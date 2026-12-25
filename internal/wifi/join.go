package wifi

import (
	"context"
	"errors"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/facts"
	"github.com/raydak-labs/travo/internal/lockout"
	"github.com/raydak-labs/travo/internal/txn"
	"github.com/raydak-labs/travo/internal/uplinkpriority"
)

type Beginner interface {
	Begin(context.Context, string, []string, func(context.Context) error, txn.Probe) (txn.Status, error)
}

type JoinDeps struct {
	UCI                     device.UCI
	Ubus                    device.Ubus
	Routes                  device.LinkRouteReader
	Links                   device.LinkIndexReader
	Keys                    device.WirelessKeyWriter
	Neighbours              device.NeighbourReader
	Txns                    Beginner
	Wired                   WiredJoin
	Clock                   func() time.Time
	ProbeBudget, ProbeEvery time.Duration
}

type Security string

const (
	SecurityOpen     Security = "open"
	SecurityWPA2     Security = "wpa2"
	SecurityWPA2WPA3 Security = "wpa2_wpa3"
	SecurityWPA3     Security = "wpa3"
	SecurityOther    Security = "other"
)

type JoinRequest struct {
	SSID, BSSID, Key string
	Security         Security
	// Acknowledge overrides a lockout refusal (invariants §2); Caller is the client IP.
	Acknowledge bool
	Caller      netip.Addr
	// KeepIfWired confirms the Join without the user when Caller is proven wired and the
	// probe passed (ADR 0050). Set by the daemon, never from the request body.
	KeepIfWired bool
}

var (
	ErrSecurityUnsupported = errors.New("wifi security unsupported")
	ErrNetworkNotFound     = errors.New("wifi network not in scan")
	ErrNoFreeRadio         = errors.New("no free radio for uplink")
	ErrTransactionPending  = errors.New("transaction pending")
	ErrValidation          = errors.New("invalid join request")
	ErrFirewallUnavailable = errors.New("wifi firewall unavailable")
	macPattern             = regexp.MustCompile("^([0-9a-f]{2}:){5}[0-9a-f]{2}$")
)

type ValidationError struct{ Code string }

func (e ValidationError) Error() string { return ErrValidation.Error() }
func (e ValidationError) Unwrap() error { return ErrValidation }

func (s *Service) WithJoin(d JoinDeps) *Service {
	if d.ProbeBudget <= 0 {
		d.ProbeBudget = 30 * time.Second
	}
	if d.ProbeEvery <= 0 {
		d.ProbeEvery = time.Second
	}
	s.join = &d
	return s
}

// ValidateJoinRequest lowercases the BSSID and applies every Join input rule.
// Join and saved uplink profiles share it so both accept the same credentials.
func ValidateJoinRequest(req JoinRequest) (JoinRequest, error) {
	req.BSSID = strings.ToLower(req.BSSID)
	if err := req.validate(); err != nil {
		return JoinRequest{}, err
	}
	return req, nil
}

func (r JoinRequest) validate() error {
	if err := validSSID(r.SSID); err != nil {
		return err
	}
	if r.BSSID != "" && !macPattern.MatchString(r.BSSID) {
		return ValidationError{"wifi_bssid_invalid"}
	}
	switch r.Security {
	case SecurityOpen:
		if r.Key != "" {
			return ValidationError{"wifi_key_not_allowed"}
		}
	case SecurityWPA2, SecurityWPA2WPA3, SecurityWPA3:
		if r.Key == "" {
			return ValidationError{"wifi_key_required"}
		}
		if err := validKey(r.Key); err != nil {
			return err
		}
	default:
		return ErrSecurityUnsupported
	}
	return nil
}

func (s *Service) Join(ctx context.Context, req JoinRequest) (txn.Status, error) {
	req, err := ValidateJoinRequest(req)
	if err != nil {
		return txn.Status{}, err
	}
	if s.join == nil || s.join.Links == nil {
		return txn.Status{}, ErrUnavailable
	}
	radios, err := s.joinRadios(ctx)
	if err != nil {
		return txn.Status{}, err
	}
	scan, err := s.Scan(ctx)
	if err != nil {
		return txn.Status{}, ErrUnavailable
	}
	bands := joinBands(scan, req)
	if len(bands) == 0 {
		return txn.Status{}, ErrNetworkNotFound
	}
	if _, err = s.prepareJoin(ctx, req, radios, bands); err != nil {
		return txn.Status{}, err
	}
	var plan joinPlan
	var oldLinks map[int]struct{}
	wired := false
	st, err := s.join.Txns.Begin(ctx, "wifi: join "+req.SSID, []string{"wireless", "network", "firewall"}, func(ctx context.Context) error {
		radios, err := s.joinRadios(ctx)
		if err != nil {
			return err
		}
		if plan, err = s.prepareJoin(ctx, req, radios, bands); err != nil {
			return err
		}
		wired = req.KeepIfWired && s.callerWired(ctx, req.Caller)
		links, err := s.join.Links.LinkIndices(ctx)
		if err != nil || len(links) == 0 {
			return ErrUnavailable
		}
		oldLinks = make(map[int]struct{}, len(links))
		for _, index := range links {
			oldLinks[index] = struct{}{}
		}
		return s.stageWrites(ctx, plan.writes, req.Key)
	}, func(ctx context.Context) error { return s.probe(plan, oldLinks)(ctx) })
	if errors.Is(err, txn.ErrActive) {
		return st, ErrTransactionPending
	}
	// Pending means the probe passed. The Join may have changed the caller's path: prove it again.
	if err == nil && wired && st.State == txn.Pending && s.callerWired(ctx, req.Caller) {
		return s.keep(st), nil
	}
	return st, err
}

func (s *Service) joinRadios(ctx context.Context) ([]facts.Radio, error) {
	raw, err := s.join.Ubus.Call(ctx, "network.wireless", "status", nil)
	if err != nil {
		return nil, ErrUnavailable
	}
	radios, err := facts.ParseWirelessRadios(raw)
	if err != nil {
		return nil, ErrUnavailable
	}
	return radios, nil
}

func joinBands(scan ScanResult, req JoinRequest) []string {
	for _, network := range scan.Networks {
		if network.SSID != req.SSID {
			continue
		}
		if req.BSSID == "" {
			return network.Bands
		}
		for _, ap := range network.AccessPoints {
			if strings.EqualFold(ap.BSSID, req.BSSID) {
				return []string{ap.Band}
			}
		}
	}
	return nil
}

// joinPlan is a staged join: the STA radio and section, the writes in an order that
// never stages an enabled AP and STA on one radio, and the APs the probe must prove.
type joinPlan struct {
	radio, section string
	writes         []uciWrite
	expect         []apExpectation
}

func (s *Service) prepareJoin(ctx context.Context, req JoinRequest, radios []facts.Radio, bands []string) (joinPlan, error) {
	wireless, err := s.join.UCI.Show(ctx, "wireless")
	if err != nil {
		return joinPlan{}, ErrUnavailable
	}
	network, err := s.join.UCI.Show(ctx, "network")
	if err != nil {
		return joinPlan{}, ErrUnavailable
	}
	firewall, err := s.join.UCI.Show(ctx, "firewall")
	if err != nil {
		return joinPlan{}, ErrUnavailable
	}
	caller := classifyCaller(ctx, s.join.Ubus, s.join.Neighbours, apNetworks(wireless), req.Caller)
	layout := joinLayout(radios, bands, wireless, caller)
	if layout.radio == "" {
		return joinPlan{}, ErrNoFreeRadio
	}
	radio := layout.radio
	metric, err := uplinkpriority.LookupMetric(ctx, s.join.UCI, "wwan")
	if err != nil {
		return joinPlan{}, ErrUnavailable
	}
	writes, before, after, err := planJoin(wireless, network, firewall, req, radio, metric)
	if err != nil {
		return joinPlan{}, err
	}
	if layout.changesAPs() || movesUplinkSTA(wireless, radio) {
		writes = displaceWrites(wireless, writes, layout)
	}
	// A moved AP drops its clients: it does not count as the caller's AP staying up.
	markAPsDown(after, layout.disabled)
	for _, m := range layout.moves {
		markAPsDown(after, []string{m.section})
	}
	// A restored AP counts as up: the probe proves it, or the Join rolls back.
	markAPsUp(after, layout.restored)
	if err := checkJoinLockout(caller, withIfnames(ctx, s.join.Ubus, before), after, req.Acknowledge); err != nil {
		return joinPlan{}, err
	}
	section := "wwan"
	if sta := uplinkSections(wireless); len(sta) > 0 {
		section = sta[0].Name
	}
	return joinPlan{radio: radio, section: section, writes: writes, expect: joinAPExpectations(wireless, layout.disabled, layout.restored)}, nil
}

// joinLayout picks the STA radio (a free radio, else a reconcile where every enabled AP on
// a radio moves to one target, else a displace) and what the Join restores on the radios
// the uplink STA leaves. An empty radio means no layout works.
func joinLayout(radios []facts.Radio, bands []string, wireless []device.Section, caller lockout.Caller) displacePlan {
	plan := displacePlan{radio: pickRadio(radios, bands, wireless)}
	if plan.radio == "" {
		if radio, target, moved := reconcileRadio(radios, bands, wireless); radio != "" {
			plan.radio = radio
			for _, section := range moved {
				plan.moves = append(plan.moves, apMove{section: section, target: target})
			}
		} else if plan = displaceRadio(radios, bands, wireless, caller); plan.radio == "" {
			return plan
		}
	}
	plan.restored, plan.unmarked = vacatedRestore(radios, wireless, plan.radio, movedRoles(wireless, plan.moves))
	return plan
}

// checkJoinLockout runs only when the join takes an AP down (a move counts as down).
func checkJoinLockout(caller lockout.Caller, before, after []lockout.AP, acknowledge bool) error {
	if !disablesAP(before, after) {
		return nil
	}
	return lockout.Check(caller, lockout.Plan{Before: before, After: after}, acknowledge)
}

func (s *Service) probe(plan joinPlan, oldLinks map[int]struct{}) txn.Probe {
	return s.probeUntil("fresh STA carrier, default route and access points not proven", func(ctx context.Context) bool {
		// Every enabled AP is proven individually too: a moved AP must come up.
		return s.proven(ctx, plan.radio, plan.section, oldLinks) && s.apsProven(ctx, plan.expect)
	})
}

// probeUntil checks every ProbeEvery until proven holds; after ProbeBudget it fails with failure.
func (s *Service) probeUntil(failure string, proven func(context.Context) bool) txn.Probe {
	return func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, s.join.ProbeBudget)
		defer cancel()
		ticker := time.NewTicker(s.join.ProbeEvery)
		defer ticker.Stop()
		for {
			if ctx.Err() == nil && proven(ctx) {
				return nil
			}
			select {
			case <-ctx.Done():
				return errors.New(failure)
			case <-ticker.C:
			}
		}
	}
}

func (s *Service) proven(ctx context.Context, radio, section string, oldLinks map[int]struct{}) bool {
	radios, err := s.joinRadios(ctx)
	if err != nil {
		return false
	}
	for _, r := range radios {
		if r.Name != radio || r.Disabled {
			continue
		}
		for _, iface := range r.Ifaces {
			if iface.Section == section && iface.Mode == "sta" && iface.Ifname != "" {
				return s.provenFreshLink(ctx, iface.Ifname, oldLinks)
			}
		}
	}
	return false
}

func (s *Service) provenFreshLink(ctx context.Context, ifname string, oldLinks map[int]struct{}) bool {
	before, err := s.join.Links.LinkIndices(ctx)
	index := before[ifname]
	if err != nil || index <= 0 {
		return false
	}
	if _, stale := oldLinks[index]; stale || !s.provenLink(ctx, ifname) {
		return false
	}
	// A name can be reused while carrier and route checks are in flight.
	after, err := s.join.Links.LinkIndices(ctx)
	return err == nil && after[ifname] == index
}

func (s *Service) provenLink(ctx context.Context, ifname string) bool {
	raw, err := s.join.Ubus.Call(ctx, "network.device", "status", map[string]string{"name": ifname})
	if err != nil {
		return false
	}
	link, err := facts.ParseDeviceStatus(raw)
	if err != nil || !link.Present || !link.Carrier {
		return false
	}
	route, found, err := s.join.Routes.DefaultIPv4RouteVia(ctx, ifname)
	return err == nil && found && route.Device == ifname
}
