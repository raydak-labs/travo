package wifi

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateJoinRequestMatchesJoin(t *testing.T) {
	got, err := ValidateJoinRequest(JoinRequest{SSID: "Test", BSSID: "02:AB:00:00:00:01", Security: SecurityWPA2, Key: "example-only"})
	if err != nil || got.BSSID != "02:ab:00:00:00:01" || got.Key != "example-only" {
		t.Fatal(got, err)
	}
	service := New(t.Context(), &fakeUbus{}, nil)
	for _, req := range []JoinRequest{
		{Security: SecurityOpen},
		{SSID: strings.Repeat("ü", 17), Security: SecurityOpen},
		{SSID: "Test", BSSID: "wrong", Security: SecurityOpen},
		{SSID: "Test", Security: SecurityWPA2},
		{SSID: "Test", Security: SecurityWPA2, Key: "seven77"},
		{SSID: "Test", Security: SecurityWPA2, Key: strings.Repeat("x", 64)},
		{SSID: "Test", Security: SecurityWPA3},
		{SSID: "Test", Security: SecurityWPA3, Key: "seven77"},
		{SSID: "Test", Security: SecurityOpen, Key: "secret"},
		{SSID: "Test", Security: SecurityOther},
		{SSID: "Test", Security: "wep"},
	} {
		_, shared := ValidateJoinRequest(req)
		_, joined := service.Join(t.Context(), req)
		// ValidationError is comparable, so errors.Is also checks the code.
		if shared == nil || !errors.Is(joined, shared) {
			t.Fatalf("%#v: shared %v, join %v", req, shared, joined)
		}
	}
}
