package vpndns

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/txn"
	"github.com/raydak-labs/travo/internal/uciwrite"
)

// setupTxn puts a real transaction manager under the layer stack and the reconciler's
// settled read, sharing one guard dir as the daemon does. wrap, when set, wraps the
// manager's device.
func setupTxn(t *testing.T, wrap func(device.Device) device.Device) (*env, *txn.Manager) {
	t.Helper()
	e := setup(t)
	if err := e.dev.SetType(ctx, "network", "wg0", "interface"); err != nil {
		t.Fatal(err)
	}
	if err := e.dev.Commit(ctx, "network"); err != nil {
		t.Fatal(err)
	}
	var d device.Device = e.dev
	if wrap != nil {
		d = wrap(d)
	}
	dir := t.TempDir()
	m := &txn.Manager{Device: d, Locks: &uciwrite.Locks{}, Guards: e.layers.Guards,
		Dir: filepath.Join(dir, "txn"), ConfigDir: filepath.Join(dir, "config"), Reload: []string{"true"}, UCI: "true",
		Spawner: stubSpawner{}, Clock: wallClock{}, NewID: func() string { return "0000000000000001" },
		Window: txn.MinWindow, ApplyBudget: 5 * time.Second, ArmLimit: 30 * time.Second, Settle: time.Second}
	e.layers.Apply = m
	e.svc.Resolvers = settledResolvers(e, m, nil)
	return e, m
}

// settledResolvers reads through m.ShowSettled like the daemon; check, when set, wraps
// every NoTransactionSince call.
func settledResolvers(e *env, m *txn.Manager, check func(since func() (bool, error)) (bool, error)) Resolvers {
	return func(ctx context.Context, _ bool) (Read, error) {
		got, err := m.ShowSettled(ctx, "network")
		since := got.NoTransactionSince
		if check != nil {
			since = func() (bool, error) { return check(got.NoTransactionSince) }
		}
		return Read{DNS: e.profile.dns, NoTransactionDuringRead: got.NoTransactionDuringRead, NoTransactionSince: since}, err
	}
}

// contended is closed when a caller is about to block on config's lock.
func contended(m *txn.Manager, config string) <-chan struct{} {
	ch := make(chan struct{})
	var once sync.Once
	m.Locks.OnContended(func(c string) {
		if c == config {
			once.Do(func() { close(ch) })
		}
	})
	return ch
}

func await(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(10 * time.Second):
		t.Errorf("timed out waiting for %s", what)
	}
}

func awaitErr(t *testing.T, ch <-chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("transaction never finished")
		return nil
	}
}

// commitHook runs onCommit before each commit through the wrapped device.
type commitHook struct {
	device.Device
	onCommit func(cfg string)
}

func (h *commitHook) Commit(ctx context.Context, cfg string) error {
	if h.onCommit != nil {
		h.onCommit(cfg)
	}
	return h.Device.Commit(ctx, cfg)
}

// stubSpawner starts no watchdog: these tests never let a transaction expire.
type stubSpawner struct{}

func (stubSpawner) Start(string, ...string) (int, error) { return 1, nil }
func (stubSpawner) Run(string, ...string) error          { return nil }

type wallClock struct{}

func (wallClock) Now() time.Time { return time.Now() }
