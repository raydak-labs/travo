package txn

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestAbsentConfigIsDeletedOnRestore(t *testing.T) {
	t.Parallel()
	m, d := setup(t, 60*time.Second)
	_ = d.SetType(ctx, "travo", "s", "x")
	_ = d.Device.Commit(ctx, "travo") // known to uci, but no file on disk yet
	st, err := m.Begin(ctx, "t", []string{"travo"}, stageSet(d, "travo"), nil)
	if err != nil || content(t, m, "travo") != "changed\n" {
		t.Fatal(err)
	}
	if _, err := m.Rollback(st.ID); err != nil {
		t.Fatal(err)
	}
	if content(t, m, "travo") != "<absent>" {
		t.Fatal("config that did not exist survived restore")
	}
}

func TestFailedRestoreKeepsGuardAndSaysSo(t *testing.T) {
	t.Parallel()
	m, d := setup(t, 60*time.Second)
	m.Reload = []string{"false"} // restore cannot complete
	st, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), func(context.Context) error { return errors.New("down") })
	if err == nil || st.State != RollbackFailed || !guarded(t, m) {
		t.Fatalf("must not claim rolled back: %+v %v", st, err)
	}
}

func TestBadIDsAreNotFound(t *testing.T) {
	t.Parallel()
	m, _ := setup(t, time.Second)
	for _, id := range []string{"", "../x", "0123456789abcdeg", "0123456789abcdef"} {
		if _, err := m.Get(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%q: %v", id, err)
		}
	}
}

func TestRecoverRestoresWhenWatchdogIsGone(t *testing.T) {
	t.Parallel()
	m, d := setup(t, 60*time.Second)
	st, _ := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	// simulate reboot: watchdog died, daemon restarts
	out, err := m.Recover(ctx, func(int, string) bool { return false })
	if err != nil || len(out) != 1 || out[0].State != RolledBack || out[0].ID != st.ID {
		t.Fatal(out, err)
	}
	if content(t, m, "network") != "original network\n" || guarded(t, m) {
		t.Fatal("recovery incomplete")
	}
}

func TestRecoverKeepsLiveWatchdogAndCleansConfirmed(t *testing.T) {
	t.Parallel()
	m, d := setup(t, 60*time.Second)
	st, _ := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	out, err := m.Recover(ctx, func(int, string) bool { return true })
	if err != nil || len(out) != 1 || out[0].State != Pending || !guarded(t, m) {
		t.Fatal(out, err)
	}
	if content(t, m, "network") != "changed\n" {
		t.Fatal("recover restored under a live watchdog")
	}
	_ = os.WriteFile(filepath.Join(m.Dir, st.ID, "claim"), []byte("confirm\n"), 0o600) // confirmed, crash before cleanup
	if _, err := m.Recover(ctx, func(int, string) bool { return false }); err != nil || guarded(t, m) {
		t.Fatal(err)
	}
	if content(t, m, "network") != "changed\n" {
		t.Fatal("confirmed change restored")
	}
}

func TestRecoverDiscardsCrashBeforeWatchdog(t *testing.T) {
	t.Parallel()
	m, d := setup(t, 30*time.Second)
	_ = m.Guards.Acquire(GuardName)
	dir := filepath.Join(m.Dir, "00000000000000aa")
	_ = os.MkdirAll(filepath.Join(dir, "snap"), 0o700)
	_ = os.WriteFile(filepath.Join(dir, "configs"), []byte("network\n"), 0o600) // no meta, no pid
	_ = stageSet(d, "network")(ctx)
	if _, err := m.Recover(ctx, func(int, string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	if guarded(t, m) {
		t.Fatal("crash before any commit left the guard stuck")
	}
	if p, _ := d.Pending(ctx, "network"); p {
		t.Fatal("staging not reverted")
	}
	if content(t, m, "network") != "original network\n" {
		t.Fatal("touched config")
	}
}

func TestRollbackWaitsForClaimedRestore(t *testing.T) {
	t.Parallel()
	m, d := setup(t, 30*time.Second)
	st, _ := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	_ = os.WriteFile(filepath.Join(m.Dir, st.ID, "claim"), []byte("restore\n"), 0o600) // watchdog claimed, still running
	m.Settle = 0
	got, err := m.Rollback(st.ID)
	if got.State != Restoring || err == nil || !guarded(t, m) {
		t.Fatalf("must report restoring, not failed: %+v %v", got, err)
	}
	_ = os.WriteFile(filepath.Join(m.Dir, st.ID, "result"), []byte("restored\n"), 0o600)
	if s, _ := m.Get(st.ID); s.State != RolledBack || guarded(t, m) {
		t.Fatalf("%+v", s)
	}
}

func TestBadTimingRejected(t *testing.T) {
	t.Parallel()
	for _, f := range []func(*Manager){
		func(m *Manager) { m.Window = time.Second },
		func(m *Manager) { m.ApplyBudget = 0 },
		func(m *Manager) { m.ArmLimit = m.ApplyBudget }, // no margin: commit could land after restore
	} {
		m, d := setup(t, time.Second)
		f(m)
		if _, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil); !errors.Is(err, ErrBadWindow) {
			t.Error(err)
		}
		if guarded(t, m) {
			t.Error("guard left")
		}
	}
}

func TestReapDoesNotReleaseGuardHeldByFailedRestore(t *testing.T) {
	t.Parallel()
	m, d := setup(t, 30*time.Second)
	m.Reload = []string{"false"}
	failed, _ := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), func(context.Context) error { return errors.New("down") })
	if failed.State != RollbackFailed {
		t.Fatal(failed)
	}
	// a second, restored dir appears (e.g. after an operator guard clear)
	other := filepath.Join(m.Dir, "00000000000000ff")
	_ = os.MkdirAll(other, 0o700)
	_ = os.WriteFile(filepath.Join(other, "meta.json"), []byte(`{"id":"00000000000000ff","configs":["network"]}`), 0o600)
	_ = os.WriteFile(filepath.Join(other, "result"), []byte("restored\n"), 0o600)
	if s, _ := m.Get("00000000000000ff"); s.State != RolledBack {
		t.Fatal(s)
	}
	if !guarded(t, m) {
		t.Fatal("reaping a restored txn released the guard of a failed one")
	}
}

// A reader must not see a delta staged by a transaction that then aborts:
// ShowSettled waits for the stage and reads the reverted config.
func TestShowSettledWaitsForStagingAndSeesRevert(t *testing.T) {
	t.Parallel()
	m, d := setup(t, 60*time.Second)
	staged, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := m.Begin(ctx, "t", []string{"network"}, func(ctx context.Context) error {
			if err := stageSet(d, "network")(ctx); err != nil {
				return err
			}
			close(staged)
			<-release
			return errors.New("abort after staging")
		}, nil)
		done <- err
	}()
	<-staged
	waiting := make(chan struct{})
	var once sync.Once
	m.Locks.OnContended(func(string) { once.Do(func() { close(waiting) }) })
	read := make(chan Settled, 1)
	go func() {
		got, err := m.ShowSettled(ctx, "network")
		if err != nil {
			t.Error(err)
		}
		read <- got
	}()
	select {
	case <-waiting: // the reader is blocked on the lock the stage holds
	case <-read:
		t.Fatal("read returned while the transaction was staging")
	case <-time.After(10 * time.Second):
		t.Fatal("reader never reached the network lock")
	}
	if secs, _ := d.Show(ctx, "network"); secs[0].Options["k"] != "v" {
		t.Fatal("test setup: unlocked read should see the staged delta")
	}
	close(release)
	if err := <-done; err == nil {
		t.Fatal("Begin should fail")
	}
	got := <-read
	if len(got.Sections) != 1 || got.Sections[0].Options["k"] != "" {
		t.Fatalf("settled read saw the aborted delta: %+v", got.Sections)
	}
	if got.NoTransactionDuringRead {
		t.Fatal("a read that overlapped a transaction must report it")
	}
}

// A transaction that begins and rolls back entirely between the reader's first guard check
// and its read leaves no guard behind, yet the read reports it.
func TestShowSettledSeesAWholeTransactionDuringTheRead(t *testing.T) {
	t.Parallel()
	m, d := setup(t, 60*time.Second)
	if got, err := m.ShowSettled(ctx, "network"); err != nil || !got.NoTransactionDuringRead {
		t.Fatalf("idle read: %+v %v", got, err)
	}
	m.testHookAfterFirstCheck = func() {
		_, err := m.Begin(ctx, "t", []string{"network"}, func(ctx context.Context) error {
			_ = stageSet(d, "network")(ctx)
			return errors.New("abort")
		}, nil)
		if err == nil {
			t.Error("Begin should fail")
		}
	}
	got, err := m.ShowSettled(ctx, "network")
	if err != nil {
		t.Fatal(err)
	}
	if guarded(t, m) {
		t.Fatal("guard left after the abort")
	}
	if got.NoTransactionDuringRead {
		t.Fatal("a read with a whole transaction inside it must report it")
	}
}
