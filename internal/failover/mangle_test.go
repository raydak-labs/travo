package failover

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/raydak-labs/travo/internal/device"
)

func TestPlanMangleCleanupTakesOnlyMWAN3(t *testing.T) {
	left, err := PlanMangleCleanup("ip", capture(t, "nft-ruleset-ip-leftover.json"))
	if err != nil {
		t.Fatal(err)
	}
	wantRules := []device.NftRule{{Chain: "PREROUTING", Handle: 21}, {Chain: "OUTPUT", Handle: 23}, {Chain: "PREROUTING", Handle: 43}, {Chain: "OUTPUT", Handle: 44}}
	slices.SortFunc(left.Rules, func(a, b device.NftRule) int { return a.Handle - b.Handle })
	if !slices.Equal(left.Rules, wantRules) {
		t.Fatalf("rules = %+v", left.Rules)
	}
	if len(left.Chains) != 15 || slices.Contains(left.Chains, "ts-probe") || slices.Contains(left.Chains, "PREROUTING") ||
		!slices.Contains(left.Chains, "mwan3_policy_travo_failover") || !slices.Contains(left.Chains, "mwan3_hook") {
		t.Fatalf("chains = %v", left.Chains)
	}
}

func TestPlanMangleCleanupIsEmptyWhenClean(t *testing.T) {
	for family, name := range map[string]string{"ip": "nft-ruleset-ip-cleaned.json", "ip6": "nft-ruleset-ip6-cleaned.json", "arp": "nft-ruleset-empty.json"} {
		if left, err := PlanMangleCleanup(family, capture(t, name)); err != nil || !left.Empty() {
			t.Fatalf("%s: %+v, %v", family, left, err)
		}
	}
	if _, err := PlanMangleCleanup("ip", "iptables v1.8.10"); err == nil {
		t.Fatal("garbage parsed")
	}
}

func TestPlanMangleCleanupRefusesForeignJumps(t *testing.T) {
	// The ts-probe chain of the capture, jumping into mwan3_hook instead of marking.
	raw := strings.Replace(capture(t, "nft-ruleset-ip-leftover.json"),
		`"chain": "ts-probe", "handle": 69, "expr": [`, `"chain": "ts-probe", "handle": 69, "expr": [{"jump": {"target": "mwan3_hook"}}, `, 1)
	if _, err := PlanMangleCleanup("ip", raw); !errors.Is(err, ErrForeignJump) {
		t.Fatalf("err = %v", err)
	}
}

func leftoverRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, true)
	r.d.NftRulesets = map[string]string{
		"ip":  capture(t, "nft-ruleset-ip-leftover.json"),
		"ip6": capture(t, "nft-ruleset-ip6-leftover.json"),
	}
	return r
}

func TestDisableRemovesMWAN3LeftoversAndKeepsForeignRules(t *testing.T) {
	r := leftoverRig(t)
	if err := r.s.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, family := range MangleFamilies {
		raw, _ := r.d.NftRuleset(t.Context(), family)
		if strings.Contains(raw, "mwan3_") || !strings.Contains(raw, `"target":"ts-probe"`) || !strings.Contains(raw, `"name":"ts-probe"`) {
			t.Fatalf("%s after disable: %s", family, raw)
		}
	}
	if r.d.MangleDeletes != 2 {
		t.Fatalf("deletes = %d", r.d.MangleDeletes)
	}
	if err := r.s.Disable(t.Context()); err != nil || r.d.MangleDeletes != 2 {
		t.Fatalf("second disable: %v, deletes %d", err, r.d.MangleDeletes)
	}
}

func TestDisableCleansWithoutTheMWAN3Package(t *testing.T) {
	r := leftoverRig(t)
	_ = r.pm.Remove(t.Context(), Package)
	if err := r.s.Disable(t.Context()); err != nil || r.d.MangleDeletes != 2 {
		t.Fatalf("disable: %v, deletes %d", err, r.d.MangleDeletes)
	}
}

func TestDisableReportsAFailedCleanup(t *testing.T) {
	r := leftoverRig(t)
	r.d.DeleteMangleErr = errors.New("nft: Error: Could not process rule")
	if err := r.s.Disable(t.Context()); err == nil {
		t.Fatal("want error")
	}
	st, err := r.s.Status(t.Context())
	if err != nil || st.Enabled || st.Running || !st.Blocked {
		t.Fatalf("status = %+v, %v (mwan3 stopped, the guard kept until disabling again works)", st, err)
	}
	r.d.DeleteMangleErr = nil
	if err := r.s.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	r.noGuards(t)
}
