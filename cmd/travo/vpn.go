package main

import (
	"context"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/raydak-labs/travo/internal/api"
	"github.com/raydak-labs/travo/internal/app"
	"github.com/raydak-labs/travo/internal/auth"
	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/dnslayer"
	"github.com/raydak-labs/travo/internal/lifecycle"
	"github.com/raydak-labs/travo/internal/vpnkill"
	"github.com/raydak-labs/travo/internal/vpnprofiles"
	"github.com/raydak-labs/travo/internal/vpnstatus"
	"github.com/raydak-labs/travo/internal/vpntunnel"
)

type vpnServices struct {
	profiles *vpnprofiles.Service
	status   api.VPNStatusReader
	tunnel   api.VPNTunnelSetter
	split    api.VPNSplit
	kill     api.VPNKillSwitch
	dns      api.VPNDNS
}

func startVPN(deps app.Deps, dnsLayers *dnslayer.Service, workers *lifecycle.Group, clock auth.SystemClock) vpnServices {
	out := vpnServices{
		profiles: vpnprofiles.New(filepath.Join(deps.Paths.State, "vpn-profiles.json")),
	}
	if wg, ok := deps.Device.(device.WireGuardReader); ok {
		statusStart := time.Now()
		keys, hasKeys := deps.Device.(device.WireGuardKeyWriter)
		control, hasControl := deps.Device.(device.WireGuardControl)
		routes, hasRoutes := deps.Device.(device.DefaultRouteReader)
		if hasKeys && hasControl && hasRoutes && deps.Txn != nil {
			tunnel := vpntunnel.New(deps.Device, keys, deps.Device, control, wg, routes, out.profiles, deps.Txn, clock.Now)
			out.tunnel, out.split = tunnel, tunnel
		}
		out.status = vpnstatus.New(deps.Device, deps.Device, wg, out.profiles, clock.Now, func() time.Duration {
			return time.Since(statusStart)
		})
		if deps.Txn != nil {
			out.kill = &vpnkill.Service{UCI: deps.Device, Tunnel: out.status, Txns: deps.Txn}
		}
	}
	if out.status != nil {
		svc := newVPNDNS(deps, dnsLayers, out.status, out.profiles)
		out.dns = svc
		workers.Go("vpn-dns-layer", lifecycle.Every(15*time.Second, func(c context.Context) {
			if _, err := svc.Reconcile(c); err != nil && c.Err() == nil {
				slog.Warn("vpn dns layer", "err", err)
			}
		}))
	}
	return out
}
