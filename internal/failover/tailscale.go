package failover

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/guard"
	"github.com/raydak-labs/travo/internal/tailscale"
)

// Running Tailscale next to mwan3 (ADR 0047). In its default
// nftables mode tailscaled writes native rules into ip mangle, and mwan3 cannot manage its
// chains there. So Enable stops tailscaled, switches it to iptables mode in the same
// transaction as mwan3, and starts it again; Disable and a rollback switch it back.

// Tailnet is what failover needs of Tailscale (tailscale.Service). Callers hold Exclusive.
type Tailnet interface {
	Installed(ctx context.Context) (bool, error)
	// Busy: a Tailscale install or change is in progress or was interrupted.
	Busy() (bool, error)
	Running(ctx context.Context) (bool, error)
	// ExitNode is empty for none. It and State need a running daemon.
	ExitNode(ctx context.Context) (string, error)
	State(ctx context.Context) (string, error)
	// Stop and Start wait until the daemon is gone or answers; the boot link stays.
	Stop(ctx context.Context) error
	Start(ctx context.Context) error
}

// resumeTimeout bounds one Stop and Start of tailscaled outside the apply probe.
const resumeTimeout = 60 * time.Second

var (
	// ErrTailscale: the package or its config may be half changed.
	ErrTailscale = errors.New("a Tailscale install or change is in progress or was interrupted; finish it on the Tailscale page, then enable failover")
	// ErrTailscaleDown comes with the reason Enable failed for.
	ErrTailscaleDown = errors.New("tailscaled did not start again; enabling or disabling failover retries it")
	// ErrExitNode: an exit node and failover both decide the default route.
	ErrExitNode = errors.New("a Tailscale exit node is in use; failover cannot run next to it")
)

// tailnetRun is Tailscale's part in one Enable; the zero value is "no Tailscale".
type tailnetRun struct {
	installed bool
	// wanted: tailscaled runs, starts at boot or was stopped by a failed change, so it has to
	// run after the apply.
	wanted  bool
	running bool
	// state is the settled BackendState before the stop, which has to come back; empty
	// when there is none to compare with.
	state string
	// restart: the apply stops tailscaled and starts it behind mwan3 (tailnetNeedsRestart).
	restart bool
	// guarded: this Enable holds ServiceGuard.
	guarded bool
}

// inspectTailnet reads Tailscale and refuses what failover cannot run next to. It writes
// nothing. A failed check is an error, never "absent".
func (s *Service) inspectTailnet(ctx context.Context) (tailnetRun, error) {
	if s.Tailnet == nil {
		return tailnetRun{}, nil
	}
	if busy, err := s.Tailnet.Busy(); err != nil {
		return tailnetRun{}, fmt.Errorf("tailscale guards: %w", err)
	} else if busy {
		return tailnetRun{}, ErrTailscale
	}
	var t tailnetRun
	var err error
	if t.installed, err = s.Tailnet.Installed(ctx); err != nil || !t.installed {
		return t, wrapTailnet("query", err)
	}
	if t.running, err = s.Tailnet.Running(ctx); err != nil {
		return t, wrapTailnet("running", err)
	}
	boot, err := s.Autostart.ServiceEnabled(ctx, tailscale.Package)
	if err != nil {
		return t, wrapTailnet("enabled", err)
	}
	_, owed, err := s.interrupted()
	if err != nil {
		return t, err
	}
	t.wanted = t.running || boot || owed
	if !t.running {
		return t, nil
	}
	if exit, err := s.Tailnet.ExitNode(ctx); err != nil {
		return t, wrapTailnet("exit node", err)
	} else if exit != "" {
		return t, ErrExitNode
	}
	state, err := s.Tailnet.State(ctx)
	if settled(state) {
		t.state = state
	}
	return t, wrapTailnet("state", err)
}

// settled: tailscaled stays in this state on its own; Starting and NoState pass.
func settled(state string) bool {
	return !slices.Contains([]string{"", "NoState", "Starting"}, state)
}

func wrapTailnet(what string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("tailscale %s: %w", what, err)
}

// tailnetNeedsRestart: tailscaled has to run after the apply, and not merely keep running.
// It keeps running through a change of the uplink order: failover is on, so tailscaled
// already runs in the committed iptables mode.
func (s *Service) tailnetNeedsRestart(ctx context.Context, t tailnetRun, installed bool, mwan3 []device.Section) (bool, error) {
	if !t.wanted || !t.running || installed {
		return t.wanted, nil
	}
	set, err := s.LoadSettings(ctx)
	if err != nil {
		return false, errors.Join(ErrUnavailable, err)
	}
	m, _, err := s.firewallMode(ctx)
	if err != nil {
		return false, err
	}
	on, err := s.Services.ServiceRunning(ctx, Package)
	return !set.Enabled || !Active(mwan3) || !on || m.Mode != tailscale.ModeIPTables, err
}

// pauseTailnet stops a running tailscaled under ServiceGuard, which stays held until the
// probe hands over (handOver) or resumeTailnet is done. A guard kept by an earlier failure
// ends here: it said that tailscaled may be stopped, and this Enable starts it.
func (s *Service) pauseTailnet(ctx context.Context, t *tailnetRun) error {
	if err := s.Guards.Clear(ServiceGuard); err != nil || !t.restart {
		return err
	}
	if err := s.acquireServiceGuard(true); err != nil {
		return err
	}
	t.guarded = true
	if !t.running {
		return nil
	}
	return wrapTailnet("stop", s.Tailnet.Stop(ctx))
}

// handOver releases ServiceGuard right before mwan3 starts. From here on the transaction
// guards the change: after a daemon crash its watchdog restores the configs, and Reconcile,
// which a kept ServiceGuard would block, stops mwan3 and starts tailscaled again.
func (s *Service) handOver(t *tailnetRun) error {
	if !t.guarded {
		return nil
	}
	if err := s.Guards.Release(ServiceGuard); err != nil {
		return err
	}
	t.guarded = false
	return nil
}

// tailnetBack proves the apply left Tailscale as it was: same state, no exit node.
func (s *Service) tailnetBack(ctx context.Context, t *tailnetRun) error {
	if !t.wanted {
		return nil
	}
	if t.state != "" {
		if state, err := s.Tailnet.State(ctx); err != nil {
			return probeErr(CheckTailscale, "tailscale state: %w", err)
		} else if state != t.state {
			return probeErr(CheckTailscale, "tailscale is %s, was %s", state, t.state)
		}
	}
	if exit, err := s.Tailnet.ExitNode(ctx); err != nil {
		return probeErr(CheckTailscale, "tailscale exit node: %w", err)
	} else if exit != "" {
		return probeErr(CheckTailscale, "tailscale has an exit node set")
	}
	return nil
}

// resumeTailnet restarts tailscaled after an Enable that did not apply: the restored
// fw_mode needs a restart. mwan3 stops first unless failover was on before. If tailscaled
// does not come back, the kept guard blocks Reconcile, which must not leave mwan3 running on
// its restored stock config. It finishes even if the caller went away.
func (s *Service) resumeTailnet(ctx context.Context, t *tailnetRun) error {
	if !t.restart {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	if !t.guarded {
		if err := s.acquireServiceGuard(true); err != nil {
			return err
		}
		t.guarded = true
	}
	keep, err := s.mwan3Wanted(ctx, true)
	if err != nil {
		slog.Warn("failover: cannot tell whether failover was on before; stopping mwan3", "err", err)
	}
	if running, err := s.Services.ServiceRunning(ctx, Package); err == nil && !running {
		keep = true // nothing to stop
	}
	if keep {
		return s.releaseServiceGuard(s.restartTailnet(ctx))
	}
	return s.releaseServiceGuard(s.stopMwan3NextToTailnet(ctx))
}

// mwan3Wanted: the settings and the committed config both say failover. tailscaled says
// whether tailscaled runs or is about to: outside iptables mode mwan3 cannot run next to it.
// That is what a rollback leaves when it brings back an earlier config of Travo's.
func (s *Service) mwan3Wanted(ctx context.Context, tailscaled bool) (bool, error) {
	set, err := s.LoadSettings(ctx)
	if err != nil {
		return false, err
	}
	current, err := s.UCI.Show(ctx, Config)
	if err != nil {
		return false, err
	}
	if !set.Enabled || !Active(current) {
		return false, nil
	}
	if s.Tailnet == nil {
		return true, nil
	}
	if m, ok, err := s.firewallMode(ctx); err != nil || !ok || m.Mode == tailscale.ModeIPTables {
		return err == nil, err
	}
	if !tailscaled {
		if tailscaled, err = s.Tailnet.Running(ctx); err != nil {
			return false, wrapTailnet("running", err)
		}
	}
	return !tailscaled, nil
}

// restartTailnet stops tailscaled if it runs and starts it. Callers hold ServiceGuard.
func (s *Service) restartTailnet(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), resumeTimeout)
	defer cancel()
	running, err := s.Tailnet.Running(ctx)
	if err != nil {
		return wrapTailnet("running", err)
	}
	if running {
		if err := s.Tailnet.Stop(ctx); err != nil {
			return wrapTailnet("stop", err)
		}
	}
	return wrapTailnet("start", s.Tailnet.Start(ctx))
}

// firewallMode reads tailscaled's mode; ok is false when the config or its section is absent.
func (s *Service) firewallMode(ctx context.Context) (m tailscale.FirewallMode, ok bool, err error) {
	current, err := s.UCI.Show(ctx, tailscale.Config)
	if errors.Is(err, device.ErrNotFound) {
		return m, false, nil
	}
	if err != nil {
		return m, false, wrapTailnet("config", err)
	}
	m, ok = tailscale.ParseFirewallMode(current)
	return m, ok, nil
}

// stageIPTablesMode switches tailscaled to iptables mode, under the caller's lock. A mode
// that already is iptables was the user's choice: it gets no marker, so Disable keeps it.
func (s *Service) stageIPTablesMode(ctx context.Context) error {
	m, ok, err := s.firewallMode(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("the tailscale config has no settings section")
	}
	if m.Mode == tailscale.ModeIPTables {
		return nil
	}
	if err := s.UCI.Set(ctx, tailscale.Config, tailscale.ConfigSection, tailscale.ModeOption, tailscale.ModeIPTables); err != nil {
		return err
	}
	return s.UCI.Set(ctx, tailscale.Config, tailscale.ConfigSection, tailscale.ModeMarker, "1")
}

func (s *Service) stageNFTablesMode(ctx context.Context) error {
	if err := s.UCI.Set(ctx, tailscale.Config, tailscale.ConfigSection, tailscale.ModeOption, tailscale.ModeNFTables); err != nil {
		return err
	}
	return s.UCI.DeleteOption(ctx, tailscale.Config, tailscale.ConfigSection, tailscale.ModeMarker)
}

// revertTailnet undoes stageIPTablesMode once mwan3 is stopped and its chains are gone, and
// restarts a running tailscaled to apply it. Without the marker there is nothing to undo.
// interrupted: an earlier change kept the guard and may have left tailscaled stopped, so one
// that starts at boot or ran before (owed) is started again even when the marker is gone.
// Callers hold ServiceGuard.
func (s *Service) revertTailnet(ctx context.Context, interrupted, owed bool) error {
	if s.Tailnet == nil {
		return nil
	}
	m, _, err := s.firewallMode(ctx)
	if err != nil {
		return err
	}
	restart := false // read before the marker goes: a failed read has to stay retryable
	switch {
	case interrupted:
		restart, err = s.tailnetWanted(ctx, owed)
	case m.Marked:
		restart, err = s.Tailnet.Running(ctx)
	}
	if err != nil {
		return wrapTailnet("running", err)
	}
	if m.Marked {
		if err := s.Txns.Apply(ctx, []string{tailscale.Config}, s.stageNFTablesMode); err != nil {
			return wrapTailnet("firewall mode", err)
		}
	}
	if !restart {
		return nil
	}
	if err := s.Guards.Clear(ServiceGuard); err != nil { // write it again, now owing tailscaled
		return err
	}
	if err := s.acquireServiceGuard(true); err != nil {
		return err
	}
	return s.restartTailnet(ctx)
}

// stopUnwanted stops an mwan3 that failover does not want, usually after a rollback, and
// restarts tailscaled so it picks up the restored mode. A tailscaled that a crash during
// Enable left stopped is still boot-enabled, and starts again here.
func (s *Service) stopUnwanted(ctx context.Context) error {
	s.Exclusive.Lock()
	defer s.Exclusive.Unlock()
	restart, readErr := s.tailnetWanted(ctx, false)
	if err := s.acquireServiceGuard(restart); err != nil {
		return err
	}
	if !restart {
		return s.releaseServiceGuard(errors.Join(readErr, s.mwan3Actions(ctx, "stop", "disable")))
	}
	return s.releaseServiceGuard(s.stopMwan3NextToTailnet(ctx))
}

// stopMwan3NextToTailnet stops tailscaled, then mwan3, and starts tailscaled again. mwan3's
// own stop cannot clean its chains next to tailscaled's nftables rules. mwan3 stops whatever
// tailscaled does. Callers hold ServiceGuard.
func (s *Service) stopMwan3NextToTailnet(ctx context.Context) error {
	if running, err := s.Tailnet.Running(ctx); err == nil && running {
		if err := s.Tailnet.Stop(ctx); err != nil {
			slog.Warn("failover: tailscaled did not stop before mwan3", "err", err)
		}
	}
	return errors.Join(s.mwan3Actions(ctx, "stop", "disable"), s.restartTailnet(ctx))
}

// interrupted: an earlier change kept ServiceGuard; owed: it had stopped tailscaled.
func (s *Service) interrupted() (kept, owed bool, err error) {
	held, err := s.Guards.Stale()
	i := slices.IndexFunc(held, func(g guard.Info) bool { return g.Name == ServiceGuard })
	return i >= 0, i >= 0 && held[i].Detail[owedDetail] != "", err
}

// tailnetWanted: Tailscale is installed and runs, starts at boot or is owed. An interrupted
// Tailscale change is left to the user's retry.
func (s *Service) tailnetWanted(ctx context.Context, owed bool) (bool, error) {
	if s.Tailnet == nil {
		return false, nil
	}
	if busy, err := s.Tailnet.Busy(); err != nil || busy {
		return false, err
	}
	if on, err := s.Tailnet.Installed(ctx); err != nil || !on {
		return false, err
	}
	if on, err := s.Tailnet.Running(ctx); err != nil || on || owed {
		return err == nil, err
	}
	return s.Autostart.ServiceEnabled(ctx, tailscale.Package)
}

// Enabled reports that failover is chosen or mwan3 still runs, which after a rollback or a
// failed disable outlasts the choice until it is stopped (ADR 0047).
func (s *Service) Enabled(ctx context.Context) (bool, error) {
	set, err := s.LoadSettings(ctx)
	if err != nil || set.Enabled {
		return set.Enabled, err
	}
	return s.Services.ServiceRunning(ctx, Package)
}
