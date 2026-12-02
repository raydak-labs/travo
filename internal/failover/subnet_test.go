package failover

import (
	"errors"
	"os"
	"testing"
)

// Live on the AXT1800: wan (cable) and wwan (WiFi) to one home router, both 10.0.1.0/24.
// With wan dropped, wwan's tracking went offline too and the policy had no member left.
func TestEnableRefusesUplinksInOneSubnet(t *testing.T) {
	r := newRig(t, true)
	for _, u := range []string{"wan", "wwan", "usbtether"} {
		r.d.SetUbusReply("network.interface."+u, "status", []byte(deviceCapture(t, "interface-"+u+"-status-failover.json")))
	}
	if _, err := r.s.Enable(t.Context(), []string{"wan", "usbtether", "wwan"}); !errors.Is(err, ErrSameSubnet) || err.Error() != ErrSameSubnet.Error()+": wan and wwan" {
		t.Fatalf("wan+wwan: %v", err)
	}
	if len(r.d.ServiceActions) != 0 || r.txns.probeErr != nil {
		t.Fatalf("refusal acted: %v", r.d.ServiceActions)
	}
	if _, err := r.s.Enable(t.Context(), []string{"wan", "usbtether"}); err != nil {
		t.Fatalf("wan+usbtether: %v", err)
	}
}

func TestSharedMetric(t *testing.T) {
	for _, tc := range []struct {
		name    string
		uplinks []string
		metrics map[string]int
		wantA   string
		wantB   string
		wantOK  bool
	}{
		{"wan 0 + wwan 0 refused", []string{"wan", "wwan"}, map[string]int{"wan": 0, "wwan": 0}, "wan", "wwan", true},
		{"wan 0 + wwan 20 allowed", []string{"wan", "wwan"}, map[string]int{"wan": 0, "wwan": 20}, "", "", false},
		{"wwan 20 + usbtether 10 allowed", []string{"wwan", "usbtether"}, map[string]int{"wwan": 20, "usbtether": 10}, "", "", false},
		{"unconfigured uplink skipped", []string{"wan", "usbtether"}, map[string]int{"wan": 0}, "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b, ok := SharedMetric(tc.uplinks, tc.metrics)
			if a != tc.wantA || b != tc.wantB || ok != tc.wantOK {
				t.Fatalf("SharedMetric = (%q, %q, %v), want (%q, %q, %v)", a, b, ok, tc.wantA, tc.wantB, tc.wantOK)
			}
		})
	}
}

// Verbatim AXT1800 captures on different subnets (10.0.1.0/24 and 192.168.90.0/24) whose
// wan and wwan both carry metric 0 (pre-fix wwan): Enable refuses before any write.
func TestEnableRefusesSharedMetricBeforeWrite(t *testing.T) {
	r := newRig(t, true)
	r.d.SetUbusReply("network.interface.wan", "status", []byte(deviceCapture(t, "interface-wan-status-failover.json")))
	wwan, err := os.ReadFile("../../testdata/device/axt1800-25.12.6/interface-wwan-status.json")
	if err != nil {
		t.Fatal(err)
	}
	r.d.SetUbusReply("network.interface.wwan", "status", wwan)
	if _, err := r.s.Enable(t.Context(), []string{"wan", "wwan"}); !errors.Is(err, ErrSameMetric) || err.Error() != ErrSameMetric.Error()+": wan and wwan" {
		t.Fatalf("wan+wwan same metric: %v", err)
	}
	if len(r.d.ServiceActions) != 0 || r.txns.probeErr != nil || Active(show(t, r.d)) {
		t.Fatalf("refusal acted: actions=%v probe=%v active=%v", r.d.ServiceActions, r.txns.probeErr, Active(show(t, r.d)))
	}
}
