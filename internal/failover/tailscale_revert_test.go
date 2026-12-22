package failover

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/guard"
	"github.com/raydak-labs/travo/internal/tailscale"
)

func TestDisableGoesBackToTheModeTailscaleHad(t *testing.T) {
	r := loggedInRig(t)
	if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
		t.Fatal(err)
	}
	r.d.ServiceActions = nil
	if err := r.s.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"mwan3 stop", "mwan3 disable", "tailscale stop", "tailscale start"}; !slices.Equal(r.d.ServiceActions, want) {
		t.Fatalf("actions = %v, want %v", r.d.ServiceActions, want)
	}
	if r.mode(t) != stock || !r.kmod(t) {
		t.Fatalf("mode = %+v, kmod %v (the module stays)", r.mode(t), r.kmod(t))
	}
	r.noGuards(t)
}

func TestAModeTheUserChoseStays(t *testing.T) {
	r := loggedInRig(t)
	if err := r.d.Set(t.Context(), tailscale.Config, tailscale.ConfigSection, tailscale.ModeOption, tailscale.ModeIPTables); err != nil {
		t.Fatal(err)
	}
	_ = r.d.Commit(t.Context(), tailscale.Config)
	if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
		t.Fatal(err)
	}
	r.d.ServiceActions = nil
	if err := r.s.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := r.mode(t); got.Mode != tailscale.ModeIPTables || got.Marked {
		t.Fatalf("mode = %+v", got)
	}
	if !slices.Equal(r.d.ServiceActions, []string{"mwan3 stop", "mwan3 disable"}) {
		t.Fatalf("actions = %v (tailscaled needs no restart)", r.d.ServiceActions)
	}
}

// A failed restart keeps the guard; disabling again starts tailscaled although the mode is
// already back.
func TestDisableRetriesTheTailscaleRestart(t *testing.T) {
	r := loggedInRig(t)
	if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
		t.Fatal(err)
	}
	r.s.Tailnet = &faultyTailnet{Tailnet: r.ts, startErr: errors.New("tailscaled not answering")}
	if err := r.s.Disable(t.Context()); err == nil {
		t.Fatal("want error")
	}
	if st, err := r.s.Status(t.Context()); err != nil || !st.Blocked || r.tailscaled(t) || r.mode(t) != stock {
		t.Fatalf("status = %+v, %v", st, err)
	}
	r.s.Tailnet = r.ts
	if err := r.s.Disable(t.Context()); err != nil || !r.tailscaled(t) {
		t.Fatalf("retry: %v, running %v", err, r.tailscaled(t))
	}
	r.noGuards(t)
}

// An unconfirmed apply is rolled back by the watchdog, which restarts nothing: Reconcile
// stops mwan3 and restarts tailscaled for the restored mode, once.
func TestReconcileRestartsTailscaleOnceAfterAnExpiredWindow(t *testing.T) {
	for name, usedBefore := range map[string]bool{"first enable": false, "enabled and disabled before": true} {
		t.Run(name, func(t *testing.T) {
			r := loggedInRig(t)
			if usedBefore { // the rollback then restores a config that is Travo's own
				if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
					t.Fatal(err)
				}
				if err := r.s.Disable(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
				t.Fatal(err)
			}
			r.txns.expire()
			r.d.ServiceActions = nil
			for range 3 {
				if err := r.s.Reconcile(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			if want := []string{"tailscale stop", "mwan3 stop", "mwan3 disable", "tailscale start"}; !slices.Equal(r.d.ServiceActions, want) {
				t.Fatalf("actions = %v, want %v", r.d.ServiceActions, want)
			}
			if r.mode(t) != stock || !r.tailscaled(t) {
				t.Fatalf("mode = %+v, running %v", r.mode(t), r.tailscaled(t))
			}
			r.noGuards(t)
		})
	}
}

// After a daemon crash in the probe no Enable is left to start tailscaled again. No guard
// blocks the reconciler then, so the stock mwan3 config does not stay live either.
func TestReconcileRecoversFromACrashInTheProbe(t *testing.T) {
	r := loggedInRig(t)
	r.txns.onCommit = func() {
		held, err := r.s.Guards.Stale()
		if err != nil || !slices.ContainsFunc(held, func(g guard.Info) bool { return g.Name == ServiceGuard }) {
			t.Errorf("guards before the probe = %+v, %v", held, err)
		}
	}
	r.s.Online = func(context.Context) bool {
		if running, _ := r.d.ServiceRunning(t.Context(), Package); running {
			r.noGuards(t) // mwan3 runs: the transaction guards the change now
		}
		return true
	}
	if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
		t.Fatal(err)
	}
	r.txns.expire()
	r.d.SetService(tailscale.Package, true, false) // the crash came before the start
	if err := r.s.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	if running, _ := r.d.ServiceRunning(t.Context(), Package); running || !r.tailscaled(t) {
		t.Fatalf("mwan3 %v, tailscaled %v", running, r.tailscaled(t))
	}
}

// A refused retry keeps "Last change unfinished": only a completed one starts tailscaled.
func TestARefusedRetryKeepsTheGuard(t *testing.T) {
	r := tailscaleRig(t, true, false)
	if err := r.s.Guards.Acquire(ServiceGuard); err != nil { // an Enable died with tailscaled stopped
		t.Fatal(err)
	}
	r.online = false
	if _, err := r.s.Enable(t.Context(), twoUplinks); !errors.Is(err, ErrOffline) {
		t.Fatalf("err = %v", err)
	}
	if st, err := r.s.Status(t.Context()); err != nil || !st.Blocked {
		t.Fatalf("status = %+v, %v", st, err)
	}
	if err := r.s.Disable(t.Context()); err != nil || !r.tailscaled(t) {
		t.Fatalf("disable: %v, running %v", err, r.tailscaled(t))
	}
	r.noGuards(t)
}

func TestDisableSettlesAFailedInstall(t *testing.T) {
	r := loggedInRig(t)
	if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
		t.Fatal(err)
	}
	// A firmware upgrade kept the configs but dropped mwan3, and installing it again failed.
	_ = r.pm.Remove(t.Context(), Package)
	if err := r.s.Guards.Acquire(InstallGuard); err != nil {
		t.Fatal(err)
	}
	if err := r.s.Disable(t.Context()); err != nil || r.mode(t) != stock {
		t.Fatalf("disable: %v, mode %+v", err, r.mode(t))
	}
	r.noGuards(t)
}

func TestDisableFinishesAfterTheCallerLeft(t *testing.T) {
	r := loggedInRig(t)
	if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
		t.Fatal(err)
	}
	r.s.Services = ctxServices{r.d}
	r.s.Tailnet = &faultyTailnet{Tailnet: r.ts}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := r.s.Disable(ctx); err != nil || r.mode(t) != stock || !r.tailscaled(t) {
		t.Fatalf("disable: %v, mode %+v", err, r.mode(t))
	}
	r.noGuards(t)
}

// Whatever step of Disable fails, the next one knows that Tailscale is not done.
func TestDisableStaysRetryable(t *testing.T) {
	r := loggedInRig(t)
	if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
		t.Fatal(err)
	}
	r.s.Tailnet = &faultyTailnet{Tailnet: r.ts, readErr: "running"}
	if err := r.s.Disable(t.Context()); err == nil || r.mode(t) != switched {
		t.Fatalf("unreadable tailscaled: %v, mode %+v", err, r.mode(t))
	}
	r.s.Tailnet = &faultyTailnet{Tailnet: r.ts, startErr: errors.New("tailscaled not answering")}
	if err := r.s.Disable(t.Context()); err == nil || r.mode(t) != stock {
		t.Fatalf("failed start: %v, mode %+v", err, r.mode(t))
	}
	r.s.Tailnet = r.ts
	r.d.NftRulesets = map[string]string{"ip": "garbage"}
	if err := r.s.Disable(t.Context()); err == nil {
		t.Fatal("want the cleanup error")
	}
	r.d.NftRulesets = nil
	if err := r.s.Disable(t.Context()); err != nil || !r.tailscaled(t) {
		t.Fatalf("last retry: %v, running %v", err, r.tailscaled(t))
	}
	r.noGuards(t)
}

// Changes of tailscaled wait for a Tailscale change that is running.
func TestTailscaleChangesWaitForTheSharedLock(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(*rig)
		run     func(*Service, context.Context) error
	}{
		"disable":   {func(*rig) {}, (*Service).Disable},
		"reconcile": {func(r *rig) { r.txns.expire() }, (*Service).Reconcile},
	} {
		t.Run(name, func(t *testing.T) {
			r := loggedInRig(t)
			if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
				t.Fatal(err)
			}
			tc.prepare(r)
			n := len(r.d.ServiceActions)
			r.s.Exclusive.Lock()
			done := make(chan error, 1)
			go func() { done <- tc.run(r.s, t.Context()) }()
			select {
			case err := <-done:
				t.Fatalf("ran past the lock: %v", err)
			case <-time.After(50 * time.Millisecond):
			}
			r.s.Exclusive.Unlock()
			if err := <-done; err != nil || len(r.d.ServiceActions) == n {
				t.Fatalf("after the lock: %v, actions %v", err, r.d.ServiceActions[n:])
			}
		})
	}
}

// A failed or interrupted change can leave mwan3 on its restored stock config behind a kept
// guard. Offline, Enable cannot retry, so the reconciler stops it, once.
func TestReconcileStopsAStockMwan3BehindAKeptGuard(t *testing.T) {
	r := tailscaleRig(t, true, false)
	r.d.SetService(Package, true, true)
	if err := r.s.Guards.Acquire(ServiceGuard); err != nil {
		t.Fatal(err)
	}
	r.d.ServiceErr = errors.New("init script failed")
	if err := r.s.Reconcile(t.Context()); err == nil {
		t.Fatal("want the stop error")
	}
	n := len(r.d.ServiceActions)
	if err := r.s.Reconcile(t.Context()); err != nil || len(r.d.ServiceActions) != n {
		t.Fatalf("retried for the same guard: %v %v", err, r.d.ServiceActions)
	}
	if err := r.s.Disable(t.Context()); err == nil { // replaces the guard, and fails as well
		t.Fatal("want the stop error")
	}
	r.d.ServiceErr = nil
	r.d.ServiceActions = nil
	if err := r.s.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.d.ServiceActions, []string{"mwan3 stop", "mwan3 disable"}) {
		t.Fatalf("actions = %v (tailscaled is left to the retry)", r.d.ServiceActions)
	}
	if st, err := r.s.Status(t.Context()); err != nil || !st.Blocked {
		t.Fatalf("status = %+v, %v", st, err)
	}
}

// mwan3 stops whatever tailscaled does, or whether it can be read at all.
func TestReconcileStopsMwan3WhenTailscaleMisbehaves(t *testing.T) {
	for name, tailnet := range map[string]*faultyTailnet{
		"does not stop": {stopErr: errors.New("tailscaled still running")},
		"unreadable":    {readErr: "running"},
	} {
		t.Run(name, func(t *testing.T) {
			r := loggedInRig(t)
			if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
				t.Fatal(err)
			}
			r.txns.expire()
			tailnet.Tailnet = r.ts
			r.s.Tailnet = tailnet
			if err := r.s.Reconcile(t.Context()); err == nil {
				t.Fatal("want the Tailscale error")
			}
			if st, err := r.s.Status(t.Context()); err != nil || st.Running || !st.Blocked {
				t.Fatalf("status = %+v, %v", st, err)
			}
		})
	}
}

func TestReconcileStopsAStockMwan3AfterAFailedInstall(t *testing.T) {
	r := newRig(t, true)
	r.d.SetService(Package, true, true)
	if err := r.s.Guards.Acquire(InstallGuard); err != nil {
		t.Fatal(err)
	}
	if err := r.s.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st, err := r.s.Status(t.Context()); err != nil || st.Running || !st.Blocked {
		t.Fatalf("status = %+v, %v", st, err)
	}
}

// A tailscaled that ran without starting at boot leaves no trace once it is stopped; the
// kept guard remembers it for either retry.
func TestARetryStartsATailscaledThatDoesNotStartAtBoot(t *testing.T) {
	for name, retry := range map[string]func(*rig) error{
		"disable": func(r *rig) error { return r.s.Disable(t.Context()) },
		"enable":  func(r *rig) error { _, err := r.s.Enable(t.Context(), twoUplinks); return err },
	} {
		t.Run(name, func(t *testing.T) {
			r := loggedInRig(t)
			r.d.SetService(tailscale.Package, false, true)
			if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
				t.Fatal(err)
			}
			r.s.Tailnet = &faultyTailnet{Tailnet: r.ts, startErr: errors.New("tailscaled not answering")}
			for range 2 {
				if err := r.s.Disable(t.Context()); err == nil || r.tailscaled(t) {
					t.Fatalf("disable: %v, running %v", err, r.tailscaled(t))
				}
			}
			r.s.Tailnet = r.ts
			if err := retry(r); err != nil || !r.tailscaled(t) {
				t.Fatalf("retry: %v, running %v", err, r.tailscaled(t))
			}
			r.noGuards(t)
		})
	}
}

// An expired window that nobody polled must not refuse the next Enable.
func TestEnableReapsARestoredTransaction(t *testing.T) {
	r := loggedInRig(t)
	r.txns.hold = true
	if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
		t.Fatal(err)
	}
	r.txns.expire()
	r.txns.restored = true
	if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
		t.Fatalf("err = %v", err)
	}
}
