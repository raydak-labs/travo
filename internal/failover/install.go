package failover

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/raydak-labs/travo/internal/guard"
	"github.com/raydak-labs/travo/internal/pkgmgr"
	"github.com/raydak-labs/travo/internal/tailscale"
)

// NeedFree is the free flash an install needs: the 20 MB headroom (invariants §13). mwan3
// and kmod-ipt-nat themselves are far below 1 MiB.
const NeedFree = 20 << 20

// ErrNoSpace: refused before any package is installed.
var ErrNoSpace = errors.New("not enough free flash to install failover")

// install adds the missing packages under InstallGuard, which a failure keeps: mwan3, and
// next to Tailscale the kernel module its iptables mode needs. mwan3 is stopped at once: its
// stock config routes 0/0 into a policy with no healthy member (device-facts §9). It reports
// whether anything was installed.
func (s *Service) install(ctx context.Context, withTailscale bool) (bool, error) {
	pkgs := []string{Package}
	if withTailscale {
		pkgs = append(pkgs, tailscale.ModeKmod)
	}
	missing, err := s.missing(ctx, pkgs)
	if err != nil {
		return false, err
	}
	if len(missing) == 0 {
		return false, s.Guards.Clear(InstallGuard)
	}
	release, err := pkgmgr.Exclusive(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	if free, err := s.FreeBytes(); err != nil {
		return false, fmt.Errorf("free flash: %w", err)
	} else if free < NeedFree {
		return false, fmt.Errorf("%w: %d MiB free, %d MiB needed", ErrNoSpace, free>>20, NeedFree>>20)
	}
	if err := s.Guards.Clear(InstallGuard); err != nil {
		return false, err
	}
	s.rescued = false
	if err := s.Guards.AcquireExclusive(InstallGuard, guard.RefuseTerminal); err != nil {
		return false, fmt.Errorf("failover guard: %w", err)
	}
	if err := s.Packages.Update(ctx); err != nil {
		slog.Warn("failover: package list refresh failed; installing from cached lists", "err", err)
	}
	for _, pkg := range missing {
		if err := s.Packages.Install(ctx, pkg); err != nil {
			return false, fmt.Errorf("install %s: %w (guard %s kept)", pkg, err, InstallGuard)
		}
		if pkg != Package {
			continue
		}
		if err := s.mwan3Actions(ctx, "stop", "disable"); err != nil {
			return false, fmt.Errorf("%w (guard %s kept)", err, InstallGuard)
		}
	}
	return true, s.Guards.Release(InstallGuard)
}

// missing lists the absent packages. A failed query is not "absent" (invariants §13).
func (s *Service) missing(ctx context.Context, pkgs []string) ([]string, error) {
	var out []string
	for _, pkg := range pkgs {
		if _, err := s.Packages.Version(ctx, pkg); errors.Is(err, pkgmgr.ErrNotInstalled) {
			out = append(out, pkg)
		} else if err != nil {
			return nil, fmt.Errorf("query %s: %w", pkg, err)
		}
	}
	return out, nil
}
