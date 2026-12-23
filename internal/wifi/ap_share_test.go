package wifi

import (
	"errors"
	"testing"

	"github.com/raydak-labs/travo/internal/device"
)

func TestShareAP(t *testing.T) {
	captured := configFixture(t, "wireless", "uci-show-wireless.txt")
	const ap = "default_radio1"
	for name, tc := range map[string]struct {
		wireless []device.Section
		section  string
		want     APShare
		err      error
	}{
		"captured AP":   {captured, ap, APShare{SSID: "TravelAP", Key: "REDACTED"}, nil},
		"named cipher":  {withOption(captured, ap, "encryption", "sae-mixed+ccmp"), ap, APShare{SSID: "TravelAP", Key: "REDACTED"}, nil},
		"hidden":        {withOption(captured, ap, "hidden", "1"), ap, APShare{SSID: "TravelAP", Key: "REDACTED", Hidden: true}, nil},
		"open":          {withOption(captured, ap, "encryption", "none"), ap, APShare{SSID: "TravelAP"}, nil},
		"enterprise":    {withOption(captured, ap, "encryption", "wpa2"), ap, APShare{}, ErrNoSharedKey},
		"key missing":   {withOption(captured, ap, "key", ""), ap, APShare{}, ErrNoSharedKey},
		"uplink's key":  {captured, "wifinet3", APShare{}, ErrAPNotFound},
		"radio section": {captured, "radio1", APShare{}, ErrAPNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			s := &Service{join: &JoinDeps{UCI: showUCI{sections: tc.wireless}}}
			if got, err := s.ShareAP(t.Context(), tc.section); got != tc.want || !errors.Is(err, tc.err) {
				t.Fatalf("got %+v, %v", got, err)
			}
		})
	}
	broken := &Service{join: &JoinDeps{UCI: showUCI{err: errors.New("uci")}}}
	for _, s := range []*Service{{}, broken} {
		if _, err := s.ShareAP(t.Context(), ap); !errors.Is(err, ErrUnavailable) {
			t.Fatal(err)
		}
	}
}
