package adguard

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/dnslayer"
)

// newDriftedRig has the `adguard` layer on record while the committed dhcp config forwards
// nowhere, as a config restore or a hand edit in LuCI leaves it (#355).
func newDriftedRig(t *testing.T) *dnsRig {
	t.Helper()
	r := newDNSRig(t)
	r.tick(t) // adopts the captured forwarding as the layer
	r.dropForwarding(t)
	return r
}

func (r *dnsRig) dropForwarding(t *testing.T) {
	t.Helper()
	sec, _ := r.live(t)
	for _, opt := range []string{"server", "noresolv"} {
		if err := r.dev.DeleteOption(t.Context(), "dhcp", sec, opt); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.dev.Commit(t.Context(), "dhcp"); err != nil {
		t.Fatal(err)
	}
}

func (r *dnsRig) live(t *testing.T) (string, dnslayer.State) {
	t.Helper()
	sec, st, err := dnslayer.ReadState(t.Context(), r.dev)
	if err != nil {
		t.Fatal(err)
	}
	return sec, st
}

func (r *dnsRig) forwards(t *testing.T) bool {
	t.Helper()
	_, st := r.live(t)
	return slices.Equal(st.Server.Values, DNSLayer.Servers) && st.NoResolv == dnslayer.Opt{Set: true, Value: "1"}
}

func (r *dnsRig) saveFailOpen(t *testing.T) {
	t.Helper()
	since := r.now.Add(-time.Hour)
	if err := r.d.save(dnsState{FailOpenSince: &since}); err != nil {
		t.Fatal(err)
	}
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

func TestDriftAfterFailOpenIsRepairedAfterHoldDown(t *testing.T) {
	r := newDriftedRig(t)
	r.saveFailOpen(t)
	logs := captureLog(t)
	for elapsed := time.Duration(0); elapsed < HoldDown; elapsed += 15 * time.Second {
		if st := r.tick(t); st.FailOpenSince == nil || r.forwards(t) {
			t.Fatalf("re-enabled after %v", elapsed)
		}
	}
	if st := r.tick(t); st.FailOpenSince != nil || !st.DefaultDNS || !r.forwards(t) {
		t.Fatalf("want forwarding back and the flag cleared: %+v, forwards %v", st, r.forwards(t))
	}
	if n := strings.Count(logs.String(), "layer record not applied"); n != 1 {
		t.Fatalf("want one warning per drift, got %d:\n%s", n, logs)
	}
}

func TestDriftWithoutFailOpenIsRepairedOnFirstPassingTick(t *testing.T) {
	r := newDriftedRig(t)
	logs := captureLog(t)
	r.probe = ErrProbe
	if st := r.tick(t); st.FailOpenSince != nil || r.forwards(t) {
		t.Fatalf("one failing probe must change nothing: %+v", st)
	}
	r.probe = nil
	if r.tick(t); !r.forwards(t) {
		t.Fatal("the first passing tick must re-stage the layer")
	}
	r.dropForwarding(t) // a second drift is repaired and warned about again
	if r.tick(t); !r.forwards(t) {
		t.Fatal("second drift not repaired")
	}
	if n := strings.Count(logs.String(), "layer record not applied"); n != 2 {
		t.Fatalf("want one warning per drift, got %d:\n%s", n, logs)
	}
}

// A LuCI edit next to AGH's address is drift too, but dnsmasq still asks a dead AGH.
func TestPartialDriftStillFailsOpen(t *testing.T) {
	r := newDNSRig(t)
	r.tick(t)
	sec, _ := r.live(t)
	r.probe = ErrProbe
	if err := r.dev.AddToList(t.Context(), "dhcp", sec, "server", "/corp.example/10.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if err := r.dev.Commit(t.Context(), "dhcp"); err != nil {
		t.Fatal(err)
	}
	for range FailThreshold {
		r.tick(t)
	}
	st, err := r.d.Status()
	if err != nil {
		t.Fatal(err)
	}
	if s := r.servers(t); st.DefaultDNS || st.FailOpenSince == nil || slices.Contains(s, DNSLayer.Servers[0]) {
		t.Fatalf("want fail open: %+v, servers %v", st, s)
	}
}

func TestDriftWithUserOffWritesNothing(t *testing.T) {
	r := newDriftedRig(t)
	if err := r.d.save(dnsState{UserOff: true}); err != nil {
		t.Fatal(err)
	}
	_, before := r.live(t)
	r.tick(t)
	if _, after := r.live(t); !slices.Equal(after.Order, before.Order) || r.forwards(t) {
		t.Fatalf("user off: dhcp changed from %+v to %+v", before, after)
	}
	if st, err := r.d.load(); err != nil || !st.UserOff {
		t.Fatalf("user off lost: %+v, %v", st, err)
	}
}

func TestStaleFailOpenFlagClearsWhileLayerIsApplied(t *testing.T) {
	r := newDNSRig(t)
	r.tick(t)
	r.saveFailOpen(t)
	r.layers.Apply = nil // any dhcp write would panic
	r.probe = ErrProbe
	if st := r.tick(t); st.FailOpenSince == nil {
		t.Fatal("a failing probe must keep the flag")
	}
	r.probe = nil
	if st := r.tick(t); st.FailOpenSince != nil || !st.DefaultDNS {
		t.Fatalf("a passing probe must clear the flag: %+v", st)
	}
}

func TestHoldDownRestartsAfterDriftHealedByHand(t *testing.T) {
	r := newDriftedRig(t)
	r.saveFailOpen(t)
	r.tick(t) // hold-down starts
	sec, _ := r.live(t)
	if err := r.dev.AddToList(t.Context(), "dhcp", sec, "server", DNSLayer.Servers[0]); err != nil {
		t.Fatal(err)
	}
	if err := r.dev.Set(t.Context(), "dhcp", sec, "noresolv", "1"); err != nil {
		t.Fatal(err)
	}
	if err := r.dev.Commit(t.Context(), "dhcp"); err != nil {
		t.Fatal(err)
	}
	if st := r.tick(t); st.FailOpenSince != nil {
		t.Fatalf("applied again: %+v", st)
	}
	r.now = r.now.Add(HoldDown)
	r.probe = ErrProbe
	for range FailThreshold {
		r.tick(t)
	}
	r.probe = nil
	if st := r.tick(t); st.DefaultDNS || st.FailOpenSince == nil {
		t.Fatalf("a later fail-open must wait its own hold-down: %+v", st)
	}
}
