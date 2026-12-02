package failover

import (
	"context"
	"errors"
	"fmt"
	"net/netip"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/facts"
)

// ErrSameSubnet: two chosen uplinks sit in one IPv4 subnet (Ethernet and WiFi to the same
// home router). On the AXT1800 the backup's tracking then fails together with the primary,
// so failover would leave no uplink (SPIKES.md "Failover wan+wwan same subnet").
var ErrSameSubnet = errors.New("two uplinks are in the same IPv4 subnet; failover cannot keep the backup tracked when the first one fails")

// SharedSubnet returns the first two uplinks, in list order, whose IPv4 prefixes overlap.
func SharedSubnet(uplinks []string, addrs map[string][]netip.Prefix) (string, string, bool) {
	for i, a := range uplinks {
		for _, b := range uplinks[i+1:] {
			for _, p := range addrs[a] {
				for _, q := range addrs[b] {
					if p.Masked().Overlaps(q.Masked()) {
						return a, b, true
					}
				}
			}
		}
	}
	return "", "", false
}

// refuseSharedSubnet reads netifd's IPv4 prefixes of the chosen uplinks; a down uplink has
// none and passes here (the probe needs it online anyway). A failed read is an error.
func (s *Service) refuseSharedSubnet(ctx context.Context, uplinks []string) error {
	addrs := map[string][]netip.Prefix{}
	for _, u := range uplinks {
		raw, err := s.Ubus.Call(ctx, "network.interface."+u, "status", nil)
		if errors.Is(err, device.ErrNotFound) {
			continue // not configured (no usbtether yet): nothing to compare
		}
		if err != nil {
			return fmt.Errorf("%s status: %w", u, err)
		}
		st, err := facts.ParseInterfaceStatus(raw)
		if err != nil {
			return fmt.Errorf("%s status: %w", u, err)
		}
		addrs[u] = st.IPv4
	}
	if a, b, ok := SharedSubnet(uplinks, addrs); ok {
		return fmt.Errorf("%w: %s and %s", ErrSameSubnet, a, b)
	}
	return nil
}

// ErrSameMetric: two chosen uplinks share one netifd interface metric (most commonly wan
// and a wwan created before Join wrote network.wwan.metric='20'). When two uplinks share
// a metric, netifd installs only one default route in main, so mwan3 cannot populate the
// other's routing table and never marks it online (ADR 0018).
var ErrSameMetric = errors.New("two uplinks share the same interface metric; join the WiFi uplink again so it gets its own metric, then enable failover")

// SharedMetric returns the first two uplinks, in list order, that share a netifd metric.
// Uplinks absent from metrics (unconfigured or down) are skipped.
func SharedMetric(uplinks []string, metrics map[string]int) (string, string, bool) {
	for i, a := range uplinks {
		ma, ok := metrics[a]
		if !ok {
			continue
		}
		for _, b := range uplinks[i+1:] {
			if mb, ok := metrics[b]; ok && ma == mb {
				return a, b, true
			}
		}
	}
	return "", "", false
}

// refuseSharedMetric reads netifd's metric of the chosen uplinks; an unconfigured or down
// uplink reports no metric and passes here (the probe needs it online anyway). A failed
// read is an error.
func (s *Service) refuseSharedMetric(ctx context.Context, uplinks []string) error {
	metrics := map[string]int{}
	for _, u := range uplinks {
		raw, err := s.Ubus.Call(ctx, "network.interface."+u, "status", nil)
		if errors.Is(err, device.ErrNotFound) {
			continue // not configured (no usbtether yet): nothing to compare
		}
		if err != nil {
			return fmt.Errorf("%s status: %w", u, err)
		}
		st, err := facts.ParseInterfaceStatus(raw)
		if err != nil {
			return fmt.Errorf("%s status: %w", u, err)
		}
		if st.Metric != nil {
			metrics[u] = *st.Metric
		}
	}
	if a, b, ok := SharedMetric(uplinks, metrics); ok {
		return fmt.Errorf("%w: %s and %s", ErrSameMetric, a, b)
	}
	return nil
}
