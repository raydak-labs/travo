package vpnstatus

import (
	"context"

	"github.com/raydak-labs/travo/internal/device/facts"
	"github.com/raydak-labs/travo/internal/vpnprofiles"
)

// describe adds what is known about the tunnel that is switched on. None of it is evidence
// for State: a part that cannot be read stays empty.
func (t *TunnelStatus) describe(in Observation) {
	t.UptimeSeconds = in.Uptime
	if id := in.Section.Options[ProfileOption]; vpnprofiles.ValidID(id) {
		t.ProfileID = &id
	}
}

// traffic reads wg0's kernel counters. Not from `wg show dump`, which prints the private key.
func (s *Service) traffic(ctx context.Context) (rx, tx *uint64) {
	raw, err := s.ubus.Call(ctx, "network.device", "status", map[string]string{"name": Interface})
	if err != nil {
		return nil, nil
	}
	counters, err := facts.ParseDeviceTraffic(raw)
	if err != nil {
		return nil, nil
	}
	return &counters.RXBytes, &counters.TXBytes
}
