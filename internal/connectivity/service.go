// Package connectivity reports kernel uplink and on-demand internet reachability.
package connectivity

import (
	"context"
	"sync"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/facts"
)

type Internet string

const (
	Online  Internet = "online"
	Offline Internet = "offline"
	Captive Internet = "captive"
	Unknown Internet = "unknown"
)

type Status struct {
	ActiveInterface *string `json:"active_interface" nullable:"true"`
	// UplinkInterface differs from ActiveInterface only under a full tunnel.
	UplinkInterface *string `json:"uplink_interface" nullable:"true" doc:"Kernel device of the uplink in use by the main routing table: active_interface, or the uplink below the VPN tunnel that holds the default route; null when unknown. Failover may send traffic through another uplink"`
	Carrier         *bool   `json:"carrier" nullable:"true"`
	// Medium of the active interface from sysfs (device-facts §12); null when unknown.
	Medium   *string  `json:"medium" nullable:"true" enum:"ethernet,wifi,usb,virtual"`
	Internet Internet `json:"internet" enum:"online,offline,captive,unknown"`
	// PortalURL is where a captive portal redirected the probe (http or https only).
	PortalURL *string `json:"portal_url" nullable:"true" doc:"Captive portal login URL; null unless internet is captive"`
}

type Probe func(context.Context) Result

type flight struct {
	done   chan struct{}
	result Result
}

// Service keeps only the current route generation's completed or pending probe.
type Service struct {
	daemon context.Context
	routes device.DefaultRouteReader
	ubus   device.Ubus
	probe  Probe
	now    func() time.Time
	// Links names the medium of the active interface; nil leaves medium null.
	Links device.NetLinkReader
	// Uplinks finds the uplink below a full tunnel; nil leaves it null then.
	Uplinks device.UplinkRouteReader

	observe  chan struct{} // serialize kernel observations, not their probes
	mu       sync.Mutex
	route    device.IPv4DefaultRoute
	selected bool
	current  *flight
	expires  time.Time
}

func New(daemon context.Context, routes device.DefaultRouteReader, ubus device.Ubus, probe Probe, now func() time.Time) *Service {
	return &Service{daemon: daemon, routes: routes, ubus: ubus, probe: probe, now: now, observe: make(chan struct{}, 1)}
}

func (s *Service) Status(ctx context.Context) Status {
	route, pending, initial := s.observeRoute(ctx)
	if pending == nil {
		return Status{Internet: initial}
	}
	carrier := s.carrier(ctx, route.Device)
	st := Status{ActiveInterface: &route.Device, UplinkInterface: s.uplink(ctx, route.Device), Carrier: carrier, Medium: s.medium(ctx, route.Device), Internet: initial}
	select {
	case <-ctx.Done():
	case <-s.daemon.Done():
	case <-pending.done:
		st.Internet = pending.result.Internet
		if st.Internet == Captive && pending.result.Portal != "" {
			portal := pending.result.Portal
			st.PortalURL = &portal
		}
	}
	return st
}

func (s *Service) observeRoute(ctx context.Context) (device.IPv4DefaultRoute, *flight, Internet) {
	select {
	case s.observe <- struct{}{}:
		defer func() { <-s.observe }()
	case <-ctx.Done():
		return device.IPv4DefaultRoute{}, nil, Unknown
	case <-s.daemon.Done():
		return device.IPv4DefaultRoute{}, nil, Unknown
	}
	if ctx.Err() != nil || s.daemon.Err() != nil {
		return device.IPv4DefaultRoute{}, nil, Unknown
	}
	route, selected, err := s.routes.DefaultIPv4Route(ctx)
	if ctx.Err() != nil || s.daemon.Err() != nil {
		return route, nil, Unknown
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	selected = selected && err == nil
	if selected != s.selected || route != s.route {
		s.route, s.selected = route, selected
		s.current, s.expires = nil, time.Time{}
	}
	if err != nil {
		return route, nil, Unknown
	}
	if !selected {
		return route, nil, Offline
	}
	if s.current == nil || (!s.expires.IsZero() && !s.now().Before(s.expires)) {
		s.expires = time.Time{}
		s.current = &flight{done: make(chan struct{})}
		go s.runProbe(s.current)
	}
	return route, s.current, Unknown
}

// tunnel is the WireGuard interface: with a full tunnel it holds the default route.
const tunnel = "wg0"

func (s *Service) uplink(ctx context.Context, active string) *string {
	if active != tunnel {
		return &active
	}
	if s.Uplinks == nil {
		return nil
	}
	route, found, err := s.Uplinks.UplinkIPv4Route(ctx)
	if err != nil || !found {
		return nil
	}
	return &route.Device
}

func (s *Service) carrier(ctx context.Context, iface string) *bool {
	raw, err := s.ubus.Call(ctx, "network.device", "status", map[string]string{"name": iface})
	if err != nil {
		return nil
	}
	link, err := facts.ParseDeviceStatus(raw)
	if err != nil {
		return nil
	}
	return &link.Carrier
}

func (s *Service) medium(ctx context.Context, iface string) *string {
	if s.Links == nil {
		return nil
	}
	links, err := s.Links.NetLinks(ctx)
	if err != nil {
		return nil
	}
	for _, l := range links {
		if l.Name == iface {
			m := string(facts.ClassifyMedium(l))
			return &m
		}
	}
	return nil
}

func (s *Service) runProbe(f *flight) {
	f.result = s.probe(s.daemon)
	s.mu.Lock()
	if s.current == f {
		s.expires = s.now().Add(2 * time.Second)
	}
	close(f.done)
	s.mu.Unlock()
}

// Invalidate drops the current probe generation after a DNS apply attempt.
func (s *Service) Invalidate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current, s.expires = nil, time.Time{}
}
