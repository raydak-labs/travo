//go:build integration

package cli

import (
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/failover"
)

// Real netifd (booted container): the route rules failover writes to /etc/config/network
// reach the kernel with their mark, mask, destination and table (ADR 0018).
func TestRealRouteRules(t *testing.T) {
	ctx, d := t.Context(), New()
	want, err := failover.RouteRules([]string{"wan", "wwan"}, map[string]int{"wan": 1, "wwan": 5})
	if err != nil {
		t.Fatal(err)
	}
	network, err := d.Show(ctx, failover.NetworkConfig)
	if err != nil {
		t.Fatal(err)
	}
	if err := failover.StageRoutes(ctx, d, network, want); err != nil {
		t.Fatal(err)
	}
	if err := d.Commit(ctx, failover.NetworkConfig); err != nil {
		t.Fatal(err)
	}
	if err := d.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	var out string
	for range 20 {
		if out, err = d.IPv4Rules(ctx); err == nil {
			if err = failover.CheckRouteRules(out, want); err == nil {
				return
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("%v; ip -4 rule:\n%s", err, out)
}
