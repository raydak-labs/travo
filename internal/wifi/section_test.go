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

func TestListOptionsAcrossWiFiSeams(t *testing.T) {
	radios := []facts.Radio{
		{Name: "radio0", Band: "2g"},
		{Name: "radio1", Band: "5g"},
	}

	t.Run("list device AP blocks pickRadio and reconciles", func(t *testing.T) {
		wireless := []device.Section{
			{Name: "radio0", Type: "wifi-device", Options: map[string]string{"band": "2g"}},
			{Name: "radio1", Type: "wifi-device", Options: map[string]string{"band": "5g"}},
			{Name: "ap0", Type: "wifi-iface", Options: map[string]string{"mode": "ap", "ssid": "Home"}, Lists: map[string][]string{"device": {"radio0"}, "network": {"lan"}}},
		}
		if got := pickRadio(radios, []string{"2g"}, wireless); got != "" {
			t.Fatalf("pickRadio(2g) = %q, want empty (radio0 holds list-device AP)", got)
		}
		sta, target, moved := reconcileRadio(radios, []string{"2g"}, wireless)
		if sta != "radio0" || target != "radio1" || !slices.Equal(moved, []string{"ap0"}) {
			t.Fatalf("reconcileRadio = (%q, %q, %v), want (radio0, radio1, [ap0])", sta, target, moved)
		}
	})

	t.Run("list network STA seen as uplink by MAC, planAP, disconnect, and displace", func(t *testing.T) {
		wireless := []device.Section{
			{Name: "radio0", Type: "wifi-device", Options: map[string]string{"band": "2g"}},
			{Name: "radio1", Type: "wifi-device", Options: map[string]string{"band": "5g"}},
			{Name: "wwan", Type: "wifi-iface", Options: map[string]string{"mode": "sta"}, Lists: map[string][]string{"device": {"radio0"}, "network": {"wwan"}}},
			{Name: "ap0", Type: "wifi-iface", Options: map[string]string{"mode": "ap", "ssid": "Home", "disabled": "1", displacedOption: "1"}, Lists: map[string][]string{"device": {"radio0"}, "network": {"lan"}}},
			{Name: "ap1", Type: "wifi-iface", Options: map[string]string{"mode": "ap", "ssid": "Home"}, Lists: map[string][]string{"device": {"radio1"}, "network": {"lan"}}},
		}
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
		if _, _, _, err := planAP(wireless, APRequest{Section: "ap0", SSID: "Home", Enabled: true}); !errors.Is(err, ErrRadioInUse) {
			t.Fatalf("planAP enabling AP on list-device STA radio = %v, want ErrRadioInUse", err)
		}
		writes, disabledSTAs, expect, err := planDisconnect(wireless, radios)
		if err != nil {
			t.Fatalf("planDisconnect error: %v", err)
		}
		if !slices.Equal(disabledSTAs, []string{"wwan"}) {
			t.Fatalf("disabledSTAs = %v, want [wwan]", disabledSTAs)
		}
		if !slices.ContainsFunc(expect, func(e apExpectation) bool { return e.section == "ap0" && e.enabled }) {
			t.Fatalf("planDisconnect did not restore list-device displaced ap0: writes=%v expect=%v", writes, expect)
		}
		plan := displaceRadio(radios, []string{"5g"}, wireless, lockout.Caller{Method: lockout.Ethernet})
		if plan.radio != "radio1" || !slices.Equal(plan.disabled, []string{"ap1"}) {
			t.Fatalf("displaceRadio(5g) = %+v, want radio1 disabling ap1 (twin ap0 restores on vacated radio0)", plan)
		}
		restored, _ := vacatedRestore(radios, wireless, "radio1", nil)
		if !slices.Equal(restored, []string{"ap0"}) {
			t.Fatalf("vacatedRestore = %v, want [ap0]", restored)
		}
	})

	t.Run("list device AP seen by planSetup and planGuest", func(t *testing.T) {
		wireless := []device.Section{
			{Name: "radio0", Type: "wifi-device", Options: map[string]string{"band": "2g", "disabled": "1"}},
			{Name: "radio1", Type: "wifi-device", Options: map[string]string{"band": "5g"}},
			{Name: "wwan", Type: "wifi-iface", Options: map[string]string{"mode": "sta"}, Lists: map[string][]string{"device": {"radio1"}, "network": {"wwan"}}},
			{Name: "ap0", Type: "wifi-iface", Options: map[string]string{"mode": "ap", "disabled": "1"}, Lists: map[string][]string{"device": {"radio0"}, "network": {"lan"}}},
			{Name: "guest", Type: "wifi-iface", Options: map[string]string{"mode": "ap", "ssid": "Guest", "disabled": "0"}, Lists: map[string][]string{"device": {"radio0"}, "network": {"guest"}}},
		}
		writes, expect, err := planSetup(wireless, SetupRequest{SSID: "Travo", Key: "password123"})
		if err != nil {
			t.Fatalf("planSetup error: %v", err)
		}
		if !slices.Contains(writes, uciWrite{"set", "wireless", "radio0", "disabled", "0"}) {
			t.Fatalf("planSetup did not enable list-device radio0: %v", writes)
		}
		if !slices.ContainsFunc(expect, func(e apExpectation) bool { return e.section == "guest" && e.enabled }) {
			t.Fatalf("planSetup did not expect enabled list-device guest AP on enabled radio0: %v", expect)
		}
		// Guest on list device radio0 keeps radio0 when Radio is omitted.
		c := guestConfigs{wireless: wireless}
		gWrites, _, _, err := planGuest(c, nil, GuestRequest{SSID: "Guest", Key: "password123", Enabled: true})
		if err != nil {
			t.Fatalf("planGuest error: %v", err)
		}
		if !slices.Contains(gWrites, uciWrite{"set", "wireless", "guest", "device", "radio0"}) {
			t.Fatalf("planGuest did not keep radio0 as scalar write: %v", gWrites)
		}
	})
}
