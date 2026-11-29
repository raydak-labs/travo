package vpndns

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/cli"
	"github.com/raydak-labs/travo/internal/device/mock"
	"github.com/raydak-labs/travo/internal/dnslayer"
	"github.com/raydak-labs/travo/internal/guard"
	"github.com/raydak-labs/travo/internal/txn"
	"github.com/raydak-labs/travo/internal/uciwrite"
	"github.com/raydak-labs/travo/internal/vpnprofiles"
	"github.com/raydak-labs/travo/internal/vpnstatus"
)

var ctx = context.Background()

// The router's captured dnsmasq config (testdata/device/axt1800-25.12.6/PROVENANCE.md).
const dhcpFixture = "../../testdata/device/axt1800-25.12.6/uci-export-dhcp.txt"

type commitApplier struct {
	d    *mock.Device
	fail bool
}

// Mirrors txn.Manager.Apply: stage, commit, revert on failure.
func (a *commitApplier) Apply(ctx context.Context, configs []string, stage func(context.Context) error) error {
	if err := stage(ctx); err != nil {
		return errors.Join(err, a.d.Revert(ctx, "dhcp"))
	}
	if a.fail {
		return errors.Join(errors.New("apply failed"), a.d.Revert(ctx, "dhcp"))
	}
	for _, c := range configs {
		if err := a.d.Commit(ctx, c); err != nil {
			return err
		}
	}
	return nil
}

func (a *commitApplier) ApplyWithLocks(ctx context.Context, configs, _ []string, stage func(context.Context) error) error {
	return a.Apply(ctx, configs, stage)
}

type tunnel struct {
	status vpnstatus.TunnelStatus
	err    error
}

func (t *tunnel) Status(context.Context) (vpnstatus.TunnelStatus, error) { return t.status, t.err }

type profiles struct {
	dns                   []netip.Addr
	transactionDuringRead bool
	transactionSinceRead  bool
	err                   error
}

func (p *profiles) resolvers(context.Context, bool) (Read, error) {
	return Read{DNS: p.dns, NoTransactionDuringRead: !p.transactionDuringRead,
		NoTransactionSince: func() (bool, error) { return !p.transactionDuringRead && !p.transactionSinceRead, nil }}, p.err
}

type env struct {
	svc     *Service
	layers  *dnslayer.Service
	dev     *mock.Device
	apply   *commitApplier
	tunnel  *tunnel
	profile *profiles
	lookups []string
	lookErr error
}

func setup(t *testing.T) *env {
	t.Helper()
	raw, err := os.ReadFile(dhcpFixture)
	if err != nil {
		t.Fatal(err)
	}
	secs, err := cli.ParseExport("dhcp", string(raw))
	if err != nil {
		t.Fatal(err)
	}
	d := mock.New()
	if err := d.Load(ctx, "dhcp", secs); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	e := &env{dev: d, apply: &commitApplier{d: d},
		tunnel:  &tunnel{status: vpnstatus.TunnelStatus{State: vpnstatus.Connected}},
		profile: &profiles{dns: []netip.Addr{netip.MustParseAddr("10.64.0.1")}}}
	e.layers = &dnslayer.Service{Device: d, Guards: guard.Dir{Path: filepath.Join(dir, "guards"), Now: time.Now},
		RecordPath: filepath.Join(dir, "dns-layers.json"), Apply: e.apply}
	e.svc = &Service{Tunnel: e.tunnel, Resolvers: e.profile.resolvers, Layers: e.layers,
		ReadDNS: func(ctx context.Context) (dnslayer.State, error) {
			_, st, err := dnslayer.ReadState(ctx, d)
			return st, err
		},
		Lookup: func(_ context.Context, host string) error {
			e.lookups = append(e.lookups, host)
			return e.lookErr
		},
		Nonce: func() string { return "n1" }}
	return e
}

func (e *env) live(t *testing.T) dnslayer.State {
	t.Helper()
	_, st, err := dnslayer.ReadState(ctx, e.dev)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func (e *env) reconcile(t *testing.T, want Action) {
	t.Helper()
	got, err := e.svc.Reconcile(ctx)
	if err != nil || got != want {
		t.Fatalf("reconcile: %v %v, want %v", got, err, want)
	}
}

func TestReconcilePushesThenPopsToBase(t *testing.T) {
	e := setup(t)
	base := e.live(t)
	e.reconcile(t, Push)
	st := e.live(t)
	if !slices.Equal(st.Server.Values, []string{"10.64.0.1"}) || st.NoResolv.Value != "1" {
		t.Fatalf("vpn layer not live: %+v", st)
	}
	e.reconcile(t, Keep) // idempotent
	e.tunnel.status.State = vpnstatus.NoHandshake
	e.reconcile(t, Keep)
	e.tunnel.status.State = vpnstatus.Disabled
	e.reconcile(t, Pop)
	if got := e.live(t); !reflect.DeepEqual(got, base) {
		t.Fatalf("base not restored:\n got %+v\nwant %+v", got, base)
	}
	if _, err := os.Stat(e.layers.RecordPath); !os.IsNotExist(err) {
		t.Fatalf("record kept after last pop: %v", err)
	}
}

func TestReconcileUnreadableInputsChangeNothing(t *testing.T) {
	e := setup(t)
	e.tunnel.err = errors.New("ubus timeout")
	e.reconcile(t, Keep)
	e.tunnel.err = nil
	e.profile.err = errors.New("corrupt store")
	e.reconcile(t, Keep)
	if _, err := os.Stat(e.layers.RecordPath); !os.IsNotExist(err) {
		t.Fatal("layer written from unreadable inputs")
	}
}

func TestReconcileNoProfileMeansNoResolvers(t *testing.T) {
	e := setup(t)
	e.reconcile(t, Push)
	e.profile.err = vpnprofiles.ErrNotFound
	e.reconcile(t, Pop)
}

func TestFailedApplyIsReportedAndNotRetried(t *testing.T) {
	e := setup(t)
	e.apply.fail = true
	if _, err := e.svc.Reconcile(ctx); err == nil {
		t.Fatal("want apply error")
	}
	e.apply.fail = false
	e.reconcile(t, Keep) // guard kept: waits for the explicit retry
	st, err := e.svc.Status(ctx)
	if err != nil || st.Layer != Failed {
		t.Fatalf("%+v %v", st, err)
	}
	v, err := e.svc.Verify(ctx)
	if err != nil || v.Result != LayerFailed {
		t.Fatalf("%+v %v", v, err)
	}
}

// Coexistence with captive and AdGuard: precedence is by name, pops remove only their own entry.
func TestCoexistenceWithOtherLayers(t *testing.T) {
	e := setup(t)
	base := e.live(t)
	adguard := dnslayer.Layer{Name: dnslayer.AdGuard, Servers: []string{"127.0.0.1#5353"}, NoResolv: true}
	if err := e.layers.Push(ctx, adguard); err != nil {
		t.Fatal(err)
	}
	e.reconcile(t, Push)
	if got := e.live(t).Server.Values; !slices.Equal(got, adguard.Servers) {
		t.Fatalf("adguard must win over vpn: %v", got)
	}
	v, err := e.svc.Verify(ctx)
	if err != nil || v.Result != Overridden || v.Status.Top == nil || *v.Status.Top != "adguard" {
		t.Fatalf("%+v %v", v, err)
	}
	captive := dnslayer.Layer{Name: dnslayer.Captive, Servers: []string{"192.0.2.53"}, DisableRebind: true}
	if err := e.layers.Push(ctx, captive); err != nil {
		t.Fatal(err)
	}
	if got := e.live(t).Server.Values; !slices.Equal(got, captive.Servers) {
		t.Fatalf("captive must win: %v", got)
	}
	if err := e.layers.Pop(ctx, dnslayer.Captive); err != nil {
		t.Fatal(err)
	}
	if err := e.layers.Pop(ctx, dnslayer.AdGuard); err != nil {
		t.Fatal(err)
	}
	if got := e.live(t).Server.Values; !slices.Equal(got, []string{"10.64.0.1"}) {
		t.Fatalf("vpn layer lost by other pops: %v", got)
	}
	e.tunnel.status.State = vpnstatus.Configured
	e.reconcile(t, Pop)
	if got := e.live(t); !reflect.DeepEqual(got, base) {
		t.Fatalf("base not restored: %+v", got)
	}
}

func TestVerify(t *testing.T) {
	e := setup(t)
	v, err := e.svc.Verify(ctx)
	if err != nil || v.Result != NotActive || v.Status.Layer != Inactive || len(e.lookups) != 0 {
		t.Fatalf("%+v %v %v", v, err, e.lookups)
	}
	e.reconcile(t, Push)
	v, err = e.svc.Verify(ctx)
	if err != nil || v.Result != OK || !slices.Equal(e.lookups, []string{"n1." + VerifyDomain}) {
		t.Fatalf("%+v %v %v", v, err, e.lookups)
	}
	if !slices.Equal(v.Status.Effective, []string{"10.64.0.1"}) || !slices.Equal(v.Status.Resolvers, []string{"10.64.0.1"}) {
		t.Fatalf("%+v", v.Status)
	}
	e.lookErr = errors.New("i/o timeout")
	if v, _ = e.svc.Verify(ctx); v.Result != LookupFailed {
		t.Fatalf("%+v", v)
	}
	e.profile.dns = []netip.Addr{netip.MustParseAddr("10.8.0.1")} // wg0 re-applied, reconcile pending
	if v, _ = e.svc.Verify(ctx); v.Result != Mismatch {
		t.Fatalf("%+v", v)
	}
}

func TestStatusWithoutDnsmasqStillReportsLayer(t *testing.T) {
	e := setup(t)
	e.svc.ReadDNS = func(context.Context) (dnslayer.State, error) { return dnslayer.State{}, errors.New("uci") }
	st, err := e.svc.Status(ctx)
	if err != nil || st.Effective != nil || st.Layer != Inactive || st.Top != nil {
		t.Fatalf("%+v %v", st, err)
	}
	if _, err := e.svc.Verify(ctx); err != nil {
		t.Fatalf("inactive layer needs no live read: %v", err)
	}
}

type networkWithoutWG0 struct{}

func (networkWithoutWG0) Show(context.Context, string) ([]device.Section, error) {
	return []device.Section{{Name: "lan", Type: "interface", Options: map[string]string{"proto": "static"}}}, nil
}

type selectedProfile struct{}

func (selectedProfile) List() (vpnprofiles.List, error) {
	id := "p1"
	return vpnprofiles.List{Profiles: []vpnprofiles.Summary{}, SelectedID: &id}, nil
}

// #290: the layer record survives but network.wg0 is deleted (for example in LuCI).
// The real classifier reads that as configured, so the next reconcile pops the layer.
func TestReconcilePopsWhenTunnelConfigIsDeleted(t *testing.T) {
	e := setup(t)
	base := e.live(t)
	e.reconcile(t, Push)
	e.svc.Tunnel = vpnstatus.New(networkWithoutWG0{}, nil, nil, selectedProfile{}, time.Now, func() time.Duration { return 0 })
	e.reconcile(t, Pop)
	if got := e.live(t); !reflect.DeepEqual(got, base) {
		t.Fatalf("base not restored:\n got %+v\nwant %+v", got, base)
	}
}

// A transaction that overlapped the settled read blocks the push of what the read returned.
func TestReconcileDoesNotPushAReadATransactionOverlapped(t *testing.T) {
	e := setup(t)
	e.profile.transactionDuringRead = true
	e.reconcile(t, Keep)
	if _, err := os.Stat(e.layers.RecordPath); !os.IsNotExist(err) {
		t.Fatal("pushed resolvers of a read a transaction overlapped")
	}
	e.profile.transactionDuringRead = false // next tick
	e.reconcile(t, Push)
}

// Status and Verify only show the resolvers: they must not wait for a transaction.
func TestStatusUsesTheUnsettledRead(t *testing.T) {
	e := setup(t)
	e.svc.Resolvers = func(_ context.Context, settled bool) (Read, error) {
		if settled {
			t.Error("Status waited for a settled read")
		}
		return Read{DNS: e.profile.dns}, nil
	}
	if _, err := e.svc.Status(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Verify(ctx); err != nil {
		t.Fatal(err)
	}
}

// A foreign travo_dns that cannot be read must not block the fail-safe pop of a tunnel
// that is off.
func TestUnreadableResolversStillPopAnOffTunnel(t *testing.T) {
	e := setup(t)
	e.reconcile(t, Push)
	e.profile.err = errors.New("network.wg0.travo_dns is malformed")
	e.reconcile(t, Keep) // connected: change nothing
	e.tunnel.status.State = vpnstatus.Disabled
	e.reconcile(t, Pop)
}

// The tunnel went off while the settled read waited: Decide must see that, not the state
// from before the wait.
func TestReconcileReadsTunnelStateAfterTheWait(t *testing.T) {
	e := setup(t)
	e.reconcile(t, Push)
	e.svc.Resolvers = func(_ context.Context, settled bool) (Read, error) {
		if settled {
			e.tunnel.status.State = vpnstatus.Disabled // a Disable applied during the wait
		}
		return Read{DNS: e.profile.dns, NoTransactionDuringRead: true}, nil
	}
	e.reconcile(t, Pop)
}

// An Enable that begins after the read, before the push, may be applying other resolvers:
// the push is skipped this tick.
func TestReconcileRechecksTransactionsBeforePush(t *testing.T) {
	e := setup(t)
	e.profile.transactionSinceRead = true
	e.reconcile(t, Keep)
	if _, err := os.Stat(e.layers.RecordPath); !os.IsNotExist(err) {
		t.Fatal("pushed resolvers while a transaction had begun")
	}
	e.profile.transactionSinceRead = false
	e.reconcile(t, Push)
}

// #291: a WireGuard transaction that begins after Reconcile's unlocked check takes network
// before the push does. The push waits for it, sees it under the locks and writes nothing.
func TestReconcileSkipsPushWhenATransactionBeginsFirst(t *testing.T) {
	e, m := setupTxn(t, nil)
	base := e.live(t)
	pushWaits := contended(m, "network")
	staged, begun := make(chan struct{}), make(chan error, 1)
	checks := 0
	e.svc.Resolvers = settledResolvers(e, m, func(since func() (bool, error)) (bool, error) {
		checks++
		unchanged, err := since()
		if checks == 1 { // the unlocked check passed; the transaction begins right after it
			go func() {
				_, err := m.Begin(ctx, "wg", []string{"firewall", "network"}, func(lctx context.Context) error {
					close(staged)
					await(t, pushWaits, "the push to wait for network")
					return e.dev.Set(lctx, "network", "wg0", "travo_dns", "10.8.0.1")
				}, nil)
				begun <- err
			}()
			await(t, staged, "the transaction to stage")
		}
		return unchanged, err
	})
	action, err := e.svc.Reconcile(ctx)
	if berr := awaitErr(t, begun); berr != nil {
		t.Fatal(berr)
	}
	if action != Keep || err != nil {
		t.Fatalf("reconcile: %v %v, want Keep", action, err)
	}
	if checks != 2 {
		t.Fatalf("NoTransactionSince checked %d times, want the unlocked and the locked check", checks)
	}
	if _, err := os.Stat(e.layers.RecordPath); !os.IsNotExist(err) {
		t.Fatal("pushed resolvers a transaction may be replacing")
	}
	if p, _ := e.dev.Pending(ctx, "dhcp"); p || !reflect.DeepEqual(e.live(t), base) {
		t.Fatal("dhcp changed")
	}
	if st, err := e.layers.Status(); err != nil || st.Pending {
		t.Fatalf("layer guard left: %+v %v", st, err)
	}
}

// #291: a WireGuard transaction that begins while the push holds its locks stages network
// only after the push committed and reloaded dhcp.
func TestReconcilePushFinishesBeforeATransactionStages(t *testing.T) {
	hook := &commitHook{}
	e, m := setupTxn(t, func(d device.Device) device.Device { hook.Device = d; return hook })
	begun := make(chan error, 1)
	hook.onCommit = func(cfg string) {
		if cfg != "dhcp" {
			return
		}
		hook.onCommit = nil
		beginWaits := contended(m, "network")
		go func() {
			_, err := m.Begin(ctx, "wg", []string{"firewall", "network"}, func(lctx context.Context) error {
				if p, _ := e.dev.Pending(lctx, "dhcp"); p || e.dev.Reloads != 1 {
					t.Error("transaction staged before the push committed and reloaded dhcp")
				}
				return e.dev.Set(lctx, "network", "wg0", "travo_dns", "10.8.0.1")
			}, nil)
			begun <- err
		}()
		await(t, beginWaits, "the transaction to wait for network")
	}
	action, err := e.svc.Reconcile(ctx)
	if berr := awaitErr(t, begun); berr != nil {
		t.Fatal(berr)
	}
	if action != Push || err != nil {
		t.Fatalf("reconcile: %v %v, want Push", action, err)
	}
	if got := e.live(t).Server.Values; !slices.Equal(got, []string{"10.64.0.1"}) {
		t.Fatalf("vpn layer not live: %v", got)
	}
	if st, err := e.layers.Status(); err != nil || st.Pending {
		t.Fatalf("layer guard left: %+v %v", st, err)
	}
}

// setupTxn puts a real transaction manager under the layer stack and the reconciler's
// settled read, sharing one guard dir as the daemon does. wrap, when set, wraps the
// manager's device.
func setupTxn(t *testing.T, wrap func(device.Device) device.Device) (*env, *txn.Manager) {
	t.Helper()
	e := setup(t)
	if err := e.dev.SetType(ctx, "network", "wg0", "interface"); err != nil {
		t.Fatal(err)
	}
	if err := e.dev.Commit(ctx, "network"); err != nil {
		t.Fatal(err)
	}
	var d device.Device = e.dev
	if wrap != nil {
		d = wrap(d)
	}
	dir := t.TempDir()
	m := &txn.Manager{Device: d, Locks: &uciwrite.Locks{}, Guards: e.layers.Guards,
		Dir: filepath.Join(dir, "txn"), ConfigDir: filepath.Join(dir, "config"), Reload: []string{"true"}, UCI: "true",
		Spawner: stubSpawner{}, Clock: wallClock{}, NewID: func() string { return "0000000000000001" },
		Window: txn.MinWindow, ApplyBudget: 5 * time.Second, ArmLimit: 30 * time.Second, Settle: time.Second}
	e.layers.Apply = m
	e.svc.Resolvers = settledResolvers(e, m, nil)
	return e, m
}

// settledResolvers reads through m.ShowSettled like the daemon; check, when set, wraps
// every NoTransactionSince call.
func settledResolvers(e *env, m *txn.Manager, check func(since func() (bool, error)) (bool, error)) Resolvers {
	return func(ctx context.Context, _ bool) (Read, error) {
		got, err := m.ShowSettled(ctx, "network")
		since := got.NoTransactionSince
		if check != nil {
			since = func() (bool, error) { return check(got.NoTransactionSince) }
		}
		return Read{DNS: e.profile.dns, NoTransactionDuringRead: got.NoTransactionDuringRead, NoTransactionSince: since}, err
	}
}

// contended is closed when a caller is about to block on config's lock.
func contended(m *txn.Manager, config string) <-chan struct{} {
	ch := make(chan struct{})
	var once sync.Once
	m.Locks.OnContended(func(c string) {
		if c == config {
			once.Do(func() { close(ch) })
		}
	})
	return ch
}

func await(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(10 * time.Second):
		t.Errorf("timed out waiting for %s", what)
	}
}

func awaitErr(t *testing.T, ch <-chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("transaction never finished")
		return nil
	}
}

// commitHook runs onCommit before each commit through the wrapped device.
type commitHook struct {
	device.Device
	onCommit func(cfg string)
}

func (h *commitHook) Commit(ctx context.Context, cfg string) error {
	if h.onCommit != nil {
		h.onCommit(cfg)
	}
	return h.Device.Commit(ctx, cfg)
}

// stubSpawner starts no watchdog: these tests never let a transaction expire.
type stubSpawner struct{}

func (stubSpawner) Start(string, ...string) (int, error) { return 1, nil }
func (stubSpawner) Run(string, ...string) error          { return nil }

type wallClock struct{}

func (wallClock) Now() time.Time { return time.Now() }
