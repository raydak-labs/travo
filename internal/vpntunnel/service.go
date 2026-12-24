// Package vpntunnel applies and verifies guarded WireGuard tunnel changes.
package vpntunnel

import (
	"context"
	"errors"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/ipv6settings"
	"github.com/raydak-labs/travo/internal/txn"
	"github.com/raydak-labs/travo/internal/vpnkill"
	"github.com/raydak-labs/travo/internal/vpnprofiles"
)

const iface = "wg0"

var errUnavailable = errors.New("WireGuard tunnel changes are unavailable")
var errProof = errors.New("could not verify WireGuard tunnel change")

// ErrIPv6Enabled: the tunnel is IPv4 only, so IPv6 traffic would bypass it (the reverse of
// ipv6settings.ErrVPNLeak).
var ErrIPv6Enabled = errors.New("turn IPv6 off before enabling the VPN tunnel: IPv6 traffic would bypass it")

type ProfileStore interface {
	SelectedConfig() (vpnprofiles.Config, error)
}

// Profiles is what Enable needs: the selected profile with its id, read together.
type Profiles interface {
	ProfileStore
	SelectedProfile() (id string, config vpnprofiles.Config, err error)
	// Config answers vpnprofiles.ErrNotFound for a profile that is not saved.
	Config(id string) (vpnprofiles.Config, error)
}

type Transactions interface {
	BeginWireGuard(context.Context, string, func(context.Context) error, txn.Probe) (txn.Status, error)
	BeginWireGuardWith(context.Context, string, []string, func(context.Context) error, txn.Probe) (txn.Status, error)
	ShowSettled(ctx context.Context, config string) (txn.Settled, error)
	Confirm(id string) (txn.Status, error)
}

type Service struct {
	uci        device.UCI
	keys       device.WireGuardKeyWriter
	ubus       device.Ubus
	control    device.WireGuardControl
	handshakes device.WireGuardReader
	routes     device.DefaultRouteReader
	profiles   Profiles
	txns       Transactions
	now        func() time.Time
}

func New(uci device.UCI, keys device.WireGuardKeyWriter, ubus device.Ubus, control device.WireGuardControl, handshakes device.WireGuardReader, routes device.DefaultRouteReader, profiles Profiles, txns Transactions, now func() time.Time) *Service {
	return &Service{uci, keys, ubus, control, handshakes, routes, profiles, txns, now}
}

func (s *Service) Set(ctx context.Context, enabled bool) (txn.Status, error) {
	if s.txns == nil || s.uci == nil || s.control == nil || s.ubus == nil || s.routes == nil ||
		(enabled && (s.keys == nil || s.profiles == nil || s.handshakes == nil || s.now == nil)) {
		return txn.Status{}, errUnavailable
	}
	if !enabled {
		return s.txns.BeginWireGuard(ctx, "Disable WireGuard tunnel", stageBounded(s.stageDisable), s.proveDisabled)
	}

	profileID, profile, err := s.profiles.SelectedProfile()
	if err != nil {
		return txn.Status{}, err
	}
	desired, err := desiredSections(profile)
	if err != nil {
		return txn.Status{}, errUnavailable
	}
	desired[0].Options[ProfileOption] = profileID
	// Checked before the transaction so a refusal takes no guard and writes no snapshot.
	network, err := s.uci.Show(ctx, "network")
	if err != nil {
		return txn.Status{}, errUnavailable
	}
	if err := s.refuseIPv6(ctx, network); err != nil {
		return txn.Status{}, err
	}
	var proof enableProof
	networkChanged := true
	// The VPN zone lets LAN clients use wg0 (device-facts §1, #87): it is staged with the
	// tunnel in one transaction, independent of the kill switch.
	return s.txns.BeginWireGuardWith(ctx, "Enable WireGuard tunnel", []string{"firewall"}, stageBounded(func(ctx context.Context) error {
		current, err := s.uci.Show(ctx, "network")
		if err != nil {
			return errUnavailable
		}
		// Again under the network lock: an IPv6 change (network + dhcp) may have committed since.
		if err := s.refuseIPv6(ctx, current); err != nil {
			return err
		}
		firewall, err := s.uci.Show(ctx, "firewall")
		if err != nil {
			return errUnavailable
		}
		zoneMissing, err := vpnkill.ZoneMissing(firewall)
		if err != nil {
			return errUnavailable
		}
		wasEnabled, err := configuredEnabled(current)
		if err != nil {
			return err
		}
		if err := checkPeerNames(current, desired[1:]); err != nil {
			return err
		}
		split, err := s.splitForProfile(current, profile)
		if err != nil {
			return err
		}
		if split.isSplit() {
			desired = withRouteAll(desired, "0")
		}
		networkChanged = !matches(current, desired, wasEnabled) || split.changed()
		recordsChanged := false
		if !networkChanged {
			if recordsChanged, err = s.recordsOnly(ctx, current, desired); err != nil {
				return errUnavailable
			}
		}
		if !networkChanged && !zoneMissing && !recordsChanged {
			return txn.ErrNoChanges
		}
		if zoneMissing {
			if err := vpnkill.StageZone(ctx, s.uci, firewall); err != nil {
				return errUnavailable
			}
		}
		if !networkChanged {
			return nil // only the zone or the recorded profile or resolvers changed
		}

		proof.wasEnabled = wasEnabled
		peerKeys, err := configuredPeerKeys(desired)
		if err != nil {
			return err
		}
		if err := s.recordHandshakes(ctx, &proof, peerKeys); err != nil {
			return err
		}
		if err := s.stageEnable(ctx, current, desired); err != nil {
			return err
		}
		if !split.changed() {
			return nil
		}
		return s.stageSplit(ctx, withoutPeers(current), split.next)
	}), func(ctx context.Context) error {
		if !networkChanged {
			return nil // a zone or records-only change leaves wg0 running
		}
		return s.proveEnabled(ctx, proof)
	})
}

func stageBounded(stage func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if err := stage(ctx); err != nil {
			return err
		}
		return ctx.Err()
	}
}

func (s *Service) stageDisable(ctx context.Context) error {
	current, err := s.uci.Show(ctx, "network")
	if err != nil {
		return errUnavailable
	}
	enabled, err := configuredEnabled(current)
	if err != nil {
		return err
	}
	if !enabled {
		return txn.ErrNoChanges
	}
	if s.profileDeleted(current) {
		return s.stageRemove(ctx, current)
	}
	if err := s.uci.Set(ctx, "network", iface, "disabled", "1"); err != nil {
		return errUnavailable
	}
	return nil
}

// refuseIPv6 answers ErrIPv6Enabled while any part of IPv6 runs, and ipv6settings.ErrForeign
// for a shape Travo cannot judge. It reads dhcp and never writes it. Show includes staged
// changes and the transaction locks no dhcp, so IPv6 reading off counts only with no staged
// dhcp delta: a staged, unapplied IPv6 off fails closed.
func (s *Service) refuseIPv6(ctx context.Context, network []device.Section) error {
	dhcp, err := s.uci.Show(ctx, "dhcp")
	if err != nil {
		return errUnavailable
	}
	active, err := ipv6settings.Active(network, dhcp)
	if err != nil {
		return err
	}
	if active {
		return ErrIPv6Enabled
	}
	pending, err := s.uci.Pending(ctx, "dhcp")
	if err != nil {
		return errors.Join(errUnavailable, err)
	}
	if pending {
		return errors.Join(errUnavailable, txn.ErrForeignStaged)
	}
	return nil
}
