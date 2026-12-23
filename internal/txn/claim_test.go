package txn

import (
	"errors"
	"syscall"
	"testing"
)

// confirmOnFullFlash confirms while files can be created but take no bytes, as on a full
// flash. The limit is process-wide, so callers must not run in parallel.
func confirmOnFullFlash(t *testing.T, m *Manager, id string) {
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
	st, err := m.Confirm(id)
	if rerr := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); rerr != nil {
		t.Fatal(rerr)
	}
	if !errors.Is(err, syscall.EFBIG) || st.State == Confirmed {
		t.Fatalf("confirm without space: %+v %v", st, err)
	}
}

func TestFailedConfirmStillRollsBack(t *testing.T) {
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
