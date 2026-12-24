package clients

import (
	"context"
	"net/netip"
	"slices"

	"github.com/raydak-labs/travo/internal/device/facts"
)

// The neighbour table alone cannot tell a wired device from one that left the WiFi: both stay
// in it as STALE for as long as the kernel has room (ADR 0054). The bridge can.

// bridgeLinks is what one LAN bridge says about the devices behind it.
type bridgeLinks struct {
	// Ports a MAC was learned on. An entry ages out after minutes of silence, so a missing MAC
	// proves nothing; nil when the table cannot be read.
	Ports map[string][]string
	// Cable: a port that is no access point has a link. True when unknown.
	Cable bool
}

// linkInputs is one listing's evidence. Stations and APs must be complete.
type linkInputs struct {
	Neighbours []facts.Neighbour
	APs        []AP
	Bridges    map[string]bridgeLinks // by netdev
	Caller     netip.Addr
	SeenOnWiFi map[string]bool // from the listing before
}

// goneDevices returns the neighbours that are on no link any more, and which MACs were last
// seen on an access point (the next listing's SeenOnWiFi). Without evidence a neighbour is
// not gone. Pure.
func goneDevices(in linkInputs) (gone, onWiFi map[string]bool) {
	gone, onWiFi = map[string]bool{}, map[string]bool{}
	var aps []string
	stations := map[string]bool{}
	for _, ap := range in.APs {
		aps = append(aps, ap.Ifname)
		for _, st := range ap.Stations {
			stations[st.MAC], onWiFi[st.MAC] = true, true
		}
	}
	isAP := func(port string) bool { return slices.Contains(aps, port) }
	// One device can have several entries, an old address or another bridge: a single one that
	// shows it is here decides for all.
	here := map[string]bool{}
	for _, n := range in.Neighbours {
		here[n.MAC] = here[n.MAC] || stations[n.MAC] ||
			// The device that asks is here, whatever the tables say.
			(in.Caller.IsValid() && n.IP == in.Caller.Unmap()) ||
			// Learned on a cable port, or on one Travo does not know.
			slices.ContainsFunc(in.Bridges[n.Dev].Ports[n.MAC], func(port string) bool { return !isAP(port) })
	}
	for _, n := range in.Neighbours {
		if here[n.MAC] {
			continue
		}
		bridge, known := in.Bridges[n.Dev]
		switch {
		case !known:
			if in.SeenOnWiFi[n.MAC] {
				onWiFi[n.MAC] = true // one failed read forgets nothing
			}
		case len(bridge.Ports[n.MAC]) > 0 || in.SeenOnWiFi[n.MAC]:
			gone[n.MAC], onWiFi[n.MAC] = true, true
		case !bridge.Cable:
			gone[n.MAC] = true
		}
	}
	return gone, onWiFi
}

// gone reads the bridges only when a neighbour is on no station list, so the usual WiFi-only
// listing costs nothing more.
func (s *Service) gone(ctx context.Context, in Inputs) map[string]bool {
	stations := map[string]bool{}
	for _, ap := range in.APs {
		for _, st := range ap.Stations {
			stations[st.MAC] = true
		}
	}
	var bridges map[string]bridgeLinks
	if slices.ContainsFunc(in.Neighbours, func(n facts.Neighbour) bool { return !stations[n.MAC] }) {
		bridges = s.bridges(ctx, in)
	}
	s.linkMu.Lock()
	defer s.linkMu.Unlock()
	gone, onWiFi := goneDevices(linkInputs{Neighbours: in.Neighbours, APs: in.APs, Bridges: bridges,
		Caller: in.Caller, SeenOnWiFi: s.onWiFi})
	s.onWiFi = onWiFi
	return gone
}

// bridges reads every LAN bridge a neighbour sits on. Nil when netifd's device list cannot be
// read; a netdev that is no bridge is left out.
func (s *Service) bridges(ctx context.Context, in Inputs) map[string]bridgeLinks {
	raw, err := s.Ubus.Call(ctx, "network.device", "status", nil)
	if err != nil {
		return nil
	}
	devices, err := facts.ParseDevices(raw)
	if err != nil {
		return nil
	}
	isAP := func(port string) bool {
		return slices.ContainsFunc(in.APs, func(ap AP) bool { return ap.Ifname == port })
	}
	out := map[string]bridgeLinks{}
	for _, n := range in.Neighbours {
		dev, ok := devices[n.Dev]
		if _, done := out[n.Dev]; done || !ok || dev.Members == nil {
			continue
		}
		links := bridgeLinks{Cable: slices.ContainsFunc(dev.Members, func(port string) bool {
			member, known := devices[port]
			return !isAP(port) && (!known || member.Carrier)
		})}
		if s.Bridge != nil {
			links.Ports, _ = s.Bridge.BridgePorts(ctx, n.Dev)
		}
		out[n.Dev] = links
	}
	return out
}
