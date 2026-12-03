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

// displacePlan is the AP side of a Join: the STA radio, the APs it moves or displaces,
// and on the radios the uplink STA leaves, the displaced APs it restores and the enabled
// APs whose stale mark it deletes (ADR 0037).
type displacePlan struct {
	radio    string
	moves    []apMove
	disabled []string
	restored []string
	unmarked []string
}

// changesAPs: the plan stages AP writes, so the STA writes need the displace order.
func (p displacePlan) changesAPs() bool {
	return len(p.moves)+len(p.disabled)+len(p.restored)+len(p.unmarked) > 0
}

// movesUplinkSTA: an enabled uplink STA leaves its radio for radio, so it is disabled
// first and enabled last.
func movesUplinkSTA(wireless []device.Section, radio string) bool {
	return slices.ContainsFunc(enabledUplinkSTAs(wireless), func(s device.Section) bool {
		devices := sectionDevices(s)
		return len(devices) == 0 || slices.ContainsFunc(devices, func(r string) bool { return r != radio })
	})
}

// displaceRadio chooses a band-compatible enabled radio R whose enabled APs can each
// move under reconcile rules or be disabled because a twin AP (same SSID, same role)
// stays enabled on another enabled radio, or comes back on the radio the uplink STA
// leaves. Among candidates it prefers a radio that does not host the caller's AP, then
// radio name ascending.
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
		return cmp.Compare(boolRank(hasTwinAP(radios, wireless, radio, a, takenRoles)), boolRank(hasTwinAP(radios, wireless, radio, b, takenRoles)))
	})
	for _, ap := range aps {
		twin := hasTwinAP(radios, wireless, radio, ap, takenRoles)
		if target := findMoveTarget(radios, wireless, radio, ap, takenRoles, twin); target != "" {
			plan.moves = append(plan.moves, apMove{section: ap.Name, target: target})
			roles := takenRoles[target]
			roles[roleIndex(ap)] = true
			takenRoles[target] = roles
			continue
		}
		if twin {
			plan.disabled = append(plan.disabled, ap.Name)
			continue
		}
		return displacePlan{}, false
	}
	// A displaced twin counts only if it comes back: a later move of its role onto its
	// radio keeps it off.
	for _, ap := range aps {
		if slices.Contains(plan.disabled, ap.Name) && !hasTwinAP(radios, wireless, radio, ap, takenRoles) {
			return displacePlan{}, false
		}
	}
	return plan, true
}

// findMoveTarget prefers a radio where the move keeps no displaced AP off. An AP with a
// twin never takes such a radio: displacing it lets the displaced AP come back instead.
func findMoveTarget(radios []facts.Radio, wireless []device.Section, radio string, ap device.Section, takenRoles map[string][2]bool, twin bool) string {
	idx := roleIndex(ap)
	fallback := ""
	for _, other := range radios {
		if other.Name == radio || takenRoles[other.Name][idx] || !canTakeAPs(wireless, other, []device.Section{ap}) {
			continue
		}
		if !keepsDisplacedOff(radios, wireless, radio, other.Name, idx) {
			return other.Name
		}
		if fallback == "" && !twin {
			fallback = other.Name
		}
	}
	return fallback
}

// keepsDisplacedOff: moving an AP of role idx onto target keeps off a displaced AP there
// that the Join putting the STA on staRadio would otherwise restore.
func keepsDisplacedOff(radios []facts.Radio, wireless []device.Section, staRadio, target string, idx int) bool {
	return slices.ContainsFunc(wireless, func(s device.Section) bool {
		return sectionOnRadio(s, target) && isAP(s) && roleIndex(s) == idx && restoresOnVacate(radios, wireless, staRadio, s, false)
	})
}

func roleIndex(ap device.Section) int {
	if isGuestRole(ap) {
		return 1
	}
	return 0
}

// hasTwinAP: another AP with ap's SSID and role stays enabled on another enabled radio,
// or is displaced on a radio the uplink STA leaves and comes back in the same Join.
// takenRoles holds the roles already moving onto each radio.
func hasTwinAP(radios []facts.Radio, wireless []device.Section, radio string, ap device.Section, takenRoles map[string][2]bool) bool {
	return slices.ContainsFunc(wireless, func(other device.Section) bool {
		if other.Name == ap.Name || !isTwin(ap, other) || sectionOnRadio(other, radio) {
			return false
		}
		devices := sectionDevices(other)
		if len(devices) == 0 {
			return false
		}
		if other.Options["disabled"] != "1" {
			return slices.ContainsFunc(devices, func(r string) bool { return radioEnabled(radios, wireless, r) })
		}
		roleMoved := slices.ContainsFunc(devices, func(r string) bool { return takenRoles[r][roleIndex(other)] })
		return restoresOnVacate(radios, wireless, radio, other, roleMoved)
	})
}

// isTwin: other is an AP with ap's non-empty SSID and role (main or guest).
func isTwin(ap, other device.Section) bool {
	ssid := ap.Options["ssid"]
	return ssid != "" && isAP(other) && other.Options["ssid"] == ssid && isGuestRole(other) == isGuestRole(ap)
}

// restoresOnVacate: a Join that puts the STA on staRadio restores ap, a displaced AP on a
// radio whose enabled uplink STA it moves away, unless an AP of ap's role is enabled there
// or moves onto it (roleMoved).
func restoresOnVacate(radios []facts.Radio, wireless []device.Section, staRadio string, ap device.Section, roleMoved bool) bool {
	devices := sectionDevices(ap)
	return len(devices) > 0 && !sectionOnRadio(ap, staRadio) &&
		slices.ContainsFunc(devices, func(r string) bool { return hostsUplinkSTA(wireless, r) }) &&
		canRestoreDisplacedAP(radios, wireless, ap) && !roleMoved && !roleEnabledOn(wireless, ap)
}

// roleEnabledOn: an enabled AP of ap's role (main or guest) is on any of ap's radios.
func roleEnabledOn(wireless []device.Section, ap device.Section) bool {
	return slices.ContainsFunc(sectionDevices(ap), func(radio string) bool {
		return slices.ContainsFunc(enabledAPsOn(wireless, radio), func(s device.Section) bool { return isGuestRole(s) == isGuestRole(ap) })
	})
}

// hostsUplinkSTA: an enabled managed uplink STA (`wwan`) is on radio.
func hostsUplinkSTA(wireless []device.Section, radio string) bool {
	return slices.ContainsFunc(enabledUplinkSTAs(wireless), func(s device.Section) bool { return sectionOnRadio(s, radio) })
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

// displaceWrites orders a Join's AP writes so no staged state has an enabled AP and STA
// on one radio: disable enabled uplink STAs, disable and mark displaced APs, move any
// movable APs, restore displaced APs and delete stale marks on the radios the STA leaves,
// stage the STA writes, and enable the STA last.
func displaceWrites(wireless []device.Section, staWrites []uciWrite, plan displacePlan) []uciWrite {
	var out []uciWrite
	for _, s := range enabledUplinkSTAs(wireless) {
		out = append(out, uciWrite{"set", "wireless", s.Name, "disabled", "1"})
	}
	for _, section := range plan.disabled {
		out = append(out,
			uciWrite{"set", "wireless", section, "disabled", "1"},
			uciWrite{"set", "wireless", section, displacedOption, "1"})
	}
	for _, m := range plan.moves {
		out = append(out, planAPMove(m.section, m.target))
	}
	for _, section := range plan.restored {
		out = append(out, restoreAPWrites(section)...)
	}
	for _, section := range plan.unmarked {
		out = append(out, uciWrite{"delete", "wireless", section, displacedOption, ""})
	}
	enable := uciWrite{"set", "wireless", "wwan", "disabled", "0"}
	if sta := uplinkSections(wireless); len(sta) > 0 {
		enable.section = sta[0].Name
	}
	for _, w := range staWrites {
		if w != enable && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return append(out, enable)
}

func joinAPExpectations(wireless []device.Section, disabled, restored []string) []apExpectation {
	var out []apExpectation
	for _, section := range wireless {
		if !isAP(section) {
			continue
		}
		if slices.Contains(disabled, section.Name) {
			out = append(out, apExpectation{section: section.Name, enabled: false})
		} else if slices.Contains(restored, section.Name) ||
			(section.Options["disabled"] != "1" && !allRadiosDisabled(wireless, section)) {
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

func markAPsUp(aps []lockout.AP, sections []string) {
	for i := range aps {
		if slices.Contains(sections, aps[i].Section) {
			aps[i].Enabled = true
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
		return s.Type == "wifi-iface" && sectionOnRadio(s, radio) && s.Options["mode"] == "sta" &&
			!isUplinkSTA(s) && s.Options["disabled"] != "1"
	})
}

// canRestoreDisplacedAP: ap is a displaced AP on an enabled radio that no foreign STA
// holds. The managed uplink STA is the caller's to disable or move in the same transaction.
func canRestoreDisplacedAP(radios []facts.Radio, wireless []device.Section, ap device.Section) bool {
	devices := sectionDevices(ap)
	return isDisplacedAP(ap) && len(devices) > 0 && !slices.ContainsFunc(devices, func(radio string) bool {
		return !radioEnabled(radios, wireless, radio) || hasForeignSTA(wireless, radio)
	})
}

// restoreAPWrites enables a displaced AP and deletes its mark.
func restoreAPWrites(section string) []uciWrite {
	return []uciWrite{
		{"set", "wireless", section, "disabled", "0"},
		{"delete", "wireless", section, displacedOption, ""},
	}
}

// vacatedRestore lists, for a Join that puts the STA on staRadio, the displaced APs it
// restores and the enabled APs whose stale mark it deletes on the radios its uplink STA
// leaves. takenRoles holds the roles the Join moves onto each radio.
func vacatedRestore(radios []facts.Radio, wireless []device.Section, staRadio string, takenRoles map[string][2]bool) (restored, unmarked []string) {
	for _, s := range wireless {
		if !isAP(s) {
			continue
		}
		devices := sectionDevices(s)
		roleMoved := slices.ContainsFunc(devices, func(r string) bool { return takenRoles[r][roleIndex(s)] })
		switch {
		case restoresOnVacate(radios, wireless, staRadio, s, roleMoved):
			restored = append(restored, s.Name)
		case s.Options["disabled"] != "1" && hasDisplacedMark(s) && !sectionOnRadio(s, staRadio) &&
			slices.ContainsFunc(devices, func(r string) bool { return hostsUplinkSTA(wireless, r) }):
			unmarked = append(unmarked, s.Name)
		}
	}
	return restored, unmarked
}

// movedRoles: the roles (main, guest) each move target receives.
func movedRoles(wireless []device.Section, moves []apMove) map[string][2]bool {
	out := map[string][2]bool{}
	for _, m := range moves {
		roles := out[m.target]
		for _, s := range wireless {
			if s.Name == m.section {
				roles[roleIndex(s)] = true
			}
		}
		out[m.target] = roles
	}
	return out
}
