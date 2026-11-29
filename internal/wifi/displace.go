package wifi

import (
	"cmp"
	"slices"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/facts"
	"github.com/raydak-labs/travo/internal/lockout"
)

// displacedOption marks an AP that a Join disabled to free its radio for the uplink STA
// (ADR 0037). It lives in the AP's own UCI section, so the transaction snapshot rolls it
// back with `disabled`, and an explicit AP enable or disable through Travo deletes it.
const displacedOption = "travo_displaced"

type apMove struct {
	section, target string
}

type displacePlan struct {
	radio    string
	moves    []apMove
	disabled []string
}

// displaceRadio chooses a band-compatible enabled radio R whose enabled APs can each
// move under reconcile rules or be disabled because a twin AP (same SSID, same role)
// stays enabled on another enabled radio. Among candidates it prefers a radio that
// does not host the caller's AP, then radio name ascending.
func displaceRadio(radios []facts.Radio, bands []string, wireless []device.Section, caller lockout.Caller) displacePlan {
	sorted := slices.Clone(radios)
	slices.SortFunc(sorted, func(a, b facts.Radio) int { return cmp.Compare(a.Name, b.Name) })
	avoid := callerRadio(sorted, caller)
	var best displacePlan
	for _, radio := range sorted {
		if radio.Disabled || !slices.Contains(bands, radio.Band) || radioDisabled(wireless, radio.Name) {
			continue
		}
		plan, ok := planRadioDisplace(sorted, wireless, radio.Name)
		if !ok {
			continue
		}
		if best.radio == "" || (best.radio == avoid && plan.radio != avoid) {
			best = plan
		}
	}
	return best
}

func planRadioDisplace(radios []facts.Radio, wireless []device.Section, radio string) (displacePlan, bool) {
	aps := enabledAPsOn(wireless, radio)
	if len(aps) == 0 {
		return displacePlan{}, false
	}
	plan := displacePlan{radio: radio}
	takenRoles := map[string][2]bool{}
	// APs without a twin can only move, so they claim move targets before APs that
	// could fall back to being disabled.
	slices.SortStableFunc(aps, func(a, b device.Section) int {
		return cmp.Compare(boolRank(hasTwinAP(radios, wireless, radio, a)), boolRank(hasTwinAP(radios, wireless, radio, b)))
	})
	for _, ap := range aps {
		if target := findMoveTarget(radios, wireless, radio, ap, takenRoles); target != "" {
			plan.moves = append(plan.moves, apMove{section: ap.Name, target: target})
			roles := takenRoles[target]
			roles[roleIndex(ap)] = true
			takenRoles[target] = roles
			continue
		}
		if hasTwinAP(radios, wireless, radio, ap) {
			plan.disabled = append(plan.disabled, ap.Name)
			continue
		}
		return displacePlan{}, false
	}
	return plan, true
}

func findMoveTarget(radios []facts.Radio, wireless []device.Section, radio string, ap device.Section, takenRoles map[string][2]bool) string {
	idx := roleIndex(ap)
	for _, other := range radios {
		if other.Name == radio || takenRoles[other.Name][idx] {
			continue
		}
		if canTakeAPs(wireless, other, []device.Section{ap}) {
			return other.Name
		}
	}
	return ""
}

func roleIndex(ap device.Section) int {
	if isGuestRole(ap) {
		return 1
	}
	return 0
}

func hasTwinAP(radios []facts.Radio, wireless []device.Section, radio string, ap device.Section) bool {
	ssid := ap.Options["ssid"]
	if ssid == "" {
		return false
	}
	guest := isGuestRole(ap)
	return slices.ContainsFunc(wireless, func(other device.Section) bool {
		otherRadio := other.Options["device"]
		return other.Name != ap.Name &&
			isAP(other) &&
			other.Options["disabled"] != "1" &&
			otherRadio != "" &&
			otherRadio != radio &&
			radioEnabled(radios, wireless, otherRadio) &&
			other.Options["ssid"] == ssid &&
			isGuestRole(other) == guest
	})
}

func radioEnabled(radios []facts.Radio, wireless []device.Section, name string) bool {
	if radioDisabled(wireless, name) {
		return false
	}
	return slices.ContainsFunc(radios, func(r facts.Radio) bool {
		return r.Name == name && !r.Disabled
	})
}

func callerRadio(radios []facts.Radio, caller lockout.Caller) string {
	if caller.Method != lockout.WifiAP || caller.AP == "" {
		return ""
	}
	for _, r := range radios {
		for _, iface := range r.Ifaces {
			if iface.Mode == "ap" && iface.Ifname == caller.AP {
				return r.Name
			}
		}
	}
	return ""
}

// displaceWrites orders a displace or a reconcile (a plan with moves only) so no staged
// state has an enabled AP and STA on one radio: disable enabled uplink STAs, disable and
// mark displaced APs, move any movable APs, stage the STA writes, and enable the STA last.
func displaceWrites(wireless []device.Section, staWrites []uciWrite, plan displacePlan) []uciWrite {
	var out []uciWrite
	sta := uplinkSections(wireless)
	for _, s := range sta {
		if s.Options["disabled"] != "1" {
			out = append(out, uciWrite{"set", "wireless", s.Name, "disabled", "1"})
		}
	}
	for _, section := range plan.disabled {
		out = append(out,
			uciWrite{"set", "wireless", section, "disabled", "1"},
			uciWrite{"set", "wireless", section, displacedOption, "1"})
	}
	for _, m := range plan.moves {
		out = append(out, planAPMove(m.section, m.target))
	}
	enable := uciWrite{"set", "wireless", "wwan", "disabled", "0"}
	if len(sta) > 0 {
		enable.section = sta[0].Name
	}
	for _, w := range staWrites {
		if w != enable && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return append(out, enable)
}

func joinAPExpectations(wireless []device.Section, disabled []string) []apExpectation {
	var out []apExpectation
	for _, section := range wireless {
		if !isAP(section) {
			continue
		}
		if slices.Contains(disabled, section.Name) {
			out = append(out, apExpectation{section: section.Name, enabled: false})
		} else if section.Options["disabled"] != "1" && !radioDisabled(wireless, section.Options["device"]) {
			out = append(out, apExpectation{section: section.Name, enabled: true})
		}
	}
	return out
}

func markAPsDown(aps []lockout.AP, sections []string) {
	for i := range aps {
		if slices.Contains(sections, aps[i].Section) {
			aps[i].Enabled = false
		}
	}
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// hasDisplacedMark: the section carries the marker, whatever its value, so an explicit AP
// edit deletes a malformed one too.
func hasDisplacedMark(section device.Section) bool {
	_, ok := section.Options[displacedOption]
	return ok
}

// isDisplacedAP: an AP section that is disabled and marked `1`, the state a displacing Join
// leaves until an explicit enable or disable through Travo clears the mark.
func isDisplacedAP(section device.Section) bool {
	return isAP(section) && section.Options[displacedOption] == "1" && section.Options["disabled"] == "1"
}

// hasForeignSTA: an enabled STA on radio that is not the managed uplink (`wwan`). Travo
// never disables it, so an AP restored next to it would put AP and STA on one radio.
func hasForeignSTA(wireless []device.Section, radio string) bool {
	return slices.ContainsFunc(wireless, func(s device.Section) bool {
		return s.Type == "wifi-iface" && s.Options["device"] == radio && s.Options["mode"] == "sta" &&
			s.Options["network"] != "wwan" && s.Options["disabled"] != "1"
	})
}

// canRestoreDisplacedAP: ap is a displaced AP on an enabled radio that no foreign STA
// holds. The managed uplink STA is the caller's to disable or move in the same transaction.
func canRestoreDisplacedAP(radios []facts.Radio, wireless []device.Section, ap device.Section) bool {
	radio := ap.Options["device"]
	return isDisplacedAP(ap) && radioEnabled(radios, wireless, radio) && !hasForeignSTA(wireless, radio)
}

// restoreAPWrites enables a displaced AP and deletes its mark.
func restoreAPWrites(section string) []uciWrite {
	return []uciWrite{
		{"set", "wireless", section, "disabled", "0"},
		{"delete", "wireless", section, displacedOption, ""},
	}
}
