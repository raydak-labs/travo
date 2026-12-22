package txn

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/device/mock"
	"github.com/raydak-labs/travo/internal/guard"
	"github.com/raydak-labs/travo/internal/uciwrite"
)

// fileDevice makes Commit write the config file, like real uci does.
type fileDevice struct {
	*mock.Device
	cfgDir    string
	commitErr error
}

func (d *fileDevice) Commit(ctx context.Context, cfg string) error {
	if d.commitErr != nil {
		return d.commitErr
	}
	if p, _ := d.Pending(ctx, cfg); p {
		if err := os.WriteFile(filepath.Join(d.cfgDir, cfg), []byte("changed\n"), 0o600); err != nil {
			return err
		}
	}
	return d.Device.Commit(ctx, cfg)
}

// shortSpawner rewrites the watchdog's deadlines. The unit shell shrinks every sleep to
// 20 ms, so they count loop iterations, not seconds. They never pass unless a test asks: a
// deadline a few iterations long expires under load while the test still needs the watchdog.
type shortSpawner struct {
	ShellSpawner
	window string
	arm    string
	ticks  string // the unit shell appends one line per watchdog sleep
	mu     sync.Mutex
	pids   []int
}

const (
	never       = "1000000"
	immediately = "1"
)

func watchdog(m *Manager) *shortSpawner { return m.Spawner.(*shortSpawner) }

// stopAll kills every watchdog session this spawner started and waits until each is reaped.
// The scaled sleep lets a watchdog restore within milliseconds, so one still writing into the
// temp dir would race t.TempDir's removal.
func (s *shortSpawner) stopAll(t *testing.T) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, pid := range s.pids {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		waitFor(t, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) })
	}
}

func (s *shortSpawner) Start(script string, args ...string) (int, error) {
	args = append([]string(nil), args...)
	args[2], args[3] = s.window, s.arm
	pid, err := s.ShellSpawner.Start(script, args...)
	if err == nil {
		s.mu.Lock()
		s.pids = append(s.pids, pid)
		s.mu.Unlock()
	}
	return pid, err
}

var ctx = context.Background()

// stepClock advances on every Now so waitOutcome terminates deterministically.
type stepClock struct{ n atomic.Int64 }

func (c *stepClock) Now() time.Time { return time.Unix(1700000000+c.n.Add(1), 0) }

func setup(t *testing.T) (*Manager, *fileDevice) {
	t.Helper()
	root := t.TempDir()
	// These tests prove transaction state, not host-wide disk durability or wall-clock
	// sleep length. A real sync can exceed the restore timeout on loaded runners, and
	// scaling watchdog sleep keeps unit runs sub-second; integration uses real binaries.
	shell := filepath.Join(root, "unit-shell")
	ticks := filepath.Join(root, "ticks")
	if err := os.WriteFile(shell, []byte("#!/bin/sh\nsync() { :; }\nsleep() { command sleep 0.02; echo >>\"${0%/*}/ticks\"; }\nscript=$1\nshift\n. \"$script\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfgDir := filepath.Join(root, "config")
	_ = os.MkdirAll(cfgDir, 0o755)
	for _, c := range []string{"network", "wireless"} {
		_ = os.WriteFile(filepath.Join(cfgDir, c), []byte("original "+c+"\n"), 0o644)
	}
	d := &fileDevice{Device: mock.New(), cfgDir: cfgDir}
	for _, c := range []string{"network", "wireless"} {
		_ = d.SetType(ctx, c, "s", "x")
		_ = d.Device.Commit(ctx, c)
	}
	spawner := &shortSpawner{Shell: shell, RunTimeout: 10 * time.Second, window: never, arm: never, ticks: ticks}
	t.Cleanup(func() { spawner.stopAll(t) })
	var n atomic.Int64
	m := &Manager{
		Device: d, Locks: &uciwrite.Locks{},
		Guards:    guard.Dir{Path: filepath.Join(root, "guards"), Now: time.Now},
		Dir:       filepath.Join(root, "txn"),
		ConfigDir: cfgDir, Reload: []string{"true"}, UCI: "true",
		Spawner:     spawner,
		Clock:       &stepClock{},
		NewID:       func() string { return fmt.Sprintf("%016x", n.Add(1)) },
		Window:      MinWindow,
		ArmLimit:    30 * time.Second,
		ApplyBudget: 5 * time.Second,
		Settle:      20 * time.Second,
	}
	return m, d
}

func stageSet(d *fileDevice, cfg string) func(context.Context) error {
	return func(ctx context.Context) error { return d.Set(ctx, cfg, "s", "k", "v") }
}

func content(t *testing.T, m *Manager, cfg string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(m.ConfigDir, cfg))
	if errors.Is(err, os.ErrNotExist) {
		return "<absent>"
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func guarded(t *testing.T, m *Manager) bool {
	t.Helper()
	st, err := m.Guards.Stale()
	if err != nil {
		t.Fatal(err)
	}
	return len(st) > 0
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for range 100 {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("timed out")
}

func TestConfirmKeepsChangeAndDisarmsWatchdog(t *testing.T) {
	t.Parallel() // each test owns its temp dirs and manager
	m, d := setup(t)
	st, err := m.Begin(ctx, "test", []string{"network"}, stageSet(d, "network"), nil)
	if err != nil || st.State != Pending {
		t.Fatal(st, err)
	}
	if content(t, m, "network") != "changed\n" || d.Reloads != 1 {
		t.Fatal("not applied")
	}
	pidRaw, err := os.ReadFile(filepath.Join(m.Dir, st.ID, "pid"))
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(pidRaw)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Confirm(st.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) })
	if content(t, m, "network") != "changed\n" {
		t.Fatal("watchdog restored a confirmed transaction")
	}
	if guarded(t, m) {
		t.Fatal("guard left after confirm")
	}
}

func TestNoConfirmWatchdogRestores(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	watchdog(m).window = immediately
	st, err := m.Begin(ctx, "test", []string{"network", "wireless"}, func(ctx context.Context) error {
		return errors.Join(stageSet(d, "network")(ctx), stageSet(d, "wireless")(ctx))
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The script restores configs one by one, then writes result: wait for result, not for one file.
	waitFor(t, func() bool { _, err := os.Stat(filepath.Join(m.Dir, st.ID, "result")); return err == nil })
	if content(t, m, "network") != "original network\n" || content(t, m, "wireless") != "original wireless\n" {
		t.Fatal("not restored")
	}
	if _, err := m.Confirm(st.ID); !errors.Is(err, ErrClosed) {
		t.Fatalf("late confirm must lose: %v", err)
	}
	if guarded(t, m) {
		t.Fatal("timeout restore left the guard: next change would be blocked until restart")
	}
	watchdog(m).window = never
	st2, err := m.Begin(ctx, "next", []string{"network"}, stageSet(d, "network"), nil)
	if err != nil {
		t.Fatalf("second Begin after timeout restore: %v", err)
	}
	if _, err := m.Confirm(st2.ID); err != nil {
		t.Fatalf("confirm second Begin: %v", err)
	}
}

func TestTimeoutRestoreIsReapedByNextBeginWithoutStatusCall(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	watchdog(m).window = immediately
	st, _ := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	waitFor(t, func() bool { _, err := os.Stat(filepath.Join(m.Dir, st.ID, "result")); return err == nil })
	watchdog(m).window = never
	st2, err := m.Begin(ctx, "next", []string{"network"}, stageSet(d, "network"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Confirm(st2.ID); err != nil {
		t.Fatal(err)
	}
}

// A window-expiry restore nobody polls must release the guard without another Begin,
// or guarded workers (uplink reconnect, DNS layers) stay idle (found on the AXT1800).
func TestReapReleasesGuardAfterUnpolledTimeoutRestore(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	watchdog(m).window = immediately
	st, _ := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	waitFor(t, func() bool { _, err := os.Stat(filepath.Join(m.Dir, st.ID, "result")); return err == nil })
	if !guarded(t, m) {
		t.Fatal("precondition: guard held until reaped")
	}
	m.Reap(ctx)
	if guarded(t, m) {
		t.Fatal("guard kept after a finished restore")
	}
	if _, err := os.Stat(filepath.Join(m.Dir, st.ID)); !os.IsNotExist(err) {
		t.Fatalf("transaction dir kept: %v", err)
	}
}

func TestWindowStartsAfterArm(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	const window = 50
	watchdog(m).window = strconv.Itoa(window)
	slow := func(context.Context) error { // outlasts a whole window
		waitFor(t, func() bool {
			b, _ := os.ReadFile(watchdog(m).ticks)
			return len(b) > window
		})
		return nil
	}
	st, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), slow)
	if err != nil || st.State != Pending {
		t.Fatalf("slow probe ate the window: %+v %v", st, err)
	}
	if _, err := m.Confirm(st.ID); err != nil {
		t.Fatal("user did not get the window:", err)
	}
}

func TestArmLimitRestoresWhenApplyHangs(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	watchdog(m).arm = immediately // the script's view; Manager validation uses ArmLimit
	hang := func(context.Context) error {
		waitFor(t, func() bool {
			matches, _ := filepath.Glob(filepath.Join(m.Dir, "*", "result"))
			return len(matches) > 0
		})
		return nil
	}
	st, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), hang)
	if err == nil || st.State != RolledBack {
		t.Fatalf("must not report pending over a restored config: %+v %v", st, err)
	}
	if content(t, m, "network") != "original network\n" || guarded(t, m) {
		t.Fatal("not restored or guard left")
	}
}

func TestStopDuringBeginDoesNotCommit(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	stop := false
	m.Stopped = func() bool { return stop }
	_, err := m.Begin(ctx, "t", []string{"network"}, func(ctx context.Context) error {
		stop = true // SIGTERM arrives while staging
		return stageSet(d, "network")(ctx)
	}, nil)
	if !errors.Is(err, ErrStopped) || content(t, m, "network") != "original network\n" {
		t.Fatal(err)
	}
}

func TestConfirmBeforeArmIsRefused(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	st, _ := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	_ = os.Remove(filepath.Join(m.Dir, st.ID, "armed")) // as during commit/reload/probe
	if _, err := m.Confirm(st.ID); !errors.Is(err, ErrClosed) {
		t.Fatalf("confirmed an unarmed change: %v", err)
	}
	if _, err := os.Stat(filepath.Join(m.Dir, st.ID, "claim")); err == nil {
		t.Fatal("unarmed confirm wrote a claim and disarmed the watchdog")
	}
	_, _ = m.Rollback(st.ID)
}

func TestProbeFailureRollsBackAtOnce(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	st, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), func(context.Context) error {
		return errors.New("wlan1 carrier=false")
	})
	if !errors.Is(err, ErrProbeFailed) || st.State != RolledBack {
		t.Fatal(st, err)
	}
	if content(t, m, "network") != "original network\n" || guarded(t, m) {
		t.Fatal("not restored or guard left")
	}
	if _, err := os.Stat(filepath.Join(m.Dir, st.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("txn dir left")
	}
}

func TestCommitFailureRollsBack(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	d.commitErr = errors.New("disk full")
	st, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	if err == nil || st.State != RolledBack {
		t.Fatal(st, err)
	}
}

func TestStageErrorRevertsAndCommitsNothing(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	_, err := m.Begin(ctx, "t", []string{"network"}, func(ctx context.Context) error {
		_ = stageSet(d, "network")(ctx)
		return errors.New("validation")
	}, nil)
	if err == nil || guarded(t, m) || d.Reloads != 0 {
		t.Fatal(err)
	}
	if p, _ := d.Pending(ctx, "network"); p {
		t.Fatal("staged delta left")
	}
}

func TestRefusals(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	if _, err := m.Begin(ctx, "t", []string{"network"}, func(context.Context) error { return nil }, nil); !errors.Is(err, ErrNoChanges) {
		t.Errorf("no changes: %v", err)
	}
	_ = d.Set(ctx, "network", "s", "foreign", "1")
	if _, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil); err == nil {
		t.Error("committed foreign staged changes")
	}
	_ = d.Revert(ctx, "network")
	if _, err := m.Begin(ctx, "t", []string{"network"}, func(ctx context.Context) error {
		_, _, err := m.Locks.Lock(ctx, []string{"dhcp"})
		return err
	}, nil); !errors.Is(err, uciwrite.ErrReentrant) {
		t.Errorf("reentrant: %v", err)
	}
	m.Stopped = func() bool { return true }
	if _, err := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil); !errors.Is(err, ErrStopped) {
		t.Errorf("stopped: %v", err)
	}
	if guarded(t, m) {
		t.Error("guard left by a refusal")
	}
}

func TestSecondTransactionWhilePendingIsRefused(t *testing.T) {
	t.Parallel()
	m, d := setup(t)
	st, _ := m.Begin(ctx, "t", []string{"network"}, stageSet(d, "network"), nil)
	if _, err := m.Begin(ctx, "t", []string{"wireless"}, stageSet(d, "wireless"), nil); !errors.Is(err, ErrActive) {
		t.Fatal(err)
	}
	if _, err := m.Rollback(st.ID); err != nil {
		t.Fatal(err)
	}
	if content(t, m, "network") != "original network\n" || guarded(t, m) {
		t.Fatal("explicit rollback incomplete")
	}
}
