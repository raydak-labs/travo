package wifi

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/facts"
	"github.com/raydak-labs/travo/internal/lockout"
	"github.com/raydak-labs/travo/internal/txn"
)

// DisconnectRequest disconnects the WiFi uplink. Acknowledge overrides a lockout refusal
// (invariants §2); Caller is the client IP.
type DisconnectRequest struct {
	Acknowledge bool
	Caller      netip.Addr
}

// disconnectPlan is what one Disconnect stages and what its probe must then prove.
type disconnectPlan struct {
	writes       []uciWrite
	disabledSTAs []string
	expect       []apExpectation
}

// Disconnect disables the uplink STA and restores the displaced APs whose radio is free in
// one guarded transaction (ADR 0037). It plans once without the lock (fail fast, no guard),
// then again inside the transaction stage so the writes match the config the lock protects.
func (s *Service) Disconnect(ctx context.Context, req DisconnectRequest) (txn.Status, error) {
	if s.join == nil {
		return txn.Status{}, ErrUnavailable
	}
	if _, err := s.prepareDisconnect(ctx, req); err != nil {
		return txn.Status{}, err
	}
	var plan disconnectPlan
	st, err := s.join.Txns.Begin(ctx, "wifi: disconnect uplink", []string{"wireless", "network", "firewall"}, func(ctx context.Context) error {
		var err error
		if plan, err = s.prepareDisconnect(ctx, req); err != nil {
			return err
		}
		return s.stageWrites(ctx, plan.writes, "")
	}, func(ctx context.Context) error { return s.probeDisconnect(plan.disabledSTAs, plan.expect)(ctx) })
	if errors.Is(err, txn.ErrActive) {
		return st, ErrTransactionPending
	}
	return st, err
}

// prepareDisconnect plans before the lockout check, so a router without an uplink answers
// ErrNoUplink whoever asks.
func (s *Service) prepareDisconnect(ctx context.Context, req DisconnectRequest) (disconnectPlan, error) {
	wireless, err := s.join.UCI.Show(ctx, "wireless")
	if err != nil {
		return disconnectPlan{}, ErrUnavailable
	}
	radios, err := s.joinRadios(ctx)
	if err != nil {
		return disconnectPlan{}, err
	}
	writes, disabledSTAs, expect, err := planDisconnect(wireless, radios)
	if err != nil {
		return disconnectPlan{}, err
	}
	if err := s.checkDisconnectLockout(ctx, wireless, radios, req.Caller, req.Acknowledge); err != nil {
		return disconnectPlan{}, err
	}
	return disconnectPlan{writes: writes, disabledSTAs: disabledSTAs, expect: expect}, nil
}

// planDisconnect disables every enabled uplink STA, then restores each displaced AP whose
// radio is free and carries no enabled AP of its role (ADR 0037). STAs go first, so no
// staged state has an enabled AP and STA on one radio. expect lists every AP the probe must
// prove up: the restored ones and the ones already enabled on an enabled radio. An enabled
// AP loses a stale mark and nothing else; an operator-disabled AP and a displaced AP that
// cannot come back stay as they are, the latter with its mark for a later Join or Disconnect.
func planDisconnect(wireless []device.Section, radios []facts.Radio) (writes []uciWrite, disabledSTAs []string, expect []apExpectation, err error) {
	for _, s := range enabledUplinkSTAs(wireless) {
		writes = append(writes, uciWrite{"set", "wireless", s.Name, "disabled", "1"})
		disabledSTAs = append(disabledSTAs, s.Name)
	}
	if len(disabledSTAs) == 0 {
		return nil, nil, nil, ErrNoUplink
	}
	for _, ap := range wireless {
		if !isAP(ap) {
			continue
		}
		switch {
		case isDisplacedAP(ap):
			if canRestoreDisplacedAP(radios, wireless, ap) && !roleEnabledOn(wireless, ap.Options["device"], ap) {
				writes = append(writes, restoreAPWrites(ap.Name)...)
				expect = append(expect, apExpectation{section: ap.Name, enabled: true})
			}
		case ap.Options["disabled"] != "1":
			if hasDisplacedMark(ap) {
				writes = append(writes, uciWrite{"delete", "wireless", ap.Name, displacedOption, ""})
			}
			if !radioDisabled(wireless, ap.Options["device"]) {
				expect = append(expect, apExpectation{section: ap.Name, enabled: true})
			}
		}
	}
	return writes, disabledSTAs, expect, nil
}

// checkDisconnectLockout refuses, unless acknowledged, a caller on the uplink side (the STA
// it reaches the router through goes away) and a caller the STA restart layout would strand
// because an enabled AP shares a STA radio (ADR 0037). Disconnecting the only uplink alone
// strands nobody on br-lan, so it is not refused.
func (s *Service) checkDisconnectLockout(ctx context.Context, wireless []device.Section, radios []facts.Radio, ip netip.Addr, acknowledge bool) error {
	if acknowledge {
		return nil
	}
	before, after := staRestartPlan(wireless, radios)
	caller := classifyCaller(ctx, s.join.Ubus, s.join.Neighbours, apNetworks(wireless), ip)
	if caller.Method == lockout.WifiClient {
		return lockout.ErrLockoutRisk
	}
	if slices.Equal(before, after) {
		return nil
	}
	return lockout.Check(caller, lockout.Plan{Before: before, After: after}, acknowledge)
}

// probeDisconnect proves every disabled STA gone and every expected AP up individually, both
// from one network.wireless status reply per poll. No default route is required: the router
// may have no other uplink.
func (s *Service) probeDisconnect(disabledSTAs []string, expect []apExpectation) txn.Probe {
	return func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, s.join.ProbeBudget)
		defer cancel()
		ticker := time.NewTicker(s.join.ProbeEvery)
		defer ticker.Stop()
		for {
			if ctx.Err() == nil && s.disconnectProven(ctx, disabledSTAs, expect) {
				return nil
			}
			select {
			case <-ctx.Done():
				return errors.New("uplink STA absence and access points not proven")
			case <-ticker.C:
			}
		}
	}
}

// disconnectProven: an unreadable status proves nothing (fail closed).
func (s *Service) disconnectProven(ctx context.Context, disabledSTAs []string, expect []apExpectation) bool {
	radios, err := s.joinRadios(ctx)
	return err == nil && stasAbsent(radios, disabledSTAs) && s.apsProvenIn(ctx, radios, expect)
}

// stasAbsent: netifd lists only enabled interfaces, so a disabled STA still listed is not
// applied yet. An entry without section or mode could be that STA, so it proves nothing.
func stasAbsent(radios []facts.Radio, sections []string) bool {
	for _, r := range radios {
		for _, iface := range r.Ifaces {
			if iface.Section == "" || iface.Mode == "" || (iface.Mode == "sta" && slices.Contains(sections, iface.Section)) {
				return false
			}
		}
	}
	return true
}
