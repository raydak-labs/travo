package tailscale

import (
	"context"
	"errors"

	"github.com/raydak-labs/travo/internal/pkgmgr"
)

// The methods below are failover's view of Tailscale (failover.Tailnet, docs/adr/0047).
// Failover calls them while it holds Exclusive and its own service guard, so they take no
// lock and no guard.

// Installed: the package is present. A failed query is an error, never "absent".
func (s *Service) Installed(ctx context.Context) (bool, error) {
	_, err := s.Packages.Version(ctx, Package)
	if errors.Is(err, pkgmgr.ErrNotInstalled) {
		return false, nil
	}
	return err == nil, err
}

// Busy: an install or change is in progress or was interrupted.
func (s *Service) Busy() (bool, error) { return s.busy() }

// Running: procd reports a running tailscaled.
func (s *Service) Running(ctx context.Context) (bool, error) {
	return s.Services.ServiceRunning(ctx, Package)
}

// ExitNode is the selected exit node, empty for none. It needs a running daemon.
func (s *Service) ExitNode(ctx context.Context) (string, error) {
	b, err := s.backend(ctx)
	return b.Prefs.ExitNode, err
}

// State is tailscaled's BackendState. It needs a running daemon.
func (s *Service) State(ctx context.Context) (string, error) {
	b, err := s.backend(ctx)
	return b.State, err
}

// Stop stops tailscaled and waits until it is gone; its boot link stays as it is.
func (s *Service) Stop(ctx context.Context) error {
	if err := s.serviceActions(ctx, "stop"); err != nil {
		return err
	}
	return s.waitStopped(ctx)
}

// Start starts tailscaled and waits until the CLI answers; its boot link stays as it is.
func (s *Service) Start(ctx context.Context) error {
	if err := s.serviceActions(ctx, "start"); err != nil {
		return err
	}
	return s.waitReady(ctx)
}
