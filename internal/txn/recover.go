package txn

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/raydak-labs/travo/internal/atomicfile"
)

// Alive reports whether a watchdog pid is still running it (production: ProcAlive).
type Alive func(pid int, script string) bool

// Recover runs at startup, before any Begin. For each transaction on disk:
//   - confirmed or restored: cleaned up
//   - restore failed: kept, guard kept
//   - watchdog alive: kept (the user can still confirm after a daemon restart)
//   - watchdog gone (reboot, kill) and something may be committed: restored now
//   - no watchdog pid and no watchdog claim: nothing was committed; staging reverted, removed
//
// The guard is released only when nothing is left pending.
func (m *Manager) Recover(ctx context.Context, alive Alive) ([]Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entries, err := os.ReadDir(m.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Status{}, m.Guards.Release(GuardName)
	}
	if err != nil {
		return nil, err
	}
	out := []Status{}
	pending := false
	for _, e := range entries {
		id := e.Name()
		if strings.HasSuffix(id, discardedSuffix) {
			_ = os.RemoveAll(m.path(id)) // the daemon died while removing it
			continue
		}
		if !e.IsDir() || !idRe.MatchString(id) {
			continue
		}
		if _, err := os.Stat(m.path(id, "pid")); errors.Is(err, os.ErrNotExist) && m.claimForDiscard(id) {
			// Commit happens only after the pid is recorded: nothing reached /etc/config.
			if err := m.discardUnstarted(ctx, id); err != nil {
				pending = true
			}
			continue
		}
		meta, err := m.load(id)
		if err != nil {
			pending = true // unreadable but possibly committed: operator decides
			continue
		}
		st := m.outcome(id, meta)
		switch {
		case st.State == Confirmed:
			_ = m.discard(id)
		case st.State == RolledBack:
			out = append(out, m.finish(id, st))
		case st.State == RollbackFailed:
			pending = true
			out = append(out, st)
		case watchdogAlive(m.path(id), alive):
			pending = true
			out = append(out, st)
		default:
			m.dropEmptyClaim(id)
			st := m.restoreSync(id, meta)
			if st.State == RollbackFailed && m.outcome(id, meta).State == Pending {
				st = m.retryDetached(id, meta)
			}
			pending = pending || st.State != RolledBack
			out = append(out, st)
		}
	}
	if pending {
		return out, nil
	}
	return out, m.Guards.Release(GuardName)
}

// retryDetached hands a restore that could not claim (full flash) to a new watchdog, which
// retries until it can: the original one is gone.
func (m *Manager) retryDetached(id string, meta Meta) Status {
	pid, err := m.Spawner.Start(m.path(id, "watchdog.sh"), m.watchdogArgs(id, time.Second, 0)...)
	if err != nil {
		return Status{Meta: meta, State: RollbackFailed}
	}
	// Best effort: without it the next Recover starts another restorer, and one claim wins.
	_ = atomicfile.Write(m.path(id, "pid"), []byte(strconv.Itoa(pid)+"\n"), 0o600)
	return m.outcome(id, meta)
}

// claimForDiscard takes the claim a watchdog needs before it restores, and fails when a
// watchdog holds it. The claim is a directory: created in one step, and told apart from a
// watchdog's claim file when the daemon died while discarding.
func (m *Manager) claimForDiscard(id string) bool {
	claim := m.path(id, "claim")
	if err := os.Mkdir(claim, 0o700); err == nil {
		return true
	}
	fi, err := os.Stat(claim)
	return err == nil && fi.IsDir()
}

// dropEmptyClaim removes the claim that a full flash left behind before #445: its writer gave
// up, so nobody restores. Claims now appear with their content.
func (m *Manager) dropEmptyClaim(id string) {
	claim := m.path(id, "claim")
	if fi, err := os.Stat(claim); err == nil && fi.Mode().IsRegular() && fi.Size() == 0 {
		_ = os.Remove(claim)
	}
}

func (m *Manager) discardUnstarted(ctx context.Context, id string) error {
	b, err := os.ReadFile(m.path(id, "configs"))
	if err == nil {
		for c := range strings.FieldsSeq(string(b)) {
			_ = m.Device.Revert(ctx, c)
		}
	}
	return m.discard(id)
}

// Reap clears transactions a detached watchdog finished restoring. Without it, a
// window-expiry restore that no client polls keeps the txn guard, and every guarded
// worker (uplink reconnect, DNS layers) stays idle until the next Begin.
func (m *Manager) Reap(context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reapFinished()
}

// reapFinished clears restored transactions left by a detached watchdog, so a timeout
// restore does not block the next Begin until restart. Failed ones keep the guard.
func (m *Manager) reapFinished() {
	entries, err := os.ReadDir(m.Dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if meta, err := m.load(e.Name()); err == nil {
			m.finish(e.Name(), m.outcome(e.Name(), meta))
		}
	}
}

func watchdogAlive(dir string, alive Alive) bool {
	b, err := os.ReadFile(filepath.Join(dir, "pid"))
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	return err == nil && pid > 0 && alive(pid, filepath.Join(dir, "watchdog.sh"))
}
