package wifi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/mock"
)

const fixtureRoot = "../../testdata/device/axt1800-25.12.6"

var errInjected = errors.New("injected")

type ubusKey struct {
	object, method, name string
}

type fakeUbus struct {
	replies  map[ubusKey]json.RawMessage
	failures map[ubusKey]error
	calls    []ubusKey
}

func (f *fakeUbus) Call(_ context.Context, object, method string, args any) (json.RawMessage, error) {
	key := ubusKey{object: object, method: method}
	if args != nil {
		fields, ok := args.(map[string]string)
		if !ok {
			return nil, fmt.Errorf("unexpected args %#v", args)
		}
		key.name = fields["name"]
		if key.name == "" {
			key.name = fields["device"]
		}
	}
	f.calls = append(f.calls, key)
	if err := f.failures[key]; err != nil {
		return nil, err
	}
	if reply, ok := f.replies[key]; ok {
		return reply, nil
	}
	return nil, device.ErrNotFound
}

func fixture(t *testing.T, name string) json.RawMessage {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixtureRoot, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mutatedFixture(t *testing.T, name string, mutate func(map[string]any)) json.RawMessage {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(fixture(t, name), &payload); err != nil {
		t.Fatal(err)
	}
	mutate(payload)
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func summaryUbus(t *testing.T, wireless string) *fakeUbus {
	t.Helper()
	return &fakeUbus{replies: map[ubusKey]json.RawMessage{
		{object: "network.wireless", method: "status"}:                  fixture(t, wireless),
		{object: "network.device", method: "status", name: "phy0-sta0"}: fixture(t, "wifi-scan/connected/device-status-phy0-sta0.json"),
		{object: "network.device", method: "status", name: "phy1-ap0"}:  fixture(t, "wifi-scan/connected/device-status-phy1-ap0.json"),
	}}
}

//go:fix inline

func TestSummaryConnected(t *testing.T) {
	u := summaryUbus(t, "wifi-scan/connected/wireless-status.json")
	d := mock.New()
	seedWirelessSections(t, d, configFixture(t, "wireless", "wifi-scan/connected/uci-show-wireless.txt"))
	got, err := New(t.Context(), u, nil).WithJoin(JoinDeps{UCI: d}).Summary(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := Summary{
		Radios: []RadioInfo{{Name: "radio0", Band: "5g", Up: true}, {Name: "radio1", Band: "2g", Up: true}},
		STAs:   []STA{{Section: "wwan", Radio: "radio0", SSID: "HomeUplink", Security: "wpa2", Ifname: "phy0-sta0", Uplink: true, Associated: new(true)}},
		APs:    []AP{{Section: "default_radio1", Radio: "radio1", SSID: "TravelAP", Ifname: "phy1-ap0", Up: new(true)}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
	wantCalls := []ubusKey{
		{object: "network.wireless", method: "status"},
		{object: "network.device", method: "status", name: "phy0-sta0"},
		{object: "network.device", method: "status", name: "phy1-ap0"},
	}
	if !reflect.DeepEqual(u.calls, wantCalls) {
		t.Fatalf("read calls %v, want %v", u.calls, wantCalls)
	}
}

func TestSummaryWithoutSTAKeepsInterfaceLessRadio(t *testing.T) {
	u := summaryUbus(t, "wifi-scan/no-sta/wireless-status.json")
	got, err := New(t.Context(), u, nil).Summary(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Radios) != 2 || got.Radios[0].Name != "radio0" {
		t.Fatalf("radios: %+v", got.Radios)
	}
	if got.STAs == nil || len(got.STAs) != 0 {
		t.Fatalf("STAs must be []: %#v", got.STAs)
	}
	if len(got.APs) != 1 || got.APs[0].Up == nil || !*got.APs[0].Up {
		t.Fatalf("AP: %+v", got.APs)
	}
}

func TestSummaryInterfaceFailuresAreIndependent(t *testing.T) {
	u := summaryUbus(t, "wifi-scan/connected/wireless-status.json")
	u.replies[ubusKey{object: "network.device", method: "status", name: "phy0-sta0"}] = fixture(t, "wwan-down/device-status-phy0-sta0-disconnected.json")
	u.failures = map[ubusKey]error{{object: "network.device", method: "status", name: "phy1-ap0"}: errInjected}
	got, err := New(t.Context(), u, nil).Summary(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.STAs) != 1 || got.STAs[0].Associated == nil || *got.STAs[0].Associated {
		t.Fatalf("STA: %+v", got.STAs)
	}
	if len(got.APs) != 1 || got.APs[0].Up != nil {
		t.Fatalf("AP read failure must be null, not down or absent: %+v", got.APs)
	}
}

func TestSummaryUnavailable(t *testing.T) {
	for _, tc := range []struct {
		name    string
		failure error
		reply   json.RawMessage
	}{
		{name: "call", failure: errInjected},
		{name: "payload", reply: json.RawMessage("not JSON")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key := ubusKey{object: "network.wireless", method: "status"}
			u := &fakeUbus{replies: map[ubusKey]json.RawMessage{key: tc.reply}, failures: map[ubusKey]error{key: tc.failure}}
			_, err := New(t.Context(), u, nil).Summary(t.Context())
			if !errors.Is(err, ErrUnavailable) {
				t.Fatalf("%v", err)
			}
		})
	}
}

// A listed STA's uplink flag comes from the UCI wireless config (staged changes included):
// unreadable, the STA cannot be classified. Without a listed STA there is nothing to
// classify, and without the UCI port nothing is offered.
func TestSummaryUplinkNeedsTheWirelessConfig(t *testing.T) {
	for _, tc := range []struct {
		name, status string
		uciPort      bool
		wantShows    int
		wantErr      error
		wantSTAs     []STA
	}{
		{name: "listed STA, config unreadable", status: "wifi-scan/connected/wireless-status.json", uciPort: true, wantShows: 1, wantErr: ErrUnavailable},
		{name: "no listed STA, config unreadable", status: "wifi-scan/no-sta/wireless-status.json", uciPort: true, wantSTAs: []STA{}},
		{name: "listed STA, no UCI port", status: "wifi-scan/connected/wireless-status.json",
			wantSTAs: []STA{{Section: "wwan", Radio: "radio0", SSID: "HomeUplink", Security: "wpa2", Ifname: "phy0-sta0", Associated: new(true)}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deps := JoinDeps{}
			uci := &failingShow{Device: mock.New()}
			if tc.uciPort {
				deps.UCI = uci
			}
			got, err := New(t.Context(), summaryUbus(t, tc.status), nil).WithJoin(deps).Summary(t.Context())
			if !errors.Is(err, tc.wantErr) || uci.shows != tc.wantShows {
				t.Fatalf("err %v after %d wireless reads, want %v after %d", err, uci.shows, tc.wantErr, tc.wantShows)
			}
			if err == nil && !reflect.DeepEqual(got.STAs, tc.wantSTAs) {
				t.Fatalf("STAs %+v, want %+v", got.STAs, tc.wantSTAs)
			}
		})
	}
}

// failingShow counts its wireless config reads, each of which fails.
type failingShow struct {
	*mock.Device
	shows int
}

func (f *failingShow) Show(context.Context, string) ([]device.Section, error) {
	f.shows++
	return nil, errInjected
}

func TestConfiguredSecurityUsesTheScanLabels(t *testing.T) {
	for encryption, want := range map[string]string{
		"": "open", "none": "open",
		"psk2": "wpa2", "psk2+ccmp": "wpa2", "psk-mixed+tkip+ccmp": "wpa2",
		"sae-mixed": "wpa2_wpa3", "sae": "wpa3",
		"psk3-mixed": "wpa2_wpa3", "sae-compat": "wpa2_wpa3", "psk3+ccmp": "wpa3",
		"psk": "other", "wpa2": "other", "owe": "other",
	} {
		if got := configuredSecurity(encryption); got != want {
			t.Errorf("%q: %s, want %s", encryption, got, want)
		}
	}
}
