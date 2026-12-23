package txn

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// inOwnProcess reruns the test in a child and reports true in the parent: onFullFlash limits
// the whole process, which must not hit parallel tests or go test's own log.
func inOwnProcess(t *testing.T) bool {
	t.Helper()
	const child = "TRAVO_TXN_TEST_CHILD"
	if os.Getenv(child) != "" {
		return false
	}
	t.Parallel()
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), child+"=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return true
}

// onFullFlash runs f while files can be created but take no bytes, as on a full flash.
// Processes that f starts inherit the limit.
func onFullFlash(t *testing.T, f func()) {
	t.Helper()
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		t.Fatal(err)
	}
	full := limit
	full.Cur = 0
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &full); err != nil {
		t.Fatal(err)
	}
	f()
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		t.Fatal(err)
	}
}

func confirmOnFullFlash(t *testing.T, m *Manager, id string) {
	t.Helper()
	var st Status
	var err error
	onFullFlash(t, func() { st, err = m.Confirm(id) })
	if !errors.Is(err, syscall.EFBIG) || st.State == Confirmed {
		t.Fatalf("confirm without space: %+v %v", st, err)
	}
}

func TestFailedConfirmStillRollsBack(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	m, d := setup(t)
	st, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	if err != nil {
		t.Fatal(err)
	}
	confirmOnFullFlash(t, m, st.ID)
	if got, err := m.Get(st.ID); err != nil || got.State != Pending {
		t.Fatalf("failed confirm decided the change: %+v %v", got, err)
	}
	if got, err := m.Rollback(st.ID); err != nil || got.State != RolledBack {
		t.Fatalf("failed confirm disarmed the watchdog: %+v %v", got, err)
	}
	if got := content(t, m, "network"); got != "original network\n" || guarded(t, m) {
		t.Fatalf("not restored or guard left: network = %q", got)
	}
}

func TestFailedConfirmCanBeRetried(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	m, d := setup(t)
	st, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	if err != nil {
		t.Fatal(err)
	}
	confirmOnFullFlash(t, m, st.ID)
	if got, err := m.Confirm(st.ID); err != nil || got.State != Confirmed {
		t.Fatalf("retry refused: %+v %v", got, err)
	}
	if got := content(t, m, "network"); got != "changed\n" || guarded(t, m) {
		t.Fatalf("not kept or guard left: network = %q", got)
	}
}

// Undoing a config that did not exist only deletes it, so this restore needs no space.
func TestRestoreClaimsOnFullFlash(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	m, d := setup(t)
	_ = d.SetType(ctx, "travo", "s", "x")
	_ = d.Device.Commit(ctx, "travo") // known to uci, but no file on disk yet
	st, err := m.Begin(ctx, "t", []string{"travo"}, stageSet(d, "travo"), nil)
	if err != nil {
		t.Fatal(err)
	}
	onFullFlash(t, func() {
		_ = m.Spawner.Run(m.path(st.ID, "watchdog.sh"), m.watchdogArgs(st.ID, 0, 0)...) // cannot write its result
	})
	if got := content(t, m, "travo"); got != "<absent>" {
		t.Fatalf("not restored: travo = %q", got)
	}
	if got, err := m.Confirm(st.ID); !errors.Is(err, ErrClosed) || got.State != Restoring {
		t.Fatalf("claim does not say who won: %+v %v", got, err)
	}
}

func TestRestoreOfAnExistingConfigOnFullFlash(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	m, d := setup(t)
	st, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	if err != nil {
		t.Fatal(err)
	}
	onFullFlash(t, func() {
		_ = m.Spawner.Run(m.path(st.ID, "watchdog.sh"), m.watchdogArgs(st.ID, 0, 0)...) // cannot write its result
	})
	if got := content(t, m, "network"); got != "original network\n" {
		t.Fatalf("not restored: network = %q", got)
	}
}

// unclaimable makes the transaction directory take no new entry until the returned func runs.
func unclaimable(t *testing.T, m *Manager, id string) func() {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	set := func(mode os.FileMode) {
		if err := os.Chmod(m.path(id), mode); err != nil {
			t.Fatal(err)
		}
	}
	set(0o500)
	return func() { set(0o700) }
}

func TestWatchdogWaitsUntilItCanClaim(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	st, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	if err != nil {
		t.Fatal(err)
	}
	args := m.watchdogArgs(st.ID, time.Second, 0)
	allow := unclaimable(t, m, st.ID)
	restored := make(chan error, 1)
	go func() { restored <- m.Spawner.Run(m.path(st.ID, "watchdog.sh"), args...) }()
	time.Sleep(400 * time.Millisecond) // more attempts fail than an immediate restore makes
	allow()
	if err := <-restored; err != nil {
		t.Fatal(err)
	}
	if got := content(t, m, "network"); got != "original network\n" {
		t.Fatalf("gave up on the restore: network = %q", got)
	}
}

func TestRecoverKeepsTryingWhenItCannotClaim(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	st, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	if err != nil {
		t.Fatal(err)
	}
	watchdog(m).stopAll(t) // as after a reboot
	watchdog(m).window = immediately
	allow := unclaimable(t, m, st.ID)
	out, err := m.Recover(ctx, func(int, string) bool { return false })
	allow()
	if err != nil || len(out) != 1 || out[0].State != Pending || !guarded(t, m) {
		t.Fatalf("must stay pending under its guard: %+v %v", out, err)
	}
	waitFor(t, func() bool { m.Reap(ctx); return !guarded(t, m) })
	if got := content(t, m, "network"); got != "original network\n" {
		t.Fatalf("not restored: network = %q", got)
	}
}

// A version before #445 could leave an empty claim, and nobody restores past it.
func TestRecoverRestoresPastAnEmptyClaim(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	st, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(m.path(st.ID, "claim"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := m.Recover(ctx, func(int, string) bool { return false })
	if err != nil || len(out) != 1 || out[0].State != RolledBack || guarded(t, m) {
		t.Fatalf("stranded: %+v %v", out, err)
	}
	if got := content(t, m, "network"); got != "original network\n" {
		t.Fatalf("not restored: network = %q", got)
	}
}
