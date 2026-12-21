package failover

import (
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/cli"
	"github.com/raydak-labs/travo/internal/txn"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile("../../testdata/" + path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exported(t *testing.T, config, text string) []device.Section {
	t.Helper()
	secs, err := cli.ParseExport(config, "package "+config+"\n\n"+text)
	if err != nil {
		t.Fatal(err)
	}
	return secs
}

// Ids are positions in `uci export` order, disabled interfaces included: usbtether is id 6
// (mark 0x600) on the AXT1800 (device-facts §9).
func TestTableIDsFollowExportOrder(t *testing.T) {
	stock := readFile(t, "device/axt1800-25.12.6/mwan3/stock-config-mwan3.txt")
	appended := stock + "\nconfig interface 'wwan'\n\nconfig interface 'usbtether'\n"
	for _, tc := range []struct {
		name, text string
		want       map[string]int
	}{
		{"stock plus uplinks", appended, map[string]int{"wan": 1, "wan6": 2, "wanb": 3, "wanb6": 4, "wwan": 5, "usbtether": 6}},
		{"container config", readFile(t, "container/openwrt-25.12.6/mwan3/config-mwan3.txt"), map[string]int{"wwan": 1, "usbtether": 2}},
	} {
		if got := TableIDs(exported(t, Config, tc.text)); !maps.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestRouteRules(t *testing.T) {
	got, err := RouteRules([]string{"wan", "wwan"}, map[string]int{"wan": 1, "wwan": 5})
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		name string
		opts map[string]string
	}{
		{"travo_fo_wan", map[string]string{"mark": "0x80100/0xff3f00", "lookup": "1", "priority": "901"}},
		{"travo_fo_wwan", map[string]string{"mark": "0x80500/0xff3f00", "lookup": "5", "priority": "905"}},
		{"travo_fo_self", map[string]string{"mark": "0x80000/0xff0000", "lookup": "main", "priority": "980"}},
		{"travo_fo_tailnet", map[string]string{"dest": "100.64.0.0/10", "lookup": "52", "priority": "990"}},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d rules: %+v", len(got), got)
	}
	for i, w := range want {
		if got[i].Name != w.name || got[i].Type != "rule" || !maps.Equal(got[i].Options, w.opts) {
			t.Errorf("rule %d = %+v, want %s %v", i, got[i], w.name, w.opts)
		}
	}
	for name, ids := range map[string]map[string]int{
		"missing id": {"wan": 1},
		"id too big": {"wan": 1, "wwan": 61},
	} {
		if _, err := RouteRules([]string{"wan", "wwan"}, ids); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestParseIPRulesFromCapture(t *testing.T) {
	got := ParseIPRules(readFile(t, "device/axt1800-25.12.6/tailscale/ip-rule-up.txt"))
	want := []IPRule{
		{Priority: 0, Table: "local"},
		{Priority: 5210, Mark: "0x80000/0xff0000", Table: "main"},
		{Priority: 5230, Mark: "0x80000/0xff0000", Table: "default"},
		{Priority: 5250, Mark: "0x80000/0xff0000", Extra: "unreachable"},
		{Priority: 5270, Table: "52"},
		{Priority: 32766, Table: "main"},
		{Priority: 32767, Table: "default"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestCheckRouteRulesAgainstIPOutput(t *testing.T) {
	out := readFile(t, "container/iproute2-6.1.0/ip-rule-travo-fo.txt")
	want, err := RouteRules([]string{"wan", "wwan"}, map[string]int{"wan": 1, "wwan": 5})
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckRouteRules(out, want); err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		if !strings.HasPrefix(line, "9") {
			continue
		}
		var pe *ProbeError
		if err := CheckRouteRules(strings.Replace(out, line+"\n", "", 1), want); !errors.As(err, &pe) || pe.Check != CheckRouteRule {
			t.Errorf("without %q: %v", line, err)
		}
	}
}

// A rule narrowed by hand is still in the kernel until netifd reloads; it must not pass.
func TestCheckRouteRulesRefusesANarrowerRule(t *testing.T) {
	out := readFile(t, "container/iproute2-6.1.0/ip-rule-travo-fo.txt")
	want, err := RouteRules([]string{"wan"}, map[string]int{"wan": 1})
	if err != nil {
		t.Fatal(err)
	}
	for from, passes := range map[string]bool{
		"901:\tfrom 192.0.2.0/24 fwmark":   false,
		"901:\tnot from all fwmark":        false,
		"901:\tfrom all iif br-lan fwmark": false,
		"901:\tfrom all fwmark":            true,
	} {
		err := CheckRouteRules(strings.Replace(out, "901:\tfrom all fwmark", from, 1), want)
		if (err == nil) != passes {
			t.Errorf("%q: %v", from, err)
		}
	}
	if err := CheckRouteRules(strings.Replace(out, "lookup 1\n", "lookup 1 proto static\n", 1), want); err != nil {
		t.Errorf("proto suffix: %v", err)
	}
}

func TestCheckRouteMarksFromCapture(t *testing.T) {
	mangle, uplinks := capture(t, "mangle-online.txt"), []string{"wwan", "usbtether"}
	if err := CheckRouteMarks(mangle, map[string]int{"wwan": 1, "usbtether": 2}, uplinks); err != nil {
		t.Fatal(err)
	}
	var pe *ProbeError
	if err := CheckRouteMarks(mangle, map[string]int{"wwan": 5, "usbtether": 2}, uplinks); !errors.As(err, &pe) || pe.Check != CheckRouteRule {
		t.Fatalf("wrong id passed: %v", err)
	}
}

func routeNames(t *testing.T, r *rig) []string {
	t.Helper()
	secs, err := r.d.Show(t.Context(), NetworkConfig)
	if err != nil && !errors.Is(err, device.ErrNotFound) {
		t.Fatal(err)
	}
	var names []string
	for _, s := range secs {
		if strings.HasPrefix(s.Name, RoutePrefix) {
			names = append(names, s.Name)
		}
	}
	slices.Sort(names)
	return names
}

func TestEnableStagesRouteRulesAndDropsStaleOnes(t *testing.T) {
	r := newRig(t, true)
	st, err := r.s.Enable(t.Context(), []string{"wan", "wwan", "usbtether"})
	if err != nil || !slices.Equal(st.Configs, []string{Config, NetworkConfig}) {
		t.Fatalf("enable = %+v, %v", st, err)
	}
	if got := routeNames(t, r); !slices.Equal(got, []string{"travo_fo_self", "travo_fo_tailnet", "travo_fo_usbtether", "travo_fo_wan", "travo_fo_wwan"}) {
		t.Fatalf("rules = %v", got)
	}
	if _, err := r.s.Enable(t.Context(), []string{"wan", "wwan"}); err != nil {
		t.Fatal(err)
	}
	if got := routeNames(t, r); !slices.Equal(got, []string{"travo_fo_self", "travo_fo_tailnet", "travo_fo_wan", "travo_fo_wwan"}) {
		t.Fatalf("after dropping usbtether: %v", got)
	}
	if err := r.s.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := routeNames(t, r); len(got) != 4 {
		t.Fatalf("disable changed the rules: %v", got)
	}
}

// Set-if-different: an unchanged apply stages nothing, an edited rule is replaced whole.
func TestStageRoutesIsSetIfDifferent(t *testing.T) {
	r := newRig(t, true)
	uplinks := []string{"wan", "wwan"}
	if _, err := r.s.Enable(t.Context(), uplinks); err != nil {
		t.Fatal(err)
	}
	stage := func() (Plan, bool) {
		t.Helper()
		p, err := r.s.stagePlan(t.Context(), Settings{Enabled: true, Uplinks: uplinks})
		if err != nil {
			t.Fatal(err)
		}
		pending, err := r.d.Pending(t.Context(), NetworkConfig)
		if err != nil {
			t.Fatal(err)
		}
		return p, pending
	}
	if _, pending := stage(); pending {
		t.Fatal("unchanged apply staged something")
	}
	if err := r.d.Set(t.Context(), NetworkConfig, "travo_fo_wan", "src", "192.0.2.0/24"); err != nil {
		t.Fatal(err)
	}
	p, _ := stage()
	secs, _ := r.d.Show(t.Context(), NetworkConfig)
	if got, _ := get(secs, "travo_fo_wan"); !maps.Equal(got.Options, p.Routes[0].Options) {
		t.Fatalf("edited rule kept: %v", got.Options)
	}
}

func TestSecondIdenticalEnableHasNoChanges(t *testing.T) {
	r := newRig(t, true)
	if _, err := r.s.Enable(t.Context(), []string{"wan", "wwan"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.Enable(t.Context(), []string{"wan", "wwan"}); !errors.Is(err, txn.ErrNoChanges) {
		t.Fatalf("second enable: %v", err)
	}
}

func TestEnableRefusesForeignSectionOnARouteName(t *testing.T) {
	r := newRig(t, true)
	if err := r.d.Load(t.Context(), NetworkConfig, []device.Section{{Name: "travo_fo_wan", Type: "interface"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.Enable(t.Context(), []string{"wan", "wwan"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v", err)
	}
	if Active(show(t, r.d)) || len(r.d.ServiceActions) != 0 {
		t.Fatalf("refusal wrote: %v", r.d.ServiceActions)
	}
}

func TestWrongMwan3IDRollsBackBothConfigs(t *testing.T) {
	r := newRig(t, true)
	wrong := `-A PREROUTING -j mwan3_hook
-A OUTPUT -j mwan3_hook
-A mwan3_rules -m mark --mark 0x0/0x3f00 -j mwan3_policy_travo_failover
-A mwan3_policy_travo_failover -m mark --mark 0x0/0x3f00 -m comment --comment "wan 1 1" -j MARK --set-xmark 0x100/0x3f00
-A mwan3_iface_in_wan -i wan -m mark --mark 0x0/0x3f00 -m comment --comment wan -j MARK --set-xmark 0x700/0x3f00
`
	r.d.MangleOut = wrong
	st, err := r.s.Enable(t.Context(), []string{"wan", "wwan"})
	var pe *ProbeError
	if st.State != txn.RolledBack || !errors.As(err, &pe) || pe.Check != CheckRouteRule {
		t.Fatalf("enable = %+v, %v", st, err)
	}
	if Active(show(t, r.d)) || len(routeNames(t, r)) != 0 {
		t.Fatalf("rollback left %v", routeNames(t, r))
	}
}
