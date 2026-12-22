package tailscale

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/pkgmgr"
)

// tailscaled's firewall mode in UCI (docs/adr/0018 "Failover and Tailscale"). The init
// script passes it to the daemon at start and has no reload trigger: only a restart applies
// a change (testdata/device/axt1800-25.12.6/tailscale/initd.txt).
const (
	// Config and ConfigSection hold the daemon flags (uci-tailscale.txt).
	Config        = "tailscale"
	ConfigSection = "settings"
	ModeOption    = "fw_mode"
	// ModeMarker says Travo, not the user, set ModeOption to ModeIPTables.
	ModeMarker = "travo_fw_mode"
	// ModeNFTables is the package default. mwan3 cannot manage its chains next to it.
	ModeNFTables = "nftables"
	ModeIPTables = "iptables"
	// ModeKmod is the kernel module tailscaled's NAT rules need in iptables mode.
	ModeKmod = "kmod-ipt-nat"
)

// FirewallMode is the committed mode and whether Travo set it.
type FirewallMode struct {
	Mode   string
	Marked bool
}

// ParseFirewallMode reads the sections of /etc/config/tailscale; ok is false without the
// settings section. An absent option is the init script's default, nftables.
func ParseFirewallMode(current []device.Section) (m FirewallMode, ok bool) {
	i := slices.IndexFunc(current, func(s device.Section) bool { return s.Name == ConfigSection })
	if i < 0 {
		return FirewallMode{}, false
	}
	m = FirewallMode{Mode: current[i].Options[ModeOption], Marked: current[i].Options[ModeMarker] == "1"}
	if m.Mode == "" {
		m.Mode = ModeNFTables
	}
	return m, true
}

// failoverOn reads failover's saved choice; callers hold exclusive().
func (s *Service) failoverOn() (bool, error) {
	if s.FailoverEnabled == nil {
		return false, nil
	}
	on, err := s.FailoverEnabled()
	if err != nil {
		return false, fmt.Errorf("failover settings: %w", err)
	}
	return on, nil
}

// failoverReady lets tailscaled run next to failover only in the mode failover's enable set
// up: iptables, with its kernel module. A router that enabled failover before Travo could
// switch the mode has neither. Callers hold exclusive().
func (s *Service) failoverReady(ctx context.Context) (on bool, err error) {
	if on, err = s.failoverOn(); err != nil || !on {
		return on, err
	}
	if s.UCI == nil {
		return on, ErrUnavailable
	}
	current, err := s.UCI.Show(ctx, Config)
	if err != nil {
		return on, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if m, _ := ParseFirewallMode(current); m.Mode != ModeIPTables {
		return on, ErrFailoverNotReady
	}
	if _, err := s.Packages.Version(ctx, ModeKmod); errors.Is(err, pkgmgr.ErrNotInstalled) {
		return on, ErrFailoverNotReady
	} else if err != nil {
		return on, fmt.Errorf("query %s: %w", ModeKmod, err) // a failed query is not "absent"
	}
	return on, nil
}
