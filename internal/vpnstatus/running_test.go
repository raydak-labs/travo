package vpnstatus

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/device"
)

func TestRunningTunnelDetails(t *testing.T) {
	id := strings.Repeat("a", 32)
	for _, tc := range []struct{ fixture string }{{"connected"}, {"no-handshake"}, {"disabled"}} {
		t.Run(tc.fixture, func(t *testing.T) {
			sections := fixtureSections(t, tc.fixture)
			at := slices.IndexFunc(sections, func(s device.Section) bool { return s.Name == Interface })
			sections[at].Options[ProfileOption] = id
			d, _ := fixtureCLI(t, tc.fixture)
			s := New(&configResult{sections: sections}, d, d, selectionResult{selected: true},
				func() time.Time { return fixtureTime(t, tc.fixture) }, zeroElapsed)
			got, err := s.Status(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if tc.fixture == "disabled" {
				// The record outlives the tunnel; it must not name a running profile.
				if got.ProfileID != nil || got.RXBytes != nil || got.UptimeSeconds != nil {
					t.Fatalf("%+v", got)
				}
				return
			}
			if got.ProfileID == nil || *got.ProfileID != id || got.UptimeSeconds == nil {
				t.Fatalf("%+v", got)
			}
			if tc.fixture == "connected" && (*got.RXBytes != 732 || *got.TXBytes != 916) {
				t.Fatalf("rx %d tx %d", *got.RXBytes, *got.TXBytes)
			}
		})
	}
}

// A counter that cannot be read, or a record Travo did not write, never changes the state.
func TestRunningDetailsAreNoStateEvidence(t *testing.T) {
	sections := fixtureSections(t, "connected")
	at := slices.IndexFunc(sections, func(s device.Section) bool { return s.Name == Interface })
	sections[at].Options[ProfileOption] = "edited by hand"
	d, _ := fixtureCLI(t, "connected")
	run := d.Run
	d.Run = func(ctx context.Context, name string, args ...string) (string, int, error) {
		if slices.Contains(args, "network.device") {
			return "{}", 0, nil
		}
		return run(ctx, name, args...)
	}
	s := New(&configResult{sections: sections}, d, d, selectionResult{selected: true},
		func() time.Time { return fixtureTime(t, "connected") }, zeroElapsed)
	got, err := s.Status(t.Context())
	if err != nil || got.State != Connected || got.Stale || got.ProfileID != nil || got.RXBytes != nil {
		t.Fatalf("%+v %v", got, err)
	}
}
