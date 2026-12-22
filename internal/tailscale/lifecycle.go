package tailscale

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/raydak-labs/travo/internal/guard"
	"github.com/raydak-labs/travo/internal/pkgmgr"
)

// Install adds the package on the user's request; there is no automatic install. It clears
// InstallGuard by name first (the explicit retry) and keeps it on any failure.
func (s *Service) Install(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.exclusive()()
	if on, err := s.failoverOn(); err != nil {
		return err
	} else if on {
		return ErrFailover
	}
	if err := s.Guards.Clear(InstallGuard); err != nil {
		return err
	}
	if held, err := s.guardHeld(ChangeGuard); err != nil || held {
		return errors.Join(err, busyIf(held))
	}
	if _, err := s.Packages.Version(ctx, Package); err == nil {
		return nil
	} else if !errors.Is(err, pkgmgr.ErrNotInstalled) {
		return err
	}
	if !s.Online(ctx) {
		return ErrOffline
	}
	release, err := pkgmgr.Exclusive(ctx)
	if err != nil {
		return err
	}
	defer release()
	if free, err := s.FreeBytes(); err != nil {
		return fmt.Errorf("free flash: %w", err)
	} else if free < NeedFree {
		return fmt.Errorf("%w: %d MiB free, %d MiB needed", ErrNoSpace, free>>20, NeedFree>>20)
	}
	if err := s.Guards.AcquireExclusive(InstallGuard, guard.RefuseTerminal); err != nil {
		return err
	}
	if err := s.Packages.Update(ctx); err != nil {
		slog.Warn("tailscale: package list refresh failed; installing from cached lists", "err", err)
	}
	if err := s.install(ctx); err != nil {
		return fmt.Errorf("%w (guard %s kept)", err, InstallGuard)
	}
	return s.Guards.Release(InstallGuard)
}

// install: the package's post-install already starts tailscaled (apk-add.txt). Restart makes
// the running instance explicit so DNS can be pinned off, then Tailscale is stopped and its
// boot link removed: it stays off until the user switches it on (SetRunning).
func (s *Service) install(ctx context.Context) error {
	if err := s.Packages.Install(ctx, Package); err != nil {
		return fmt.Errorf("install %s: %w", Package, err)
	}
	if err := s.Services.ServiceAction(ctx, Package, "restart"); err != nil {
		return fmt.Errorf("%s restart: %w", Package, err)
	}
	if err := s.waitReady(ctx); err != nil {
		return fmt.Errorf("tailscaled not answering after install: %w", err)
	}
	if err := s.CLI.Set(ctx, []string{"--accept-dns=false"}); err != nil {
		return err
	}
	return s.serviceActions(ctx, "stop", "disable")
}

func (s *Service) serviceActions(ctx context.Context, actions ...string) error {
	for _, a := range actions {
		if err := s.Services.ServiceAction(ctx, Package, a); err != nil {
			return fmt.Errorf("%s %s: %w", Package, a, err)
		}
	}
	return nil
}

// SetRunning switches tailscaled on (boot link, start, wait until it answers) or off (stop,
// no boot link). Off is not a logout: the node key and preferences stay in the state file, so
// switching on again rejoins the same tailnet. The DNS reconciler pops the MagicDNS layer
// while the daemon is stopped (Want).
//
// While failover is on, tailscaled needs the firewall mode mwan3 can share, and no exit node.
// A stored exit node shows only once the daemon answers; then Tailscale is switched off again.
func (s *Service) SetRunning(ctx context.Context, on bool) (Status, error) {
	if err := s.setRunning(ctx, on); err != nil {
		return Status{}, err
	}
	return s.Status(ctx)
}

func (s *Service) setRunning(ctx context.Context, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.exclusive()()
	if held, err := s.guardHeld(InstallGuard); err != nil || held {
		return errors.Join(err, busyIf(held))
	}
	if _, err := s.Packages.Version(ctx, Package); err != nil {
		return err
	}
	change := s.switchOff
	if on {
		failover, err := s.failoverReady(ctx)
		if err != nil {
			return err
		}
		change = func(ctx context.Context) error { return s.switchOn(ctx, failover) }
	}
	return s.guarded(func() error { return change(ctx) })
}

func (s *Service) switchOn(ctx context.Context, failover bool) error {
	if err := s.serviceActions(ctx, "enable", "start"); err != nil {
		return err
	}
	err := s.waitReady(ctx)
	if err != nil {
		err = fmt.Errorf("tailscaled not answering: %w", err)
	}
	if !failover {
		return err
	}
	exit := ""
	if err == nil {
		exit, err = s.ExitNode(ctx)
	}
	if err == nil && exit == "" {
		return nil
	}
	// Switching off must finish even if the caller went away: the exit node took the default route.
	off, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	offErr := s.switchOff(off)
	switch {
	case err != nil: // whether an exit node is set is unknown
		return errors.Join(err, offErr)
	case offErr != nil:
		return errors.Join(ErrExitNodeFailover, offErr)
	}
	return restored{ErrExitNodeFailover}
}

func (s *Service) switchOff(ctx context.Context) error {
	if err := s.serviceActions(ctx, "stop", "disable"); err != nil {
		return err
	}
	if err := s.waitStopped(ctx); err != nil {
		return fmt.Errorf("tailscaled still running: %w", err)
	}
	return nil
}

func (s *Service) waitReady(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, ReadyTimeout)
	defer cancel()
	every := s.every()
	for {
		_, err := s.CLI.Status(ctx)
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w (last: %w)", ctx.Err(), err)
		case <-time.After(every):
		}
	}
}

// waitStopped polls procd until tailscaled is gone: right after `stop` procd still lists the
// instance for a moment, and a status read then fails against the stopped daemon (hardware).
func (s *Service) waitStopped(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, ReadyTimeout)
	defer cancel()
	for {
		running, err := s.Services.ServiceRunning(ctx, Package)
		if err == nil && !running {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w (last: running=%v err=%w)", ctx.Err(), running, err)
		case <-time.After(s.every()):
		}
	}
}

func (s *Service) every() time.Duration {
	if s.Every <= 0 {
		return 500 * time.Millisecond
	}
	return s.Every
}
