package tailscale

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/mock"
	"github.com/raydak-labs/travo/internal/pkgmgr"
)

func (r *rig) failover(on bool, err error) *sync.Mutex {
	mu := new(sync.Mutex)
	r.svc.Exclusive = mu
	r.svc.FailoverEnabled = func(context.Context) (bool, error) { return on, err }
	return mu
}

func TestInstallRefusedWhileFailoverIsEnabled(t *testing.T) {
	r := newRig(t)
	r.failover(true, nil)
	if err := r.svc.Install(t.Context()); !errors.Is(err, ErrFailover) {
		t.Fatalf("err = %v", err)
	}
	if v, _ := r.pkgs.Version(t.Context(), Package); v != "" || r.held(t, InstallGuard) || len(r.dev.ServiceActions) != 0 {
		t.Fatalf("refusal wrote: version %q, actions %v", v, r.dev.ServiceActions)
	}
	r.failover(false, nil)
	if err := r.svc.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// sharedMode is what failover's enable leaves: iptables mode and its kernel module.
func (r *rig) sharedMode(t *testing.T, mode string, kmod bool) {
	t.Helper()
	if err := r.dev.Load(t.Context(), Config, []device.Section{{Name: ConfigSection, Type: ConfigSection,
		Options: map[string]string{ModeOption: mode}}}); err != nil {
		t.Fatal(err)
	}
	if kmod {
		if err := r.pkgs.Install(t.Context(), ModeKmod); err != nil {
			t.Fatal(err)
		}
	}
}

// A router that enabled failover before Travo switched the mode has to apply it again first.
func TestTailscaleNeedsTheSharedModeWhileFailoverIsEnabled(t *testing.T) {
	for name, tc := range map[string]struct {
		mode string
		kmod bool
		want error
	}{
		"package default": {ModeNFTables, true, ErrFailoverNotReady},
		"no module":       {ModeIPTables, false, ErrFailoverNotReady},
		"ready":           {ModeIPTables, true, nil},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.installed(t)
			r.failover(true, nil)
			r.sharedMode(t, tc.mode, tc.kmod)
			if _, err := r.svc.Login(t.Context()); !errors.Is(err, tc.want) {
				t.Fatalf("login: %v", err)
			}
			if tc.want != nil && len(r.cli.Calls) != 0 {
				t.Fatalf("refused login wrote: %v", r.cli.Calls)
			}
			r.dev.SetService(Package, false, false)
			if _, err := r.svc.SetRunning(t.Context(), true); !errors.Is(err, tc.want) {
				t.Fatalf("switch on: %v", err)
			}
			if tc.want != nil && len(r.dev.ServiceActions) != 0 || r.held(t, ChangeGuard) {
				t.Fatalf("refused switch acted: %v", r.dev.ServiceActions)
			}
		})
	}
}

func TestLogoutAndSwitchingOffStayAllowedWithFailover(t *testing.T) {
	r := newRig(t)
	r.installed(t)
	r.failover(true, nil)
	if _, err := r.svc.Logout(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.SetRunning(t.Context(), false); err != nil {
		t.Fatal(err)
	}
}

func TestExitNodeRefusedWhileFailoverIsEnabled(t *testing.T) {
	r := loggedIn(t)
	r.failover(true, nil)
	r.sharedMode(t, ModeIPTables, true)
	calls := len(r.cli.Calls)
	if _, err := r.svc.SetSettings(t.Context(), Settings{ExitNode: "nMock1CNTRL"}); !errors.Is(err, ErrExitNodeFailover) {
		t.Fatalf("select: %v", err)
	}
	if len(r.cli.Calls) != calls || r.held(t, ChangeGuard) {
		t.Fatalf("refusal wrote: %v", r.cli.Calls[calls:])
	}
	if _, err := r.svc.SetSettings(t.Context(), Settings{SSH: true}); err != nil {
		t.Fatalf("other settings stay allowed: %v", err)
	}
	if err := r.cli.Set(t.Context(), []string{"--exit-node=100.64.0.2"}); err != nil {
		t.Fatal(err)
	}
	calls = len(r.cli.Calls)
	if _, err := r.svc.Login(t.Context()); !errors.Is(err, ErrExitNodeFailover) || len(r.cli.Calls) != calls {
		t.Fatalf("login: %v", err)
	}
	if _, err := r.svc.SetSettings(t.Context(), Settings{}); err != nil {
		t.Fatalf("clearing the exit node stays allowed: %v", err)
	}
}

// The stored exit node shows only once the daemon answers, so switching on is undone.
func TestSwitchingOnWithAStoredExitNodeIsUndone(t *testing.T) {
	r := loggedIn(t)
	r.failover(true, nil)
	r.sharedMode(t, ModeIPTables, true)
	if err := r.cli.Set(t.Context(), []string{"--exit-node=100.64.0.2"}); err != nil {
		t.Fatal(err)
	}
	r.dev.SetService(Package, false, false)
	if _, err := r.svc.SetRunning(t.Context(), true); !errors.Is(err, ErrExitNodeFailover) {
		t.Fatalf("err = %v", err)
	}
	want := []string{"tailscale start", "tailscale stop", "tailscale disable"} // no boot link in between
	if !slices.Equal(r.dev.ServiceActions, want) || r.held(t, ChangeGuard) {
		t.Fatalf("actions = %v", r.dev.ServiceActions)
	}
}

// unreadablePrefs fails after the daemon answered, so whether an exit node is set is unknown.
type unreadablePrefs struct{ *Mock }

func (unreadablePrefs) Prefs(context.Context) ([]byte, error) {
	return nil, errors.New("tailscaled: connection refused")
}

func TestSwitchingOnIsUndoneWhenTheExitNodeIsUnreadable(t *testing.T) {
	r := loggedIn(t)
	r.failover(true, nil)
	r.sharedMode(t, ModeIPTables, true)
	r.svc.CLI = unreadablePrefs{r.cli}
	r.dev.SetService(Package, false, false)
	if _, err := r.svc.SetRunning(t.Context(), true); err == nil || errors.Is(err, ErrExitNodeFailover) {
		t.Fatalf("err = %v", err)
	}
	if on, _ := r.dev.ServiceRunning(t.Context(), Package); on || !r.held(t, ChangeGuard) {
		t.Fatalf("running %v, guard %v", on, r.held(t, ChangeGuard))
	}
}

func TestSwitchingOnIsUndoneWhenTailscaledDoesNotAnswer(t *testing.T) {
	for failover, undone := range map[bool]bool{true: true, false: false} {
		r := loggedIn(t)
		r.failover(failover, nil)
		r.sharedMode(t, ModeIPTables, true)
		r.svc.CLI = deadDaemon{r.cli}
		r.dev.SetService(Package, false, false)
		ctx, cancel := context.WithCancel(t.Context())
		cancel() // ends the wait at once
		if _, err := r.svc.SetRunning(ctx, true); err == nil {
			t.Fatal("want error")
		}
		if on, _ := r.dev.ServiceRunning(t.Context(), Package); on == undone || !r.held(t, ChangeGuard) {
			t.Fatalf("failover %v: running %v, guard %v", failover, on, r.held(t, ChangeGuard))
		}
	}
}

// stopFails lets tailscaled start but not stop.
type stopFails struct{ *mock.Device }

func (s stopFails) ServiceAction(ctx context.Context, name, action string) error {
	if action == "stop" {
		return errors.New("init script failed")
	}
	return s.Device.ServiceAction(ctx, name, action)
}

// Tailscale still runs with the exit node then, so it is not the plain refusal.
func TestAFailedUndoIsNotReportedAsARefusal(t *testing.T) {
	r := loggedIn(t)
	r.failover(true, nil)
	r.sharedMode(t, ModeIPTables, true)
	if err := r.cli.Set(t.Context(), []string{"--exit-node=100.64.0.2"}); err != nil {
		t.Fatal(err)
	}
	r.svc.Services = stopFails{r.dev}
	if _, err := r.svc.SetRunning(t.Context(), true); err == nil || errors.Is(err, ErrExitNodeFailover) || !r.held(t, ChangeGuard) {
		t.Fatalf("err = %v, guard %v", err, r.held(t, ChangeGuard))
	}
}

type deadDaemon struct{ *Mock }

func (deadDaemon) Status(context.Context) ([]byte, error) {
	return nil, errors.New("tailscaled: connection refused")
}

// lockedDB fails the query of the kernel module.
type lockedDB struct{ *pkgmgr.Mock }

func (l lockedDB) Version(ctx context.Context, pkg string) (string, error) {
	if pkg == ModeKmod {
		return "", errors.New("apk: database locked")
	}
	return l.Mock.Version(ctx, pkg)
}

func TestAFailedModuleQueryIsNotAMissingModule(t *testing.T) {
	r := newRig(t)
	r.installed(t)
	r.failover(true, nil)
	r.sharedMode(t, ModeIPTables, true)
	r.svc.Packages = lockedDB{r.pkgs}
	if _, err := r.svc.SetRunning(t.Context(), true); err == nil || errors.Is(err, ErrFailoverNotReady) {
		t.Fatalf("err = %v", err)
	}
}

func TestFailoverReadErrorRefuses(t *testing.T) {
	r := newRig(t)
	r.failover(false, errors.New("failover.json: unexpected end of JSON input"))
	if err := r.svc.Install(t.Context()); err == nil || errors.Is(err, ErrFailover) {
		t.Fatalf("err = %v", err)
	}
}

func TestInstallWaitsForAFailoverEnableHoldingTheLock(t *testing.T) {
	r := newRig(t)
	mu := r.failover(false, nil)
	on := false
	r.svc.FailoverEnabled = func(context.Context) (bool, error) { return on, nil }
	mu.Lock() // a failover enable in flight
	done := make(chan error, 1)
	go func() { done <- r.svc.Install(t.Context()) }()
	select {
	case err := <-done:
		t.Fatalf("install ran past the lock: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	on = true // the enable saved its settings
	mu.Unlock()
	if err := <-done; !errors.Is(err, ErrFailover) {
		t.Fatalf("err = %v", err)
	}
}
