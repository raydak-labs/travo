package mock

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/raydak-labs/travo/internal/device"
)

func TestScanWirelessUsesExactName(t *testing.T) {
	d := New()
	d.SetScanReply("radio0", json.RawMessage(`{"results":[]}`))
	if _, err := d.ScanWireless(t.Context(), "radio0"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"phy0", "phy1-ap0", "unknown"} {
		if _, err := d.ScanWireless(t.Context(), name); !errors.Is(err, device.ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
