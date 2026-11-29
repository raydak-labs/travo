package wifi

import (
	"context"
	"maps"
	"net/netip"
	"testing"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/mock"
)

// sequenceCaller is the wired laptop of the verbatim captures, so no step is refused for
// lockout.
const sequenceCaller = "192.168.1.2"

// The Join restore (ADR 0037 "Join restore") and the Disconnect (ADR 0037 "Disconnect")
// act on the same marks. From the dual-AP config, a 5 GHz Join displaces default_radio0, a
// 2.4 GHz Join swaps the twins, and the Disconnect brings the displaced twin back: both
// main APs up on their own radios, no mark left, the STA off.
func TestJoinBandSwapThenDisconnectRestoresBothTwins(t *testing.T) {
	s, d, _, _ := seedDualAPService(t, dualAPWireless(t), false)

	applyJoin(t, s, d, "5g")
	assertSequenceState(t, d, map[string]apState{
		"default_radio0": {"radio0", "1", "1"}, "default_radio1": {"radio1", "0", ""}, "wwan": {"radio0", "0", ""},
	})
	applyJoin(t, s, d, "2g")
	assertSequenceState(t, d, map[string]apState{
		"default_radio0": {"radio0", "0", ""}, "default_radio1": {"radio1", "1", "1"}, "wwan": {"radio1", "0", ""},
	})
	applyDisconnect(t, s, d)
	assertSequenceState(t, d, map[string]apState{
		"default_radio0": {"radio0", "0", ""}, "default_radio1": {"radio1", "0", ""}, "wwan": {"radio1", "1", ""},
	})
	assertNoDisplacedMark(t, d)
}

// A Disconnect leaves no mark behind, so the next Join displaces again and marks again:
// the config after it equals the config after the first Join.
func TestDisconnectThenJoinDisplacesAndMarksAgain(t *testing.T) {
	s, d, _, _ := seedDualAPService(t, dualAPWireless(t), false)
	joined := map[string]apState{
		"default_radio0": {"radio0", "1", "1"}, "default_radio1": {"radio1", "0", ""}, "wwan": {"radio0", "0", ""},
	}

	applyJoin(t, s, d, "5g")
	assertSequenceState(t, d, joined)
	afterFirstJoin := uciShow("wireless", showWireless(t, d))
	applyDisconnect(t, s, d)
	assertSequenceState(t, d, map[string]apState{
		"default_radio0": {"radio0", "0", ""}, "default_radio1": {"radio1", "0", ""}, "wwan": {"radio0", "1", ""},
	})
	assertNoDisplacedMark(t, d)
	applyJoin(t, s, d, "5g")
	assertSequenceState(t, d, joined)
	if got := uciShow("wireless", showWireless(t, d)); got != afterFirstJoin {
		t.Fatalf("wireless after the second Join:\n%s\nwant the config after the first Join:\n%s", got, afterFirstJoin)
	}
}

// applyJoin plans a Join onto band against the committed wireless config, replays its
// writes (failing on any staged AP and STA on one radio), and commits them.
func applyJoin(t *testing.T, s *Service, d *mock.Device, band string) {
	t.Helper()
	ctx := context.Background()
	radios, err := s.joinRadios(ctx)
	if err != nil {
		t.Fatal(err)
	}
	req := JoinRequest{SSID: "HotelWiFi", Security: SecurityOpen, Caller: netip.MustParseAddr(sequenceCaller)}
	plan, err := s.prepareJoin(ctx, req, radios, []string{band})
	if err != nil {
		t.Fatalf("join %s: %v", band, err)
	}
	commitSequenceStep(t, s, d, plan.writes)
}

// applyDisconnect does the same for a Disconnect.
func applyDisconnect(t *testing.T, s *Service, d *mock.Device) {
	t.Helper()
	plan, err := s.prepareDisconnect(context.Background(), DisconnectRequest{Caller: netip.MustParseAddr(sequenceCaller)})
	if err != nil {
		t.Fatalf("disconnect: %v", err)
	}
	commitSequenceStep(t, s, d, plan.writes)
}

func commitSequenceStep(t *testing.T, s *Service, d *mock.Device, writes []uciWrite) {
	t.Helper()
	ctx := context.Background()
	replay(t, showWireless(t, d), writes)
	if err := s.stageWrites(ctx, writes, ""); err != nil {
		t.Fatal(err)
	}
	for _, config := range []string{"wireless", "network", "firewall"} {
		if err := d.Commit(ctx, config); err != nil {
			t.Fatal(err)
		}
	}
}

func showWireless(t *testing.T, d *mock.Device) []device.Section {
	t.Helper()
	wireless, err := d.Show(context.Background(), "wireless")
	if err != nil {
		t.Fatal(err)
	}
	return wireless
}

func assertSequenceState(t *testing.T, d *mock.Device, want map[string]apState) {
	t.Helper()
	got := map[string]apState{}
	for _, s := range showWireless(t, d) {
		if _, ok := want[s.Name]; ok {
			got[s.Name] = apState{s.Options["device"], s.Options["disabled"], s.Options[displacedOption]}
		}
	}
	if !maps.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func assertNoDisplacedMark(t *testing.T, d *mock.Device) {
	t.Helper()
	for _, s := range showWireless(t, d) {
		if hasDisplacedMark(s) {
			t.Fatalf("%s keeps %s=%q", s.Name, displacedOption, s.Options[displacedOption])
		}
	}
}
