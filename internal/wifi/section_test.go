package wifi

import (
	"errors"
	"slices"
	"testing"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/facts"
	"github.com/raydak-labs/travo/internal/lockout"
)

func TestSectionNetworks(t *testing.T) {
	tests := []struct {
		name    string
		section device.Section
		want    []string
	}{
		{
			name:    "empty",
			section: device.Section{Type: "wifi-iface"},
		},
		{
			name:    "scalar",
			section: device.Section{Type: "wifi-iface", Options: map[string]string{"network": "wwan"}},
			want:    []string{"wwan"},
		},
		{
			name:    "scalar space-separated",
			section: device.Section{Type: "wifi-iface", Options: map[string]string{"network": "lan wwan"}},
			want:    []string{"lan", "wwan"},
		},
		{
			name:    "list",
			section: device.Section{Type: "wifi-iface", Lists: map[string][]string{"network": {"wwan"}}},
			want:    []string{"wwan"},
		},
		{
			name:    "list multiple",
			section: device.Section{Type: "wifi-iface", Lists: map[string][]string{"network": {"guest", "wwan"}}},
			want:    []string{"guest", "wwan"},
		},
		{
			name: "both scalar and list",
			section: device.Section{
				Type:    "wifi-iface",
				Options: map[string]string{"network": "lan"},
				Lists:   map[string][]string{"network": {"wwan"}},
			},
			want: []string{"lan", "wwan"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := sectionNetworks(tc.section)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("sectionNetworks() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSectionDevices(t *testing.T) {
	tests := []struct {
		name      string
		section   device.Section
		wantAll   []string
		wantFirst string
		checkOn   string
		wantOn    bool
	}{
		{
			name:      "empty",
			section:   device.Section{Type: "wifi-iface"},
			wantFirst: "",
			checkOn:   "radio0",
			wantOn:    false,
		},
		{
			name:      "scalar",
			section:   device.Section{Type: "wifi-iface", Options: map[string]string{"device": "radio0"}},
			wantAll:   []string{"radio0"},
			wantFirst: "radio0",
			checkOn:   "radio0",
			wantOn:    true,
		},
		{
			name:      "scalar space-separated",
			section:   device.Section{Type: "wifi-iface", Options: map[string]string{"device": "radio0 radio1"}},
			wantAll:   []string{"radio0", "radio1"},
			wantFirst: "radio0",
			checkOn:   "radio1",
			wantOn:    true,
		},
		{
			name:      "list",
			section:   device.Section{Type: "wifi-iface", Lists: map[string][]string{"device": {"radio1"}}},
			wantAll:   []string{"radio1"},
			wantFirst: "radio1",
			checkOn:   "radio1",
			wantOn:    true,
		},
		{
			name:      "list multiple",
			section:   device.Section{Type: "wifi-iface", Lists: map[string][]string{"device": {"radio0", "radio1"}}},
			wantAll:   []string{"radio0", "radio1"},
			wantFirst: "radio0",
			checkOn:   "radio1",
			wantOn:    true,
		},
		{
			name: "both scalar and list",
			section: device.Section{
				Type:    "wifi-iface",
				Options: map[string]string{"device": "radio0"},
				Lists:   map[string][]string{"device": {"radio1"}},
			},
			wantAll:   []string{"radio0", "radio1"},
			wantFirst: "radio0",
			checkOn:   "radio1",
			wantOn:    true,
		},
		{
			name:      "empty radio target never matches",
			section:   device.Section{Type: "wifi-iface", Lists: map[string][]string{"device": {""}}},
			wantAll:   []string{""},
			wantFirst: "",
			checkOn:   "",
			wantOn:    false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := sectionDevices(tc.section); !slices.Equal(got, tc.wantAll) {
				t.Errorf("sectionDevices() = %v, want %v", got, tc.wantAll)
			}
			if got := sectionDevice(tc.section); got != tc.wantFirst {
				t.Errorf("sectionDevice() = %q, want %q", got, tc.wantFirst)
			}
			if got := sectionOnRadio(tc.section, tc.checkOn); got != tc.wantOn {
				t.Errorf("sectionOnRadio(%q) = %v, want %v", tc.checkOn, got, tc.wantOn)
			}
		})
	}
}

func TestIsUplinkSTA(t *testing.T) {
	tests := []struct {
		name    string
		section device.Section
		want    bool
	}{
		{
			name:    "scalar wwan",
			section: device.Section{Type: "wifi-iface", Options: map[string]string{"mode": "sta", "network": "wwan"}},
			want:    true,
		},
		{
			name:    "list wwan",
			section: device.Section{Type: "wifi-iface", Options: map[string]string{"mode": "sta"}, Lists: map[string][]string{"network": {"wwan"}}},
			want:    true,
		},
		{
			name: "both scalar and list with wwan in list",
			section: device.Section{
				Type:    "wifi-iface",
				Options: map[string]string{"mode": "sta", "network": "other"},
				Lists:   map[string][]string{"network": {"wwan"}},
			},
			want: true,
		},
		{
			name: "both scalar and list with wwan in scalar",
			section: device.Section{
				Type:    "wifi-iface",
				Options: map[string]string{"mode": "sta", "network": "wwan"},
				Lists:   map[string][]string{"network": {"other"}},
			},
			want: true,
		},
		{
			name:    "foreign sta list",
			section: device.Section{Type: "wifi-iface", Options: map[string]string{"mode": "sta"}, Lists: map[string][]string{"network": {"other"}}},
			want:    false,
		},
		{
			name:    "ap on wwan list is not sta",
			section: device.Section{Type: "wifi-iface", Options: map[string]string{"mode": "ap"}, Lists: map[string][]string{"network": {"wwan"}}},
			want:    false,
		},
		{
			name:    "wifi-device is not sta",
			section: device.Section{Type: "wifi-device", Options: map[string]string{"mode": "sta", "network": "wwan"}},
			want:    false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isUplinkSTA(tc.section); got != tc.want {
				t.Fatalf("isUplinkSTA() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAllRadiosDisabled(t *testing.T) {
	wireless := []device.Section{
		{Name: "radio0", Type: "wifi-device", Options: map[string]string{"disabled": "1"}},
		{Name: "radio1", Type: "wifi-device", Options: map[string]string{"disabled": "0"}},
		{Name: "radio2", Type: "wifi-device", Options: map[string]string{"disabled": "1"}},
	}
	tests := []struct {
		name    string
		section device.Section
		want    bool
	}{
		{
			name:    "empty device",
			section: device.Section{Type: "wifi-iface"},
			want:    false,
		},
		{
			name:    "scalar disabled radio",
			section: device.Section{Type: "wifi-iface", Options: map[string]string{"device": "radio0"}},
			want:    true,
		},
		{
			name:    "scalar enabled radio",
			section: device.Section{Type: "wifi-iface", Options: map[string]string{"device": "radio1"}},
			want:    false,
		},
		{
			name:    "list disabled radio",
			section: device.Section{Type: "wifi-iface", Lists: map[string][]string{"device": {"radio0"}}},
			want:    true,
		},
		{
			name:    "list mixed enabled and disabled",
			section: device.Section{Type: "wifi-iface", Lists: map[string][]string{"device": {"radio0", "radio1"}}},
			want:    false,
		},
		{
			name:    "both scalar and list all disabled",
			section: device.Section{Type: "wifi-iface", Options: map[string]string{"device": "radio0"}, Lists: map[string][]string{"device": {"radio2"}}},
			want:    true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := allRadiosDisabled(wireless, tc.section); got != tc.want {
				t.Fatalf("allRadiosDisabled() = %v, want %v", got, tc.want)
			}
		})
	}
}

// asListOptions moves every wifi-iface's scalar device and network options into Lists.
func asListOptions(in []device.Section) []device.Section {
	out := cloneSections(in)
	for i := range out {
		if out[i].Type != "wifi-iface" {
			continue
		}
		if out[i].Lists == nil {
			out[i].Lists = map[string][]string{}
		}
		for _, key := range []string{"device", "network"} {
			if val, ok := out[i].Options[key]; ok {
				out[i].Lists[key] = append(out[i].Lists[key], val)
				delete(out[i].Options, key)
			}
		}
	}
	return out
}

func TestHasTwinAPMultiDevice(t *testing.T) {
	t.Run("enabled twin also bound to displaced radio does not count", func(t *testing.T) {
		wireless, radios := reconcileFixture(t, "wifi-scan/no-sta/")
		wireless = withOption(wireless, "default_radio0", "ssid", "TravelAP")
		wireless = withOption(wireless, "default_radio0", "disabled", "0")
		wireless = asListOptions(wireless)
		for i := range wireless {
			if wireless[i].Name == "default_radio0" {
				wireless[i].Lists["device"] = []string{"radio1", "radio0"}
			}
		}
		var ap device.Section
		for _, s := range wireless {
			if s.Name == "default_radio1" {
				ap = s
			}
		}
		if hasTwinAP(radios, wireless, "radio1", ap, nil) {
			t.Fatal("hasTwinAP = true, want false when twin is also bound to the displaced radio")
		}
	})

	t.Run("displaced multi-radio twin blocked by takenRoles on another bound radio agrees with vacatedRestore", func(t *testing.T) {
		wireless, radios := reconcileFixture(t, "wifi-scan/connected/")
		radios = append(radios, facts.Radio{Name: "radio2", Band: "6g"})
		wireless = append(wireless, device.Section{Name: "radio2", Type: "wifi-device", Options: map[string]string{"band": "6g", "disabled": "0"}})
		wireless = withOption(wireless, "default_radio0", "ssid", "TravelAP")
		wireless = withOption(wireless, "default_radio0", displacedOption, "1")
		wireless = asListOptions(wireless)
		for i := range wireless {
			if wireless[i].Name == "default_radio0" {
				wireless[i].Lists["device"] = []string{"radio0", "radio2"}
			}
		}
		var ap device.Section
		for _, s := range wireless {
			if s.Name == "default_radio1" {
				ap = s
			}
		}
		taken := map[string][2]bool{"radio2": {true, false}}
		restored, _ := vacatedRestore(radios, wireless, "radio1", taken)
		if slices.Contains(restored, "default_radio0") {
			t.Fatalf("vacatedRestore restored default_radio0 despite takenRoles on radio2: %v", restored)
		}
		if hasTwinAP(radios, wireless, "radio1", ap, taken) {
			t.Fatal("hasTwinAP = true, want false to match vacatedRestore when takenRoles blocks another bound radio")
		}
	})
}

func TestListOptionsAcrossWiFiSeams(t *testing.T) {
	t.Run("list device AP blocks pickRadio and reconciles", func(t *testing.T) {
		wireless, radios := reconcileFixture(t, "wifi-scan/no-sta/")
		wireless = asListOptions(wireless)
		if got := pickRadio(radios, []string{"2g"}, wireless); got != "" {
			t.Fatalf("pickRadio(2g) = %q, want empty (radio1 holds list-device AP)", got)
		}
		sta, target, moved := reconcileRadio(radios, []string{"2g"}, wireless)
		if sta != "radio1" || target != "radio0" || !slices.Equal(moved, []string{"default_radio1"}) {
			t.Fatalf("reconcileRadio = (%q, %q, %v), want (radio1, radio0, [default_radio1])", sta, target, moved)
		}
	})

	t.Run("list network STA seen as uplink by MAC, planAP, disconnect, and displace", func(t *testing.T) {
		wireless, radios := reconcileFixture(t, "wifi-scan/connected/")
		wireless = withOption(wireless, "default_radio0", "ssid", "TravelAP")
		wireless = withOption(wireless, "default_radio0", displacedOption, "1")
		wireless = asListOptions(wireless)

		sta, ok := enabledUplink(wireless)
		if !ok || sta.Name != "wwan" {
			t.Fatalf("enabledUplink = (%q, %v), want (wwan, true)", sta.Name, ok)
		}
		if !radioHasSTA(wireless, "radio0") {
			t.Fatal("radioHasSTA(radio0) = false, want true")
		}
		if hasForeignSTA(wireless, "radio0") {
			t.Fatal("hasForeignSTA(radio0) = true, want false (list network wwan is managed uplink)")
		}
		if !hostsUplinkSTA(wireless, "radio0") {
			t.Fatal("hostsUplinkSTA(radio0) = false, want true")
		}
		if !movesUplinkSTA(wireless, "radio1") || movesUplinkSTA(wireless, "radio0") {
			t.Fatal("movesUplinkSTA mismatch for list-device uplink STA")
		}
		if _, _, _, err := planAP(wireless, APRequest{Section: "default_radio0", SSID: "TravelAP", Enabled: true}); !errors.Is(err, ErrRadioInUse) {
			t.Fatalf("planAP enabling AP on list-device STA radio = %v, want ErrRadioInUse", err)
		}
		writes, disabledSTAs, expect, err := planDisconnect(wireless, radios)
		if err != nil {
			t.Fatalf("planDisconnect error: %v", err)
		}
		if !slices.Equal(disabledSTAs, []string{"wwan"}) {
			t.Fatalf("disabledSTAs = %v, want [wwan]", disabledSTAs)
		}
		if !slices.ContainsFunc(expect, func(e apExpectation) bool { return e.section == "default_radio0" && e.enabled }) {
			t.Fatalf("planDisconnect did not restore list-device displaced default_radio0: writes=%v expect=%v", writes, expect)
		}
		plan := displaceRadio(radios, []string{"2g"}, wireless, lockout.Caller{Method: lockout.Ethernet})
		if plan.radio != "radio1" || !slices.Equal(plan.disabled, []string{"default_radio1"}) {
			t.Fatalf("displaceRadio(2g) = %+v, want radio1 disabling default_radio1 (twin default_radio0 restores on vacated radio0)", plan)
		}
		restored, _ := vacatedRestore(radios, wireless, "radio1", nil)
		if !slices.Equal(restored, []string{"default_radio0"}) {
			t.Fatalf("vacatedRestore = %v, want [default_radio0]", restored)
		}
	})

	t.Run("list device AP seen by planSetup and planGuest", func(t *testing.T) {
		wireless := configFixture(t, "wireless", "wifi-scan/connected/uci-show-wireless.txt")
		wireless = withOption(wireless, "radio1", "disabled", "1")
		wireless = withOption(wireless, "default_radio1", "disabled", "1")
		wireless = append(wireless, device.Section{
			Name:    "guest",
			Type:    "wifi-iface",
			Options: map[string]string{"mode": "ap", "ssid": "Guest", "disabled": "0", "device": "radio1", "network": "guest"},
		})
		wireless = asListOptions(wireless)

		writes, expect, err := planSetup(wireless, SetupRequest{SSID: "Travo", Key: "password123"})
		if err != nil {
			t.Fatalf("planSetup error: %v", err)
		}
		if !slices.Contains(writes, uciWrite{"set", "wireless", "radio1", "disabled", "0"}) {
			t.Fatalf("planSetup did not enable list-device radio1: %v", writes)
		}
		if !slices.ContainsFunc(expect, func(e apExpectation) bool { return e.section == "guest" && e.enabled }) {
			t.Fatalf("planSetup did not expect enabled list-device guest AP on enabled radio1: %v", expect)
		}
		// Guest on list device radio1 keeps radio1 when Radio is omitted.
		c := guestConfigs{wireless: wireless}
		gWrites, _, _, err := planGuest(c, nil, GuestRequest{SSID: "Guest", Key: "password123", Enabled: true})
		if err != nil {
			t.Fatalf("planGuest error: %v", err)
		}
		if !slices.Contains(gWrites, uciWrite{"set", "wireless", "guest", "device", "radio1"}) {
			t.Fatalf("planGuest did not keep radio1 as scalar write: %v", gWrites)
		}
	})
}
