package failover

import (
	"context"
	"slices"

	"github.com/raydak-labs/travo/internal/device"
)

// StagePlan writes a planned mwan3 config under the caller's transaction locks.
func (s *Service) StagePlan(ctx context.Context, current []device.Section, plan Plan) error {
	return Stage(ctx, s.UCI, s.Reorder, current, plan, s.Ordered)
}

// ProvePlan restarts mwan3 and verifies the committed config, tracking, mangle rules and
// outbound reachability against plan. tailscaled keeps running: it notices that mwan3's stop
// deleted its rules and adds them again.
func (s *Service) ProvePlan(ctx context.Context, plan *Plan) error {
	return s.prove(ctx, plan, &tailnetRun{})
}

// SaveOrder updates the persisted failover.json uplink order while preserving Enabled.
func (s *Service) SaveOrder(ctx context.Context, uplinks []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	set, err := s.LoadSettings(ctx)
	if err != nil {
		return err
	}
	set.Uplinks = slices.Clone(uplinks)
	if err := set.Validate(); err != nil {
		return err
	}
	return s.saveSettings(set)
}
