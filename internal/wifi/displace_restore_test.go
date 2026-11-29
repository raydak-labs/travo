package wifi

import (
	"slices"
	"testing"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/facts"
)

func TestHasDisplacedMark(t *testing.T) {
	base, _ := displacedAPFixture(t)
	for _, tc := range []struct {
		name     string
		wireless []device.Section
		want     bool
	}{
		{"unmarked", base, false},
		{"marked", withOption(base, "default_radio0", "travo_displaced", "1"), true},
		{"any value counts", withOption(base, "default_radio0", "travo_displaced", "0"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasDisplacedMark(sectionNamed(t, tc.wireless, "default_radio0")); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIsDisplacedAP(t *testing.T) {
	base, _ := displacedAPFixture(t)
	marked := withOption(base, "default_radio0", "travo_displaced", "1")
	for _, tc := range []struct {
		name     string
		wireless []device.Section
		section  string
		want     bool
	}{
		{"disabled and marked", marked, "default_radio0", true},
		{"operator-disabled, no mark", base, "default_radio0", false},
		{"mark other than 1", withOption(base, "default_radio0", "travo_displaced", "0"), "default_radio0", false},
		{"marked but enabled", withOption(withOption(base, "default_radio1", "travo_displaced", "1"), "default_radio1", "disabled", "0"), "default_radio1", false},
		{"marked STA is no AP", withOption(withOption(base, "sta0", "travo_displaced", "1"), "sta0", "disabled", "1"), "sta0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isDisplacedAP(sectionNamed(t, tc.wireless, tc.section)); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHasForeignSTA(t *testing.T) {
	base, _ := displacedAPFixture(t)
	for _, tc := range []struct {
		name     string
		wireless []device.Section
		radio    string
		want     bool
	}{
		{"managed uplink STA is not foreign", base, "radio0", false},
		{"enabled foreign STA", withForeignSTA(base, "radio0", "0"), "radio0", true},
		{"foreign STA on another radio", withForeignSTA(base, "radio0", "0"), "radio1", false},
		{"disabled foreign STA", withForeignSTA(base, "radio0", "1"), "radio0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasForeignSTA(tc.wireless, tc.radio); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCanRestoreDisplacedAP(t *testing.T) {
	base, radios := displacedAPFixture(t)
	marked := withOption(base, "default_radio0", "travo_displaced", "1")
	radio0LiveOff := slices.Clone(radios)
	radio0LiveOff[0].Disabled = true
	for _, tc := range []struct {
		name     string
		radios   []facts.Radio
		wireless []device.Section
		want     bool
	}{
		// The managed uplink STA still holds radio0: the caller disables or moves it in the same transaction.
		{"displaced AP beside the managed uplink STA", radios, marked, true},
		{"operator-disabled AP", radios, base, false},
		{"radio disabled in UCI", radios, withOption(marked, "radio0", "disabled", "1"), false},
		{"radio disabled live", radio0LiveOff, marked, false},
		{"radio missing live", radios[1:], marked, false},
		{"enabled foreign STA on the radio", radios, withForeignSTA(marked, "radio0", "0"), false},
		{"disabled foreign STA on the radio", radios, withForeignSTA(marked, "radio0", "1"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := canRestoreDisplacedAP(tc.radios, tc.wireless, sectionNamed(t, tc.wireless, "default_radio0")); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRestoreAPWrites(t *testing.T) {
	want := []uciWrite{
		{"set", "wireless", "default_radio0", "disabled", "0"},
		{"delete", "wireless", "default_radio0", "travo_displaced", ""},
	}
	if got := restoreAPWrites("default_radio0"); !slices.Equal(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// displacedAPFixture is the verbatim capture where the uplink STA (wifinet3) holds radio0
// and default_radio0 is off with its twin up on radio1, plus the live radios of the
// verbatim connected capture.
func displacedAPFixture(t *testing.T) ([]device.Section, []facts.Radio) {
	t.Helper()
	radios, err := facts.ParseWirelessRadios(fixture(t, "wifi-scan/connected/wireless-status.json"))
	if err != nil {
		t.Fatal(err)
	}
	return configFixture(t, "wireless", "uci-show-wireless.txt"), radios
}

// withForeignSTA adds a STA on radio that is not the managed uplink (network other than wwan).
func withForeignSTA(in []device.Section, radio, disabled string) []device.Section {
	return append(cloneSections(in), device.Section{
		Name: "foreign", Type: "wifi-iface",
		Options: map[string]string{"device": radio, "mode": "sta", "network": "trm_wwan", "ssid": "Other", "disabled": disabled},
	})
}

func sectionNamed(t *testing.T, wireless []device.Section, name string) device.Section {
	t.Helper()
	at := slices.IndexFunc(wireless, func(s device.Section) bool { return s.Name == name })
	if at < 0 {
		t.Fatalf("no section %s", name)
	}
	return wireless[at]
}
