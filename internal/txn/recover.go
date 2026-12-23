package txn

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/raydak-labs/travo/internal/atomicfile"
)

// Running lists the pids that run a transaction's script (production: ProcRunning). Pids alone
// prove nothing after a reboot; the script path is unique to the transaction.
type Running func(script string) ([]int, error)

// Recover runs at startup, before any Begin. For each transaction on disk:
//   - confirmed or restored: cleaned up
//   - restore failed: kept, guard kept
//   - watchdog or restore alive: kept (the user can still confirm an unclaimed one)
//   - watchdog gone (reboot, kill) and something may be committed: restored now
//   - restore claimed, but proven to run no more: restored again from the same snapshot
//   - no watchdog pid and no restore ever claimed: nothing was committed; staging reverted, removed
//
// The guard is released only when nothing is left pending.
func (m *Manager) Recover(ctx context.Context, running Running) ([]Status, error) {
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
		if _, err := os.Stat(m.path(id, "pid")); errors.Is(err, os.ErrNotExist) && !m.interrupted(id) && m.claimForDiscard(id) {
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
		// In this order: a claimant that is not listed is dead, and its result is final.
		claimed := m.claimed(id)
		alive := m.restorerAlive(id, claimed, running)
		st := m.outcome(id, meta)
		switch {
		case st.State == Confirmed:
			_ = m.discard(id)
		case st.State == RolledBack:
			out = append(out, m.finish(id, st))
		case st.State == RollbackFailed:
			pending = true
			out = append(out, st)
		case alive:
			pending = true
			out = append(out, st)
		default:
			if claimed {
				if err := m.reopenClaim(id); err != nil {
					pending = true
					out = append(out, st)
					continue
				}
			}
			st := m.restoreSync(id, meta)
			if st.State == RollbackFailed && !m.claimed(id) {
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

// reopenClaim withdraws the claim of a restore that died, so a new restorer can take it. The
// caller has proof that nobody works under it. The rename leaves "interrupted" in the same
// step: the configs may be half restored, so Confirm must stay refused from here on.
func (m *Manager) reopenClaim(id string) error {
	claim, interrupted := m.path(id, "claim"), m.path(id, "interrupted")
	b, err := os.ReadFile(claim)
	if err != nil {
		return err
	}
	// Empty: a full flash before #445 left it, and its writer gave up.
	if c := strings.TrimSpace(string(b)); c != "" && c != "restore" {
		return fmt.Errorf("txn: unknown claim %q", c)
	}
	// A daemon from before "interrupted" (downgrade) does not know it, but refuses Confirm without "armed".
	if err := os.Remove(m.path(id, "armed")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// Both names can be links to restore-claim; a rename between links of one file does nothing.
	if _, err := os.Lstat(interrupted); err == nil {
		return os.Remove(claim)
	}
	return os.Rename(claim, interrupted)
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

// restorerAlive reports whether a process still takes care of the restore. Without a claim only
// the recorded watchdog counts: a new restorer races any other one for the claim. Under a claim
// any process counts, because an immediate restore records no pid, and an unreadable process
// list proves nothing.
func (m *Manager) restorerAlive(id string, claimed bool, running Running) bool {
	pids, err := running(m.path(id, "watchdog.sh"))
	if claimed {
		return err != nil || len(pids) > 0
	}
	b, err := os.ReadFile(m.path(id, "pid"))
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	return err == nil && slices.Contains(pids, pid)
}
