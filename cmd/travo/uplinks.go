package main

import (
	"context"
	"log/slog"
	"path/filepath"
	"sync"

	"github.com/raydak-labs/travo/internal/api"
	"github.com/raydak-labs/travo/internal/app"
	"github.com/raydak-labs/travo/internal/ddns"
	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/failover"
	"github.com/raydak-labs/travo/internal/ipv6settings"
	"github.com/raydak-labs/travo/internal/lifecycle"
	"github.com/raydak-labs/travo/internal/uplinkpriority"
	"github.com/raydak-labs/travo/internal/usbtether"
	"github.com/raydak-labs/travo/internal/wansettings"
)

// newUSBTether wires the USB tethering uplink; nil when the device cannot list netdevs.
func newUSBTether(deps app.Deps) api.USBTether {
	links, ok := deps.Device.(device.NetLinkReader)
	if !ok {
		return nil
	}
	s := &usbtether.Service{UCI: deps.Device, Ubus: deps.Device, Links: links, Packages: deps.Packages, Guards: deps.Guards}
	if services, ok := deps.Device.(device.Services); ok {
		s.Services = services
	}
	s.FreeBytes = overlayFreeBytes(deps.Mock)
	if deps.Txn != nil {
		s.Txns = deps.Txn
	}
	return s
}

// newWAN wires the wan settings; nil (503) without the password writer or route reader.
func newWAN(deps app.Deps) api.WANSettings {
	keys, hasKeys := deps.Device.(device.WANPasswordWriter)
	routes, hasRoutes := deps.Device.(device.DefaultRouteReader)
	if !hasKeys || !hasRoutes || deps.Txn == nil {
		return nil
	}
	return &wansettings.Service{UCI: deps.Device, Keys: keys, Ubus: deps.Device, Routes: routes, Txns: deps.Txn}
}

// newIPv6 wires the IPv6 switch; nil (503) without the route reader or transactions.
func newIPv6(deps app.Deps) api.IPv6Settings {
	routes, ok := deps.Device.(device.DefaultRouteReader)
	if !ok || deps.Txn == nil {
		return nil
	}
	return &ipv6settings.Service{UCI: deps.Device, Routes: routes, Txns: deps.Txn}
}

// newDDNS wires dynamic DNS; nil (503) without the token writer, services or transactions.
func newDDNS(deps app.Deps, connection api.ConnectivityReader) api.DDNS {
	keys, hasKeys := deps.Device.(device.DDNSPasswordWriter)
	services, hasServices := deps.Device.(device.Services)
	if !hasKeys || !hasServices || deps.Txn == nil {
		return nil
	}
	s := &ddns.Service{UCI: deps.Device, Keys: keys, Packages: deps.Packages, Services: services,
		Guards: deps.Guards, Txns: deps.Txn, FreeBytes: overlayFreeBytes(deps.Mock), Online: isOnline(connection)}
	return s
}

// newFailover wires multi-WAN failover; nil without the ports it needs (reorder, services,
// the shared connectivity probe). exclusive is shared with Tailscale: each checks the other
// while holding it (docs/adr/0047). The caller sets Tailnet before startFailover.
func newFailover(deps app.Deps, connection api.ConnectivityReader, exclusive *sync.Mutex) *failover.Service {
	reorder, hasReorder := deps.Device.(device.UCIReorderer)
	services, hasServices := deps.Device.(device.Services)
	committed, hasCommitted := deps.Device.(device.CommittedUCI)
	runtime, hasRuntime := deps.Device.(device.MWAN3Reader)
	rules, hasRules := deps.Device.(device.IPRuleReader)
	mangle, hasMangle := deps.Device.(device.MangleCleaner)
	autostart, hasAutostart := deps.Device.(device.ServiceAutostart)
	if !hasReorder || !hasServices || !hasCommitted || !hasRuntime || !hasRules || !hasMangle || !hasAutostart || connection == nil || deps.Txn == nil {
		return nil
	}
	return &failover.Service{
		UCI: deps.Device, Reorder: reorder, Ubus: deps.Device, Committed: committed, Services: services, Runtime: runtime, Rules: rules,
		Mangle: mangle, Autostart: autostart, Exclusive: exclusive, Packages: deps.Packages, Guards: deps.Guards, Txns: deps.Txn,
		FreeBytes: overlayFreeBytes(deps.Mock),
		Online:    isOnline(connection),
		Path:      filepath.Join(deps.Paths.State, "failover.json"),
		Ordered:   !deps.Mock, // the cli adapter keeps `uci export` order; the mock sorts by name
	}
}

// startFailover starts the reconciler that keeps mwan3 in line with the settings.
func startFailover(svc *failover.Service, workers *lifecycle.Group) {
	workers.Go("failover-mwan3", lifecycle.Every(failover.Interval, func(ctx context.Context) {
		if err := svc.Reconcile(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("failover reconcile", "err", err)
		}
	}))
}

// newUplinkPriority wires the uplink priority service; nil (503) without transactions.
func newUplinkPriority(deps app.Deps, fo *failover.Service) api.UplinkPriority {
	if deps.Txn == nil {
		return nil
	}
	routes, _ := deps.Device.(device.DefaultRouteReader)
	s := &uplinkpriority.Service{UCI: deps.Device, Routes: routes, Txns: deps.Txn}
	if fo != nil {
		s.Failover = fo
	}
	return s
}
