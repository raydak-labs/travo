package txn

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/uciwrite"
)

func TestDirectApplyCommitsAndReloads(t *testing.T) {
	t.Parallel()
	m, d := setup(t, time.Second)
	_ = d.Device.SetType(ctx, "dhcp", "s", "x")
	_ = d.Device.Commit(ctx, "dhcp")
	if err := m.Apply(ctx, []string{"dhcp"}, stageSet(d, "dhcp")); err != nil {
		t.Fatal(err)
	}
	if p, _ := d.Pending(ctx, "dhcp"); p || d.Reloads != 1 {
		t.Fatal("not committed or not reloaded")
	}
}

func TestDirectApplyRefusesConnectivityConfigs(t *testing.T) {
	t.Parallel()
	m, d := setup(t, time.Second)
	for _, c := range []string{"wireless", "network", "firewall"} {
		if err := m.Apply(ctx, []string{"dhcp", c}, stageSet(d, c)); err == nil {
			t.Errorf("%s applied without watchdog", c)
		}
	}
	if d.Reloads != 0 {
		t.Fatal("reloaded")
	}
}

func TestDirectApplyRevertsOnStageAndCommitError(t *testing.T) {
	t.Parallel()
	m, d := setup(t, time.Second)
	_ = d.Device.SetType(ctx, "dhcp", "s", "x")
	_ = d.Device.Commit(ctx, "dhcp")
	err := m.Apply(ctx, []string{"dhcp"}, func(ctx context.Context) error {
		_ = stageSet(d, "dhcp")(ctx)
		return errors.New("bad")
	})
	if err == nil {
		t.Fatal("want error")
	}
	if p, _ := d.Pending(ctx, "dhcp"); p {
		t.Fatal("stage error left delta")
	}
	d.commitErr = errors.New("disk")
	if err := m.Apply(ctx, []string{"dhcp"}, stageSet(d, "dhcp")); err == nil {
		t.Fatal("want error")
	}
	if p, _ := d.Pending(ctx, "dhcp"); p {
		t.Fatal("commit error left delta")
	}
}

func TestDirectApplyRefusesForeignStaged(t *testing.T) {
	t.Parallel()
	m, d := setup(t, time.Second)
	_ = d.Device.SetType(ctx, "dhcp", "s", "x")
	if err := m.Apply(ctx, []string{"dhcp"}, stageSet(d, "dhcp")); !errors.Is(err, ErrForeignStaged) {
		t.Fatal(err)
	}
	if p, _ := d.Pending(ctx, "dhcp"); !p {
		t.Fatal("reverted someone else's delta")
	}
}

func TestApplyWithLocksRefusesConnectivityConfigsAndBadLockNames(t *testing.T) {
	t.Parallel()
	m, d := setup(t, time.Second)
	for _, c := range []string{"wireless", "network", "firewall"} {
		if err := m.ApplyWithLocks(ctx, []string{"dhcp", c}, []string{"network"}, stageSet(d, c)); err == nil {
			t.Errorf("%s applied without watchdog", c)
		}
	}
	if err := m.ApplyWithLocks(ctx, []string{"dhcp"}, []string{"Bad name"}, stageSet(d, "dhcp")); !errors.Is(err, uciwrite.ErrBadConfig) {
		t.Errorf("bad lock-only name: %v", err)
	}
	if d.Reloads != 0 {
		t.Fatal("reloaded")
	}
}

// One sorted acquisition: a Begin taking the same configs in the other order waits, never deadlocks.
func TestApplyWithLocksTakesSortedLocksOnce(t *testing.T) {
	t.Parallel()
	m, d := setup(t, 60*time.Second)
	_ = d.Device.SetType(ctx, "dhcp", "s", "x")
	_ = d.Device.Commit(ctx, "dhcp")
	var begun <-chan error
	err := m.ApplyWithLocks(ctx, []string{"dhcp"}, []string{"network"}, func(lctx context.Context) error {
		if got := uciwrite.Held(lctx); !slices.Equal(got, []string{"dhcp", "network"}) {
			t.Errorf("held %v", got)
		}
		begun = beginBlocked(t, m, []string{"network", "dhcp"}, "dhcp", stageSet(d, "network"))
		return stageSet(d, "dhcp")(lctx)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-begun; err != nil {
		t.Fatal(err)
	}
}

// Configs only in lockOnly are locked, never checked for foreign changes, committed or reverted.
func TestApplyWithLocksLeavesLockOnlyConfigsAlone(t *testing.T) {
	t.Parallel()
	m, d := setup(t, time.Second)
	_ = d.Device.SetType(ctx, "dhcp", "s", "x")
	_ = d.Device.Commit(ctx, "dhcp")
	_ = stageSet(d, "network")(ctx) // someone else's staged edit
	if err := m.ApplyWithLocks(ctx, []string{"dhcp"}, []string{"network"}, stageSet(d, "dhcp")); err != nil {
		t.Fatal(err)
	}
	err := m.ApplyWithLocks(ctx, []string{"dhcp"}, []string{"network"}, func(ctx context.Context) error {
		_ = stageSet(d, "dhcp")(ctx)
		return errors.New("bad")
	})
	if err == nil {
		t.Fatal("want error")
	}
	if p, _ := d.Pending(ctx, "network"); !p || content(t, m, "network") != "original network\n" {
		t.Fatal("lock-only network committed or reverted")
	}
	if p, _ := d.Pending(ctx, "dhcp"); p || d.Reloads != 1 {
		t.Fatal("dhcp not applied once and reverted once")
	}
}

// A WireGuard Begin that starts mid-apply stages network only after dhcp is committed and reloaded.
func TestApplyWithLocksBlocksWireGuardBeginUntilReloaded(t *testing.T) {
	t.Parallel()
	m, d := setup(t, 60*time.Second)
	_ = d.Device.SetType(ctx, "dhcp", "s", "x")
	_ = d.Device.Commit(ctx, "dhcp")
	var begun <-chan error
	err := m.ApplyWithLocks(ctx, []string{"dhcp"}, []string{"network"}, func(lctx context.Context) error {
		begun = beginBlocked(t, m, []string{"firewall", "network"}, "network", func(ctx context.Context) error {
			if p, _ := d.Pending(ctx, "dhcp"); p || d.Reloads != 1 {
				t.Error("Begin staged before the dhcp apply finished")
			}
			return stageSet(d, "network")(ctx)
		})
		return stageSet(d, "dhcp")(lctx)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-begun; err != nil {
		t.Fatal(err)
	}
}

// beginBlocked starts a Begin on configs and returns once it waits for the contended lock.
// The Begin runs stage, then aborts, so no watchdog outlives the test.
func beginBlocked(t *testing.T, m *Manager, configs []string, contended string, stage func(context.Context) error) <-chan error {
	t.Helper()
	waiting := make(chan struct{})
	var once sync.Once
	m.Locks.OnContended(func(c string) {
		if c == contended {
			once.Do(func() { close(waiting) })
		}
	})
	abort := errors.New("abort after staging")
	done := make(chan error, 1)
	go func() {
		_, err := m.Begin(ctx, "wg", configs, func(ctx context.Context) error {
			if err := stage(ctx); err != nil {
				return err
			}
			return abort
		}, nil)
		if errors.Is(err, abort) {
			err = nil
		}
		done <- err
	}()
	select {
	case <-waiting:
	case err := <-done:
		t.Fatalf("Begin did not wait for %s: %v", contended, err)
	case <-time.After(10 * time.Second):
		t.Fatalf("Begin never reached the %s lock", contended)
	}
	m.Locks.OnContended(nil)
	return done
}
