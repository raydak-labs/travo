package txn

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestAbsentConfigIsDeletedOnRestore(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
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
	m, d := setup(t)
	m.Reload = []string{"false"} // restore cannot complete
	st, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), func(context.Context) error { return errors.New("down") })
	if err == nil || st.State != RollbackFailed || !guarded(t, m) {
		t.Fatalf("must not claim rolled back: %+v %v", st, err)
	}
}

func TestBadIDsAreNotFound(t *testing.T) {
	t.Parallel()
	m, _ := setup(t)
	for _, id := range []string{"", "../x", "0123456789abcdeg", "0123456789abcdef"} {
		if _, err := m.Get(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%q: %v", id, err)
		}
	}
}

func TestRecoverRestoresWhenWatchdogIsGone(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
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
	m, d := setup(t)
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
	m, d := setup(t)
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
	m, d := setup(t)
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
		m, d := setup(t)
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
	m, d := setup(t)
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
	m, d := setup(t)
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
	m, d := setup(t)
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

// A removal that stops halfway stands in for a watchdog waking during it: whatever it finds
// at the transaction's path, it would act on.
func TestConfirmRetiresTheTransactionInOneStep(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	st, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	if err != nil {
		t.Fatal(err)
	}
	snap := filepath.Join(m.Dir, st.ID, "snap")
	if err := os.Chmod(snap, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		left, _ := filepath.Glob(filepath.Join(m.Dir, "*", "snap"))
		for _, dir := range left {
			_ = os.Chmod(dir, 0o700)
		}
	})
	if _, err := m.Confirm(st.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(m.Dir, st.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("half-removed transaction left where the watchdog reads: %v", err)
	}
	if content(t, m, "network") != "changed\n" || guarded(t, m) {
		t.Fatal("confirm did not keep the change")
	}
	if _, err := m.Recover(ctx, func(int, string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	if content(t, m, "network") != "changed\n" {
		t.Fatal("recovery restored a confirmed change")
	}
}

func TestRecoverRemovesInterruptedRemovals(t *testing.T) {
	t.Parallel()
	m, _ := setup(t)
	left := filepath.Join(m.Dir, "0000000000000001.done")
	if err := os.MkdirAll(filepath.Join(left, "snap"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Recover(ctx, func(int, string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(left); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("leftover kept on flash: %v", err)
	}
}

// Confirm can take the directory while the watchdog still waits for "armed".
func TestWatchdogExitsWhenItsTransactionIsGone(t *testing.T) {
	t.Parallel()
	m, _ := setup(t)
	dir := m.path("0000000000000001")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(t.TempDir(), "watchdog.sh")
	if err := os.WriteFile(script, WatchdogScript, 0o700); err != nil {
		t.Fatal(err)
	}
	pid, err := m.Spawner.Start(script, m.watchdogArgs("0000000000000001", m.Window, m.ArmLimit)...)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { b, _ := os.ReadFile(watchdog(m).ticks); return len(b) > 0 })
	if err := m.discard("0000000000000001"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) })
}

// The daemon can die between starting the watchdog and recording its pid, and come back
// while that watchdog is restoring.
func TestRecoverLeavesAPidlessTransactionTheWatchdogClaimed(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	st, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	if err != nil {
		t.Fatal(err)
	}
	hooks := t.TempDir()
	hold, reached := filepath.Join(hooks, "hold"), filepath.Join(hooks, "reached")
	m.UCI = filepath.Join(hooks, "uci")
	for path, body := range map[string]string{
		hold:  "",
		m.UCI: "#!/bin/sh\n: >\"${0%/*}/reached\"\nwhile [ -e \"${0%/*}/hold\" ]; do sleep 0.01; done\n",
	} {
		if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	restored := make(chan error, 1)
	go func() {
		restored <- m.Spawner.Run(m.path(st.ID, "watchdog.sh"), m.watchdogArgs(st.ID, 0, 0)...)
	}()
	waitFor(t, func() bool { _, err := os.Stat(reached); return err == nil })
	for _, f := range []string{"pid", "armed"} {
		if err := os.Remove(m.path(st.ID, f)); err != nil {
			t.Fatal(err)
		}
	}
	dead := func(int, string) bool { return false }

	out, err := m.Recover(ctx, dead)
	if err != nil || len(out) != 1 || out[0].State != Restoring || !guarded(t, m) {
		t.Fatalf("must report the running restore: %+v %v", out, err)
	}
	if err := os.Remove(hold); err != nil {
		t.Fatal(err)
	}
	if err := <-restored; err != nil {
		t.Fatal(err)
	}
	if got := content(t, m, "network"); got != "original network\n" {
		t.Fatalf("restore lost its snapshot: network = %q", got)
	}
	if _, err := m.Recover(ctx, dead); err != nil || guarded(t, m) {
		t.Fatalf("finished restore not cleared: %v", err)
	}
}

// A daemon that dies while discarding leaves its own claim: it must keep a late watchdog
// out and must not block the retry.
func TestRecoverRetriesItsOwnInterruptedDiscard(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	st, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(m.path(st.ID, "claim"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"pid", "armed"} {
		if err := os.Remove(m.path(st.ID, f)); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Spawner.Run(m.path(st.ID, "watchdog.sh"), m.watchdogArgs(st.ID, 0, 0)...); err != nil {
		t.Fatal(err)
	}
	if got := content(t, m, "network"); got != "changed\n" {
		t.Fatalf("watchdog restored past the claim: network = %q", got)
	}
	if _, err := m.Recover(ctx, func(int, string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(m.path(st.ID)); !errors.Is(err, os.ErrNotExist) || guarded(t, m) {
		t.Fatalf("stranded: %v", err)
	}
}
