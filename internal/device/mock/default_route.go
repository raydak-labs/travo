package mock

import (
	"context"
	_ "embed"

	"github.com/raydak-labs/travo/internal/device"
)

//go:embed testdata/device-status-phy0-sta0.json
var staDeviceStatus []byte

// SeedConnectivity scripts the connected uplink captured on the AXT1800.
func SeedConnectivity(d *Device) {
	d.DefaultRoute = true
	d.SetUbusReply("network.device", "status", staDeviceStatus)
}

// DefaultIPv4Route mirrors the captured AXT1800 default-route tuple.
func (d *Device) DefaultIPv4Route(ctx context.Context) (device.IPv4DefaultRoute, bool, error) {
	if err := ctx.Err(); err != nil {
		return device.IPv4DefaultRoute{}, false, err
	}
	found, err := d.HasDefaultRoute(ctx)
	if !found || err != nil {
		return device.IPv4DefaultRoute{}, false, err
	}
	return device.IPv4DefaultRoute{Device: "phy0-sta0", Gateway: "192.168.90.2", Source: "192.168.90.241"}, true, nil
}

// UplinkIPv4Route: the mock's only default route is an uplink's.
func (d *Device) UplinkIPv4Route(ctx context.Context) (device.IPv4DefaultRoute, bool, error) {
	return d.DefaultIPv4Route(ctx)
}

func (d *Device) DefaultIPv4RouteVia(ctx context.Context, dev string) (device.IPv4DefaultRoute, bool, error) {
	route, found, err := d.DefaultIPv4Route(ctx)
	if !found || err != nil || route.Device != dev {
		return device.IPv4DefaultRoute{}, false, err
	}
	return route, true, nil
}
