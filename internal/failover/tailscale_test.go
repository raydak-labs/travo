package failover

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/pkgmgr"
	"github.com/raydak-labs/travo/internal/tailscale"
	"github.com/raydak-labs/travo/internal/txn"
)

func TestEnableSwitchesARunningTailscale(t *testing.T) {
	r := loggedInRig(t)
	r.s.Mangle = loggedMangle{r.d, r.d}
	r.txns.onCommit = func() { r.d.ServiceActions = append(r.d.ServiceActions, "commit") }
	st, err := r.s.Enable(t.Context(), twoUplinks)
	if err != nil || st.State != txn.Pending {
		t.Fatalf("enable = %+v, %v (probe %v)", st, err, r.txns.probeErr)
	}
	want := []string{"tailscale stop", "read mangle", "commit", "mwan3 restart", "tailscale start"}
	if !slices.Equal(r.d.ServiceActions, want) {
		t.Fatalf("order = %v, want %v", r.d.ServiceActions, want)
	}
	if got := r.mode(t); got != switched {
		t.Fatalf("mode = %+v", got)
	}
	if !slices.Contains(r.txns.configs, tailscale.Config) || !r.kmod(t) || r.state(t) != tailscale.StateRunning {
		t.Fatalf("configs %v, kmod %v, state %s", r.txns.configs, r.kmod(t), r.state(t))
	}
	r.noGuards(t)
}

func TestEnableLeavesAStoppedTailscaleOff(t *testing.T) {
	r := tailscaleRig(t, false, false)
	if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
		t.Fatal(err)
	}
	if got := r.mode(t); got != switched || !r.kmod(t) {
		t.Fatalf("mode = %+v, kmod %v", got, r.kmod(t))
	}
	if r.tailscaled(t) || !slices.Equal(r.d.ServiceActions, []string{"mwan3 restart"}) {
		t.Fatalf("actions = %v", r.d.ServiceActions)
	}
	r.noGuards(t)
}

func TestTailscaleKeepsRunningOnlyWhereFailoverIsOn(t *testing.T) {
	running := tailnetRun{installed: true, wanted: true, running: true}
	for name, tc := range map[string]struct {
		set       func(*rig)
		run       tailnetRun
		installed bool
		want      bool
	}{
		"failover on":           {func(*rig) {}, running, false, false},
		"module just installed": {func(*rig) {}, running, true, true},
		"boot-enabled, stopped": {func(*rig) {}, tailnetRun{installed: true, wanted: true}, false, true},
		"not wanted":            {func(*rig) {}, tailnetRun{installed: true}, true, false},
		"failover off":          {func(r *rig) { _ = r.s.saveSettings(Settings{Uplinks: twoUplinks}) }, running, false, true},
		"mwan3 stopped":         {func(r *rig) { r.d.SetService(Package, true, false) }, running, false, true},
		"mwan3 config not ours": {func(r *rig) { _ = r.d.DeleteSection(t.Context(), Config, Policy) }, running, false, true},
		"tailscale in nftables": {func(r *rig) { _ = r.s.stageNFTablesMode(t.Context()) }, running, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			r := loggedInRig(t)
			if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
				t.Fatal(err)
			}
			tc.set(r)
			got, err := r.s.tailnetNeedsRestart(t.Context(), tc.run, tc.installed, show(t, r.d))
			if err != nil || got != tc.want {
				t.Fatalf("restart = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

// A tailscaled that starts at boot has to run next to mwan3 too, so the probe starts it.
func TestEnableStartsABootEnabledTailscale(t *testing.T) {
	r := tailscaleRig(t, true, false)
	if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.d.ServiceActions, []string{"mwan3 restart", "tailscale start"}) {
		t.Fatalf("actions = %v", r.d.ServiceActions)
	}
	r.noGuards(t)
}

func TestEnableWithoutTailscaleTouchesNothingOfIt(t *testing.T) {
	for name, tailnet := range map[string]bool{"package absent": true, "no support on the device": false} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, true)
			if !tailnet {
				r.s.Tailnet = nil
			}
			if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
				t.Fatal(err)
			}
			if slices.Contains(r.txns.configs, tailscale.Config) || r.kmod(t) {
				t.Fatalf("configs %v, kmod %v", r.txns.configs, r.kmod(t))
			}
			if err := r.s.Disable(t.Context()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestEnableRefusesBeforeAnyWrite(t *testing.T) {
	for name, tc := range map[string]struct {
		rig  func(*testing.T) *rig
		set  func(*testing.T, *rig)
		want error
	}{
		"change unfinished": {loggedInRig, func(t *testing.T, r *rig) {
			if err := r.s.Guards.Acquire(tailscale.ChangeGuard); err != nil {
				t.Fatal(err)
			}
		}, ErrTailscale},
		"exit node": {loggedInRig, func(t *testing.T, r *rig) {
			if err := r.tsCLI.Set(t.Context(), []string{"--exit-node=100.64.0.2"}); err != nil {
				t.Fatal(err)
			}
		}, ErrExitNode},
		"flash full": {loggedInRig, func(_ *testing.T, r *rig) {
			r.s.FreeBytes = func() (uint64, error) { return NeedFree - 1, nil }
		}, ErrNoSpace},
		"network name taken": {loggedInRig, func(t *testing.T, r *rig) {
			if err := r.d.Load(t.Context(), NetworkConfig, []device.Section{{Name: RouteSelf, Type: "interface"}}); err != nil {
				t.Fatal(err)
			}
		}, ErrConflict},
		"transaction pending": {loggedInRig, func(t *testing.T, r *rig) {
			if err := r.s.Guards.Acquire(txn.GuardName); err != nil {
				t.Fatal(err)
			}
		}, txn.ErrActive},
		"package operation": {loggedInRig, func(t *testing.T, r *rig) {
			if err := r.s.Guards.Acquire("catalog-package-in-progress"); err != nil {
				t.Fatal(err)
			}
		}, txn.ErrGuarded},
	} {
		t.Run(name, func(t *testing.T) {
			r := tc.rig(t)
			tc.set(t, r)
			guards, _ := r.s.Guards.Stale()
			hadKmod := r.kmod(t)
			if _, err := r.s.Enable(t.Context(), twoUplinks); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if len(r.d.ServiceActions) != 0 || r.kmod(t) != hadKmod || r.mode(t) != stock || !r.tailscaled(t) || Active(show(t, r.d)) {
				t.Fatalf("refusal wrote: actions %v, kmod %v, mode %+v", r.d.ServiceActions, r.kmod(t), r.mode(t))
			}
			if on, _ := r.s.Enabled(t.Context()); on {
				t.Fatal("refusal saved the settings")
			}
			if left, _ := r.s.Guards.Stale(); len(left) != len(guards) {
				t.Fatalf("guards = %+v", left)
			}
		})
	}
}

// Every way out of Enable without a pending apply leaves tailscaled running in its old mode.
func TestFailedEnableBringsTailscaleBack(t *testing.T) {
	for name, tc := range map[string]struct {
		set  func(*rig)
		want []string
	}{
		"mangle unreadable before the apply": {func(r *rig) { r.d.MangleErr = errors.New("table `mangle' is incompatible") },
			[]string{"tailscale stop", "tailscale start"}},
		"probe fails": {func(r *rig) { r.d.MWAN3Offline = []string{"wwan"} },
			[]string{"tailscale stop", "mwan3 restart", "tailscale start", "tailscale stop", "mwan3 stop", "mwan3 disable", "tailscale start"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := loggedInRig(t)
			tc.set(r)
			if _, err := r.s.Enable(t.Context(), twoUplinks); err == nil {
				t.Fatal("want error")
			}
			if !slices.Equal(r.d.ServiceActions, tc.want) {
				t.Fatalf("actions = %v, want %v", r.d.ServiceActions, tc.want)
			}
			if !r.tailscaled(t) || r.state(t) != tailscale.StateRunning || r.mode(t) != stock {
				t.Fatalf("tailscaled %v, mode %+v", r.tailscaled(t), r.mode(t))
			}
			r.noGuards(t)
		})
	}
}

// The restart after a failure must not die with the request that caused it.
func TestTailscaleComesBackAfterTheCallerLeft(t *testing.T) {
	r := loggedInRig(t)
	r.s.Tailnet = &faultyTailnet{Tailnet: r.ts}
	r.s.Services = ctxServices{r.d}
	ctx, cancel := context.WithCancel(t.Context())
	r.txns.onCommit = cancel
	if _, err := r.s.Enable(ctx, twoUplinks); err == nil {
		t.Fatal("want error")
	}
	if !r.tailscaled(t) || r.mode(t) != stock {
		t.Fatalf("tailscaled %v, mode %+v", r.tailscaled(t), r.mode(t))
	}
	r.noGuards(t)
}

func TestTailscaleThatDoesNotComeBackRollsBack(t *testing.T) {
	for name, tailnet := range map[string]*faultyTailnet{
		"other state": {after: tailscale.StateNeedsLogin},
		"exit node":   {exitAfter: "nMock1CNTRL"},
		"no start":    {startErr: errors.New("tailscaled not answering")},
	} {
		t.Run(name, func(t *testing.T) {
			r := loggedInRig(t)
			tailnet.Tailnet = r.ts
			r.s.Tailnet = tailnet
			st, err := r.s.Enable(t.Context(), twoUplinks)
			var pe *ProbeError
			if st.State != txn.RolledBack || !errors.As(err, &pe) || pe.Check != CheckTailscale {
				t.Fatalf("enable = %+v, %v", st, err)
			}
			if r.mode(t) != stock {
				t.Fatalf("mode = %+v", r.mode(t))
			}
			// A restart that fails as well is not hidden: the card shows "Last change unfinished".
			// mwan3 must not run on its restored stock config meanwhile: the guard blocks Reconcile.
			status, err := r.s.Status(t.Context())
			if err != nil || status.Blocked != (tailnet.startErr != nil) || status.Running {
				t.Fatalf("status = %+v, %v", status, err)
			}
		})
	}
}

// A new uplink order restarts mwan3 only: tailscaled already runs in the mode it needs.
func TestReapplyLeavesTailscaleRunning(t *testing.T) {
	r := loggedInRig(t)
	if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
		t.Fatal(err)
	}
	r.d.ServiceActions = nil
	if _, err := r.s.Enable(t.Context(), twoUplinks); !errors.Is(err, txn.ErrNoChanges) {
		t.Fatalf("same order: %v", err)
	}
	if len(r.d.ServiceActions) != 0 {
		t.Fatalf("an unchanged order acted: %v", r.d.ServiceActions)
	}
	if _, err := r.s.Enable(t.Context(), []string{"wwan", "wan"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.d.ServiceActions, []string{"mwan3 restart"}) {
		t.Fatalf("new order: %v", r.d.ServiceActions)
	}
	r.noGuards(t)
}

func TestEnableTreatsAFailedTailscaleReadAsAnError(t *testing.T) {
	for _, read := range []string{"running", "exit", "state"} {
		t.Run(read, func(t *testing.T) {
			r := loggedInRig(t)
			r.s.Tailnet = &faultyTailnet{Tailnet: r.ts, readErr: read}
			if _, err := r.s.Enable(t.Context(), twoUplinks); err == nil {
				t.Fatal("want error")
			}
			if len(r.d.ServiceActions) != 0 || r.kmod(t) {
				t.Fatalf("acted: %v", r.d.ServiceActions)
			}
		})
	}
}

func TestOnlyASettledStateHasToComeBack(t *testing.T) {
	for state, want := range map[string]bool{
		"": false, "NoState": false, "Starting": false,
		tailscale.StateRunning: true, tailscale.StateNeedsLogin: true, tailscale.StateStopped: true,
	} {
		if got := settled(state); got != want {
			t.Errorf("settled(%q) = %v", state, got)
		}
	}
}

// failingInstall fails the install of one package.
type failingInstall struct {
	*pkgmgr.Mock
	pkg string
}

func (f failingInstall) Install(ctx context.Context, pkg string) error {
	if pkg == f.pkg {
		return errors.New("apk: unable to select packages")
	}
	return f.Mock.Install(ctx, pkg)
}

func TestAFailedModuleInstallKeepsTheGuardAndTailscale(t *testing.T) {
	r := loggedInRig(t)
	r.s.Packages = failingInstall{Mock: r.pm, pkg: tailscale.ModeKmod}
	if _, err := r.s.Enable(t.Context(), twoUplinks); err == nil {
		t.Fatal("want error")
	}
	if held, err := r.s.guardHeld(InstallGuard); err != nil || !held || len(r.d.ServiceActions) != 0 || !r.tailscaled(t) {
		t.Fatalf("guard %v %v, actions %v", held, err, r.d.ServiceActions)
	}
	r.s.Packages = r.pm
	if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
		t.Fatalf("retry: %v", err)
	}
	r.noGuards(t)
}

// failingQuery fails the version query of one package.
type failingQuery struct {
	*pkgmgr.Mock
	pkg string
}

func (f failingQuery) Version(ctx context.Context, pkg string) (string, error) {
	if pkg == f.pkg {
		return "", errors.New("apk: database locked")
	}
	return f.Mock.Version(ctx, pkg)
}

func TestEnableTreatsAFailedTailscaleQueryAsAnError(t *testing.T) {
	r := newRig(t, true)
	r.ts.Packages = failingQuery{Mock: r.pm, pkg: tailscale.Package}
	if _, err := r.s.Enable(t.Context(), twoUplinks); err == nil {
		t.Fatal("want error")
	}
	if on, _ := r.s.Enabled(t.Context()); on || len(r.d.ServiceActions) != 0 {
		t.Fatal("enabled past a failed check")
	}
}

func TestAFailedModuleQueryIsNotAbsent(t *testing.T) {
	r := loggedInRig(t)
	r.s.Packages = failingQuery{Mock: r.pm, pkg: tailscale.ModeKmod}
	if _, err := r.s.Enable(t.Context(), twoUplinks); err == nil || r.kmod(t) || len(r.d.ServiceActions) != 0 {
		t.Fatalf("err = %v, kmod %v, actions %v", err, r.kmod(t), r.d.ServiceActions)
	}
}
