package clients

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"testing"

	"github.com/raydak-labs/travo/internal/device/facts"
)

// Devices of the verbatim with-ap-client capture: the laptop is on Ethernet, the phone on phy1-ap0.
const (
	laptopMAC = "9c:eb:e8:d3:f8:d1"
	phoneMAC  = "22:4e:76:6c:2d:62"
)

type bridgePorts func() (map[string][]string, error)

func (f bridgePorts) BridgePorts(context.Context, string) (map[string][]string, error) { return f() }

type linkRig struct {
	s     *Service
	ports map[string][]string
	err   error
	set   func(object, method string, reply []byte)
	t     *testing.T
}

func newLinkRig(t *testing.T) *linkRig {
	s, d, _ := setup(t)
	d.SetUbusReply("network.device", "status", read(t, "device-status-all.json"))
	r := &linkRig{s: s, t: t, set: func(o, m string, b []byte) { d.SetUbusReply(o, m, b) },
		ports: map[string][]string{laptopMAC: {"lan2"}, phoneMAC: {"phy1-ap0"}}}
	s.Bridge = bridgePorts(func() (map[string][]string, error) { return r.ports, r.err })
	return r
}

func (r *linkRig) phoneLeaves() {
	r.set("hostapd.phy1-ap0", "get_clients", read(r.t, "hostapd-phy1-ap0-get_clients.json"))
}

// unplug clears the carrier of lan2, the only cable of the capture.
func (r *linkRig) unplug() {
	r.t.Helper()
	var devices map[string]map[string]any
	if err := json.Unmarshal(read(r.t, "device-status-all.json"), &devices); err != nil {
		r.t.Fatal(err)
	}
	devices["lan2"]["carrier"] = false
	b, err := json.Marshal(devices)
	if err != nil {
		r.t.Fatal(err)
	}
	r.set("network.device", "status", b)
}

func (r *linkRig) expect(laptop, phone Connection) {
	r.expectFor(netip.Addr{}, laptop, phone)
}

func (r *linkRig) expectFor(caller netip.Addr, laptop, phone Connection) {
	r.t.Helper()
	got, err := r.s.List(r.t.Context(), caller)
	if err != nil {
		r.t.Fatal(err)
	}
	for _, c := range got.Clients {
		if want := map[string]Connection{laptopMAC: laptop, phoneMAC: phone}[c.MAC]; c.Connection != want {
			r.t.Errorf("%s is %s, want %s", c.MAC, c.Connection, want)
		}
		if c.IP == "" {
			r.t.Errorf("%s lost its address", c.MAC)
		}
	}
}

func TestAPhoneThatLeftIsOffline(t *testing.T) {
	r := newLinkRig(t)
	r.expect(LAN, WiFi)
	r.phoneLeaves()
	r.expect(LAN, Offline) // the bridge still has it on the access point
	r.ports = map[string][]string{}
	r.expect(LAN, Offline) // both entries aged out: the idle laptop stays wired
	r.err = errors.New("sysfs")
	r.expect(LAN, Offline)
	r.err, r.ports = nil, map[string][]string{phoneMAC: {"lan1"}}
	r.expect(LAN, LAN) // back on a cable
}

func TestAfterARestartTheBridgeDecides(t *testing.T) {
	r := newLinkRig(t)
	r.phoneLeaves()
	r.expect(LAN, Offline)

	r = newLinkRig(t)
	r.phoneLeaves()
	r.unplug()
	r.ports = nil
	r.expect(Offline, Offline) // no cable anywhere
	r.expectFor(netip.MustParseAddr("192.168.1.2"), LAN, Offline)
}

func TestWithoutEvidenceNobodyIsGone(t *testing.T) {
	r := newLinkRig(t)
	r.phoneLeaves()
	r.set("network.device", "status", []byte("[]"))
	r.expect(LAN, LAN)

	r = newLinkRig(t)
	r.set("hostapd.phy1-ap0", "get_clients", []byte("{}")) // unreadable station list
	r.expect(LAN, LAN)
}

func TestAFailedNeighbourReadForgetsNobody(t *testing.T) {
	r := newLinkRig(t)
	r.expect(LAN, WiFi)
	r.phoneLeaves()
	r.ports = map[string][]string{}
	r.expect(LAN, Offline)
	interfaces := read(t, "interface-dump.json")
	r.set("network.interface", "dump", []byte("[]"))
	if got, err := r.s.List(t.Context(), netip.Addr{}); err != nil || !got.Partial {
		t.Fatal(got, err)
	}
	r.set("network.interface", "dump", interfaces)
	r.expect(LAN, Offline)
}

func TestOneEntryThatShowsADeviceDecidesForAll(t *testing.T) {
	old, now := netip.MustParseAddr("192.168.1.50"), netip.MustParseAddr("192.168.1.2")
	entries := []facts.Neighbour{{IP: old, MAC: phoneMAC, Dev: "br-guest"}, {IP: now, MAC: phoneMAC, Dev: "br-lan"}}
	for name, in := range map[string]linkInputs{
		"wired on another bridge": {Bridges: map[string]bridgeLinks{
			"br-guest": {}, "br-lan": {Cable: true, Ports: map[string][]string{phoneMAC: {"lan1"}}}}},
		"the device that asks": {Caller: now, SeenOnWiFi: map[string]bool{phoneMAC: true},
			Bridges: map[string]bridgeLinks{"br-guest": {}, "br-lan": {Cable: true}}},
	} {
		in.Neighbours = entries
		if gone, _ := goneDevices(in); gone[phoneMAC] {
			t.Errorf("%s: gone", name)
		}
	}
}
