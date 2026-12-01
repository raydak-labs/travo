package wifi

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/facts"
	"github.com/raydak-labs/travo/internal/device/mock"
	"github.com/raydak-labs/travo/internal/lockout"
	"github.com/raydak-labs/travo/internal/txn"
)

// The verbatim connected capture (STA section wwan on radio0, default_radio0 off,
// default_radio1 up on radio1) with default_radio0 marked: the state a displacing Join leaves.
func TestPlanDisconnect(t *testing.T) {
	connected, radios := disconnectFixture(t)
	displaced := withOption(connected, "default_radio0", "travo_displaced", "1")
	radio0LiveOff := slices.Clone(radios)
	radio0LiveOff[0].Disabled = true
	disableSTA := uciWrite{"set", "wireless", "wwan", "disabled", "1"}
	radio1Up := apExpectation{section: "default_radio1", enabled: true}
	for _, tc := range []struct {
		name     string
		wireless []device.Section
		radios   []facts.Radio
		writes   []uciWrite
		stas     []string
		expect   []apExpectation
		err      error
	}{
		{name: "STA disabled", wireless: withOption(connected, "wwan", "disabled", "1"), radios: radios, err: ErrNoUplink},
		{name: "no STA section", wireless: dualAPWireless(t), radios: radios, err: ErrNoUplink},
		{name: "displaced AP comes back", wireless: displaced, radios: radios,
			writes: []uciWrite{disableSTA, {"set", "wireless", "default_radio0", "disabled", "0"}, {"delete", "wireless", "default_radio0", "travo_displaced", ""}},
			stas:   []string{"wwan"},
			expect: []apExpectation{{section: "default_radio0", enabled: true}, radio1Up}},
		{name: "operator-disabled AP stays off", wireless: connected, radios: radios,
			writes: []uciWrite{disableSTA}, stas: []string{"wwan"}, expect: []apExpectation{radio1Up}},
		{name: "mark other than 1 is not displaced", wireless: withOption(connected, "default_radio0", "travo_displaced", "0"), radios: radios,
			writes: []uciWrite{disableSTA}, stas: []string{"wwan"}, expect: []apExpectation{radio1Up}},
		{name: "stale mark on an enabled AP", wireless: withOption(connected, "default_radio1", "travo_displaced", "1"), radios: radios,
			writes: []uciWrite{disableSTA, {"delete", "wireless", "default_radio1", "travo_displaced", ""}},
			stas:   []string{"wwan"}, expect: []apExpectation{radio1Up}},
		{name: "displaced AP on a radio disabled in UCI", wireless: withOption(displaced, "radio0", "disabled", "1"), radios: radios,
			writes: []uciWrite{disableSTA}, stas: []string{"wwan"}, expect: []apExpectation{radio1Up}},
		{name: "displaced AP on a radio disabled live", wireless: displaced, radios: radio0LiveOff,
			writes: []uciWrite{disableSTA}, stas: []string{"wwan"}, expect: []apExpectation{radio1Up}},
		{name: "displaced AP beside a foreign STA", wireless: withForeignSTA(displaced, "radio0", "0"), radios: radios,
			writes: []uciWrite{disableSTA}, stas: []string{"wwan"}, expect: []apExpectation{radio1Up}},
		// The STA left radio0 for radio1 and a Join moved default_radio1 onto radio0.
		{name: "displaced AP beside an enabled AP of its role stays displaced",
			wireless: withOption(withOption(displaced, "wwan", "device", "radio1"), "default_radio1", "device", "radio0"), radios: radios,
			writes: []uciWrite{disableSTA}, stas: []string{"wwan"}, expect: []apExpectation{radio1Up}},
		{name: "displaced main AP beside an enabled guest AP comes back",
			wireless: withGuestAP(withOption(withOption(displaced, "wwan", "device", "radio1"), "default_radio1", "disabled", "1"), "guest", "radio0", "TravoGuest"), radios: radios,
			writes: []uciWrite{disableSTA, {"set", "wireless", "default_radio0", "disabled", "0"}, {"delete", "wireless", "default_radio0", "travo_displaced", ""}},
			stas:   []string{"wwan"},
			expect: []apExpectation{{section: "default_radio0", enabled: true}, {section: "guest", enabled: true}}},
		{name: "enabled AP on a radio disabled in UCI is not expected", wireless: withOption(connected, "radio1", "disabled", "1"), radios: radios,
			writes: []uciWrite{disableSTA}, stas: []string{"wwan"}},
		{name: "every enabled uplink STA", wireless: withSecondUplinkSTA(displaced, "wwan2", "radio0"), radios: radios,
			writes: []uciWrite{disableSTA, {"set", "wireless", "wwan2", "disabled", "1"}, {"set", "wireless", "default_radio0", "disabled", "0"}, {"delete", "wireless", "default_radio0", "travo_displaced", ""}},
			stas:   []string{"wwan", "wwan2"},
			expect: []apExpectation{{section: "default_radio0", enabled: true}, radio1Up}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writes, stas, expect, err := planDisconnect(tc.wireless, tc.radios)
			if !errors.Is(err, tc.err) {
				t.Fatalf("err %v, want %v", err, tc.err)
			}
			if !slices.Equal(writes, tc.writes) || !slices.Equal(stas, tc.stas) || !slices.Equal(expect, tc.expect) {
				t.Fatalf("got writes %#v stas %v expect %+v", writes, stas, expect)
			}
			state := replay(t, tc.wireless, writes)
			for _, sta := range stas {
				if state[sta]["disabled"] != "1" {
					t.Fatalf("%s still enabled: %v", sta, state[sta])
				}
			}
		})
	}
}

// A missing uplink is reported before the lockout check: the wifi-client caller would be
// refused otherwise.
func TestDisconnectWithoutUplinkWritesNothing(t *testing.T) {
	ctx := context.Background()
	s, d, begin := apService(t, apUbus(t))
	if err := d.Set(ctx, "wireless", "wifinet3", "disabled", "1"); err != nil {
		t.Fatal(err)
	}
	if err := d.Commit(ctx, "wireless"); err != nil {
		t.Fatal(err)
	}
	_, err := s.Disconnect(ctx, DisconnectRequest{Caller: netip.MustParseAddr("192.168.90.50")})
	if !errors.Is(err, ErrNoUplink) {
		t.Fatalf("err %v", err)
	}
	if pending, _ := d.Pending(ctx, "wireless"); pending || begin.calls != 0 {
		t.Fatalf("wrote: pending=%v begin=%d", pending, begin.calls)
	}
}

func TestDisconnectUnavailableWithoutJoinDeps(t *testing.T) {
	s := New(context.Background(), apUbus(t), nil)
	if _, err := s.Disconnect(context.Background(), DisconnectRequest{}); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

// Callers from the verbatim captures: laptop 192.168.1.2 wired, phone 192.168.1.151 on
// phy1-ap0, 192.168.1.200 without a neighbour entry, 192.168.90.50 in the wwan subnet.
func TestDisconnectLockout(t *testing.T) {
	for _, tc := range []struct {
		name        string
		ubus        func(*testing.T) *fakeUbus
		caller      string
		acknowledge bool
		refused     bool
	}{
		// The captured layout: the STA on radio0, the AP on radio1. Disconnecting the only
		// uplink strands nobody on br-lan.
		{name: "ethernet", ubus: apUbus, caller: "192.168.1.2"},
		{name: "phone on the AP", ubus: apUbus, caller: "192.168.1.151"},
		{name: "unknown", ubus: apUbus, caller: "192.168.1.200"},
		{name: "loopback", ubus: apUbus, caller: "127.0.0.1"},
		{name: "wifi client", ubus: apUbus, caller: "192.168.90.50", refused: true},
		{name: "wifi client acknowledges", ubus: apUbus, caller: "192.168.90.50", acknowledge: true},
		// The AP shares the STA's radio and drops while the radio reconfigures.
		{name: "shared radio: ethernet", ubus: sharedRadioUbus, caller: "192.168.1.2"},
		{name: "shared radio: phone on the AP", ubus: sharedRadioUbus, caller: "192.168.1.151", refused: true},
		{name: "shared radio: phone acknowledges", ubus: sharedRadioUbus, caller: "192.168.1.151", acknowledge: true},
		{name: "shared radio: unknown", ubus: sharedRadioUbus, caller: "192.168.1.200", refused: true},
		{name: "shared radio: loopback", ubus: sharedRadioUbus, caller: "127.0.0.1", refused: true},
		{name: "shared radio: wifi client", ubus: sharedRadioUbus, caller: "192.168.90.50", refused: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s, d, begin := apService(t, tc.ubus(t))
			_, err := s.Disconnect(ctx, DisconnectRequest{Caller: netip.MustParseAddr(tc.caller), Acknowledge: tc.acknowledge})
			pending, _ := d.Pending(ctx, "wireless")
			if tc.refused {
				if !errors.Is(err, lockout.ErrLockoutRisk) || pending || begin.calls != 0 {
					t.Fatalf("err=%v pending=%v begin=%d, want a refusal without writes", err, pending, begin.calls)
				}
				return
			}
			if err != nil || !pending {
				t.Fatalf("err=%v pending=%v", err, pending)
			}
		})
	}
}

// From the displaced state, the commit carries the STA disabled and default_radio0 restored.
// The probe alone decides between Pending and rollback; either way the rollback restores
// /etc/config/wireless byte for byte: STA enabled, default_radio0 off and marked.
func TestDisconnectProbe(t *testing.T) {
	for _, tc := range []struct {
		name      string
		after     func(*testing.T, *sequencedUbus)
		wantState txn.State
		wantErr   error
	}{
		// No kernel default route: the route reader reports none.
		{"STA gone and both APs up", func(t *testing.T, u *sequencedUbus) {
			u.replies[ubusKey{"network.wireless", "status", ""}] = dualAPWirelessStatus(t)
		}, txn.Pending, nil},
		{"STA still listed", func(t *testing.T, u *sequencedUbus) {
			u.replies[ubusKey{"network.wireless", "status", ""}] = connectedWithDisplacedAP(t)
		}, txn.RolledBack, txn.ErrProbeFailed},
		{"wireless status unreadable", func(t *testing.T, u *sequencedUbus) {
			delete(u.replies, ubusKey{"network.wireless", "status", ""})
		}, txn.RolledBack, txn.ErrProbeFailed},
		{"restored AP not up", func(t *testing.T, u *sequencedUbus) {
			u.replies[ubusKey{"network.wireless", "status", ""}] = dualAPWirelessStatus(t)
			delete(u.replies, ubusKey{"network.device", "status", "phy0-ap0"})
		}, txn.RolledBack, txn.ErrProbeFailed},
		{"existing AP not up", func(t *testing.T, u *sequencedUbus) {
			u.replies[ubusKey{"network.wireless", "status", ""}] = dualAPWirelessStatus(t)
			delete(u.replies, ubusKey{"network.device", "status", "phy1-ap0"})
		}, txn.RolledBack, txn.ErrProbeFailed},
		// An entry that cannot be told apart from the STA proves nothing.
		{"STA listed without its mode", func(t *testing.T, u *sequencedUbus) {
			u.replies[ubusKey{"network.wireless", "status", ""}] = withoutSTAField(t, connectedWithDisplacedAP(t), "mode")
		}, txn.RolledBack, txn.ErrProbeFailed},
		{"STA listed without its section", func(t *testing.T, u *sequencedUbus) {
			u.replies[ubusKey{"network.wireless", "status", ""}] = withoutSTAField(t, connectedWithDisplacedAP(t), "section")
		}, txn.RolledBack, txn.ErrProbeFailed},
		// Each reply fails one condition: one without the STA but without the restored AP,
		// one with both APs but the STA still listed. No single reply proves both.
		{"observations split across replies", func(t *testing.T, u *sequencedUbus) {
			u.status = []json.RawMessage{fixture(t, "wifi-scan/no-sta/wireless-status.json"), connectedWithDisplacedAP(t)}
		}, txn.RolledBack, txn.ErrProbeFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			connected, _ := disconnectFixture(t)
			displaced := withOption(connected, "default_radio0", "travo_displaced", "1")
			ubus := &sequencedUbus{fakeUbus: &fakeUbus{replies: map[ubusKey]json.RawMessage{
				{"network.wireless", "status", ""}:       fixture(t, "wifi-scan/connected/wireless-status.json"),
				{"network.interface", "dump", ""}:        fixture(t, "interface-dump.json"),
				{"hostapd.phy1-ap0", "get_clients", ""}:  fixture(t, "hostapd-phy1-ap0-get_clients.json"),
				{"network.device", "status", "phy0-ap0"}: fixture(t, "wifi-scan/connected/device-status-phy1-ap0.json"),
				{"network.device", "status", "phy1-ap0"}: fixture(t, "wifi-scan/connected/device-status-phy1-ap0.json"),
			}}}
			base := mock.New()
			seedWirelessSections(t, base, displaced)
			base.SetNeighbours(fixture(t, "with-ap-client/ip-neigh.json"))
			var configDir, committed string
			manager, dir := fileTxnManager(t, base, func() {
				tc.after(t, ubus)
				// Write the wireless this commit carries (the mock still shows it staged).
				wireless, err := base.Show(ctx, "wireless")
				if err != nil {
					t.Error(err)
				}
				committed = uciShow("wireless", wireless)
				if err := os.WriteFile(filepath.Join(configDir, "wireless"), []byte(committed), 0o600); err != nil {
					t.Error(err)
				}
			})
			configDir = dir
			before := uciShow("wireless", displaced)
			if err := os.WriteFile(filepath.Join(configDir, "wireless"), []byte(before), 0o600); err != nil {
				t.Fatal(err)
			}
			s := New(ctx, ubus, nil).WithJoin(JoinDeps{
				UCI: manager.Device, Ubus: ubus, Routes: joinRoute{}, Keys: base, Neighbours: base,
				Txns: manager, ProbeBudget: 50 * time.Millisecond, ProbeEvery: time.Millisecond,
			})
			// Ethernet caller (verbatim capture laptop).
			st, err := s.Disconnect(ctx, DisconnectRequest{Caller: netip.MustParseAddr("192.168.1.2")})
			if st.State != tc.wantState || !errors.Is(err, tc.wantErr) {
				t.Fatalf("got state=%s err=%v, want %s/%v", st.State, err, tc.wantState, tc.wantErr)
			}
			for _, line := range []string{"wireless.wwan.disabled='1'", "wireless.default_radio0.disabled='0'"} {
				if !strings.Contains(committed, line) {
					t.Fatalf("committed wireless lacks %s:\n%s", line, committed)
				}
			}
			if strings.Contains(committed, displacedOption) {
				t.Fatalf("committed wireless keeps the mark:\n%s", committed)
			}
			if tc.wantState == txn.Pending {
				if _, err := manager.Rollback(st.ID); err != nil {
					t.Fatal(err)
				}
			}
			restored, err := os.ReadFile(filepath.Join(configDir, "wireless"))
			if err != nil || string(restored) != before {
				t.Fatalf("wireless not restored (%v):\n%s", err, restored)
			}
			for _, config := range []string{"network", "firewall"} {
				content, err := os.ReadFile(filepath.Join(configDir, config))
				if err != nil || string(content) != "original "+config {
					t.Fatalf("%s not restored: %v", config, err)
				}
			}
		})
	}
}

// A Disconnect is offered only on the STA rows of the WiFi summary that it disables: the
// summary flags a STA as the uplink exactly when planDisconnect disables its section.
func TestSummaryUplinkAgreesWithDisconnect(t *testing.T) {
	connected, _ := disconnectFixture(t)
	status := fixture(t, "wifi-scan/connected/wireless-status.json")
	// UCI keeps a single `list network 'wwan'` in Lists; netifd still reports ["wwan"].
	listBound := cloneSections(connected)
	for i := range listBound {
		if listBound[i].Name == "wwan" {
			delete(listBound[i].Options, "network")
			listBound[i].Lists = map[string][]string{"network": {"wwan"}}
		}
	}
	for _, tc := range []struct {
		name     string
		wireless []device.Section
		status   json.RawMessage
		listed   int
		want     []string
	}{
		{"managed uplink", connected, status, 1, []string{"wwan"}},
		{"captured managed uplink wifinet3", configFixture(t, "wireless", "uci-show-wireless.txt"), fixture(t, "wireless-status.json"), 1, []string{"wifinet3"}},
		{"managed uplink and a foreign STA", withForeignSTA(connected, "radio0", "0"), withForeignSTAStatus(t, status, true), 2, []string{"wwan"}},
		{"foreign STA only", withForeignSTA(withOption(connected, "wwan", "disabled", "1"), "radio0", "0"), withForeignSTAStatus(t, status, false), 1, nil},
		{"STA bound to wwan by a list", listBound, status, 1, nil},
		{"uplink disabled in UCI, still listed live", withOption(connected, "wwan", "disabled", "1"), status, 1, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			radios, err := facts.ParseWirelessRadios(tc.status)
			if err != nil {
				t.Fatal(err)
			}
			u := summaryUbus(t, "wifi-scan/connected/wireless-status.json")
			u.replies[ubusKey{object: "network.wireless", method: "status"}] = tc.status
			d := mock.New()
			seedWirelessSections(t, d, tc.wireless)
			summary, err := New(context.Background(), u, nil).WithJoin(JoinDeps{UCI: d}).Summary(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			var offered []string
			for _, sta := range summary.STAs {
				if sta.Uplink {
					offered = append(offered, sta.Section)
				}
			}
			_, disabled, _, err := planDisconnect(tc.wireless, radios)
			if err != nil && !errors.Is(err, ErrNoUplink) {
				t.Fatal(err)
			}
			if len(summary.STAs) != tc.listed || !slices.Equal(offered, tc.want) || !slices.Equal(disabled, tc.want) {
				t.Fatalf("summary STAs %+v offer %v, Disconnect disables %v, want %v", summary.STAs, offered, disabled, tc.want)
			}
		})
	}
}

// withForeignSTAStatus adds the foreign STA of withForeignSTA to a network.wireless status
// reply by copying the captured STA entry on radio0 (section, ifname, config.ssid and
// config.network changed only); keepUplink false drops the captured uplink entry.
func withForeignSTAStatus(t *testing.T, raw json.RawMessage, keepUplink bool) json.RawMessage {
	t.Helper()
	var doc map[string]map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	ifaces := doc["radio0"]["interfaces"].([]any)
	foreign := movedInterface(t, ifaces[0], "radio0", "foreign", "phy0-sta1")
	foreign["config"].(map[string]any)["ssid"] = "Other"
	foreign["config"].(map[string]any)["network"] = []string{"trm_wwan"}
	if !keepUplink {
		ifaces = nil
	}
	doc["radio0"]["interfaces"] = append(ifaces, foreign)
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// disconnectFixture is the verbatim wifi-scan/connected pair: `uci show wireless` and the
// live radios of `network.wireless status`, whose STA section names match.
func disconnectFixture(t *testing.T) ([]device.Section, []facts.Radio) {
	t.Helper()
	return reconcileFixture(t, "wifi-scan/connected/")
}

// withSecondUplinkSTA adds an enabled STA bound to wwan, a second managed uplink section.
func withSecondUplinkSTA(in []device.Section, name, radio string) []device.Section {
	return append(cloneSections(in), device.Section{
		Name: name, Type: "wifi-iface",
		Options: map[string]string{"device": radio, "mode": "sta", "network": "wwan", "ssid": "Other", "disabled": "0"},
	})
}

// sequencedUbus answers `network.wireless status` from status in turn once status is set,
// so one probe poll can see a different reply than the next read.
type sequencedUbus struct {
	*fakeUbus
	status []json.RawMessage
	reads  int
}

func (u *sequencedUbus) Call(ctx context.Context, object, method string, args any) (json.RawMessage, error) {
	if object == "network.wireless" && method == "status" && len(u.status) > 0 {
		reply := u.status[u.reads%len(u.status)]
		u.reads++
		return reply, nil
	}
	return u.fakeUbus.Call(ctx, object, method, args)
}

// withoutSTAField drops the STA entry's `section`, or its `config.mode` for "mode", from a
// network.wireless status payload.
func withoutSTAField(t *testing.T, raw json.RawMessage, field string) json.RawMessage {
	t.Helper()
	var doc map[string]map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for _, radio := range doc {
		ifaces, _ := radio["interfaces"].([]any)
		for _, entry := range ifaces {
			iface := entry.(map[string]any)
			config := iface["config"].(map[string]any)
			if config["mode"] != "sta" {
				continue
			}
			if field == "mode" {
				delete(config, "mode")
			} else {
				delete(iface, field)
			}
		}
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
