package wifi

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/mock"
	"github.com/raydak-labs/travo/internal/txn"
)

// Hosts of the verbatim with-ap-client capture.
const (
	laptopIP  = "192.168.1.2"
	laptopMAC = "9c:eb:e8:d3:f8:d1"
	phoneIP   = "192.168.1.151"
	phoneMAC  = "22:4e:76:6c:2d:62"
	routerIP  = "192.168.1.1"
)

type bridgePorts func(bridge string) (map[string][]string, error)

func (f bridgePorts) BridgePorts(_ context.Context, bridge string) (map[string][]string, error) {
	return f(bridge)
}

type netLinks func() ([]device.NetLink, error)

func (f netLinks) NetLinks(context.Context) ([]device.NetLink, error) { return f() }

type countingConfirmer struct {
	Confirmer
	calls int
}

func (c *countingConfirmer) Confirm(id string) (txn.Status, error) {
	c.calls++
	return c.Confirmer.Confirm(id)
}

// keepRig is a Join over a real transaction manager whose probe passes, asked by the wired
// laptop. A case breaks one thing.
type keepRig struct {
	req       JoinRequest
	ubus      *fakeUbus
	manager   *txn.Manager
	configDir string
	confirms  *countingConfirmer
	join      JoinDeps
	// learned is the bridge's forwarding table; committed runs once the wireless commit landed.
	learned   map[string][]string
	source    string
	carrier   bool
	committed func()
	service   *Service
}

func newKeepRig(t *testing.T) *keepRig {
	t.Helper()
	service, _ := noSTAScanService(t)
	base := mock.New()
	seedJoinDevice(t, base)
	base.SetNeighbours(fixture(t, "with-ap-client/ip-neigh.json"))
	sysfs, err := mock.ParseLinksTSV(fixture(t, "sysfs-net/links.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	r := &keepRig{
		ubus: service.ubus.(*fakeUbus), service: service, carrier: true, source: routerIP, committed: func() {},
		learned: map[string][]string{laptopMAC: {"lan1"}, phoneMAC: {"phy1-ap0"}},
		req: JoinRequest{SSID: joinFixtureSSID(t, service), Key: "test-password", Security: SecurityWPA2,
			Caller: netip.MustParseAddr(laptopIP), KeepIfWired: true},
	}
	r.ubus.replies[ubusKey{"network.interface", "dump", ""}] = fixture(t, "interface-dump.json")
	r.ubus.replies[ubusKey{"hostapd.phy1-ap0", "get_clients", ""}] = fixture(t, "with-ap-client/hostapd-phy1-ap0-get_clients.json")
	applied := false
	r.manager, r.configDir = fileTxnManager(t, base, func() {
		applied = true
		r.ubus.replies[ubusKey{"network.wireless", "status", ""}] = fixture(t, "wifi-scan/connected/wireless-status.json")
		sta := "wwan-down/device-status-phy0-sta0-disconnected.json"
		if r.carrier {
			sta = "device-status-phy0-sta0.json"
		}
		r.ubus.replies[ubusKey{"network.device", "status", "phy0-sta0"}] = fixture(t, sta)
		r.committed()
	})
	r.confirms = &countingConfirmer{Confirmer: r.manager}
	r.join = JoinDeps{
		UCI: r.manager.Device, Ubus: r.ubus, Routes: joinRoute{"phy0-sta0"}, Keys: base, Neighbours: base, Txns: r.manager,
		Links: joinLinks(func() (map[string]int, error) {
			if applied {
				return map[string]int{"lo": 1, "phy0-sta0": 7}, nil
			}
			return map[string]int{"lo": 1}, nil
		}),
		ProbeBudget: 50 * time.Millisecond, ProbeEvery: time.Millisecond,
		Wired: WiredJoin{
			Ports: bridgePorts(func(bridge string) (map[string][]string, error) {
				if bridge != "br-lan" {
					return nil, errors.New("no such bridge")
				}
				return r.learned, nil
			}),
			Links:       netLinks(func() ([]device.NetLink, error) { return sysfs, nil }),
			RouteSource: func(netip.Addr) (netip.Addr, error) { return netip.ParseAddr(r.source) },
			Txns:        r.confirms,
		},
	}
	return r
}

func (r *keepRig) run(t *testing.T) (txn.Status, error) {
	t.Helper()
	return r.service.WithJoin(r.join).Join(t.Context(), r.req)
}

func (r *keepRig) wantConfig(t *testing.T, prefix string) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(r.configDir, "wireless"))
	if err != nil || string(content) != prefix+" wireless" {
		t.Fatalf("wireless is %q (%v), want %q", content, err, prefix)
	}
}

func TestJoinKeptForWiredCallerWithProvenJoin(t *testing.T) {
	r := newKeepRig(t)
	st, err := r.run(t)
	if err != nil || st.State != txn.Confirmed || st.ID == "" || r.confirms.calls != 1 {
		t.Fatalf("got %+v, %v after %d confirms; want one confirm", st, err, r.confirms.calls)
	}
	if held, err := r.manager.Guards.Stale(); err != nil || len(held) != 0 {
		t.Fatalf("guard not released: %v %v", held, err)
	}
	if _, err := r.manager.Rollback(st.ID); !errors.Is(err, txn.ErrNotFound) {
		t.Fatalf("a kept join can still be rolled back: %v", err)
	}
	r.wantConfig(t, "staged")
}

func TestJoinRolledBackForWiredCallerWhenProbeFails(t *testing.T) {
	r := newKeepRig(t)
	r.carrier = false
	st, err := r.run(t)
	if !errors.Is(err, txn.ErrProbeFailed) || st.State != txn.RolledBack || r.confirms.calls != 0 {
		t.Fatalf("got %+v, %v after %d confirms", st, err, r.confirms.calls)
	}
	r.wantConfig(t, "original")
}

// Every case has a passing probe; only the proof of the caller's link is missing.
func TestJoinWaitsForTheUserWithoutWiredProof(t *testing.T) {
	stations := ubusKey{"hostapd.phy1-ap0", "get_clients", ""}
	for name, breakProof := range map[string]func(*keepRig){
		"phone on the AP":             func(r *keepRig) { r.req.Caller = netip.MustParseAddr(phoneIP) },
		"uplink side":                 func(r *keepRig) { r.req.Caller = netip.MustParseAddr("192.168.90.2") },
		"no neighbour entry":          func(r *keepRig) { r.req.Caller = netip.MustParseAddr("192.168.1.200") },
		"loopback":                    func(r *keepRig) { r.req.Caller = netip.MustParseAddr("127.0.0.1") },
		"no caller address":           func(r *keepRig) { r.req.Caller = netip.Addr{} },
		"station list unreadable":     func(r *keepRig) { delete(r.ubus.replies, stations) },
		"behind a WDS station":        func(r *keepRig) { r.learned[laptopMAC] = []string{"phy1-ap0"} },
		"learned on cable and WiFi":   func(r *keepRig) { r.learned[laptopMAC] = []string{"lan1", "phy1-ap0"} },
		"learned on a virtual port":   func(r *keepRig) { r.learned[laptopMAC] = []string{"miireg"} },
		"learned on a vanished port":  func(r *keepRig) { r.learned[laptopMAC] = []string{"lan9"} },
		"not in the forwarding table": func(r *keepRig) { delete(r.learned, laptopMAC) },
		"forwarding table unreadable": func(r *keepRig) {
			r.join.Wired.Ports = bridgePorts(func(string) (map[string][]string, error) { return nil, errors.New("read") })
		},
		"netdevs unreadable": func(r *keepRig) {
			r.join.Wired.Links = netLinks(func() ([]device.NetLink, error) { return nil, errors.New("read") })
		},
		"answered from another interface": func(r *keepRig) { r.source = "192.168.90.10" },
		"no route to the caller":          func(r *keepRig) { r.source = "" },
		"adapter without the readers":     func(r *keepRig) { r.join.Wired = WiredJoin{Txns: r.confirms} },
		"not requested by the route":      func(r *keepRig) { r.req.KeepIfWired = false },
		"moved to WiFi during the join":   func(r *keepRig) { r.committed = func() { r.learned[laptopMAC] = []string{"phy1-ap0"} } },
		"joined network takes the route":  func(r *keepRig) { r.committed = func() { r.source = "192.168.90.10" } },
		"wired only after the join": func(r *keepRig) {
			delete(r.learned, laptopMAC)
			r.committed = func() { r.learned[laptopMAC] = []string{"lan1"} }
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newKeepRig(t)
			breakProof(r)
			st, err := r.run(t)
			if err != nil || st.State != txn.Pending || r.confirms.calls != 0 {
				t.Fatalf("got %+v, %v after %d confirms; want pending", st, err, r.confirms.calls)
			}
			if _, err := r.manager.Rollback(st.ID); err != nil {
				t.Fatal(err)
			}
			r.wantConfig(t, "original")
		})
	}
}

func TestUnconfirmedJoinExpiresIntoRollback(t *testing.T) {
	r := newKeepRig(t)
	r.req.Caller = netip.MustParseAddr(phoneIP)
	// The watchdog's window is an iteration count; a short sleep makes it expire at once.
	if err := os.WriteFile(filepath.Join(filepath.Dir(r.configDir), "sleep"), []byte("#!/bin/sh\nexec /bin/sleep 0.05\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	st, err := r.run(t)
	if err != nil || st.State != txn.Pending {
		t.Fatal(st, err)
	}
	for deadline := time.Now().Add(20 * time.Second); st.State != txn.RolledBack; time.Sleep(20 * time.Millisecond) {
		if st, err = r.manager.Get(st.ID); err != nil || st.State == txn.Confirmed || time.Now().After(deadline) {
			t.Fatalf("got %+v, %v; want a rollback", st, err)
		}
	}
	if r.confirms.calls != 0 {
		t.Fatal("the daemon confirmed on a timer")
	}
	r.wantConfig(t, "original")
}

type refusingConfirmer struct{ st txn.Status }

func (c refusingConfirmer) Confirm(string) (txn.Status, error) { return c.st, txn.ErrClosed }

func TestJoinReportsAConfirmThatDidNotGoThrough(t *testing.T) {
	for name, tc := range map[string]struct {
		answer txn.Status
		want   txn.State
	}{
		"watchdog won the race": {txn.Status{ID: "0000000000000001", State: txn.RolledBack}, txn.RolledBack},
		"no answer":             {txn.Status{}, txn.Pending},
	} {
		t.Run(name, func(t *testing.T) {
			r := newKeepRig(t)
			r.join.Wired.Txns = refusingConfirmer{tc.answer}
			st, err := r.run(t)
			if err != nil || st.State != tc.want || st.ID == "" {
				t.Fatalf("got %+v, %v; want %s", st, err, tc.want)
			}
			if _, err := r.manager.Rollback(st.ID); err != nil {
				t.Fatal(err)
			}
		})
	}
}
