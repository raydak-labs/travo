package failover

import (
	"errors"
	"slices"
	"testing"

	"github.com/raydak-labs/travo/internal/txn"
)

// restore is what the watchdog does: the configs go back, and the transaction guard goes
// once someone has seen the result. It knows nothing of failover.json (#427).
func (r *rig) restore(t *testing.T) {
	t.Helper()
	r.txns.expire()
	if err := r.txns.guards.Release(txn.GuardName); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) settings(t *testing.T) Settings {
	t.Helper()
	set, err := r.s.LoadSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func (r *rig) reconcile(t *testing.T) {
	t.Helper()
	if err := r.s.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) mwan3Running(t *testing.T) bool {
	t.Helper()
	on, err := r.d.ServiceRunning(t.Context(), Package)
	if err != nil {
		t.Fatal(err)
	}
	return on
}

// rollbacks are the ways a pending enable ends without the user's confirm.
var rollbacks = map[string]func(*testing.T, *rig){
	"manual roll back": func(t *testing.T, r *rig) { r.restore(t) },
	// The detached watchdog restored; nothing has dropped the guard yet.
	"expired window": func(_ *testing.T, r *rig) { r.txns.expire() },
	// A new daemon over the same state dir finds the configs restored (txn.Recover).
	"daemon restart": func(t *testing.T, r *rig) {
		old := r.s
		r.s = &Service{UCI: old.UCI, Reorder: old.Reorder, Ubus: old.Ubus, Services: old.Services, Runtime: old.Runtime,
			Rules: old.Rules, Mangle: old.Mangle, Autostart: old.Autostart, Packages: old.Packages, Guards: old.Guards,
			Txns: old.Txns, Exclusive: old.Exclusive, Tailnet: old.Tailnet, FreeBytes: old.FreeBytes, Online: old.Online,
			Path: old.Path, ProbeWait: old.ProbeWait}
		r.restore(t)
	},
}

func TestARolledBackFirstEnableLeavesFailoverOff(t *testing.T) {
	for name, rollBack := range rollbacks {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, true)
			r.txns.hold = true
			if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
				t.Fatal(err)
			}
			if !r.settings(t).Enabled {
				t.Fatal("a pending enable is not shown")
			}
			rollBack(t, r)
			if set := r.settings(t); set.Enabled {
				t.Fatalf("settings = %+v", set)
			}
		})
	}
}

// Disable keeps the mwan3 config, so what the rollback restores still looks like Travo's. The
// reconciler must not start mwan3 on it: the user never confirmed.
func TestARolledBackEnableAfterDisableStaysOff(t *testing.T) {
	for name, rollBack := range rollbacks {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, true)
			r.enableAndConfirm(t, twoUplinks)
			if err := r.s.Disable(t.Context()); err != nil {
				t.Fatal(err)
			}
			if _, err := r.s.Enable(t.Context(), []string{"wwan", "wan"}); err != nil {
				t.Fatal(err)
			}
			rollBack(t, r)
			// The reap worker drops the guard an expired window left.
			if err := r.txns.guards.Release(txn.GuardName); err != nil {
				t.Fatal(err)
			}
			r.reconcile(t)
			if set := r.settings(t); set.Enabled || !slices.Equal(set.Uplinks, twoUplinks) || r.mwan3Running(t) {
				t.Fatalf("settings = %+v, mwan3 running %v", set, r.mwan3Running(t))
			}
		})
	}
}

func TestARolledBackOrderChangeKeepsThePreviousOrder(t *testing.T) {
	for name, rollBack := range rollbacks {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, true)
			r.enableAndConfirm(t, twoUplinks)
			if _, err := r.s.Enable(t.Context(), []string{"wwan", "wan"}); err != nil {
				t.Fatal(err)
			}
			rollBack(t, r)
			if set := r.settings(t); !set.Enabled || !slices.Equal(set.Uplinks, twoUplinks) {
				t.Fatalf("settings = %+v", set)
			}
		})
	}
}

func TestAProbeFailureKeepsThePreviousOrder(t *testing.T) {
	r := newRig(t, true)
	r.enableAndConfirm(t, twoUplinks)
	r.d.MWAN3Offline = []string{"wwan"}
	if _, err := r.s.Enable(t.Context(), []string{"wwan", "wan"}); !errors.Is(err, txn.ErrProbeFailed) {
		t.Fatalf("err = %v", err)
	}
	if set := r.settings(t); !set.Enabled || !slices.Equal(set.Uplinks, twoUplinks) {
		t.Fatalf("settings = %+v", set)
	}
}

func TestAProbeFailureLeavesFailoverOff(t *testing.T) {
	for name, usedBefore := range map[string]bool{"first enable": false, "after disable": true} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, true)
			if usedBefore {
				r.enableAndConfirm(t, twoUplinks)
				if err := r.s.Disable(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			r.d.MWAN3Offline = []string{"wwan"}
			if _, err := r.s.Enable(t.Context(), twoUplinks); !errors.Is(err, txn.ErrProbeFailed) {
				t.Fatalf("err = %v", err)
			}
			r.reconcile(t)
			if r.settings(t).Enabled || r.mwan3Running(t) {
				t.Fatalf("settings = %+v, mwan3 running %v", r.settings(t), r.mwan3Running(t))
			}
		})
	}
}

// An older Travo saved "enabled" for an enable that rolled back (#427): no apply id, mwan3 not
// running. Retrying must not take that as the choice a rollback returns to.
func TestARolledBackRetryOfAStuckEnableLeavesFailoverOff(t *testing.T) {
	r := newRig(t, true)
	if err := r.s.saveSettings(Settings{Enabled: true, Uplinks: slices.Clone(twoUplinks)}); err != nil {
		t.Fatal(err)
	}
	r.txns.hold = true
	if _, err := r.s.Enable(t.Context(), twoUplinks); err != nil {
		t.Fatal(err)
	}
	r.restore(t)
	if set := r.settings(t); set.Enabled {
		t.Fatalf("settings = %+v", set)
	}
}

func TestDisableDuringAPendingOrderChangeRollsBackToTheOldOrder(t *testing.T) {
	r := newRig(t, true)
	r.enableAndConfirm(t, twoUplinks)
	if _, err := r.s.Enable(t.Context(), []string{"wwan", "wan"}); err != nil {
		t.Fatal(err)
	}
	if err := r.s.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	r.restore(t)
	if set := r.settings(t); set.Enabled || !slices.Equal(set.Uplinks, twoUplinks) {
		t.Fatalf("settings = %+v", set)
	}
}

// The confirmed choice stays, whatever happens to the mwan3 config later.
func TestAConfirmedEnableSticks(t *testing.T) {
	r := newRig(t, true)
	r.enableAndConfirm(t, twoUplinks)
	r.reconcile(t)
	if err := r.d.DeleteSection(t.Context(), Config, Policy); err != nil {
		t.Fatal(err)
	}
	if !r.settings(t).Enabled {
		t.Fatal("a confirmed enable was forgotten")
	}
}

// #421: the sections Disable keeps leave nothing to stage, yet the enable has to be proven.
func TestEnableAgainWithTheSameOrderAfterDisable(t *testing.T) {
	r := newRig(t, true)
	r.enableAndConfirm(t, twoUplinks)
	if err := r.s.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	st, err := r.s.Enable(t.Context(), twoUplinks)
	if err != nil || st.State != txn.Pending {
		t.Fatalf("enable = %+v, %v", st, err)
	}
	if !r.settings(t).Enabled || !r.mwan3Running(t) {
		t.Fatal("failover is off")
	}
}

func TestEnableUnchangedStagesNothing(t *testing.T) {
	r := newRig(t, true)
	r.enableAndConfirm(t, twoUplinks)
	if _, err := r.s.Enable(t.Context(), twoUplinks); !errors.Is(err, txn.ErrNoChanges) {
		t.Fatalf("err = %v", err)
	}
}

func (r *rig) enableAndConfirm(t *testing.T, uplinks []string) {
	t.Helper()
	r.txns.hold = true
	if _, err := r.s.Enable(t.Context(), uplinks); err != nil {
		t.Fatal(err)
	}
	if err := r.txns.guards.Release(txn.GuardName); err != nil {
		t.Fatal(err)
	}
}
