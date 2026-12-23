// Package tailscale supervises the OpenWrt `tailscale` package (docs/adr/0017): the guarded
// install, status, login and logout, and the `tailscale` DNS layer for MagicDNS. OpenWrt owns
// the binaries, init script and state file; Travo drives them through the tailscale CLI.
package tailscale

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/guard"
	"github.com/raydak-labs/travo/internal/pkgmgr"
)

const (
	// Package is the OpenWrt package and its init script name.
	Package = "tailscale"
	// InstallGuard covers the package install; only the explicit install retry clears it.
	InstallGuard = "tailscale-install-in-progress"
	// ChangeGuard covers login, logout and preference changes; the next explicit
	// user action clears it by name (its retry path). The DNS reconciler skips while held.
	ChangeGuard = "tailscale-change-in-progress"
	// NeedFree is the installed size (26 MiB, testdata/device/axt1800-25.12.6/tailscale/apk-info.txt)
	// plus the 20 MB headroom (invariants §5).
	NeedFree = (26 + 20) << 20
	// ReadyTimeout bounds how long tailscaled may take to answer after a restart.
	ReadyTimeout = 20 * time.Second
)

var (
	ErrBusy       = errors.New("a Tailscale install or change is in progress or was interrupted")
	ErrOffline    = errors.New("no Internet uplink yet")
	ErrNoSpace    = errors.New("not enough free flash for Tailscale")
	ErrNotRunning = errors.New("tailscaled is not running")
	// ErrFailover: the package's post-install starts tailscaled in nftables mode, which breaks
	// a running mwan3 (ADR 0047).
	ErrFailover = errors.New("failover is on; turn it off to install Tailscale, then turn it on again")
	// ErrFailoverNotReady: failover was enabled without switching Tailscale's firewall mode.
	ErrFailoverNotReady = errors.New("failover is not set up for Tailscale; apply failover again, then turn Tailscale on")
	// ErrExitNodeFailover: an exit node and failover both decide the default route.
	ErrExitNodeFailover = errors.New("a Tailscale exit node cannot be used while failover is on")
)

// Status is the read-only view. A failed presence check is an error, never "absent" (invariants §13).
type Status struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version" doc:"Installed package version; empty when absent"`
	Running   bool   `json:"running" doc:"procd reports a running tailscaled"`
	Busy      bool   `json:"busy" doc:"An install or change is in progress or was interrupted"`
	Blocked   bool   `json:"blocked" doc:"The last install or change kept its guard and nothing runs now; asking again retries it"`
	// InstallUnfinished keeps the install request open on an installed package.
	InstallUnfinished bool `json:"install_unfinished" doc:"An install is running or did not finish; the install request finishes it"`
	Backend
	Settings Settings `json:"settings"`
	// FirewallInSync: the travo_ts zone and forwardings match the settings (docs/adr/0017).
	FirewallInSync bool `json:"firewall_in_sync"`
}

// Service is the only code that installs tailscale or changes its preferences.
type Service struct {
	CLI      CLI
	Packages pkgmgr.PackageManager
	Services device.Services
	Guards   guard.Dir
	// FreeBytes reads free overlay space; Online is the real Internet probe.
	FreeBytes func() (uint64, error)
	Online    func(context.Context) bool
	// Invalidate drops a cached Online result, so the probe after an exit-node change
	// runs through the new route (nil: Online is never cached).
	Invalidate func()
	// Every is the poll interval while waiting for tailscaled or the Internet probe.
	Every time.Duration
	// UCI reads network and firewall; Txns stages the firewall zone; Tunnel is the WireGuard
	// state for the exit-node conflict check (nil: no WireGuard on this device).
	UCI    device.UCI
	Txns   Transactions
	Tunnel Tunnel
	// ProbeWait bounds the Internet proof after selecting an exit node.
	ProbeWait time.Duration
	// Exclusive is shared with failover.Service; FailoverEnabled reads its saved choice
	// (both nil: no failover on this device). While failover is enabled Install and exit
	// nodes are refused, and tailscaled runs only in the mode mwan3 can share, all checked
	// under Exclusive (docs/adr/0047).
	Exclusive       *sync.Mutex
	FailoverEnabled func(context.Context) (bool, error)

	// mu is held for writing by the one running install or change; Status only tries to read it.
	mu sync.RWMutex
}

// Status never mutates. The backend part is empty while the package or daemon is absent.
func (s *Service) Status(ctx context.Context) (Status, error) {
	st := Status{Backend: emptyBackend()}
	var err error
	if st.Busy, st.Blocked, err = s.progress(); err != nil {
		return st, err
	}
	if st.InstallUnfinished, err = s.guardHeld(InstallGuard); err != nil {
		return st, err
	}
	v, err := s.Packages.Version(ctx, Package)
	if errors.Is(err, pkgmgr.ErrNotInstalled) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	st.Installed, st.Version = true, v
	if st.Running, err = s.Services.ServiceRunning(ctx, Package); err != nil || !st.Running {
		return st, err
	}
	backend, err := s.backend(ctx)
	if err != nil {
		if st.Busy { // a silent daemon must not hide the retry
			slog.Warn("tailscale: status unread while a change is running or unfinished", "err", err)
			return st, nil
		}
		return st, err
	}
	st.Backend = backend
	lan, err := s.lanPrefix(ctx)
	if err != nil && !errors.Is(err, ErrNoLAN) {
		return st, err
	}
	st.Settings = SettingsOf(st.Backend, lan)
	st.FirewallInSync, err = s.firewallInSync(ctx, st.Settings.AdvertiseLAN)
	return st, err
}

func errNotInstalled() error { return fmt.Errorf("%s: %w", Package, pkgmgr.ErrNotInstalled) }

func emptyBackend() Backend {
	return Backend{Self: Node{IPs: []string{}}, ExitNodes: []ExitNode{}, Health: []string{},
		Prefs: Prefs{AdvertiseRoutes: []string{}}}
}

func (s *Service) backend(ctx context.Context) (Backend, error) {
	raw, err := s.CLI.Status(ctx)
	if err != nil {
		return Backend{}, fmt.Errorf("tailscale status: %w", err)
	}
	prefs, err := s.CLI.Prefs(ctx)
	if err != nil {
		return Backend{}, fmt.Errorf("tailscale prefs: %w", err)
	}
	return Parse(raw, prefs)
}

func (s *Service) busy() (bool, error) {
	g, err := s.Guards.Stale()
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(g, func(x guard.Info) bool { return x.Name == InstallGuard || x.Name == ChangeGuard }), nil
}

// progress reads the guards and whether their operation still runs in this process. Holding
// the read lock across the guard read keeps a change from starting or ending in between.
func (s *Service) progress() (busy, blocked bool, err error) {
	idle := s.mu.TryRLock()
	if idle {
		defer s.mu.RUnlock()
	}
	busy, err = s.busy()
	return busy, busy && idle, err
}

func (s *Service) guardHeld(name string) (bool, error) {
	g, err := s.Guards.Stale()
	return slices.ContainsFunc(g, func(x guard.Info) bool { return x.Name == name }), err
}

// Login brings tailscaled up with Travo's prefs. Before login the CLI times out in
// NeedsLogin by design; the returned status then carries the auth URL.
func (s *Service) Login(ctx context.Context) (Status, error) {
	check := func(ctx context.Context, b Backend) error {
		on, err := s.failoverReady(ctx)
		if err == nil && on && b.Prefs.ExitNode != "" {
			return ErrExitNodeFailover
		}
		return err
	}
	err := s.changeChecked(ctx, check, func(ctx context.Context, b Backend) error {
		err := s.CLI.Up(ctx, LoginArgs(CurrentDesired(b)))
		if errors.Is(err, ErrUpTimeout) {
			return nil
		}
		return err
	})
	if err != nil {
		return Status{}, err
	}
	return s.Status(ctx)
}

// Logout signs the router out of the tailnet; the DNS reconciler pops the layer on its next tick.
func (s *Service) Logout(ctx context.Context) (Status, error) {
	err := s.change(ctx, func(ctx context.Context, _ Backend) error { return s.CLI.Logout(ctx) })
	if err != nil {
		return Status{}, err
	}
	return s.Status(ctx)
}

// change runs one user-initiated write under ChangeGuard.
func (s *Service) change(ctx context.Context, apply func(context.Context, Backend) error) error {
	return s.changeChecked(ctx, nil, apply)
}

// changeChecked runs check before the guard is taken: a refusal writes nothing and leaves
// no guard.
func (s *Service) changeChecked(ctx context.Context, check, apply func(context.Context, Backend) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.exclusive()()
	if held, err := s.guardHeld(InstallGuard); err != nil || held {
		return errors.Join(err, busyIf(held))
	}
	b, err := s.ready(ctx)
	if err != nil {
		return err
	}
	if check != nil {
		if err := check(ctx, b); err != nil {
			return err
		}
	}
	return s.guarded(func() error { return apply(ctx, b) })
}

// guarded runs one change under ChangeGuard. The user's action is the explicit retry, so a
// guard left by an earlier failure is cleared by name first. A failure keeps the guard,
// unless it is wrapped in restored.
func (s *Service) guarded(change func() error) error {
	if err := s.Guards.Clear(ChangeGuard); err != nil {
		return err
	}
	if err := s.Guards.Acquire(ChangeGuard); err != nil {
		return err
	}
	if err := change(); err != nil {
		if r, ok := errors.AsType[restored](err); ok {
			return errors.Join(r.error, s.Guards.Release(ChangeGuard))
		}
		return fmt.Errorf("%w (guard %s kept)", err, ChangeGuard)
	}
	return s.Guards.Release(ChangeGuard)
}

// ready requires the package and a running daemon, and returns the parsed backend.
func (s *Service) ready(ctx context.Context) (Backend, error) {
	if _, err := s.Packages.Version(ctx, Package); err != nil {
		return Backend{}, err
	}
	running, err := s.Services.ServiceRunning(ctx, Package)
	if err != nil {
		return Backend{}, err
	}
	if !running {
		return Backend{}, ErrNotRunning
	}
	return s.backend(ctx)
}

// exclusive takes the lock shared with failover (a no-op without failover) and returns
// its release; every change holds it, so a failover enable never interleaves with one.
func (s *Service) exclusive() func() {
	if s.Exclusive == nil {
		return func() {}
	}
	s.Exclusive.Lock()
	return s.Exclusive.Unlock
}

func busyIf(held bool) error {
	if held {
		return ErrBusy
	}
	return nil
}
