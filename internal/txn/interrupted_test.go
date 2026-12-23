package txn

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func noneRunning(string) ([]int, error) { return nil, nil }

// interruptRestore begins a change to network and wireless and kills its restore after the
// first config, as a power loss does: claimed, half restored, no result.
func interruptRestore(t *testing.T) (*Manager, Status) {
	t.Helper()
	m, d := setup(t)
	st, err := m.Begin(ctx, "t", []string{"network", "wireless"}, stageSet(d, "network"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(m.ConfigDir, "wireless"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	args := m.watchdogArgs(st.ID, 0, 0)
	args[4] = filepath.Join(t.TempDir(), "uci")
	if err := os.WriteFile(args[4], []byte("#!/bin/sh\n[ \"$2\" = network ] || kill -9 $PPID\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := m.Spawner.Run(m.path(st.ID, "watchdog.sh"), args...); err == nil {
		t.Fatal("restore was not interrupted")
	}
	if n, w := content(t, m, "network"), content(t, m, "wireless"); n != "original network\n" || w != "changed\n" {
		t.Fatalf("want a half-done restore: network %q, wireless %q", n, w)
	}
	watchdog(m).stopAll(t)
	return m, st
}

func assertRestored(t *testing.T, m *Manager) {
	t.Helper()
	for _, c := range []string{"network", "wireless"} {
		if got := content(t, m, c); got != "original "+c+"\n" {
			t.Fatalf("not restored: %s = %q", c, got)
		}
	}
	if guarded(t, m) {
		t.Fatal("guard left")
	}
}

func TestRecoverFinishesAnInterruptedRestore(t *testing.T) {
	t.Parallel()
	m, st := interruptRestore(t)
	if err := os.WriteFile(m.path(st.ID, "result"), nil, 0o600); err != nil { // torn by the power loss
		t.Fatal(err)
	}
	out, err := m.Recover(ctx, noneRunning)
	if err != nil || len(out) != 1 || out[0].State != RolledBack {
		t.Fatalf("stranded: %+v %v", out, err)
	}
	assertRestored(t, m)
}

func TestRecoverNeedsProofThatNoRestoreRuns(t *testing.T) {
	t.Parallel()
	for name, running := range map[string]Running{
		"running":    func(string) ([]int, error) { return []int{4711}, nil }, // not the recorded pid
		"unreadable": func(string) ([]int, error) { return nil, errors.New("no /proc") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m, _ := interruptRestore(t)
			out, err := m.Recover(ctx, running)
			if err != nil || len(out) != 1 || out[0].State != Restoring || !guarded(t, m) {
				t.Fatalf("must keep the claim: %+v %v", out, err)
			}
			if got := content(t, m, "wireless"); got != "changed\n" {
				t.Fatalf("restored beside another restore: wireless = %q", got)
			}
		})
	}
}

func TestInterruptedRestoreCannotBeConfirmed(t *testing.T) {
	t.Parallel()
	m, st := interruptRestore(t)
	source, aside := m.path(st.ID, "restore-claim"), m.path(st.ID, "aside")
	if err := os.Rename(source, aside); err != nil { // no restorer can claim
		t.Fatal(err)
	}
	watchdog(m).window, watchdog(m).arm = immediately, immediately
	for range 2 { // the second start finds the claim already withdrawn
		out, err := m.Recover(ctx, noneRunning)
		if err != nil || len(out) != 1 || out[0].State != Restoring || !guarded(t, m) {
			t.Fatalf("must stay restoring under its guard: %+v %v", out, err)
		}
		if got, err := m.Confirm(st.ID); !errors.Is(err, ErrClosed) || got.State != Restoring {
			t.Fatalf("confirmed a half-restored change: %+v %v", got, err)
		}
		if _, err := os.Stat(m.path(st.ID, "armed")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("a daemon that does not know the marker could confirm: %v", err)
		}
	}
	if err := os.Rename(aside, source); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { m.Reap(ctx); return !guarded(t, m) })
	assertRestored(t, m)
}

func TestRecoverKeepsAnInterruptedRestoreWithoutPid(t *testing.T) {
	t.Parallel()
	m, st := interruptRestore(t)
	if err := os.Remove(m.path(st.ID, "pid")); err != nil { // a full flash could not record it
		t.Fatal(err)
	}
	// Power lost after the claim was withdrawn, before the next restorer claimed.
	if err := os.Rename(m.path(st.ID, "claim"), m.path(st.ID, "interrupted")); err != nil {
		t.Fatal(err)
	}
	out, err := m.Recover(ctx, noneRunning)
	if err != nil || len(out) != 1 || out[0].State != RolledBack {
		t.Fatalf("half-restored change discarded: %+v %v", out, err)
	}
	assertRestored(t, m)
}

func TestRestoreTwiceOnFullFlash(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	m, d := setup(t)
	st, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	if err != nil {
		t.Fatal(err)
	}
	watchdog(m).stopAll(t)
	var out []Status
	onFullFlash(t, func() {
		_ = m.Spawner.Run(m.path(st.ID, "watchdog.sh"), m.watchdogArgs(st.ID, 0, 0)...)
		_ = os.Remove(m.path(st.ID, "result")) // as if killed just before reporting
		out, err = m.Recover(ctx, noneRunning)
	})
	if err != nil || len(out) != 1 || out[0].State != RolledBack || guarded(t, m) {
		t.Fatalf("stranded: %+v %v", out, err)
	}
	if got := content(t, m, "network"); got != "original network\n" {
		t.Fatalf("not restored: network = %q", got)
	}
	if _, err := os.Lstat(filepath.Join(m.ConfigDir, ".network.restore")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a link to the live config stayed behind: %v", err)
	}
}
