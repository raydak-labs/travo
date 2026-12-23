package txn

import (
	"errors"
	"os"

	"github.com/raydak-labs/travo/internal/atomicfile"
)

// Confirm keeps an armed change: the user's explicit request, or an exception listed in
// invariants §1.
func (m *Manager) Confirm(id string) (Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	meta, err := m.load(id)
	if err != nil {
		return Status{}, err
	}
	if _, err := os.Stat(m.path(id, "armed")); err != nil {
		return m.outcome(id, meta), ErrClosed // not yet armed, or apply failed
	}
	f, err := os.OpenFile(m.path(id, "claim"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return m.finish(id, m.outcome(id, meta)), ErrClosed // watchdog won the race
	}
	if err != nil {
		return Status{}, err
	}
	_, werr := f.WriteString("confirm\n")
	if err := errors.Join(werr, f.Sync(), f.Close()); err != nil {
		return Status{}, err
	}
	_ = m.discard(id)
	m.releaseIfIdle()
	return Status{Meta: meta, State: Confirmed}, nil
}

// Rollback is the user's "undo now".
func (m *Manager) Rollback(id string) (Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	meta, err := m.load(id)
	if err != nil {
		return Status{}, err
	}
	st := m.restoreSync(id, meta)
	return st, stateErr(st.State)
}

// Get reports state; a finished restore is cleaned up so the next change is not blocked.
func (m *Manager) Get(id string) (Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	meta, err := m.load(id)
	if err != nil {
		return Status{}, err
	}
	return m.finish(id, m.outcome(id, meta)), nil
}

func (m *Manager) load(id string) (Meta, error) {
	if !idRe.MatchString(id) {
		return Meta{}, ErrNotFound
	}
	var meta Meta
	if err := atomicfile.ReadJSON(m.path(id, "meta.json"), &meta); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Meta{}, ErrNotFound
		}
		return Meta{}, err
	}
	return meta, nil
}
