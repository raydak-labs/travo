package uplinkpriority

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/cli"
	"github.com/raydak-labs/travo/internal/device/mock"
	"github.com/raydak-labs/travo/internal/failover"
	"github.com/raydak-labs/travo/internal/guard"
	"github.com/raydak-labs/travo/internal/pkgmgr"
	"github.com/raydak-labs/travo/internal/txn"
)

type fakeTxns struct {
	d          *mock.Device
	lastConfig []string
	probeErr   error
}

func (f *fakeTxns) Begin(ctx context.Context, _ string, configs []string, stage func(context.Context) error, probe txn.Probe) (txn.Status, error) {
	f.lastConfig = slices.Clone(configs)
	snaps := map[string][]device.Section{}
	existed := map[string]bool{}
	for _, c := range configs {
		secs, err := f.d.Show(ctx, c)
		if err == nil {
			snaps[c] = secs
			existed[c] = true
		}
	}
	if err := stage(ctx); err != nil {
		for _, c := range configs {
			_ = f.d.Revert(ctx, c)
		}
		return txn.Status{}, err
	}
	for _, c := range configs {
		_ = f.d.Commit(ctx, c)
	}
	if f.probeErr = probe(ctx); f.probeErr != nil {
		for _, c := range configs {
			after, _ := f.d.Show(ctx, c)
			for _, s := range after {
				_ = f.d.DeleteSection(ctx, c, s.Name)
			}
			if existed[c] {
				_ = f.d.Load(ctx, c, snaps[c])
			}
			_ = f.d.Commit(ctx, c)
		}
		return txn.Status{ID: "0123456789abcdef", Configs: configs, State: txn.RolledBack}, fmt.Errorf("%w: %w", txn.ErrProbeFailed, f.probeErr)
	}
	return txn.Status{ID: "0123456789abcdef", Configs: configs, State: txn.Pending}, nil
}

func (f *fakeTxns) Apply(context.Context, []string, func(context.Context) error) error {
	return errors.New("uplink priority uses Begin only")
}

func (f *fakeTxns) Reap(context.Context) {}

type fakeRoutes struct {
	found bool
	err   error
	after *bool // optional override after commit
	calls int
}

func (r *fakeRoutes) DefaultIPv4Route(context.Context) (device.IPv4DefaultRoute, bool, error) {
	r.calls++
	if r.calls > 1 && r.after != nil {
		return device.IPv4DefaultRoute{Device: "eth0", Gateway: "192.0.2.1"}, *r.after, r.err
	}
	return device.IPv4DefaultRoute{Device: "eth0", Gateway: "192.0.2.1"}, r.found, r.err
}

func newRig(t *testing.T) (*Service, *mock.Device, *fakeTxns, *fakeRoutes, *failover.Service) {
	t.Helper()
	d := mock.New()
	_ = d.Load(t.Context(), "network", []device.Section{
		{Name: "lan", Type: "interface", Options: map[string]string{"proto": "static", "ipaddr": "192.168.1.1"}},
		{Name: "wan", Type: "interface", Options: map[string]string{"proto": "dhcp"}},
		{Name: "wwan", Type: "interface", Options: map[string]string{"proto": "dhcp", "metric": "20"}},
	})
	mwanSecs, err := cli.ParseExport(failover.Config, "package mwan3\n\n"+string(mock.MWAN3Stock))
	if err != nil {
		t.Fatal(err)
	}
	_ = d.Load(t.Context(), failover.Config, mwanSecs)
	d.SetService(failover.Package, false, false)

	pm := pkgmgr.NewMock()
	_ = pm.Install(t.Context(), failover.Package)
	g := guard.Dir{Path: filepath.Join(t.TempDir(), "guards"), Now: time.Now}
	tx := &fakeTxns{d: d}
	fo := &failover.Service{
		UCI: d, Reorder: d, Ubus: d, Committed: d, Services: d, Runtime: d, Rules: d, Mangle: d, Autostart: d,
		Packages: pm, Guards: g, Txns: tx, Exclusive: new(sync.Mutex),
		Online:    func(context.Context) bool { return true },
		FreeBytes: func() (uint64, error) { return 64 << 20, nil },
		Path:      filepath.Join(t.TempDir(), "failover.json"), ProbeWait: 100 * time.Millisecond,
	}
	routes := &fakeRoutes{found: true}
	svc := &Service{
		UCI: d, Routes: routes, Txns: tx, Failover: fo,
		ProbeWait: 50 * time.Millisecond, ProbeSettle: time.Millisecond, Tick: time.Millisecond,
	}
	return svc, d, tx, routes, fo
}

func TestGetAndSetWithoutFailover(t *testing.T) {
	svc, d, tx, _, _ := newRig(t)

	got, err := svc.Get(t.Context())
	if err != nil || !slices.Equal(got.Order, []string{"wan", "wwan", "usbtether"}) {
		t.Fatalf("default Get = %+v, %v", got, err)
	}
	// No-op order returns txn.ErrNoChanges.
	if _, err := svc.Set(t.Context(), []string{"wan", "wwan", "usbtether"}); !errors.Is(err, txn.ErrNoChanges) {
		t.Fatalf("no-op Set = %v, want ErrNoChanges", err)
	}
	// Invalid order returns ErrInvalid.
	if _, err := svc.Set(t.Context(), []string{"wan", "wwan"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid Set = %v, want ErrInvalid", err)
	}

	st, err := svc.Set(t.Context(), []string{"wwan", "usbtether", "wan"})
	if err != nil || st.State != txn.Pending {
		t.Fatalf("Set = %+v, %v", st, err)
	}
	if !slices.Equal(tx.lastConfig, []string{Config, "network"}) {
		t.Fatalf("configs = %v, want [travo network] (mwan3 untouched when failover disabled)", tx.lastConfig)
	}
	got, err = svc.Get(t.Context())
	if err != nil || !slices.Equal(got.Order, []string{"wwan", "usbtether", "wan"}) {
		t.Fatalf("Get after Set = %+v, %v", got, err)
	}
	netSecs, _ := d.Show(t.Context(), "network")
	byName := map[string]device.Section{}
	for _, s := range netSecs {
		byName[s.Name] = s
	}
	if byName["wwan"].Options["metric"] != "10" || byName["wan"].Options["metric"] != "30" {
		t.Fatalf("network metrics = wwan:%q wan:%q", byName["wwan"].Options["metric"], byName["wan"].Options["metric"])
	}
	if _, exists := byName["usbtether"]; exists {
		t.Fatal("usbtether should not have been created in network")
	}
}

func TestSetSyncsMwan3WhenFailoverEnabled(t *testing.T) {
	svc, d, tx, _, fo := newRig(t)

	// Enable failover with wan -> wwan first.
	if st, err := fo.Enable(t.Context(), []string{"wan", "wwan"}); err != nil || st.State != txn.Pending {
		t.Fatalf("fo.Enable = %+v, %v", st, err)
	}
	d.ServiceActions = nil

	// Change priority to wwan -> usbtether -> wan: failover active subset [wan, wwan] becomes [wwan, wan].
	st, err := svc.Set(t.Context(), []string{"wwan", "usbtether", "wan"})
	if err != nil || st.State != txn.Pending {
		t.Fatalf("Set with failover = %+v, %v (probe %v)", st, err, tx.probeErr)
	}
	if !slices.Equal(tx.lastConfig, []string{Config, "network", failover.Config}) {
		t.Fatalf("configs = %v, want [travo network mwan3]", tx.lastConfig)
	}
	foSet, err := fo.LoadSettings(t.Context())
	if err != nil || !foSet.Enabled || !slices.Equal(foSet.Uplinks, []string{"wwan", "wan"}) {
		t.Fatalf("failover settings after sync = %+v, %v", foSet, err)
	}
	mwanSecs, _ := d.Show(t.Context(), failover.Config)
	byName := map[string]device.Section{}
	for _, s := range mwanSecs {
		byName[s.Name] = s
	}
	if byName[failover.MemberName("wwan")].Options["metric"] != "1" || byName[failover.MemberName("wan")].Options["metric"] != "2" {
		t.Fatalf("mwan3 member metrics = wwan:%q wan:%q",
			byName[failover.MemberName("wwan")].Options["metric"],
			byName[failover.MemberName("wan")].Options["metric"])
	}
	if !slices.Equal(byName[failover.Policy].Lists["use_member"], []string{failover.MemberName("wwan"), failover.MemberName("wan")}) {
		t.Fatalf("policy members = %v", byName[failover.Policy].Lists["use_member"])
	}

	// Changing only usbtether's rank relative to wwan/wan when failover is [wwan, wan] should NOT touch mwan3.
	st, err = svc.Set(t.Context(), []string{"wwan", "wan", "usbtether"})
	if err != nil || st.State != txn.Pending {
		t.Fatalf("Set without mwan3 order change = %+v, %v", st, err)
	}
	if !slices.Equal(tx.lastConfig, []string{Config, "network"}) {
		t.Fatalf("configs = %v, want [travo network] when mwan3 relative order unchanged", tx.lastConfig)
	}
}

func TestSetRollsBackWhenRouteLost(t *testing.T) {
	svc, d, _, routes, _ := newRig(t)
	lost := false
	routes.after = &lost

	st, err := svc.Set(t.Context(), []string{"wwan", "wan", "usbtether"})
	if !errors.Is(err, txn.ErrProbeFailed) || st.State != txn.RolledBack {
		t.Fatalf("Set with lost route = %+v, %v", st, err)
	}
	got, _ := svc.Get(t.Context())
	if !slices.Equal(got.Order, []string{"wan", "wwan", "usbtether"}) {
		t.Fatalf("order after rollback = %v, want default", got.Order)
	}
	netSecs, _ := d.Show(t.Context(), "network")
	for _, s := range netSecs {
		if s.Name == "wwan" && s.Options["metric"] != "20" {
			t.Fatalf("wwan metric after rollback = %q, want 20", s.Options["metric"])
		}
	}
}

func TestSetRefusesWithoutAReadableRoute(t *testing.T) {
	svc, _, _, routes, _ := newRig(t)
	routes.err = errors.New("ip route failed")
	if st, err := svc.Set(t.Context(), []string{"wwan", "usbtether", "wan"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Set = %+v, %v; want ErrUnavailable", st, err)
	}
	if got, err := svc.Get(t.Context()); err != nil || !slices.Equal(got.Order, []string{"wan", "wwan", "usbtether"}) {
		t.Fatalf("Get after a refused Set = %+v, %v", got, err)
	}
}
