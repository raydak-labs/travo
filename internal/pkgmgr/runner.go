package pkgmgr

import (
	"context"
	"time"

	"github.com/raydak-labs/travo/internal/runner"
)

// Runner is the shared command runner.
type Runner = runner.Runner

// Timeout tiers for package ops: lists and installs go over the network and flash.
const (
	TierQuery   = 15 * time.Second
	TierUpdate  = 2 * time.Minute
	TierInstall = 10 * time.Minute
)

func run(ctx context.Context, r Runner, tier time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, tier)
	defer cancel()
	out, _, err := r(ctx, name, args...)
	return out, err
}
