package adguard

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"github.com/raydak-labs/travo/internal/atomicfile"
	"github.com/raydak-labs/travo/internal/guard"
	"github.com/raydak-labs/travo/internal/pkgmgr"
)

// Install adds the package once. Automatic attempts (explicit=false) happen only online
// (or with a verified offline bundle),
// once per router (Marker). explicit is the user's retry: it clears InstallGuard by name.
func (s *Service) Install(ctx context.Context, explicit bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if explicit {
		if err := s.Guards.Clear(InstallGuard); err != nil {
			return err
		}
	}
	if err := s.idle(); err != nil {
		return err
	}
	if _, err := s.Packages.Version(ctx, Package); err == nil {
		return nil
	} else if !errors.Is(err, pkgmgr.ErrNotInstalled) {
		return err
	}
	if !explicit {
		if _, err := os.Stat(s.Marker); err == nil {
			return nil // the automatic attempt already ran; only the user retries
		}
	}
	bundled := s.bundled()
	if !bundled && !s.Online(ctx) {
		return ErrOffline
	}
	unlock, err := pkgmgr.Exclusive(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	if free, err := s.FreeBytes(); err != nil {
		return fmt.Errorf("free flash: %w", err)
	} else if free < NeedFree {
		return fmt.Errorf("%w: %d MiB free, %d MiB needed", ErrNoSpace, free>>20, NeedFree>>20)
	}
	if err := s.Guards.AcquireExclusive(InstallGuard, guard.RefuseTerminal); err != nil {
		return err
	}
	release := func(err error) error { return errors.Join(err, s.Guards.Release(InstallGuard)) }
	if err := atomicfile.Write(s.Marker, []byte("1\n"), 0o600); err != nil {
		return release(fmt.Errorf("install marker: %w", err))
	}
	if bundled {
		slog.Info("adguard: installing from the offline bundle", "file", s.Bundle.Path)
	} else if err := s.Packages.Update(ctx); err != nil {
		slog.Warn("adguard: package list refresh failed; installing from cached lists", "err", err)
	}
	// The config exists before the package does: AGH must never start its first-run
	// wizard on 0.0.0.0:3000 (invariants §8).
	if err := s.prepareConfig(); err != nil {
		return release(err)
	}
	if err := s.installPackage(ctx, bundled); err != nil {
		return fmt.Errorf("install %s: %w (guard %s kept)", Package, err, InstallGuard)
	}
	for _, a := range []string{"enable", "restart"} {
		if err := s.Services.ServiceAction(ctx, Package, a); err != nil {
			return fmt.Errorf("%s %s: %w (guard %s kept)", Package, a, err, InstallGuard)
		}
	}
	if err := s.waitReady(ctx); err != nil {
		return fmt.Errorf("%s not answering after install: %w (guard %s kept)", Package, err, InstallGuard)
	}
	return s.Guards.Release(InstallGuard)
}

// SeedMissing gives a package that came without a config (preinstalled in the firmware
// image) the loopback seed and restarts it. Without a config AGH serves its first-run
// wizard on 0.0.0.0:3000 to every LAN client (invariants §8). Failure keeps the guard.
func (s *Service) SeedMissing(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.idle(); err != nil {
		return err
	}
	if _, err := os.Stat(s.Config); !errors.Is(err, os.ErrNotExist) {
		return err // appeared meanwhile, or unreadable: nothing to seed
	}
	if err := s.Guards.Acquire(ConfigGuard); err != nil {
		return err
	}
	err := s.prepareConfig()
	if err == nil {
		err = s.Services.ServiceAction(ctx, Package, "restart")
	}
	if err == nil {
		err = s.waitReady(ctx)
	}
	if err != nil {
		return fmt.Errorf("adguard: seed missing config: %w (guard %s kept)", err, ConfigGuard)
	}
	return s.Guards.Release(ConfigGuard)
}

// prepareConfig writes the seed, or migrates a config left over from an earlier install.
func (s *Service) prepareConfig() error {
	old, err := os.ReadFile(s.Config)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(s.Config), 0o700); err != nil {
			return err
		}
		return atomicfile.Write(s.Config, Seed, 0o600)
	}
	if err != nil {
		return err
	}
	out, loopback, err := Loopback(old)
	if err != nil {
		return err
	}
	capped := false
	if !s.capsApplied() {
		out, capped = Limits(out)
	}
	if !loopback && !capped {
		return nil
	}
	if err := atomicfile.Write(s.Config, out, 0o600); err != nil {
		return err
	}
	if capped {
		return s.markCaps()
	}
	return nil
}

// Recover finishes a swap a daemon crash interrupted: with a kept old file it is put back
// (the next Reconcile migrates again). Without one, either a seed was written but AGH not
// yet restarted, or a migration stopped before writing anything: restarting AGH and
// proving it answers is right for both, so a seeded config is never left unapplied while
// the old process serves its wizard. Restart or readiness failure keeps the guard.
func (s *Service) Recover(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, err := s.Guards.Stale()
	if err != nil || !slices.ContainsFunc(g, func(x guard.Info) bool { return x.Name == ConfigGuard }) {
		return err
	}
	if _, err := os.Stat(s.Backup); errors.Is(err, os.ErrNotExist) {
		if err := s.Services.ServiceAction(ctx, Package, "restart"); err != nil {
			return fmt.Errorf("adguard: restart after interrupted config write: %w (guard %s kept)", err, ConfigGuard)
		}
		if err := s.waitReady(ctx); err != nil {
			return fmt.Errorf("adguard: not answering after interrupted config write: %w (guard %s kept)", err, ConfigGuard)
		}
		return s.Guards.Release(ConfigGuard)
	}
	return s.restore(ctx, nil)
}

// restore puts the kept file back and restarts AGH. Any failure keeps the guard.
func (s *Service) restore(ctx context.Context, cause error) error {
	old, err := os.ReadFile(s.Backup)
	if err == nil {
		err = atomicfile.Write(s.Config, old, 0o600)
	}
	if err == nil {
		err = s.Services.ServiceAction(ctx, Package, "restart")
	}
	if err != nil {
		return errors.Join(cause, fmt.Errorf("adguard: restore old config: %w (guard %s kept)", err, ConfigGuard))
	}
	return errors.Join(cause, s.finishSwap())
}

func (s *Service) finishSwap() error {
	if err := os.Remove(s.Backup); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("adguard: remove kept config: %w (guard %s kept)", err, ConfigGuard)
	}
	return s.Guards.Release(ConfigGuard)
}

func (s *Service) waitReady(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, ReadyTimeout)
	defer cancel()
	return s.Ready(ctx)
}
