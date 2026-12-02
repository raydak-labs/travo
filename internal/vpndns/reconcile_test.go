package vpndns

import (
	"context"
	"errors"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/vpnprofiles"
	"github.com/raydak-labs/travo/internal/vpnstatus"
)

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
