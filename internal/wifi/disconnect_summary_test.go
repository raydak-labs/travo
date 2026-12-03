package wifi

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/facts"
	"github.com/raydak-labs/travo/internal/device/mock"
)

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
		{"STA bound to wwan by a list", listBound, status, 1, []string{"wwan"}},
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
			summary, err := New(t.Context(), u, nil).WithJoin(JoinDeps{UCI: d}).Summary(t.Context())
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
