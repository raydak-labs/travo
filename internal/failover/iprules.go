package failover

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/raydak-labs/travo/internal/device"
)

// IPRule is one line of `ip -4 rule`
// (testdata/device/axt1800-25.12.6/tailscale/ip-rule-up.txt).
type IPRule struct {
	Priority int
	// Mark is value/mask as printed; Dest is the `to` prefix; empty when absent.
	Mark, Dest string
	Table      string
	// Extra holds every other selector or action (`from <prefix>`, `iif`, `unreachable`):
	// a rule that has one is not a rule Travo planned.
	Extra string
}

// ParseIPRules reads `ip -4 rule`; lines without a priority are left out.
func ParseIPRules(out string) []IPRule {
	var rules []IPRule
	for line := range strings.SplitSeq(out, "\n") {
		prio, rest, ok := strings.Cut(line, ":")
		p, err := strconv.Atoi(strings.TrimSpace(prio))
		fields := strings.Fields(rest)
		if !ok || err != nil {
			continue
		}
		r := IPRule{Priority: p}
		var extra []string
		for i := 0; i < len(fields); i++ {
			value := ""
			if i+1 < len(fields) {
				value = fields[i+1]
			}
			switch f := fields[i]; {
			case f == "from" && value == "all", f == "proto": // who added it does not matter
			case f == "to":
				r.Dest = value
			case f == "fwmark":
				r.Mark = value
			case f == "lookup":
				r.Table = value
			default:
				extra = append(extra, f)
				continue
			}
			i++ // the value
		}
		r.Extra = strings.Join(extra, " ")
		rules = append(rules, r)
	}
	return rules
}

// CheckRouteRules proves the kernel, not UCI, holds every planned rule.
func CheckRouteRules(ipRules string, want []device.Section) error {
	have := ParseIPRules(ipRules)
	for _, w := range want {
		prio, err := strconv.Atoi(w.Options["priority"])
		if err != nil {
			return probeErr(CheckRouteRule, "%s has priority %q", w.Name, w.Options["priority"])
		}
		r := IPRule{Priority: prio, Mark: w.Options["mark"], Dest: w.Options["dest"], Table: w.Options["lookup"]}
		if !slices.Contains(have, r) {
			return probeErr(CheckRouteRule, "ip rule %d (%s) is missing", prio, w.Name)
		}
	}
	return nil
}

// CheckRouteMarks proves mwan3 gave each uplink the id the rules were written for
// (`iptables -t mangle -S`, chain mwan3_iface_in_<uplink>).
func CheckRouteMarks(mangle string, ids map[string]int, uplinks []string) error {
	lines := strings.Split(mangle, "\n")
	for _, u := range uplinks {
		prefix := "-A mwan3_iface_in_" + u + " "
		suffix := fmt.Sprintf(" --comment %s -j MARK --set-xmark 0x%x/0x%x", u, ids[u]<<8, mwan3Mask)
		if !slices.ContainsFunc(lines, func(l string) bool {
			l = strings.TrimSpace(l)
			return strings.HasPrefix(l, prefix) && strings.HasSuffix(l, suffix)
		}) {
			return probeErr(CheckRouteRule, "mwan3 does not mark %s with id %d", u, ids[u])
		}
	}
	return nil
}
