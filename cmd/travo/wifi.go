package main

import (
	"context"
	"path/filepath"

	"github.com/raydak-labs/travo/internal/api"
	"github.com/raydak-labs/travo/internal/app"
	"github.com/raydak-labs/travo/internal/auth"
	"github.com/raydak-labs/travo/internal/captive"
	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/ifrestart"
	"github.com/raydak-labs/travo/internal/lifecycle"
	"github.com/raydak-labs/travo/internal/wifi"
	"github.com/raydak-labs/travo/internal/wifiprofiles"
	"github.com/raydak-labs/travo/internal/wifireconnect"
)

type wifiServices struct {
	wireless   api.WiFiService
	join       api.WiFiJoiner
	profiles   *wifiprofiles.Service
	reconnect  api.WiFiReconnectReader
	aps        api.WiFiAPEditor
	guest      api.WiFiGuestEditor
	mac        api.WiFiMACEditor
	disconnect api.WiFiDisconnector
	staLockout ifrestart.STALockout
}

func startWiFi(ctx context.Context, deps app.Deps, workers *lifecycle.Group, clock auth.SystemClock) wifiServices {
	var out wifiServices
	var association wifiprofiles.AssociationReader
	var uplink wifireconnect.Uplink
	if scanner, ok := deps.Device.(device.WirelessScanner); ok {
		service := wifi.New(ctx, deps.Device, scanner)
		out.wireless = service
		association = service
		routes, hasRoutes := deps.Device.(device.LinkRouteReader)
		keys, hasKeys := deps.Device.(device.WirelessKeyWriter)
		links, hasLinks := deps.Device.(device.LinkIndexReader)
		neighbours, hasNeighbours := deps.Device.(device.NeighbourReader)
		if hasRoutes && hasKeys && hasLinks && hasNeighbours {
			ports, _ := deps.Device.(device.BridgePortReader)
			netLinks, _ := deps.Device.(device.NetLinkReader)
			wired := wifi.WiredJoin{Ports: ports, Links: netLinks, RouteSource: captive.KernelRouteSource, Txns: deps.Txn}
			joined := service.WithJoin(wifi.JoinDeps{UCI: deps.Device, Ubus: deps.Device, Routes: routes, Links: links, Keys: keys, Neighbours: neighbours, Txns: deps.Txn, Wired: wired})
			out.join, uplink, out.aps, out.guest, out.mac, out.staLockout = joined, joined, joined, joined, joined, joined
			out.disconnect = joined
		}
	}
	out.profiles = wifiprofiles.New(filepath.Join(deps.Paths.State, "wifi-profiles.json"), out.join, association)
	if recovery, ok := deps.Device.(device.UplinkReconnector); ok && uplink != nil {
		svc := wifireconnect.New(filepath.Join(deps.Paths.State, "wifi-reconnect.json"), uplink, deps.Device, deps.Guards, recovery, clock.Now)
		out.reconnect = svc
		workers.Go("wifi-reconnect", lifecycle.Every(wifireconnect.Interval, svc.Tick))
	}
	return out
}
