package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/raydak-labs/travo/internal/device"
)

func TestDefaultRoutesFromDevice(t *testing.T) {
	const root = "../../../testdata/device/axt1800-25.12.6"
	for _, tc := range []struct {
		fixture string
		found   bool
		route   device.IPv4DefaultRoute
	}{
		{"ip-route-default.txt", true, device.IPv4DefaultRoute{Device: "phy0-sta0", Gateway: "192.168.90.2", Source: "192.168.90.241"}},
		{"wwan-down/ip-route-default-none.txt", false, device.IPv4DefaultRoute{}},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(root, tc.fixture))
			if err != nil {
				t.Fatal(err)
			}
			route, found, err := parseDefaultRoutes(string(raw))
			if err != nil || found != tc.found || route != tc.route {
				t.Fatalf("got %+v, %v, %v", route, found, err)
			}
		})
	}
}

func TestDefaultRouteVia(t *testing.T) {
	captured, err := os.ReadFile("../../../testdata/device/axt1800-25.12.6/ip-route-default.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		label, routes, dev string
		found, unknown     bool
	}{
		{"captured only uplink", string(captured), "phy0-sta0", true, false},
		{"captured other link", string(captured), "wan", false, false},
		{"behind another uplink", "default dev wan metric 10\ndefault dev sta metric 20", "sta", true, false},
		{"tied with another uplink", "default dev wan\ndefault dev sta", "sta", true, false},
		{"beside an unreadable other link", "default dev wan metric 1 linkdown\ndefault dev sta metric 2", "sta", true, false},
		{"own route linkdown", "default dev wan\ndefault dev sta metric 2 linkdown", "sta", false, true},
		{"blackhole ahead", "blackhole default metric 3\ndefault dev sta metric 4", "sta", false, true},
		{"multipath ahead", "default metric 3\n  nexthop dev wan weight 1\n  nexthop dev lan weight 1\ndefault dev sta metric 4", "sta", false, true},
		{"invalid metric", "default dev wan metric nope\ndefault dev sta", "sta", false, true},
	} {
		t.Run(tc.label, func(t *testing.T) {
			d := Device{Run: func(context.Context, string, ...string) (string, int, error) { return tc.routes, 0, nil }}
			got, found, err := d.DefaultIPv4RouteVia(t.Context(), tc.dev)
			if found != tc.found || (err != nil) != tc.unknown || (found && got.Device != tc.dev) {
				t.Fatalf("got %+v, %v, %v", got, found, err)
			}
		})
	}
}

// Without a metric the uplink's default route is gone while the tunnel holds one.
func TestUplinkBelowACapturedTunnel(t *testing.T) {
	for _, state := range []string{"connected", "no-handshake", "disabled"} {
		t.Run(state, func(t *testing.T) {
			raw, err := os.ReadFile("../../../testdata/device/axt1800-25.12.6/wireguard/" + state + "/ip-route-main.txt")
			if err != nil {
				t.Fatal(err)
			}
			d := Device{Run: func(_ context.Context, _ string, args ...string) (string, int, error) {
				if args[len(args)-1] != "default" {
					return string(raw), 0, nil
				}
				for line := range strings.Lines(string(raw)) {
					if strings.HasPrefix(line, "default ") {
						return line, 0, nil
					}
				}
				return "", 0, nil
			}}
			got, found, err := d.UplinkIPv4Route(t.Context())
			if err != nil || !found || got.Device != "phy0-sta0" || got.Gateway != "10.0.1.1" {
				t.Fatalf("got %+v, %v, %v", got, found, err)
			}
		})
	}
}

// The first line is the captured full tunnel's (wireguard/connected/ip-route-main.txt), the
// others are made up to cover the ranking.
func TestUplinkRouteBelowATunnel(t *testing.T) {
	const wg = "default dev wg0 proto static scope link \n"
	for _, tc := range []struct{ label, routes, winner string }{
		{"tunnel over WiFi", wg + "default via 10.0.1.1 dev phy0-sta0 proto static src 10.0.1.157 metric 10", "phy0-sta0"},
		{"best of two uplinks", wg + "default dev sta metric 20\ndefault dev wan metric 10", "wan"},
		{"no tunnel", "default dev sta metric 20", "sta"},
		{"uplink route gone", wg, ""},
	} {
		t.Run(tc.label, func(t *testing.T) {
			d := Device{Run: func(context.Context, string, ...string) (string, int, error) { return tc.routes, 0, nil }}
			got, found, err := d.UplinkIPv4Route(t.Context())
			if err != nil || found != (tc.winner != "") || got.Device != tc.winner {
				t.Fatalf("got %+v, %v, %v", got, found, err)
			}
		})
	}
}

func TestEndpointRoutesMustAgree(t *testing.T) {
	const sta = "192.0.2.1 via 10.0.1.1 dev sta proto static \n"
	for routes, want := range map[string]bool{
		sta: true,
		sta + "192.0.2.2 via 10.0.1.1 dev sta proto static": true,
		sta + "192.0.2.2 via 10.0.2.1 dev wan proto static": false,
		"198.51.100.0/24 via 10.0.1.1 dev sta":              false,
	} {
		if got, found := endpointUplink(routes); found != want || found && got.Device != "sta" {
			t.Errorf("%q: %+v, %v", routes, got, found)
		}
	}
}

func TestDefaultRouteRanking(t *testing.T) {
	for _, tc := range []struct{ label, routes, winner string }{
		{"lowest", "default dev lan metric 10\ndefault dev wan metric 2", "wan"},
		{"implicit zero", "default dev lan metric 10\ndefault dev wan", "wan"},
		{"identical ties", "default dev wan\ndefault dev wan", "wan"},
		{"different ties", "default dev lan metric 5\ndefault dev wan metric 5", ""},
		{"unsupported winner", "blackhole default metric 3\ndefault dev wan metric 4", ""},
		{"invalid metric", "default dev lan metric nope\ndefault dev wan", ""},
		{"linkdown winner", "default dev lan metric 1 linkdown\ndefault dev wan metric 2", ""},
		{"missing device", "default via 192.0.2.1\ndefault dev wan metric 4", ""},
		{"multiline multipath", "default metric 3\n  nexthop via 192.0.2.1 dev lan weight 1\n  nexthop via 192.0.2.2 dev wan weight 1\ndefault dev wan metric 4", ""},
	} {
		t.Run(tc.label, func(t *testing.T) {
			got, found, err := parseDefaultRoutes(tc.routes)
			if tc.winner == "" {
				if found || err == nil {
					t.Fatalf("wanted unknown, got %+v, %v, %v", got, found, err)
				}
			} else if err != nil || !found || got.Device != tc.winner {
				t.Fatalf("got %+v, %v, %v", got, found, err)
			}
		})
	}
}
