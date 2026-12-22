package failover

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/pkgmgr"
	"github.com/raydak-labs/travo/internal/txn"
)

// Interval of the reconciler. A rolled-back first apply restores the stock config while
// mwan3 runs; this bounds how long its catch-all rules can be live (device-facts §9).
const Interval = 5 * time.Second

// Reconcile keeps mwan3 running exactly while the user wants failover and the committed
// config is Travo's: it stops mwan3 after a rollback or a disable (and restarts tailscaled,
// which picks up the restored firewall mode), and starts and boot-enables it once a confirmed
// apply is in place. It waits while a transaction awaits confirmation, and stays off while a
// failover guard is kept (the next enable or disable retries), except for rescueStock.
// A choice it cannot settle is reported and does not hold up the services.
func (s *Service) Reconcile(ctx context.Context) error {
	if !s.ready() {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if held, err := s.guardHeld(txn.GuardName); err != nil || held {
		return err
	}
	return errors.Join(s.settle(ctx), s.reconcileServices(ctx))
}

func (s *Service) reconcileServices(ctx context.Context) error {
	if held, err := s.blocked(); err != nil {
		return err
	} else if held {
		return s.rescueStock(ctx)
	}
	if _, err := s.Packages.Version(ctx, Package); errors.Is(err, pkgmgr.ErrNotInstalled) {
		return nil
	} else if err != nil {
		return err
	}
	want, err := s.mwan3Wanted(ctx, false)
	if err != nil {
		return err
	}
	running, err := s.Services.ServiceRunning(ctx, Package)
	if err != nil {
		return err
	}
	switch {
	case want && !running:
		err = s.serviceActions(ctx, "start", "enable")
		s.bootEnabled = err == nil
	case want && !s.bootEnabled:
		err = s.serviceActions(ctx, "enable")
		s.bootEnabled = err == nil
	case !want && running:
		slog.Warn("failover: stopping mwan3; its config was rolled back or Tailscale left iptables mode")
		err = s.stopUnwanted(ctx)
	}
	return err
}

// rescueStock stops an mwan3 that a failed or interrupted change left running on its stock
// config, whose catch-all rules can cut off the router (device-facts §9): offline, no Enable
// could retry. It only stops, tries once per kept guard, and leaves the guard for the user.
func (s *Service) rescueStock(ctx context.Context) error {
	if s.rescued {
		return nil
	}
	current, err := s.UCI.Show(ctx, Config)
	if errors.Is(err, device.ErrNotFound) || err == nil && Active(current) {
		return nil
	} else if err != nil {
		return err
	}
	if running, err := s.Services.ServiceRunning(ctx, Package); err != nil || !running {
		return err
	}
	s.rescued = true
	slog.Warn("failover: stopping mwan3, left on its stock config by an unfinished change")
	return s.mwan3Actions(ctx, "stop", "disable")
}
