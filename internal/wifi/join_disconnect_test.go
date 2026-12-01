package wifi

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/mock"
	"github.com/raydak-labs/travo/internal/txn"
)

// The Join restore (ADR 0037 "Join restore") and the Disconnect (ADR 0037 "Disconnect")
// act on the same marks. From the dual-AP config, a 2.4 GHz Join displaces default_radio1,
// a 5 GHz Join swaps the twins, and the Disconnect brings the displaced twin back: both
// main APs up on their own radios, no mark left, the STA off.
func TestJoinBandSwapThenDisconnectRestoresBothTwins(t *testing.T) {
	seq := newSequence(t)

	seq.join("2g", connectedLayoutStatus(t, "radio1", map[string]string{"radio0": "default_radio0"}), "phy1-sta0")
	seq.assertState(map[string]apState{
		"default_radio0": {"radio0", "0", ""}, "default_radio1": {"radio1", "1", "1"}, "wwan": {"radio1", "0", ""},
	})
	seq.join("5g", fixture(t, "wifi-scan/connected/wireless-status.json"), "phy0-sta0")
	seq.assertState(map[string]apState{
		"default_radio0": {"radio0", "1", "1"}, "default_radio1": {"radio1", "0", ""}, "wwan": {"radio0", "0", ""},
	})
	seq.disconnect(dualAPWirelessStatus(t))
	seq.assertState(map[string]apState{
		"default_radio0": {"radio0", "0", ""}, "default_radio1": {"radio1", "0", ""}, "wwan": {"radio0", "1", ""},
	})
	seq.assertNoDisplacedMark()
}

// A Disconnect leaves no mark behind, so the next Join displaces again and marks again:
// the config after it equals the config after the first Join.
func TestDisconnectThenJoinDisplacesAndMarksAgain(t *testing.T) {
	seq := newSequence(t)
	joined := map[string]apState{
		"default_radio0": {"radio0", "0", ""}, "default_radio1": {"radio1", "1", "1"}, "wwan": {"radio1", "0", ""},
	}

	seq.join("2g", connectedLayoutStatus(t, "radio1", map[string]string{"radio0": "default_radio0"}), "phy1-sta0")
	seq.assertState(joined)
	afterFirstJoin := uciShow("wireless", seq.wireless())
	seq.disconnect(dualAPWirelessStatus(t))
	seq.assertState(map[string]apState{
		"default_radio0": {"radio0", "0", ""}, "default_radio1": {"radio1", "0", ""}, "wwan": {"radio1", "1", ""},
	})
	seq.assertNoDisplacedMark()
	seq.join("2g", connectedLayoutStatus(t, "radio1", map[string]string{"radio0": "default_radio0"}), "phy1-sta0")
	seq.assertState(joined)
	if got := uciShow("wireless", seq.wireless()); got != afterFirstJoin {
		t.Fatalf("wireless after the second Join:\n%s\nwant the config after the first Join:\n%s", got, afterFirstJoin)
	}
}

// An AP edit renames the displaced default_radio0 while it stays off, so it keeps its mark
// but is no longer default_radio1's twin. The 2.4 GHz Join then moves default_radio1 onto
// radio0, which keeps default_radio0 off. The Disconnect leaves it off and marked too: radio0
// already carries an enabled main AP (ADR 0037 "Disconnect").
func TestDisconnectKeepsADisplacedAPOffBesideAnAPOfItsRole(t *testing.T) {
	seq := newSequence(t)

	seq.join("5g", fixture(t, "wifi-scan/connected/wireless-status.json"), "phy0-sta0")
	seq.updateAP(APRequest{Section: "default_radio0", SSID: "OtherMain", Key: "example-only", Enabled: false})
	seq.join("2g", connectedLayoutStatus(t, "radio1", map[string]string{"radio0": "default_radio1"}), "phy1-sta0")
	seq.assertState(map[string]apState{
		"default_radio0": {"radio0", "1", "1"}, "default_radio1": {"radio0", "0", ""}, "wwan": {"radio1", "0", ""},
	})
	seq.disconnect(connectedLayoutStatus(t, "", map[string]string{"radio0": "default_radio1"}))
	seq.assertState(map[string]apState{
		"default_radio0": {"radio0", "1", "1"}, "default_radio1": {"radio0", "0", ""}, "wwan": {"radio1", "1", ""},
	})
	seq.assertOneMainAPPerRadio()
}

// sequence runs Joins and Disconnects one after another through a real file-backed
// txn.Manager, confirming each before the next. Every staged wireless write is replayed
// against the config it started from, so no step stages an AP and a STA on one radio.
type sequence struct {
	t        *testing.T
	service  *Service
	base     *mock.Device
	ubus     *fakeUbus
	manager  *txn.Manager
	writes   *[]uciWrite
	requests map[string]JoinRequest
	// after is the network.wireless status and links holds the kernel links the router
	// shows once the step's wireless commit lands.
	after      json.RawMessage
	links      map[string]int
	afterLinks map[string]int
	route      string
}

// sequenceCaller is the wired laptop of the verbatim captures, so no step is refused for
// lockout.
const sequenceCaller = "192.168.1.2"

// newSequence starts from dualAPWireless and its status (dualAPWirelessStatus), with the
// verbatim device status, hostapd clients and scan captures served for every interface
// name a step can list.
func newSequence(t *testing.T) *sequence {
	t.Helper()
	service, scanner := noSTAScanService(t)
	for _, name := range []string{"radio0", "phy0-ap0", "phy0-sta0"} {
		scanner.replies[name] = fixture(t, "wifi-scan/no-sta/iwinfo-scan-radio0.json")
	}
	for _, name := range []string{"radio1", "phy1-ap0", "phy1-sta0"} {
		scanner.replies[name] = fixture(t, "wifi-scan/no-sta/iwinfo-scan-phy1-ap0.json")
	}
	ubus := service.ubus.(*fakeUbus)
	ubus.replies[ubusKey{"network.wireless", "status", ""}] = dualAPWirelessStatus(t)
	ubus.replies[ubusKey{"network.interface", "dump", ""}] = fixture(t, "interface-dump.json")
	for _, ap := range []string{"phy0-ap0", "phy1-ap0"} {
		ubus.replies[ubusKey{"hostapd." + ap, "get_clients", ""}] = fixture(t, "hostapd-phy1-ap0-get_clients.json")
		ubus.replies[ubusKey{"network.device", "status", ap}] = fixture(t, "wifi-scan/connected/device-status-phy1-ap0.json")
	}
	for _, sta := range []string{"phy0-sta0", "phy1-sta0"} {
		ubus.replies[ubusKey{"network.device", "status", sta}] = fixture(t, "wifi-scan/connected/device-status-phy0-sta0.json")
	}
	seq := &sequence{t: t, service: service, ubus: ubus, writes: &[]uciWrite{}, links: map[string]int{"lo": 1}}
	seq.requests = map[string]JoinRequest{"2g": bandOnlyRequest(t, service, "2g"), "5g": bandOnlyRequest(t, service, "5g")}

	seq.base = mock.New()
	seedWirelessSections(t, seq.base, dualAPWireless(t))
	seq.base.SetNeighbours(fixture(t, "with-ap-client/ip-neigh.json"))
	seq.manager, _ = fileTxnManager(t, seq.base, func() {
		ubus.replies[ubusKey{"network.wireless", "status", ""}] = seq.after
		seq.links = seq.afterLinks
	})
	// Confirm does not wait for a step's watchdog to exit, so no later step reuses its ID.
	steps := 0
	seq.manager.NewID = func() string {
		steps++
		return fmt.Sprintf("%016d", steps)
	}
	service.WithJoin(JoinDeps{
		UCI: recordingUCI{UCI: seq.manager.Device, writes: seq.writes}, Ubus: ubus,
		Routes: joinRouteFunc(func() string { return seq.route }), Keys: seq.base, Neighbours: seq.base,
		Links:       joinLinks(func() (map[string]int, error) { return seq.links, nil }),
		Txns:        seq.manager,
		ProbeBudget: 50 * time.Millisecond, ProbeEvery: time.Millisecond,
	})
	return seq
}

// join joins the capture's network that is only on band; after its commit the router
// lists status and a fresh STA link staIfname carrying the default route.
func (s *sequence) join(band string, status json.RawMessage, staIfname string) {
	s.t.Helper()
	s.after, s.route = status, staIfname
	s.afterLinks = map[string]int{"lo": 1, staIfname: maxLinkIndex(s.links) + 1}
	req := s.requests[band]
	req.Caller = netip.MustParseAddr(sequenceCaller)
	s.apply("join "+band, func(ctx context.Context) (txn.Status, error) { return s.service.Join(ctx, req) })
}

// disconnect disconnects the uplink; after its commit the router lists status.
func (s *sequence) disconnect(status json.RawMessage) {
	s.t.Helper()
	s.after, s.route = status, ""
	s.afterLinks = map[string]int{"lo": 1}
	s.apply("disconnect", func(ctx context.Context) (txn.Status, error) {
		return s.service.Disconnect(ctx, DisconnectRequest{Caller: netip.MustParseAddr(sequenceCaller)})
	})
}

// updateAP edits an AP; the router's status stays as it is.
func (s *sequence) updateAP(req APRequest) {
	s.t.Helper()
	s.after, s.afterLinks = s.ubus.replies[ubusKey{"network.wireless", "status", ""}], s.links
	req.Caller = netip.MustParseAddr(sequenceCaller)
	s.apply("AP edit "+req.Section, func(ctx context.Context) (txn.Status, error) { return s.service.UpdateAP(ctx, req) })
}

func (s *sequence) apply(step string, run func(context.Context) (txn.Status, error)) {
	s.t.Helper()
	before := s.wireless()
	*s.writes = nil
	st, err := run(context.Background())
	if err != nil || st.State != txn.Pending {
		s.t.Fatalf("%s: state=%s err=%v, want pending", step, st.State, err)
	}
	replay(s.t, before, *s.writes)
	if st, err := s.manager.Confirm(st.ID); err != nil || st.State != txn.Confirmed {
		s.t.Fatalf("%s: confirm state=%s err=%v", step, st.State, err)
	}
}

func (s *sequence) wireless() []device.Section {
	s.t.Helper()
	wireless, err := s.base.Show(context.Background(), "wireless")
	if err != nil {
		s.t.Fatal(err)
	}
	return wireless
}

func (s *sequence) assertState(want map[string]apState) {
	s.t.Helper()
	got := map[string]apState{}
	for _, section := range s.wireless() {
		if _, ok := want[section.Name]; ok {
			got[section.Name] = apState{section.Options["device"], section.Options["disabled"], section.Options[displacedOption]}
		}
	}
	if !maps.Equal(got, want) {
		s.t.Fatalf("got %+v, want %+v", got, want)
	}
}

func (s *sequence) assertNoDisplacedMark() {
	s.t.Helper()
	for _, section := range s.wireless() {
		if hasDisplacedMark(section) {
			s.t.Fatalf("%s keeps %s=%q", section.Name, displacedOption, section.Options[displacedOption])
		}
	}
}

func (s *sequence) assertOneMainAPPerRadio() {
	s.t.Helper()
	enabled := map[string][]string{}
	for _, section := range s.wireless() {
		if isAP(section) && !isGuestRole(section) && section.Options["disabled"] != "1" {
			enabled[section.Options["device"]] = append(enabled[section.Options["device"]], section.Name)
		}
	}
	for radio, aps := range enabled {
		if len(aps) > 1 {
			s.t.Fatalf("%s carries %d enabled main APs: %v", radio, len(aps), aps)
		}
	}
}

func maxLinkIndex(links map[string]int) int {
	out := 0
	for _, index := range links {
		out = max(out, index)
	}
	return out
}

// recordingUCI records the wireless writes a transaction stages.
type recordingUCI struct {
	device.UCI
	writes *[]uciWrite
}

func (r recordingUCI) Set(ctx context.Context, config, section, option, value string) error {
	*r.writes = append(*r.writes, uciWrite{"set", config, section, option, value})
	return r.UCI.Set(ctx, config, section, option, value)
}

func (r recordingUCI) SetType(ctx context.Context, config, section, typ string) error {
	*r.writes = append(*r.writes, uciWrite{"type", config, section, "", typ})
	return r.UCI.SetType(ctx, config, section, typ)
}

func (r recordingUCI) DeleteOption(ctx context.Context, config, section, option string) error {
	*r.writes = append(*r.writes, uciWrite{"delete", config, section, option, ""})
	return r.UCI.DeleteOption(ctx, config, section, option)
}

// connectedLayoutStatus is the verbatim connected capture (STA wwan on radio0, AP
// default_radio1 on radio1) with its two interface entries placed on other radios: the STA
// on staRadio ("" drops it) and the AP entry once per radio in aps, under that section
// name. Only section, ifname and config.device change; no payload fields are invented.
func connectedLayoutStatus(t *testing.T, staRadio string, aps map[string]string) json.RawMessage {
	t.Helper()
	var doc map[string]map[string]any
	if err := json.Unmarshal(fixture(t, "wifi-scan/connected/wireless-status.json"), &doc); err != nil {
		t.Fatal(err)
	}
	sta := doc["radio0"]["interfaces"].([]any)[0]
	ap := doc["radio1"]["interfaces"].([]any)[0]
	for radio, entry := range doc {
		phy := "phy" + strings.TrimPrefix(radio, "radio")
		ifaces := []any{}
		if section, ok := aps[radio]; ok {
			ifaces = append(ifaces, movedInterface(t, ap, radio, section, phy+"-ap0"))
		}
		if radio == staRadio {
			ifaces = append(ifaces, movedInterface(t, sta, radio, "wwan", phy+"-sta0"))
		}
		entry["interfaces"] = ifaces
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// movedInterface copies a captured interface entry onto radio as section / ifname.
func movedInterface(t *testing.T, entry any, radio, section, ifname string) map[string]any {
	t.Helper()
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	out["section"], out["ifname"] = section, ifname
	out["config"].(map[string]any)["device"] = []string{radio}
	return out
}
