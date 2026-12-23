package failover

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
	"github.com/raydak-labs/travo/internal/device/mock"
	"github.com/raydak-labs/travo/internal/guard"
	"github.com/raydak-labs/travo/internal/pkgmgr"
	"github.com/raydak-labs/travo/internal/tailscale"
	"github.com/raydak-labs/travo/internal/txn"
)

// fakeTxns commits and probes like Begin; rollback restores the snapshot when the probe fails.
type fakeTxns struct {
	d        *mock.Device
	guards   guard.Dir
	probeErr error
	hold     bool // keep the txn guard as if the user has not confirmed yet
	configs  []string
	// expire restores what the last Begin replaced, as an expired confirm window does.
	expire func()
	// onCommit runs between the commit and the probe.
	onCommit func()
	// restored: the window expired and the watchdog is done, but nothing dropped the guard yet.
	restored bool
}

func (f *fakeTxns) Reap(context.Context) {
	if f.restored {
		_ = f.guards.Release(txn.GuardName)
	}
}

// Apply commits without a probe, like txn.Manager.Apply.
func (f *fakeTxns) Apply(ctx context.Context, configs []string, stage func(context.Context) error) error {
	if err := f.guards.Check(txn.Conflicts(ctx)); err != nil {
		return err
	}
	if err := stage(ctx); err != nil {
		return err
	}
	for _, c := range configs {
		if err := f.d.Commit(ctx, c); err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeTxns) Begin(ctx context.Context, _ string, configs []string, stage func(context.Context) error, probe txn.Probe) (txn.Status, error) {
	f.configs = configs
	before := map[string][]device.Section{}
	for _, c := range configs {
		before[c], _ = f.d.Show(ctx, c)
	}
	f.expire = func() {
		for _, c := range configs { // the watchdog restores the whole files
			after, _ := f.d.Show(ctx, c)
			for _, s := range after {
				_ = f.d.DeleteSection(ctx, c, s.Name)
			}
			_ = f.d.Load(ctx, c, before[c])
			_ = f.d.Commit(ctx, c)
		}
	}
	if err := stage(ctx); err != nil {
		for _, c := range configs {
			_ = f.d.Revert(ctx, c)
		}
		return txn.Status{}, err
	}
	changed := false
	for _, c := range configs {
		pending, _ := f.d.Pending(ctx, c)
		changed = changed || pending
	}
	if !changed {
		return txn.Status{}, txn.ErrNoChanges
	}
	for _, c := range configs {
		if err := f.d.Commit(ctx, c); err != nil {
			return txn.Status{}, err
		}
	}
	if f.onCommit != nil {
		f.onCommit()
	}
	if f.probeErr = probe(ctx); f.probeErr != nil {
		f.expire()
		return txn.Status{ID: "0123456789abcdef", State: txn.RolledBack}, fmt.Errorf("%w: %w", txn.ErrProbeFailed, f.probeErr) // as txn.Manager wraps it
	}
	if f.hold {
		_ = f.guards.Acquire(txn.GuardName)
	}
	return txn.Status{ID: "0123456789abcdef", Configs: configs, State: txn.Pending}, nil
}

type rig struct {
	s      *Service
	d      *mock.Device
	pm     *pkgmgr.Mock
	txns   *fakeTxns
	online bool
	// ts and tsCLI are the real Tailscale service over the same mocks (tailscale_test.go).
	ts    *tailscale.Service
	tsCLI *tailscale.Mock
}

func newRig(t *testing.T, installed bool) *rig {
	t.Helper()
	d := stockRouter(t)
	d.SetService(Package, false, false)
	pm := pkgmgr.NewMock()
	if installed {
		_ = pm.Install(t.Context(), Package)
	}
	g := guard.Dir{Path: filepath.Join(t.TempDir(), "guards"), Now: time.Now}
	r := &rig{d: d, pm: pm, online: true, tsCLI: tailscale.NewMock()}
	d.SetService(tailscale.Package, false, false)
	r.ts = &tailscale.Service{CLI: r.tsCLI, Packages: pm, Services: d, UCI: d, Guards: g, Every: time.Millisecond}
	r.txns = &fakeTxns{d: d, guards: g}
	r.s = &Service{UCI: d, Reorder: d, Ubus: d, Committed: d, Services: d, Runtime: d, Rules: d, Mangle: d, Autostart: d, Packages: pm, Guards: g, Txns: r.txns, Exclusive: new(sync.Mutex),
		Tailnet: r.ts, FreeBytes: func() (uint64, error) { return 64 << 20, nil },
		Online: func(context.Context) bool { return r.online }, Path: filepath.Join(t.TempDir(), "failover.json"),
		ProbeWait: 100 * time.Millisecond}
	return r
}

func TestEnableInstallsStopsStockThenAppliesAndProves(t *testing.T) {
	r := newRig(t, false)
	st, err := r.s.Enable(t.Context(), []string{"wwan", "wan"})
	if err != nil || st.State != txn.Pending {
		t.Fatalf("enable = %+v, %v (probe %v)", st, err, r.txns.probeErr)
	}
	if v, _ := r.pm.Version(t.Context(), Package); v == "" {
		t.Fatal("mwan3 not installed")
	}
	if !slices.Equal(r.d.ServiceActions, []string{"mwan3 stop", "mwan3 disable", "mwan3 restart"}) {
		t.Fatalf("service actions = %v (stock config must be stopped before any start)", r.d.ServiceActions)
	}
	set, _ := r.s.LoadSettings(t.Context())
	if !set.Enabled || !slices.Equal(set.Uplinks, []string{"wwan", "wan"}) {
		t.Fatalf("settings = %+v", set)
	}
	if !Active(show(t, r.d)) {
		t.Fatal("config not active")
	}
}

func TestEnableRefusesOfflineAndBadSettings(t *testing.T) {
	r := newRig(t, true)
	r.online = false
	if _, err := r.s.Enable(t.Context(), []string{"wan", "wwan"}); !errors.Is(err, ErrOffline) {
		t.Fatalf("offline: %v", err)
	}
	r.online = true
	if _, err := r.s.Enable(t.Context(), []string{"wan"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("one uplink: %v", err)
	}
	if len(r.d.ServiceActions) != 0 {
		t.Fatalf("refusals acted: %v", r.d.ServiceActions)
	}
}

func TestProbeFailureRollsBackAndReconcilerStopsMwan3(t *testing.T) {
	r := newRig(t, true)
	calls := 0
	r.s.Online = func(context.Context) bool { calls++; return calls == 1 } // online before, not after
	st, err := r.s.Enable(t.Context(), []string{"wan", "wwan"})
	if !errors.Is(err, txn.ErrProbeFailed) || st.State != txn.RolledBack || !errors.Is(r.txns.probeErr, ErrNotUp) {
		t.Fatalf("enable = %+v, %v (probe %v)", st, err, r.txns.probeErr)
	}
	if Active(show(t, r.d)) {
		t.Fatal("rolled-back config still active")
	}
	if set, _ := r.s.LoadSettings(t.Context()); set.Enabled {
		t.Fatal("a rolled-back enable was recorded")
	}
	// mwan3 was started by the probe and now runs the restored stock config.
	if err := r.s.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	if running, _ := r.d.ServiceRunning(t.Context(), Package); running {
		t.Fatal("reconciler left mwan3 running on the stock config")
	}
}

// #277: a request through the main table is no proof. The probe needs every uplink tracked
// online and the mangle rules routing by travo_failover; otherwise the apply rolls back.
func TestProbeNeedsMwan3RoutingByThePolicy(t *testing.T) {
	for name, tc := range map[string]struct {
		script func(*mock.Device)
		check  ProbeCheck
	}{
		"backup offline":               {func(d *mock.Device) { d.MWAN3Offline = []string{"wwan"} }, CheckTracking},
		"route rule not in the kernel": {func(d *mock.Device) { d.IPRulesOut = "0:\tfrom all lookup local\n" }, CheckRouteRule},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, true)
			tc.script(r.d)
			st, err := r.s.Enable(t.Context(), []string{"wan", "wwan"})
			if !errors.Is(err, txn.ErrProbeFailed) || st.State != txn.RolledBack || !errors.Is(r.txns.probeErr, ErrNotUp) {
				t.Fatalf("enable = %+v, %v (probe %v)", st, err, r.txns.probeErr)
			}
			// The answer names the failed check (#277), so the UI can say why.
			var pe *ProbeError
			if !errors.As(err, &pe) || pe.Check != tc.check {
				t.Fatalf("probe error = %v, want check %s", err, tc.check)
			}
			if Active(show(t, r.d)) {
				t.Fatal("rolled-back config still active")
			}
		})
	}
}

func TestReconcilerWaitsForConfirmThenBootEnables(t *testing.T) {
	r := newRig(t, true)
	r.txns.hold = true
	if _, err := r.s.Enable(t.Context(), []string{"wan", "wwan"}); err != nil {
		t.Fatal(err)
	}
	n := len(r.d.ServiceActions)
	if err := r.s.Reconcile(t.Context()); err != nil || len(r.d.ServiceActions) != n {
		t.Fatalf("acted while pending: %v %v", r.d.ServiceActions, err)
	}
	if err := r.txns.guards.Release(txn.GuardName); err != nil { // the user confirmed
		t.Fatal(err)
	}
	if err := r.s.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := r.d.ServiceActions[n:]; !slices.Equal(got, []string{"mwan3 enable"}) {
		t.Fatalf("after confirm: %v", got)
	}
	if err := r.s.Reconcile(t.Context()); err != nil || len(r.d.ServiceActions) != n+1 {
		t.Fatalf("second tick acted again: %v", r.d.ServiceActions)
	}
}

func TestDisableStopsAndKeepsConfig(t *testing.T) {
	r := newRig(t, true)
	if _, err := r.s.Enable(t.Context(), []string{"wan", "wwan"}); err != nil {
		t.Fatal(err)
	}
	if err := r.s.Disable(t.Context()); err != nil {
		t.Fatal(err)
	}
	if running, _ := r.d.ServiceRunning(t.Context(), Package); running {
		t.Fatal("mwan3 still running")
	}
	if !Active(show(t, r.d)) {
		t.Fatal("disable removed the config")
	}
	st, err := r.s.Status(t.Context())
	if err != nil || st.Enabled || st.Running || !st.Active || !st.Installed {
		t.Fatalf("status = %+v, %v", st, err)
	}
}

func TestServiceFailureKeepsGuardAndBlocks(t *testing.T) {
	r := newRig(t, true)
	if _, err := r.s.Enable(t.Context(), []string{"wan", "wwan"}); err != nil {
		t.Fatal(err)
	}
	r.d.ServiceErr = errors.New("init script failed")
	if err := r.s.Disable(t.Context()); err == nil {
		t.Fatal("want error")
	}
	st, err := r.s.Status(t.Context())
	if err != nil || !st.Blocked {
		t.Fatalf("status = %+v, %v", st, err)
	}
	n := len(r.d.ServiceActions)
	if err := r.s.Reconcile(t.Context()); err != nil || len(r.d.ServiceActions) != n {
		t.Fatalf("reconciler acted past a kept guard: %v", err)
	}
}

func TestStatusWithoutPackage(t *testing.T) {
	r := newRig(t, false)
	st, err := r.s.Status(t.Context())
	if err != nil || st.Installed || st.Enabled || len(st.States) != 3 || !slices.Equal(st.Uplinks, []string{"wan", "wwan"}) {
		t.Fatalf("status = %+v, %v", st, err)
	}
	if _, err := (&Service{}).Status(t.Context()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unwired: %v", err)
	}
}

func TestStatusReportsTrackedUplinks(t *testing.T) {
	r := newRig(t, true)
	if _, err := r.s.Enable(t.Context(), []string{"wwan", "wan"}); err != nil {
		t.Fatal(err)
	}
	r.d.MWAN3Offline = []string{"wwan"}
	st, err := r.s.Status(t.Context())
	if err != nil || !st.Running {
		t.Fatalf("status = %+v, %v", st, err)
	}
	got := map[string]*bool{}
	for _, u := range st.States {
		got[u.Name] = u.Online
	}
	if got["wwan"] == nil || *got["wwan"] || got["wan"] == nil || !*got["wan"] || got["usbtether"] != nil {
		t.Fatalf("online: wwan %v, wan %v, usbtether %v", got["wwan"], got["wan"], got["usbtether"])
	}
	// Nothing tracks a stopped mwan3.
	r.d.SetService(Package, false, false)
	st, err = r.s.Status(t.Context())
	if err != nil || st.States[0].Online != nil || st.States[1].Online != nil {
		t.Fatalf("stopped: %+v, %v", st, err)
	}
}
