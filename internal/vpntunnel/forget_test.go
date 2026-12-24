package vpntunnel

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/txn"
)

func (e tunnelEnv) txns() *stageOnly { return e.s.txns.(*stageOnly) }

// addProfile saves a profile and returns its id.
func (e tunnelEnv) addProfile(t *testing.T, key byte) string {
	t.Helper()
	p, err := e.store.Import("p", profileText(key, ""))
	if err != nil {
		t.Fatal(err)
	}
	return p.ID
}

func (e tunnelEnv) setTunnel(t *testing.T, option, value string) {
	t.Helper()
	if err := errors.Join(e.d.Set(t.Context(), "network", iface, option, value), e.d.Commit(t.Context(), "network")); err != nil {
		t.Fatal(err)
	}
}

func (e tunnelEnv) tunnelSections(t *testing.T) (out []device.Section) {
	t.Helper()
	network, err := e.d.Show(t.Context(), "network")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range network {
		if strings.HasPrefix(x.Name, iface) || x.Type == peerType {
			out = append(out, x)
		}
	}
	return out
}

func TestForgetRemovesTheKeysOfATunnelThatIsOff(t *testing.T) {
	e := newTunnelEnv(t)
	id := e.addProfile(t, 1)
	e.setTunnel(t, ProfileOption, id)
	if err := e.s.Forget(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if left := e.tunnelSections(t); len(left) != 0 {
		t.Fatalf("still on the router: %+v", left)
	}
	if len(e.txns().confirmed) != 1 {
		t.Fatal("nobody is asked, so the change must confirm itself")
	}
	if err := e.txns().probe(t.Context()); err != nil {
		t.Fatal(err)
	}
}

type routeReadings struct {
	device.DefaultRouteReader
	found []bool // the last one repeats
}

func (r *routeReadings) DefaultIPv4Route(context.Context) (device.IPv4DefaultRoute, bool, error) {
	found := r.found[0]
	if len(r.found) > 1 {
		r.found = r.found[1:]
	}
	return device.IPv4DefaultRoute{Device: "phy0-sta0"}, found, nil
}

func TestForgetConfirmsOnlyWhileTheUplinkKeepsItsRoute(t *testing.T) {
	for name, tc := range map[string]struct {
		after []bool
		ok    bool
	}{
		"kept":                       {[]bool{true}, true},
		"back after the reload":      {[]bool{true, false, true}, true},
		"lost once netifd caught up": {[]bool{true, false}, false},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				e := newTunnelEnv(t)
				id := e.addProfile(t, 1)
				e.setTunnel(t, ProfileOption, id)
				e.s.routes = &routeReadings{found: append([]bool{true}, tc.after...)}
				if err := e.s.Forget(t.Context(), id); err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
				defer cancel()
				if err := e.txns().probe(ctx); (err == nil) != tc.ok {
					t.Fatal(err)
				}
			})
		})
	}
}

func TestForgetMatchesAnUnrecordedTunnelByItsKey(t *testing.T) {
	e := newTunnelEnv(t)
	id, other := e.addProfile(t, 1), e.addProfile(t, 3)
	e.setTunnel(t, "private_key", testKey(1))
	if err := e.s.Forget(t.Context(), other); err != nil || len(e.tunnelSections(t)) != 2 {
		t.Fatal("another profile's delete touched wg0", err)
	}
	if err := e.s.Forget(t.Context(), id); err != nil || len(e.tunnelSections(t)) != 0 {
		t.Fatal(err)
	}
}

func TestForgetLeavesOtherTunnelsAlone(t *testing.T) {
	for name, tc := range map[string]struct{ disabled, applied string }{
		"another profile": {"1", strings.Repeat("b", 32)},
		"still running":   {"0", "own"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newTunnelEnv(t)
			id := e.addProfile(t, 1)
			if tc.applied == "own" {
				tc.applied = id
			}
			e.setTunnel(t, ProfileOption, tc.applied)
			e.setTunnel(t, "disabled", tc.disabled)
			if err := e.s.Forget(t.Context(), id); err != nil {
				t.Fatal(err)
			}
			if len(e.tunnelSections(t)) != 2 || e.txns().configs != nil {
				t.Fatal("wg0 was touched")
			}
		})
	}
}

func TestForgetWaitsForAPendingChange(t *testing.T) {
	e := newTunnelEnv(t)
	id := e.addProfile(t, 1)
	e.setTunnel(t, ProfileOption, id)
	e.txns().pending = true
	if err := e.s.Forget(t.Context(), id); !errors.Is(err, txn.ErrActive) {
		t.Fatal(err)
	}
}

func TestDisableRemovesATunnelWhoseProfileWasDeleted(t *testing.T) {
	for name, tc := range map[string]struct {
		deleted bool
		left    int
	}{"deleted": {true, 0}, "saved": {false, 2}} {
		t.Run(name, func(t *testing.T) {
			e := newTunnelEnv(t)
			id := e.addProfile(t, 1)
			e.setTunnel(t, ProfileOption, id)
			e.setTunnel(t, "disabled", "0")
			if tc.deleted {
				if _, err := e.store.Delete(id); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := e.s.Set(t.Context(), false); err != nil {
				t.Fatal(err)
			}
			if left := e.tunnelSections(t); len(left) != tc.left {
				t.Fatalf("%+v", left)
			}
		})
	}
}

// A wg0 without Travo's record may be the user's own: off only switches it off.
func TestDisableKeepsAnUnrecordedTunnel(t *testing.T) {
	e := newTunnelEnv(t)
	e.setTunnel(t, "disabled", "0")
	if _, err := e.s.Set(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if left := e.tunnelSections(t); len(left) != 2 || left[0].Options["disabled"] != "1" {
		t.Fatalf("%+v", left)
	}
}
