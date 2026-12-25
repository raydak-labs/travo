package txn

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/raydak-labs/travo/internal/uciwrite"
)

// Apply is the direct path for changes that cannot cut the caller off the router
// (e.g. dnsmasq server options): lock, refuse foreign staged changes, stage, commit, reload.
// No watchdog and no confirm. Connectivity changes (wireless, network, firewall) use Begin.
// On a stage or commit error the staged delta is reverted; a reload error leaves the
// committed change live and is returned so the caller keeps its own guard.
func (m *Manager) Apply(ctx context.Context, configs []string, stage func(ctx context.Context) error) error {
	return m.ApplyWithLocks(ctx, configs, nil, stage)
}

// ApplyWithLocks is Apply that also holds the locks of lockOnly, taken with configs in one
// sorted acquisition. lockOnly configs are never checked, committed or reverted, so they may
// include connectivity configs: holding network keeps a WireGuard transaction from staging
// until this apply has reloaded (the `vpn` DNS layer, ADR 0010).
func (m *Manager) ApplyWithLocks(ctx context.Context, configs, lockOnly []string, stage func(ctx context.Context) error) error {
	cs, err := uciwrite.Normalize(configs)
	if err != nil {
		return err
	}
	for _, c := range cs {
		if connectivity[c] {
			return fmt.Errorf("txn: %s can cut connectivity; use Begin", c)
		}
	}
	lockSet := cs
	if len(lockOnly) > 0 {
		if lockSet, err = uciwrite.Normalize(append(slices.Clone(cs), lockOnly...)); err != nil {
			return err
		}
	}
	if m.stopped() {
		return ErrStopped
	}
	if err := m.Guards.Check(Conflicts(ctx)); err != nil {
		return err
	}
	lctx, unlock, err := m.Locks.Lock(ctx, lockSet)
	if err != nil {
		return err
	}
	defer unlock()
	if err := m.refuseForeign(lctx, cs); err != nil {
		return err
	}
	if err := stage(lctx); err != nil {
		return errors.Join(fmt.Errorf("txn: stage: %w", err), m.revertAll(lctx, cs))
	}
	for _, c := range cs {
		if m.stopped() {
			return errors.Join(ErrStopped, m.revertAll(lctx, cs))
		}
		if err := m.Device.Commit(lctx, c); err != nil {
			return errors.Join(fmt.Errorf("txn: commit %s: %w", c, err), m.revertAll(lctx, cs))
		}
	}
	if err := m.Device.Reload(lctx); err != nil {
		return fmt.Errorf("txn: %w: %w", ErrReload, err)
	}
	return nil
}

// connectivity lists configs whose change can strand the user; they need the watchdog.
var connectivity = map[string]bool{"wireless": true, "network": true, "firewall": true}
