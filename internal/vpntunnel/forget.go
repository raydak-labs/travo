package vpntunnel

import (
	"context"
	"errors"
	"slices"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/txn"
	"github.com/raydak-labs/travo/internal/vpnprofiles"
)

// A deleted profile's keys must not stay on the router (ADR 0055): wg0 holds a copy of them.
// Forget removes the copy while the tunnel is off, stageDisable when a tunnel whose profile
// was deleted goes off.

// settledReadings, one second apart, outlast netifd's reload (~1.4 s, device-facts §0).
const settledReadings = 3

// Forget removes wg0 and its peers when they are off and were applied from profile id. It runs
// before the profile is deleted, so a refusal or failure leaves both. The tunnel carries no
// traffic then, so the transaction confirms itself once its probe passed (invariants §1).
func (s *Service) Forget(ctx context.Context, id string) error {
	if s.txns == nil || s.uci == nil || s.control == nil || s.routes == nil || s.profiles == nil {
		return errUnavailable
	}
	network, err := s.txns.ShowSettled(ctx, "network")
	if err != nil {
		return errors.Join(errUnavailable, err)
	}
	// A pending change may still bring a wg0 of this profile back.
	if settled, err := network.NoTransactionSince(); err != nil {
		return errors.Join(errUnavailable, err)
	} else if !settled {
		return txn.ErrActive
	}
	if ours, err := s.offWith(network.Sections, id); err != nil || !ours {
		return err
	}
	hadUplink := false
	st, err := s.txns.BeginWireGuard(ctx, "Remove the deleted WireGuard profile", stageBounded(func(ctx context.Context) error {
		current, err := s.uci.Show(ctx, "network")
		if err != nil {
			return errUnavailable
		}
		if ours, err := s.offWith(current, id); err != nil {
			return err
		} else if !ours {
			return txn.ErrNoChanges
		}
		if hadUplink, err = s.hasUplinkDefault(ctx); err != nil {
			return errUnavailable
		}
		return s.stageRemove(ctx, current)
	}), func(ctx context.Context) error {
		if err := s.control.ReloadNetwork(ctx); err != nil {
			return errProof
		}
		if !hadUplink {
			return nil // offline before, nothing to lose
		}
		// netifd applies the reload a moment later, so one reading may still be the old state.
		held := 0
		return poll(ctx, func(ctx context.Context) (bool, error) {
			ok, err := s.hasUplinkDefault(ctx)
			if held++; !ok {
				held = 0
			}
			return held >= settledReadings, err
		})
	})
	if errors.Is(err, txn.ErrNoChanges) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = s.txns.Confirm(st.ID)
	return err
}

// offWith: wg0 is a WireGuard interface that is off and holds profile id. One applied before
// its profile was recorded is matched by its private key.
func (s *Service) offWith(network []device.Section, id string) (bool, error) {
	tunnel, ok := tunnelSection(network)
	if !ok || tunnel.Options["disabled"] != "1" {
		return false, nil
	}
	if applied, recorded := tunnel.Options[ProfileOption]; recorded {
		return applied == id, nil
	}
	profile, err := s.profiles.Config(id)
	if errors.Is(err, vpnprofiles.ErrNotFound) {
		return false, nil
	}
	return err == nil && profile.PrivateKey == tunnel.Options["private_key"], err
}

// profileDeleted: wg0 records a profile that is no longer saved. Without a record it may be
// somebody's own configuration, which is never removed.
func (s *Service) profileDeleted(network []device.Section) bool {
	tunnel, ok := tunnelSection(network)
	applied, recorded := tunnel.Options[ProfileOption]
	if !ok || !recorded || s.profiles == nil {
		return false
	}
	// Any other error proves nothing, and turning the tunnel off must always work.
	_, err := s.profiles.Config(applied)
	return errors.Is(err, vpnprofiles.ErrNotFound)
}

func tunnelSection(network []device.Section) (device.Section, bool) {
	at := slices.IndexFunc(network, func(x device.Section) bool {
		return x.Name == iface && x.Type == "interface" && x.Options["proto"] == "wireguard"
	})
	if at < 0 {
		return device.Section{}, false
	}
	return network[at], true
}

// stageRemove deletes wg0 and its peers. The split routes and the VPN zone stay: they are the
// user's choice for the next profile and hold no secret.
func (s *Service) stageRemove(ctx context.Context, network []device.Section) error {
	for _, section := range slices.Backward(network) { // last to first keeps anonymous names valid
		if section.Name != iface && section.Type != peerType {
			continue
		}
		if err := s.uci.DeleteSection(ctx, "network", section.Name); err != nil {
			return errUnavailable
		}
	}
	return nil
}
