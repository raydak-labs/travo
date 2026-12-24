package cli

import (
	"context"
	"errors"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/raydak-labs/travo/internal/device"
)

var nextHopContinuation = regexp.MustCompile(`\n[ \t]+nexthop\b`)

var errDefaultRoute = errors.New("cannot select IPv4 default route")

func (d *Device) DefaultIPv4Route(ctx context.Context) (device.IPv4DefaultRoute, bool, error) {
	out, err := d.run(ctx, TierRead, "ip", "-4", "route", "show", "default")
	if err != nil {
		return device.IPv4DefaultRoute{}, false, err
	}
	return parseDefaultRoutes(out)
}

func (d *Device) DefaultIPv4RouteVia(ctx context.Context, dev string) (device.IPv4DefaultRoute, bool, error) {
	out, err := d.run(ctx, TierRead, "ip", "-4", "route", "show", "default")
	if err != nil {
		return device.IPv4DefaultRoute{}, false, err
	}
	return parseDefaultRoutes(withoutOtherLinks(out, dev))
}

func (d *Device) UplinkIPv4Route(ctx context.Context) (device.IPv4DefaultRoute, bool, error) {
	out, err := d.run(ctx, TierRead, "ip", "-4", "route", "show", "default")
	if err != nil {
		return device.IPv4DefaultRoute{}, false, err
	}
	route, found, err := parseDefaultRoutes(withoutLinks(out, func(dev string) bool { return dev == tunnelLink }))
	if err != nil || found || !strings.Contains(out, "dev "+tunnelLink) {
		return route, found, err
	}
	// An uplink without a metric loses its default route to the tunnel's. Its packets still
	// take the host routes netifd adds for the tunnel's endpoints.
	if out, err = d.run(ctx, TierRead, "ip", "-4", "route", "show"); err != nil {
		return device.IPv4DefaultRoute{}, false, err
	}
	route, found = endpointUplink(out)
	return route, found, nil
}

// endpointUplink is the one link and gateway that every host route through a gateway uses;
// not found when they disagree.
func endpointUplink(out string) (route device.IPv4DefaultRoute, found bool) {
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[1] != "via" || fields[3] != "dev" || fields[4] == tunnelLink {
			continue
		}
		if addr, err := netip.ParseAddr(fields[0]); err != nil || !addr.Is4() {
			continue // a network or a default route
		}
		next := device.IPv4DefaultRoute{Device: fields[4], Gateway: fields[2]}
		if found && next != route {
			return device.IPv4DefaultRoute{}, false
		}
		route, found = next, true
	}
	return route, found
}

// tunnelLink is no uplink: its default route keeps ranking against an uplink's own (ADR 0048).
const tunnelLink = "wg0"

func withoutOtherLinks(out, dev string) string {
	return withoutLinks(out, func(link string) bool { return link != dev && link != tunnelLink })
}

// withoutLinks drops the default routes that sit on exactly one link that drop names.
func withoutLinks(out string, drop func(link string) bool) string {
	out = nextHopContinuation.ReplaceAllString(out, " nexthop")
	var kept []string
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		route, _, ranked := parseDefaultCandidate(fields)
		multipath := slices.Contains(fields, "nexthop") || slices.Contains(fields, "nhid")
		if ranked && !multipath && route.Device != "" && drop(route.Device) {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// IPv4Rules is `ip -4 rule`.
func (d *Device) IPv4Rules(ctx context.Context) (string, error) {
	return d.run(ctx, TierRead, "ip", "-4", "rule")
}

func parseDefaultRoutes(out string) (best device.IPv4DefaultRoute, found bool, err error) {
	out = nextHopContinuation.ReplaceAllString(out, " nexthop")
	ambiguous, valid := false, false
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		route, usable, ranked := parseDefaultCandidate(fields)
		if !ranked {
			return best, false, errDefaultRoute
		}
		switch {
		case !found || route.Metric < best.Metric:
			best, found, ambiguous, valid = route, true, false, usable
		case route.Metric == best.Metric && (route != best || !usable || !valid):
			ambiguous = true
		}
	}
	if found && (ambiguous || !valid) {
		return best, false, errDefaultRoute
	}
	return best, found, nil
}

func parseDefaultCandidate(fields []string) (route device.IPv4DefaultRoute, usable, ranked bool) {
	if len(fields) == 0 {
		return route, false, false
	}
	usable = fields[0] == "default"
	if fields[0] == "unicast" && len(fields) > 1 && fields[1] == "default" {
		usable = true
	}
	metricSeen := false
	for i := 1; i < len(fields); i++ {
		key := fields[i]
		switch key {
		case "nexthop", "nhid", "linkdown":
			usable = false
		case "dev", "via", "src", "metric":
			if i+1 == len(fields) {
				return route, false, key != "metric"
			}
			i++
			val := fields[i]
			switch key {
			case "dev":
				route.Device = val
			case "metric":
				metric, err := strconv.ParseUint(val, 10, 32)
				if err != nil || metricSeen {
					return route, false, false
				}
				route.Metric, metricSeen = metric, true
			case "via", "src":
				addr, err := netip.ParseAddr(val)
				if err != nil || !addr.Is4() {
					usable = false
				}
				if key == "via" {
					route.Gateway = val
				} else {
					route.Source = val
				}
			}
		}
	}
	return route, usable && route.Device != "", true
}
