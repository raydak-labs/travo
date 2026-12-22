package failover

import (
	"context"
	"slices"

	"github.com/raydak-labs/travo/internal/atomicfile"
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

// SaveOrder updates the persisted uplink order while preserving Enabled. It reads no config:
// the priority transaction is already pending. An unsettled choice takes the order on both
// sides, whichever turns out to be in effect.
func (s *Service) SaveOrder(_ context.Context, uplinks []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.loadChoice()
	if err != nil {
		return err
	}
	c.Uplinks = slices.Clone(uplinks)
	if c.Previous != nil {
		c.Previous.Uplinks = slices.Clone(uplinks)
	}
	if err := c.Validate(); err != nil {
		return err
	}
	return atomicfile.WriteJSON(s.Path, c, 0o600)
}
