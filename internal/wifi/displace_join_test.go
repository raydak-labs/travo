package wifi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/mock"
	"github.com/raydak-labs/travo/internal/txn"
)

// connectedWithDisplacedAP is the verbatim connected capture (STA phy0-sta0 on radio0,
// default_radio1 on radio1) with the displaced default_radio0 AP still listed on radio0,
// copied from dualAPWirelessStatus: the state a displace leaves when the AP never stops.
func connectedWithDisplacedAP(t *testing.T) json.RawMessage {
	t.Helper()
	var connected, dual map[string]map[string]any
	if err := json.Unmarshal(fixture(t, "wifi-scan/connected/wireless-status.json"), &connected); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(dualAPWirelessStatus(t), &dual); err != nil {
		t.Fatal(err)
	}
	r0 := connected["radio0"]
	r0["interfaces"] = append(r0["interfaces"].([]any), dual["radio0"]["interfaces"].([]any)...)
	out, err := json.Marshal(connected)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The STA is fully proven (fresh link, carrier, default route) in both cases, so the
// displaced AP's expectation alone decides between Pending and rollback. Either way the
// committed wireless file carries the displaced AP's travo_displaced mark, and the rollback
// restores every config file byte for byte, so the mark goes with it.
func TestJoinDisplaceProbeGatesOnDisplacedAP(t *testing.T) {
	for _, tc := range []struct {
		name      string
		after     func(*testing.T) json.RawMessage
		wantState txn.State
		wantErr   error
	}{
		{"displaced AP gone", func(t *testing.T) json.RawMessage { return fixture(t, "wifi-scan/connected/wireless-status.json") }, txn.Pending, nil},
		{"displaced AP still listed", connectedWithDisplacedAP, txn.RolledBack, txn.ErrProbeFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			service, scanner := noSTAScanService(t)
			scanner.replies["phy0-ap0"] = fixture(t, "wifi-scan/no-sta/iwinfo-scan-radio0.json")
			ubus := service.ubus.(*fakeUbus)
			ubus.replies[ubusKey{"network.wireless", "status", ""}] = dualAPWirelessStatus(t)
			ubus.replies[ubusKey{"network.interface", "dump", ""}] = fixture(t, "interface-dump.json")
			ubus.replies[ubusKey{"hostapd.phy0-ap0", "get_clients", ""}] = fixture(t, "hostapd-phy1-ap0-get_clients.json")
			ubus.replies[ubusKey{"hostapd.phy1-ap0", "get_clients", ""}] = fixture(t, "hostapd-phy1-ap0-get_clients.json")
			ubus.replies[ubusKey{"network.device", "status", "phy0-ap0"}] = fixture(t, "wifi-scan/connected/device-status-phy1-ap0.json")
			ubus.replies[ubusKey{"network.device", "status", "phy1-ap0"}] = fixture(t, "wifi-scan/connected/device-status-phy1-ap0.json")
			ubus.replies[ubusKey{"network.device", "status", "phy0-sta0"}] = fixture(t, "wifi-scan/connected/device-status-phy0-sta0.json")

			base := mock.New()
			seedWirelessSections(t, base, dualAPWireless(t))
			base.SetNeighbours(fixture(t, "with-ap-client/ip-neigh.json"))
			ssid := joinFixtureSSID(t, service)
			committed := false
			var configDir, committedWireless string
			manager, dir := fileTxnManager(t, base, func() {
				committed = true
				ubus.replies[ubusKey{"network.wireless", "status", ""}] = tc.after(t)
				// Write the wireless this commit carries (the mock still shows it staged)
				// into the file the rollback must restore, and keep what landed on disk.
				wireless, err := base.Show(ctx, "wireless")
				if err != nil {
					t.Error(err)
				}
				path := filepath.Join(configDir, "wireless")
				if err := os.WriteFile(path, []byte(uciShow("wireless", wireless)), 0o600); err != nil {
					t.Error(err)
				}
				content, err := os.ReadFile(path)
				if err != nil {
					t.Error(err)
				}
				committedWireless = string(content)
			})
			configDir = dir
			// No STA link before the commit; a fresh phy0-sta0 index after it.
			links := joinLinks(func() (map[string]int, error) {
				if committed {
					return map[string]int{"lo": 1, "phy0-sta0": 7}, nil
				}
				return map[string]int{"lo": 1}, nil
			})
			service.WithJoin(JoinDeps{
				UCI: manager.Device, Ubus: ubus, Routes: joinRoute{"phy0-sta0"}, Keys: base, Neighbours: base,
				Links: links, Txns: manager, ProbeBudget: 50 * time.Millisecond, ProbeEvery: time.Millisecond,
			})
			// Ethernet caller (verbatim capture laptop): the STA takes radio0.
			st, err := service.Join(ctx, JoinRequest{SSID: ssid, Security: SecurityWPA2, Key: "example-only", Caller: netip.MustParseAddr("192.168.1.2")})
			if st.State != tc.wantState || !errors.Is(err, tc.wantErr) {
				t.Fatalf("got state=%s err=%v, want %s/%v", st.State, err, tc.wantState, tc.wantErr)
			}
			for _, line := range []string{"wireless.default_radio0.disabled='1'", "wireless.default_radio0.travo_displaced='1'"} {
				if !strings.Contains(committedWireless, line) {
					t.Fatalf("committed /etc/config/wireless lacks %s:\n%s", line, committedWireless)
				}
			}
			if tc.wantState == txn.Pending {
				if _, err := manager.Rollback(st.ID); err != nil {
					t.Fatal(err)
				}
			}
			for _, config := range []string{"wireless", "network", "firewall"} {
				content, err := os.ReadFile(filepath.Join(configDir, config))
				if err != nil || string(content) != "original "+config {
					t.Fatalf("%s not restored: %v", config, err)
				}
			}
		})
	}
}

// apState is an AP's device, disabled and travo_displaced options after a replay; "" is absent.
type apState struct{ device, disabled, mark string }

func TestPrepareJoinRestoresDisplacedAPsOnTheVacatedRadio(t *testing.T) {
	swap := bandSwapWireless(t)
	operatorOff := withUplinkSTA(t, withOption(dualAPWireless(t), "default_radio0", "disabled", "1"))
	staleMark := withUplinkSTA(t, withOption(dualAPWireless(t), "default_radio0", displacedOption, "1"))
	const eth, phoneOnRadio1 = "192.168.1.2", "192.168.1.151"

	for _, tc := range []struct {
		name       string
		wireless   []device.Section
		bands      []string
		callerIP   string
		wantRadio  string
		wantAPs    map[string]apState
		wantExpect []apExpectation
	}{
		{
			"free radio restores the displaced AP", withOption(swap, "default_radio1", "disabled", "1"), []string{"2g"}, eth, "radio1",
			map[string]apState{"default_radio0": {"radio0", "0", ""}, "default_radio1": {"radio1", "1", ""}},
			[]apExpectation{{section: "default_radio0", enabled: true}},
		},
		{
			// The caller's AP is displaced, but the restored twin keeps a main AP up.
			"band swap swaps the twins", swap, []string{"2g"}, phoneOnRadio1, "radio1",
			map[string]apState{"default_radio0": {"radio0", "0", ""}, "default_radio1": {"radio1", "1", "1"}},
			[]apExpectation{{section: "default_radio0", enabled: true}, {section: "default_radio1", enabled: false}},
		},
		{
			"non-twin displaced AP stays off under the moved AP", withOption(swap, "default_radio0", "ssid", "OtherMain"), []string{"2g"}, eth, "radio1",
			map[string]apState{"default_radio0": {"radio0", "1", "1"}, "default_radio1": {"radio0", "0", ""}},
			[]apExpectation{{section: "default_radio1", enabled: true}},
		},
		{
			"moved guest AP leaves the main AP restorable", withGuestAP(withOption(swap, "default_radio1", "disabled", "1"), "guest", "radio1", "TravoGuest"), []string{"2g"}, eth, "radio1",
			map[string]apState{"default_radio0": {"radio0", "0", ""}, "guest": {"radio0", "0", ""}},
			[]apExpectation{{section: "default_radio0", enabled: true}, {section: "guest", enabled: true}},
		},
		{
			"operator-disabled AP stays off on a free radio", withOption(operatorOff, "default_radio1", "disabled", "1"), []string{"2g"}, eth, "radio1",
			map[string]apState{"default_radio0": {"radio0", "1", ""}, "default_radio1": {"radio1", "1", ""}},
			nil,
		},
		{
			"operator-disabled AP stays off under the moved AP", operatorOff, []string{"2g"}, eth, "radio1",
			map[string]apState{"default_radio0": {"radio0", "1", ""}, "default_radio1": {"radio0", "0", ""}},
			[]apExpectation{{section: "default_radio1", enabled: true}},
		},
		{
			"same-radio re-join keeps the AP displaced", swap, []string{"5g"}, eth, "radio0",
			map[string]apState{"default_radio0": {"radio0", "1", "1"}, "default_radio1": {"radio1", "0", ""}},
			[]apExpectation{{section: "default_radio1", enabled: true}},
		},
		{
			"enabled AP on the vacated radio loses its stale mark", staleMark, []string{"2g"}, eth, "radio1",
			map[string]apState{"default_radio0": {"radio0", "0", ""}, "default_radio1": {"radio1", "1", "1"}},
			[]apExpectation{{section: "default_radio0", enabled: true}, {section: "default_radio1", enabled: false}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _, _, radios := seedDualAPService(t, tc.wireless, false)
			req := JoinRequest{SSID: "HotelWiFi", Security: SecurityOpen, Caller: netip.MustParseAddr(tc.callerIP)}
			plan, err := s.prepareJoin(context.Background(), req, radios, tc.bands)
			if err != nil {
				t.Fatal(err)
			}
			if plan.radio != tc.wantRadio {
				t.Fatalf("radio=%q, want %q", plan.radio, tc.wantRadio)
			}
			state := replay(t, tc.wireless, plan.writes)
			for section, want := range tc.wantAPs {
				o := state[section]
				if got := (apState{o["device"], o["disabled"], o[displacedOption]}); got != want {
					t.Errorf("%s: got %+v, want %+v", section, got, want)
				}
			}
			if state["wwan"]["device"] != tc.wantRadio || state["wwan"]["disabled"] != "0" {
				t.Fatalf("STA state wrong: %v", state["wwan"])
			}
			// The STA leaving radio0 is disabled first and enabled last.
			first, last := plan.writes[0], plan.writes[len(plan.writes)-1]
			if tc.wantRadio != "radio0" && (first != uciWrite{"set", "wireless", "wwan", "disabled", "1"} || last != uciWrite{"set", "wireless", "wwan", "disabled", "0"}) {
				t.Fatalf("STA not disabled first and enabled last: %#v", plan.writes)
			}
			if !slices.Equal(plan.expect, tc.wantExpect) {
				t.Fatalf("expect=%+v, want %+v", plan.expect, tc.wantExpect)
			}
		})
	}
}

// A Join back to 5 GHz swaps the twins again: the STA leaves radio1 for radio0, where
// default_radio0 is displaced, and default_radio1 comes back. The verbatim connected
// capture is that layout. The STA is fully proven in both cases, so the restored AP alone
// decides between Pending and rollback; the rollback restores the wireless file byte for
// byte: STA on radio1, default_radio1 displaced and marked, default_radio0 up.
func TestJoinBandSwapProbeGatesOnRestoredAP(t *testing.T) {
	for _, tc := range []struct {
		name       string
		restoredUp bool
		wantState  txn.State
		wantErr    error
	}{
		{"restored AP up", true, txn.Pending, nil},
		{"restored AP never up", false, txn.RolledBack, txn.ErrProbeFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			service, scanner := noSTAScanService(t)
			scanner.replies["phy0-ap0"] = fixture(t, "wifi-scan/no-sta/iwinfo-scan-radio0.json")
			ubus := service.ubus.(*fakeUbus)
			ubus.replies[ubusKey{"network.wireless", "status", ""}] = dualAPWirelessStatus(t)
			req := bandOnlyRequest(t, service, "5g")
			req.Caller = netip.MustParseAddr("192.168.1.2") // Ethernet laptop of the verbatim capture
			ubus.replies[ubusKey{"network.interface", "dump", ""}] = fixture(t, "interface-dump.json")
			ubus.replies[ubusKey{"hostapd.phy0-ap0", "get_clients", ""}] = fixture(t, "hostapd-phy1-ap0-get_clients.json")
			// The scan service serves the verbatim STA and AP device status; the restored AP
			// (phy1-ap0) never comes up unless the case says so.
			if !tc.restoredUp {
				delete(ubus.replies, ubusKey{"network.device", "status", "phy1-ap0"})
			}

			wireless := swapBackWireless(t)
			original := uciShow("wireless", wireless)
			base := mock.New()
			seedWirelessSections(t, base, wireless)
			base.SetNeighbours(fixture(t, "with-ap-client/ip-neigh.json"))
			committed := false
			var committedWireless string
			manager, configDir := fileTxnManager(t, base, func() {
				committed = true
				ubus.replies[ubusKey{"network.wireless", "status", ""}] = fixture(t, "wifi-scan/connected/wireless-status.json")
				staged, err := base.Show(ctx, "wireless")
				if err != nil {
					t.Error(err)
				}
				committedWireless = uciShow("wireless", staged)
			})
			if err := os.WriteFile(filepath.Join(configDir, "wireless"), []byte(original), 0o600); err != nil {
				t.Fatal(err)
			}
			// The old STA link phy1-sta0 before the commit; a fresh phy0-sta0 after it.
			links := joinLinks(func() (map[string]int, error) {
				if committed {
					return map[string]int{"lo": 1, "phy0-sta0": 7}, nil
				}
				return map[string]int{"lo": 1, "phy1-sta0": 2}, nil
			})
			service.WithJoin(JoinDeps{
				UCI: manager.Device, Ubus: ubus, Routes: joinRoute{"phy0-sta0"}, Keys: base, Neighbours: base,
				Links: links, Txns: manager, ProbeBudget: 50 * time.Millisecond, ProbeEvery: time.Millisecond,
			})
			st, err := service.Join(ctx, req)
			if st.State != tc.wantState || !errors.Is(err, tc.wantErr) {
				t.Fatalf("got state=%s err=%v, want %s/%v", st.State, err, tc.wantState, tc.wantErr)
			}
			for _, line := range []string{"wireless.wwan.device='radio0'", "wireless.default_radio1.disabled='0'", "wireless.default_radio0.travo_displaced='1'"} {
				if !strings.Contains(committedWireless, line) {
					t.Fatalf("committed wireless lacks %s:\n%s", line, committedWireless)
				}
			}
			if strings.Contains(committedWireless, "wireless.default_radio1.travo_displaced") {
				t.Fatalf("committed wireless keeps the restored AP's mark:\n%s", committedWireless)
			}
			if tc.wantState == txn.Pending {
				if _, err := manager.Rollback(st.ID); err != nil {
					t.Fatal(err)
				}
			}
			for config, want := range map[string]string{"wireless": original, "network": "original network", "firewall": "original firewall"} {
				content, err := os.ReadFile(filepath.Join(configDir, config))
				if err != nil || string(content) != want {
					t.Fatalf("%s not restored: %v\n%s", config, err, content)
				}
			}
		})
	}
}

// uciShow renders sections in `uci show` form, options sorted, for a test's config file.
func uciShow(config string, sections []device.Section) string {
	var b strings.Builder
	for _, s := range sections {
		fmt.Fprintf(&b, "%s.%s=%s\n", config, s.Name, s.Type)
		for _, k := range slices.Sorted(maps.Keys(s.Options)) {
			fmt.Fprintf(&b, "%s.%s.%s='%s'\n", config, s.Name, k, s.Options[k])
		}
	}
	return b.String()
}

// bandSwapWireless is the dual-AP config (dualAPWireless) after a 5 GHz Join displaced
// default_radio0: the verbatim connected STA on radio0, default_radio1 up on radio1.
func bandSwapWireless(t *testing.T) []device.Section {
	t.Helper()
	displaced := withOption(withOption(dualAPWireless(t), "default_radio0", "disabled", "1"), "default_radio0", displacedOption, "1")
	return withUplinkSTA(t, displaced)
}

// withUplinkSTA adds the verbatim enabled `wwan` STA on radio0 of the connected capture.
func withUplinkSTA(t *testing.T, in []device.Section) []device.Section {
	t.Helper()
	sta := sectionNamed(t, configFixture(t, "wireless", "wifi-scan/connected/uci-show-wireless.txt"), "wwan")
	return append(cloneSections(in), sta)
}

// swapBackWireless is the band-swapped config (bandSwapWireless after a 2.4 GHz Join):
// the verbatim connected STA moved to radio1, default_radio1 displaced, default_radio0 up.
func swapBackWireless(t *testing.T) []device.Section {
	t.Helper()
	displaced := withOption(withOption(dualAPWireless(t), "default_radio1", "disabled", "1"), "default_radio1", displacedOption, "1")
	return withOption(withUplinkSTA(t, displaced), "wwan", "device", "radio1")
}
