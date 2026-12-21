package failover

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/raydak-labs/travo/internal/device"
)

// Routing next to Tailscale (ADR 0018 "Routing next to Tailscale"). tailscaled installs its
// `ip rule`s before or after mwan3's, depending on what it finds when it starts. These
// network rules sit before both, so LAN clients reach tailnet peers and tailscaled's own
// packets follow the active uplink either way. Without Tailscale they match nothing.
const (
	// NetworkConfig is the UCI config that holds the route rules.
	NetworkConfig = "network"
	// RoutePrefix marks Travo's route rules; they are owned by name.
	RoutePrefix = "travo_fo_"
	// RouteSelf sends tailscaled's own packets to main when no uplink rule took them.
	RouteSelf = RoutePrefix + "self"
	// RouteTailnet sends the tailnet range to tailscaled's route table.
	RouteTailnet = RoutePrefix + "tailnet"

	tailscaleMark  = 0x80000  // on every packet tailscaled sends itself
	tailscaleMask  = 0xff0000 // Tailscale's part of the mark
	tailscaleTable = "52"
	tailnetRange   = "100.64.0.0/10"
	mwan3Mask      = 0x3f00 // stock mmx_mask

	// mwan3's stop deletes every rule with a four-digit priority from 1000 to 3999, so
	// Travo's stay below. Uplink rules use uplinkPriority + id, then self, then tailnet.
	uplinkPriority  = 900
	selfPriority    = 980
	tailnetPriority = 990
	// maxTableID is the last mwan3 interface id its mask leaves room for.
	maxTableID = 60
)

// TableIDs are mwan3's interface ids, which are also its route table numbers and, shifted
// by 8, its packet marks: the 1-based position among all interface sections in config
// order, disabled ones included.
func TableIDs(mwan3 []device.Section) map[string]int {
	ids := map[string]int{}
	for _, s := range mwan3 {
		if s.Type == "interface" {
			ids[s.Name] = len(ids) + 1
		}
	}
	return ids
}

// RouteRules are the network rule sections for the chosen uplinks.
func RouteRules(uplinks []string, ids map[string]int) ([]device.Section, error) {
	var out []device.Section
	for _, u := range uplinks {
		id, ok := ids[u]
		if !ok || id < 1 || id > maxTableID {
			return nil, fmt.Errorf("mwan3 id of %s is %d, want 1 to %d", u, id, maxTableID)
		}
		out = append(out, section(RoutePrefix+u, "rule", map[string]string{
			"mark":     fmt.Sprintf("0x%x/0x%x", tailscaleMark|id<<8, tailscaleMask|mwan3Mask),
			"lookup":   strconv.Itoa(id),
			"priority": strconv.Itoa(uplinkPriority + id),
		}, nil))
	}
	return append(out,
		section(RouteSelf, "rule", map[string]string{
			"mark":     fmt.Sprintf("0x%x/0x%x", tailscaleMark, tailscaleMask),
			"lookup":   "main",
			"priority": strconv.Itoa(selfPriority),
		}, nil),
		section(RouteTailnet, "rule", map[string]string{
			"dest":     tailnetRange,
			"lookup":   tailscaleTable,
			"priority": strconv.Itoa(tailnetPriority),
		}, nil)), nil
}

// CheckRoutes refuses a network section of another type on a name Travo writes.
func CheckRoutes(network []device.Section, uplinks []string) error {
	names := []string{RouteSelf, RouteTailnet}
	for _, u := range uplinks {
		names = append(names, RoutePrefix+u)
	}
	for _, c := range network {
		if slices.Contains(names, c.Name) && c.Type != "rule" {
			return fmt.Errorf("%w: %s.%s is a %s", ErrConflict, NetworkConfig, c.Name, c.Type)
		}
	}
	return nil
}

// StageRoutes writes the rules set-if-different and deletes those of uplinks no longer
// chosen, under the caller's network lock.
func StageRoutes(ctx context.Context, uci device.UCI, network, want []device.Section) error {
	byName := map[string]device.Section{}
	for _, c := range network {
		byName[c.Name] = c
	}
	for _, w := range want {
		cur, ok := byName[w.Name]
		if ok && maps.Equal(cur.Options, w.Options) && len(cur.Lists) == 0 {
			continue
		}
		if ok { // replace the whole section: a leftover option would narrow the rule
			if err := uci.DeleteSection(ctx, NetworkConfig, w.Name); err != nil {
				return err
			}
		}
		if err := uci.SetType(ctx, NetworkConfig, w.Name, w.Type); err != nil {
			return err
		}
		for _, k := range slices.Sorted(maps.Keys(w.Options)) {
			if err := uci.Set(ctx, NetworkConfig, w.Name, k, w.Options[k]); err != nil {
				return err
			}
		}
	}
	for _, c := range network {
		if !staleRoute(c, want) {
			continue
		}
		if err := uci.DeleteSection(ctx, NetworkConfig, c.Name); err != nil {
			return err
		}
	}
	return nil
}

func staleRoute(c device.Section, want []device.Section) bool {
	uplink, ours := strings.CutPrefix(c.Name, RoutePrefix)
	return ours && c.Type == "rule" && slices.Contains(Candidates, uplink) &&
		!slices.ContainsFunc(want, func(w device.Section) bool { return w.Name == c.Name })
}

// networkSections reads /etc/config/network; a missing config has no sections.
func (s *Service) networkSections(ctx context.Context) ([]device.Section, error) {
	secs, err := s.UCI.Show(ctx, NetworkConfig)
	if err != nil && !errors.Is(err, device.ErrNotFound) {
		return nil, errors.Join(ErrUnavailable, err)
	}
	return secs, nil
}

// refuseForeignRoutes runs CheckRoutes before any write.
func (s *Service) refuseForeignRoutes(ctx context.Context, uplinks []string) error {
	network, err := s.networkSections(ctx)
	if err != nil {
		return err
	}
	return CheckRoutes(network, uplinks)
}

// stagePlan stages the mwan3 plan, then the route rules: a new interface section has its
// id only once it is staged. It returns the plan the probe verifies.
func (s *Service) stagePlan(ctx context.Context, set Settings) (Plan, error) {
	fresh, err := s.UCI.Show(ctx, Config)
	if err != nil {
		return Plan{}, err
	}
	p, err := PlanApply(fresh, set)
	if err != nil {
		return Plan{}, err
	}
	if err := Stage(ctx, s.UCI, s.Reorder, fresh, p, s.Ordered); err != nil {
		return Plan{}, err
	}
	staged, err := s.UCI.Show(ctx, Config)
	if err != nil {
		return Plan{}, err
	}
	p.IDs = TableIDs(staged)
	if p.Routes, err = RouteRules(set.Uplinks, p.IDs); err != nil {
		return Plan{}, err
	}
	network, err := s.networkSections(ctx)
	if err != nil {
		return Plan{}, err
	}
	if err := CheckRoutes(network, set.Uplinks); err != nil {
		return Plan{}, err
	}
	return p, StageRoutes(ctx, s.UCI, network, p.Routes)
}
