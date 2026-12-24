package vpntunnel

import (
	"errors"
	"slices"
	"testing"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/txn"
)

// A wg0 applied before its profile and resolvers were recorded that already runs as the selected profile:
// Enable records them alone, without restarting wg0 or proving a handshake.
func TestEnableRecordsProfileAndResolversWithoutRestart(t *testing.T) {
	ctx := t.Context()
	e := newTunnelEnv(t)
	e.importSelect(t, 1, "198.18.0.1")
	if _, err := e.s.Set(ctx, true); err != nil {
		t.Fatal(err)
	}
	d := e.d
	if err := d.DeleteOption(ctx, "network", "wg0", ResolversOption); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteOption(ctx, "network", "wg0", ProfileOption); err != nil {
		t.Fatal(err)
	}
	if err := d.Commit(ctx, "network"); err != nil {
		t.Fatal(err)
	}
	txns := e.s.txns.(*stageOnly)
	if _, err := e.s.Set(ctx, true); err != nil {
		t.Fatalf("recording the resolvers: %v", err)
	}
	if err := txns.probe(ctx); err != nil {
		t.Fatalf("probe for a resolvers-only change: %v", err)
	}
	if ups := e.s.control.(*proofDevice).ups; len(ups) != 0 {
		t.Fatalf("wg0 restarted for a resolvers-only change: %v", ups)
	}
	if got := e.resolvers(t); !slices.Equal(got, addrs("198.18.0.1")) {
		t.Fatalf("%v", got)
	}
	want, _, err := e.store.SelectedProfile()
	if err != nil {
		t.Fatal(err)
	}
	network, _ := d.Show(ctx, "network")
	at := slices.IndexFunc(network, func(s device.Section) bool { return s.Name == "wg0" })
	if got := network[at].Options[ProfileOption]; got != want {
		t.Fatalf("recorded profile %q, want %q", got, want)
	}
	if _, err := e.s.Set(ctx, true); !errors.Is(err, txn.ErrNoChanges) {
		t.Fatalf("second apply: %v", err)
	}
}
