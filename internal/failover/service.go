package failover

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/raydak-labs/travo/internal/atomicfile"
	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/guard"
	"github.com/raydak-labs/travo/internal/pkgmgr"
	"github.com/raydak-labs/travo/internal/tailscale"
	"github.com/raydak-labs/travo/internal/txn"
)

const (
	// Package is the OpenWrt package and its init script.
	Package = "mwan3"
	// InstallGuard covers the package install and the immediate stop of its stock config.
	InstallGuard = "failover-install-in-progress"
	// ServiceGuard covers starting, stopping, enabling or disabling mwan3.
	ServiceGuard = "failover-service-in-progress"
	// ProbeWait bounds the apply probe: mwan3 start, hotplug of every uplink and a real
	// outbound probe (connectivity), each a few seconds on the AXT1800.
	ProbeWait = 45 * time.Second
	// disableTimeout bounds stopping mwan3 plus one restart of tailscaled (resumeTimeout).
	disableTimeout = 2 * time.Minute
)

var (
	ErrUnavailable = errors.New("failover is unavailable")
	// ErrOffline: the apply proof is a real outbound request, so it needs one before.
	ErrOffline = errors.New("enable failover while the router is online")
	ErrBusy    = errors.New("a failover install or service change did not finish")
	ErrNotUp   = errors.New("failover did not verify after apply")
)

// Transactions is the slice of txn.Manager failover needs. Apply (no confirm) only switches
// Tailscale's firewall mode back.
type Transactions interface {
	Begin(ctx context.Context, summary string, configs []string, stage func(context.Context) error, probe txn.Probe) (txn.Status, error)
	Apply(ctx context.Context, configs []string, stage func(context.Context) error) error
	// Reap drops the guard of a transaction whose window expired and is restored.
	Reap(ctx context.Context)
}

// Service owns the failover JSON and drives mwan3 through the ports.
type Service struct {
	UCI      device.UCI
	Reorder  device.UCIReorderer
	Ubus     device.Ubus
	Services device.Services
	// Runtime reads mwan3's tracking and mangle rules for the apply probe.
	Runtime device.MWAN3Reader
	// Rules reads the kernel's policy rules for the apply probe.
	Rules device.IPRuleReader
	// Mangle removes what mwan3 left in ip/ip6 mangle when disabled (ADR 0018).
	Mangle device.MangleCleaner
	// Tailnet is Tailscale next to failover; nil when this device cannot run Tailscale.
	Tailnet Tailnet
	// Autostart reads whether tailscaled starts at boot.
	Autostart device.ServiceAutostart
	Packages  pkgmgr.PackageManager
	// FreeBytes reads free overlay space before an install.
	FreeBytes func() (uint64, error)
	Guards    guard.Dir
	Txns      Transactions
	// Online is the shared real outbound probe (connectivity.Online).
	Online func(context.Context) bool
	// Path is failover.json in the state dir.
	Path string
	// Ordered: the UCI adapter reports `uci export` order (cli yes, mock no).
	Ordered   bool
	ProbeWait time.Duration
	// Exclusive is shared with tailscale.Service: each reads the other's state and changes
	// tailscaled only while holding it (ADR 0047). Taken after mu.
	Exclusive *sync.Mutex

	mu          sync.Mutex
	bootEnabled bool
	// rescued: Reconcile already tried rescueStock for the guard that is held.
	rescued bool
}

// DefaultSettings: off, wan before wwan.
var DefaultSettings = Settings{Uplinks: []string{"wan", "wwan"}}

// LoadSettings reads failover.json; absence is the default, a torn file is an error.
func (s *Service) LoadSettings() (Settings, error) {
	var st Settings
	err := atomicfile.ReadJSON(s.Path, &st)
	if errors.Is(err, fs.ErrNotExist) {
		return Settings{Enabled: DefaultSettings.Enabled, Uplinks: slices.Clone(DefaultSettings.Uplinks)}, nil
	}
	if err != nil {
		return Settings{}, err
	}
	if st.Uplinks == nil {
		st.Uplinks = []string{}
	}
	return st, st.Validate()
}

func (s *Service) saveSettings(st Settings) error {
	return atomicfile.WriteJSON(s.Path, st, 0o600)
}

func (s *Service) ready() bool {
	return s.UCI != nil && s.Reorder != nil && s.Ubus != nil && s.Services != nil && s.Runtime != nil && s.Rules != nil && s.Mangle != nil && s.Autostart != nil && s.Packages != nil && s.FreeBytes != nil &&
		s.Txns != nil && s.Online != nil && s.Exclusive != nil && s.Guards.Path != "" && s.Path != ""
}

// Enable installs what is missing and applies the settings in one transaction over mwan3,
// network (the route rules, routes.go) and tailscale (its firewall mode, tailscale.go) the
// user confirms. The request is the explicit retry: once no check refuses it, it clears kept
// failover guards by name.
// Unless the apply is pending, a paused tailscaled runs again when Enable returns.
func (s *Service) Enable(ctx context.Context, uplinks []string) (txn.Status, error) {
	if !s.ready() {
		return txn.Status{}, ErrUnavailable
	}
	set := Settings{Enabled: true, Uplinks: uplinks}
	if err := set.Validate(); err != nil {
		return txn.Status{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Exclusive.Lock() // held through the apply: Tailscale cannot change before the settings say enabled
	defer s.Exclusive.Unlock()
	tailnet, err := s.prepare(ctx, set)
	if err != nil {
		return txn.Status{}, err
	}
	var st txn.Status
	if err = s.pauseTailnet(ctx, &tailnet); err == nil {
		st, err = s.apply(ctx, set, &tailnet)
	}
	if err == nil && st.State == txn.Pending {
		s.bootEnabled = false // enable at boot only after the user confirms (reconciler)
		return st, s.saveSettings(set)
	}
	if rerr := s.resumeTailnet(ctx, &tailnet); rerr != nil {
		slog.Warn("failover: Tailscale did not start again after a failed enable", "err", rerr)
		if errors.Is(err, txn.ErrNoChanges) {
			return st, rerr // not the harmless answer
		}
		err = errors.Join(err, ErrTailscaleDown, rerr)
	}
	return st, err
}

// prepare runs every check that needs no paused tailscaled, and installs the packages.
func (s *Service) prepare(ctx context.Context, set Settings) (tailnetRun, error) {
	tailnet, err := s.inspectTailnet(ctx)
	if err != nil {
		return tailnetRun{}, err
	}
	s.Txns.Reap(ctx)
	if err := s.Guards.Check(refusePending(ctx)); err != nil {
		return tailnetRun{}, err
	}
	if !s.Online(ctx) {
		return tailnetRun{}, ErrOffline
	}
	if err := s.refuseSharedSubnet(ctx, set.Uplinks); err != nil {
		return tailnetRun{}, err
	}
	if err := s.refuseSharedMetric(ctx, set.Uplinks); err != nil {
		return tailnetRun{}, err
	}
	if err := s.refuseForeignRoutes(ctx, set.Uplinks); err != nil {
		return tailnetRun{}, err
	}
	installed, err := s.install(ctx, tailnet.installed)
	if err != nil {
		return tailnetRun{}, err
	}
	current, err := s.UCI.Show(ctx, Config)
	if err != nil {
		return tailnetRun{}, errors.Join(ErrUnavailable, err)
	}
	plan, err := PlanApply(current, set)
	if err != nil {
		return tailnetRun{}, err
	}
	if tailnet.restart, err = s.tailnetNeedsRestart(ctx, tailnet, installed, current); err != nil {
		return tailnetRun{}, err
	}
	for _, w := range plan.Warnings {
		slog.Warn("failover: mwan3 section taken over", "section", w.Section, "reason", w.Reason)
	}
	return tailnet, nil
}

// refusePending refuses what Begin would, before anything is installed or stopped.
func refusePending(ctx context.Context) func([]guard.Info) error {
	return func(held []guard.Info) error {
		if slices.ContainsFunc(held, func(g guard.Info) bool { return g.Name == txn.GuardName }) {
			return txn.ErrActive
		}
		// The failed install of failover itself is what this request retries.
		held = slices.DeleteFunc(slices.Clone(held), func(g guard.Info) bool { return g.Name == InstallGuard })
		return txn.Conflicts(ctx)(held)
	}
}

// apply needs tailscaled out of nftables mode: its native rules would make
// clearStaleBaseChains refuse.
func (s *Service) apply(ctx context.Context, set Settings, tailnet *tailnetRun) (txn.Status, error) {
	if err := s.clearStaleBaseChains(ctx); err != nil {
		return txn.Status{}, err
	}
	configs := []string{Config, NetworkConfig}
	if tailnet.installed {
		configs = append(configs, tailscale.Config)
	}
	var plan Plan
	return s.Txns.Begin(ctx, "Enable failover: "+fmt.Sprint(set.Uplinks), configs,
		func(c context.Context) (err error) {
			if plan, err = s.stagePlan(c, set); err != nil || !tailnet.installed {
				return err
			}
			return s.stageIPTablesMode(c)
		},
		func(c context.Context) error { return s.prove(c, &plan, tailnet) })
}

// prove starts mwan3 on the committed config, then waits until every managed section reads
// back as planned, mwan3 runs, tracks every uplink online, routes by travo_failover
// (CheckRuntime) and a real outbound probe is online. A paused tailscaled starts after
// mwan3 and has to come back as it was.
func (s *Service) prove(ctx context.Context, plan *Plan, tailnet *tailnetRun) error {
	if err := s.handOver(tailnet); err != nil {
		return err
	}
	if err := s.Services.ServiceAction(ctx, Package, "restart"); err != nil {
		return err
	}
	wait := s.ProbeWait
	if wait <= 0 {
		wait = ProbeWait
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	if tailnet.restart {
		if err := s.Tailnet.Start(ctx); err != nil {
			err = probeErr(CheckTailscale, "tailscaled did not start: %w", err)
			logProbeFailure(err)
			return errors.Join(ErrNotUp, err)
		}
	}
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	var last error
	for {
		if last = s.verified(ctx, plan); last == nil {
			last = s.tailnetBack(ctx, tailnet)
		}
		if last == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			logProbeFailure(last)
			return errors.Join(ErrNotUp, last, ctx.Err())
		case <-tick.C:
		}
	}
}

func (s *Service) verified(ctx context.Context, plan *Plan) error {
	current, err := s.UCI.Show(ctx, Config)
	if err != nil {
		return &ProbeError{Check: CheckConfig, Err: err}
	}
	if err := Verify(current, *plan, s.Ordered); err != nil {
		return &ProbeError{Check: CheckConfig, Err: err}
	}
	if running, err := s.Services.ServiceRunning(ctx, Package); err != nil || !running {
		return &ProbeError{Check: CheckService, Err: errors.Join(errors.New("mwan3 is not running"), err)}
	}
	if err := s.runtimeVerified(ctx, plan); err != nil {
		return err
	}
	if !s.Online(ctx) {
		return probeErr(CheckOutbound, "no internet through the failover policy")
	}
	return nil
}

// Disable records the choice, stops mwan3 (guarded) and removes the mwan3 chains it left
// in ip/ip6 mangle, then switches Tailscale back to its own firewall mode. The config stays:
// Travo's rules do nothing while mwan3 is stopped, and the next enable reuses them.
func (s *Service) Disable(ctx context.Context) error {
	if !s.ready() {
		return ErrUnavailable
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Exclusive.Lock()
	defer s.Exclusive.Unlock()
	set, err := s.LoadSettings()
	if err != nil {
		set = Settings{Uplinks: slices.Clone(DefaultSettings.Uplinks)}
	}
	set.Enabled = false
	if err := s.saveSettings(set); err != nil {
		return err
	}
	interrupted, owed, err := s.interrupted()
	if err != nil {
		return err
	}
	if err := s.Guards.Clear(ServiceGuard); err != nil {
		return err
	}
	if err := s.acquireServiceGuard(owed); err != nil {
		return err
	}
	// Finish even if the caller went away: half a disable leaves the guard behind.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), disableTimeout)
	defer cancel()
	return s.releaseServiceGuard(s.disable(ctx, interrupted, owed))
}

// disable runs under one ServiceGuard: a step that failed is retried by the next Disable,
// which learns from the kept guard that tailscaled may be stopped.
func (s *Service) disable(ctx context.Context, interrupted, owed bool) error {
	if _, err := s.Packages.Version(ctx, Package); !errors.Is(err, pkgmgr.ErrNotInstalled) {
		if err := s.mwan3Actions(ctx, "stop", "disable"); err != nil {
			return err
		}
	}
	if err := s.cleanMangle(ctx); err != nil {
		return err
	}
	// mwan3 is stopped or absent, so a failed install of it is settled. Its guard would
	// refuse the Tailscale mode change.
	if err := s.Guards.Clear(InstallGuard); err != nil {
		return err
	}
	return s.revertTailnet(ctx, interrupted, owed)
}

// serviceActions runs mwan3 init actions under ServiceGuard.
func (s *Service) serviceActions(ctx context.Context, actions ...string) error {
	if err := s.acquireServiceGuard(false); err != nil {
		return err
	}
	return s.releaseServiceGuard(s.mwan3Actions(ctx, actions...))
}

func (s *Service) mwan3Actions(ctx context.Context, actions ...string) error {
	for _, a := range actions {
		if err := s.Services.ServiceAction(ctx, Package, a); err != nil {
			return fmt.Errorf("%s %s: %w", Package, a, err)
		}
	}
	return nil
}

// owedDetail in ServiceGuard says that tailscaled ran before the change stopped it. A retry
// cannot see that otherwise: tailscaled may run without starting at boot.
const owedDetail = "tailscaled"

// acquireServiceGuard notes in the guard whether the change owes the user a running tailscaled.
func (s *Service) acquireServiceGuard(owed bool) error {
	s.rescued = false // a new guard, a new attempt
	var detail map[string]string
	if owed {
		detail = map[string]string{owedDetail: "start"}
	}
	if err := s.Guards.AcquireExclusiveWith(ServiceGuard, detail, nil); err != nil {
		if errors.Is(err, guard.ErrActive) {
			return ErrBusy
		}
		return fmt.Errorf("failover guard: %w", err)
	}
	return nil
}

// releaseServiceGuard ends a guarded service change: a failure keeps the guard.
func (s *Service) releaseServiceGuard(err error) error {
	if err != nil {
		return fmt.Errorf("%w (guard %s kept)", err, ServiceGuard)
	}
	return s.Guards.Release(ServiceGuard)
}
