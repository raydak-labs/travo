// Package adguard supervises the OpenWrt `adguardhome` package (ADR 0006): presence and
// status, the guarded install after the first uplink, and the loopback migration of its config.
// OpenWrt owns the binary and conffile; Travo only installs, configures and restarts it.
package adguard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/guard"
	"github.com/raydak-labs/travo/internal/pkgmgr"
)

const (
	// Package is the OpenWrt package and its init script name.
	Package = "adguardhome"
	// ConfigPath is the package's conffile (UCI adguardhome.config.config_file, device-facts §11).
	ConfigPath = "/etc/adguardhome/adguardhome.yaml"
	// InstallGuard covers the package install; it is cleared only by an explicit install retry.
	InstallGuard = "adguard-install-in-progress"
	// ConfigGuard covers the config swap; Recover finishes an interrupted one at startup.
	ConfigGuard = "adguard-config-in-progress"
	// NeedFree is the overlay space an install needs: the package's installed size (32 MiB,
	// testdata/device/axt1800-25.12.6/adguard/apk-info.txt) plus the 20 MB headroom (invariants §5).
	NeedFree = (32 + 20) << 20
	// ReadyTimeout bounds how long AGH may take to answer after a restart.
	ReadyTimeout = 20 * time.Second
)

var (
	ErrBusy    = errors.New("an AdGuard Home install or config change is in progress or was interrupted")
	ErrOffline = errors.New("no Internet uplink yet")
	ErrNoSpace = errors.New("not enough free flash for AdGuard Home")
)

// Status is the read-only view. A failed presence check is an error, never "absent" (invariants §13).
type Status struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version" doc:"Installed package version; empty when absent"`
	Running   bool   `json:"running" doc:"procd reports a running instance"`
	Loopback  bool   `json:"loopback" doc:"The config binds the admin UI and DNS to loopback only (ADR 0006)"`
	Busy      bool   `json:"busy" doc:"An install or config change is in progress or was interrupted"`
	DNSStatus
	TopologyStatus
	// ConfigError says why the config could not be read as the canonical YAML shape.
	ConfigError string `json:"config_error,omitempty"`
	// MigrationFailed: the last loopback or memory-cap migration failed and was rolled back (#164).
	MigrationFailed bool `json:"migration_failed" doc:"The last loopback or memory-cap config migration failed and was rolled back; retried after an hour, on a config edit or on daemon restart"`
}

// Service is the only code that installs AGH or writes its config.
type Service struct {
	Packages pkgmgr.PackageManager
	Services device.Services
	Guards   guard.Dir
	// Config is the AGH YAML; Backup holds the previous file during a swap (state dir);
	// Marker records that the one automatic install attempt happened.
	// CapsMarker records that the YAML memory caps were applied once (empty: never cap).
	Config, Backup, Marker, CapsMarker string
	// FreeBytes reads free overlay space; Online is the real Internet probe.
	FreeBytes func() (uint64, error)
	Online    func(context.Context) bool
	// Ready returns nil once AGH's admin API answers on loopback; it waits until ctx ends.
	Ready func(context.Context) error
	// DNS owns the `adguard` layer; nil when the daemon has no DNS layer stack.
	DNS *DNS
	// Now is the clock for the migration back-off; nil means time.Now (monotonic).
	Now func() time.Time

	// Expert topology (ADR 0021). UCI, Txns or ProbeAt nil: the switch is unavailable.
	UCI  device.UCI
	Txns TopologyTxns
	// TopologyState records the mode's details (state dir); TopologyBackup keeps AGH's
	// YAML while a switch is in flight.
	TopologyState, TopologyBackup string
	// ProbeAt resolves a fresh name through addr (UDPProbe in production).
	ProbeAt func(addr string) func(context.Context) error
	// SettleWait bounds the switch's waits for dnsmasq and AGH; 0 = DefaultSettleWait.
	SettleWait time.Duration

	mu             sync.Mutex
	failed         atomic.Pointer[migrationFailure]
	expertFailures int
	// restartDue: AGH still runs without the saved memlimit. Only Reconcile uses it.
	restartDue bool
}

// Status never mutates.
func (s *Service) Status(ctx context.Context) (Status, error) {
	st := Status{MigrationFailed: s.migrationFailed()}
	busy, err := s.busy()
	if err != nil {
		return st, err
	}
	st.Busy = busy
	if st.TopologyStatus, _, err = s.topologyStatus(); err != nil {
		return st, err
	}
	if s.DNS != nil {
		if st.DNSStatus, err = s.DNS.Status(); err != nil {
			return st, err
		}
	}
	v, err := s.Packages.Version(ctx, Package)
	if errors.Is(err, pkgmgr.ErrNotInstalled) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	st.Installed, st.Version = true, v
	if st.Running, err = s.Services.ServiceRunning(ctx, Package); err != nil {
		return st, err
	}
	b, err := os.ReadFile(s.Config)
	if err != nil {
		st.ConfigError = err.Error()
		return st, nil
	}
	l, err := ParseListen(b)
	if err != nil {
		st.ConfigError = err.Error()
		return st, nil
	}
	st.Loopback = l.IsLoopback() || (st.Topology == TopologyExpert && l.HTTP == LoopbackHTTP)
	capsPending := false
	if !s.capsApplied() {
		_, capsPending = Limits(b)
	}
	st.MigrationFailed = st.MigrationFailed && (!st.Loopback || (capsPending && st.Topology != TopologyExpert))
	return st, nil
}

func (s *Service) busy() (bool, error) {
	g, err := s.Guards.Stale()
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(g, func(x guard.Info) bool {
		return x.Name == InstallGuard || x.Name == ConfigGuard || x.Name == TopologyGuard
	}), nil
}

// Idle is ErrBusy while an install, config swap or topology switch holds its guard, and
// ErrExpertTopology in expert mode: AGH's upstream must stay dnsmasq there (DoH refuses).
func (s *Service) Idle() error {
	if err := s.idle(); err != nil {
		return err
	}
	return s.expertGuard()
}

func (s *Service) idle() error {
	busy, err := s.busy()
	if err == nil && busy {
		err = ErrBusy
	}
	return err
}

// Reconcile is the background tick: one automatic install after the first uplink, the
// loopback migration of a config that still binds the LAN, and the memory caps (limits.go).
// AGH restarts at most once per tick, and only when something changed. Guards make it skip.
func (s *Service) Reconcile(ctx context.Context) error {
	st, err := s.Status(ctx)
	if err != nil || st.Busy {
		return err
	}
	if !st.Installed {
		return s.Install(ctx, false)
	}
	if _, err := os.Stat(s.Config); errors.Is(err, os.ErrNotExist) {
		return s.SeedMissing(ctx)
	}
	memChanged, err := s.applyMemLimit(ctx)
	if err != nil {
		return err
	}
	s.restartDue = s.restartDue || memChanged
	restarted := false
	// The expert config is not loopback on purpose; never migrate it back.
	if st.Topology != TopologyExpert && st.ConfigError == "" {
		if restarted, err = s.migrate(ctx, st.Running); err != nil {
			return err
		}
	}
	s.restartDue = s.restartDue && st.Running && !restarted
	if !s.restartDue {
		return nil
	}
	if err := s.restart(ctx); err != nil {
		return err
	}
	s.restartDue = false
	return nil
}

// ErrNoDNS means the daemon runs without a DNS layer stack (no default-DNS toggle).
var ErrNoDNS = errors.New("DNS layers unavailable")

// SetDefaultDNS is the user's "default DNS" toggle.
func (s *Service) SetDefaultDNS(ctx context.Context, on bool) error {
	if s.DNS == nil {
		return ErrNoDNS
	}
	if _, err := s.Packages.Version(ctx, Package); err != nil {
		return err
	}
	// In expert mode the layer would loop AGH -> dnsmasq -> AGH (ADR 0021).
	if err := s.expertGuard(); err != nil {
		return err
	}
	return s.DNS.SetDefault(ctx, on)
}

// SetEnabled is the user's on/off. Off pops the layer BEFORE stopping AGH, so LAN DNS never
// points at a stopped resolver; on clears that choice and Tick re-adds the layer once AGH resolves.
func (s *Service) SetEnabled(ctx context.Context, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.idle(); err != nil {
		return err
	}
	if _, err := s.Packages.Version(ctx, Package); err != nil {
		return err
	}
	actions := []string{"enable", "start"}
	if !on {
		// Stopping AGH while it owns :53 is a LAN-wide DNS outage.
		if err := s.expertGuard(); err != nil {
			return err
		}
		if s.DNS != nil {
			if err := s.DNS.SetDefault(ctx, false); err != nil {
				return err
			}
		}
		actions = []string{"stop", "disable"}
	}
	for _, a := range actions {
		if err := s.Services.ServiceAction(ctx, Package, a); err != nil {
			return fmt.Errorf("%s %s: %w", Package, a, err)
		}
	}
	if !on {
		return nil
	}
	if err := s.waitReady(ctx); err != nil {
		return fmt.Errorf("%s not answering: %w", Package, err)
	}
	if s.DNS != nil {
		return s.DNS.Allow()
	}
	return nil
}
