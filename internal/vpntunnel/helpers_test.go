package vpntunnel

import (
	"context"
	"encoding/base64"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/cli"
	"github.com/raydak-labs/travo/internal/device/mock"
	"github.com/raydak-labs/travo/internal/txn"
	"github.com/raydak-labs/travo/internal/vpnprofiles"
)

func testKey(b byte) string {
	var raw [32]byte
	raw[0] = b
	return base64.StdEncoding.EncodeToString(raw[:])
}

// profileText: a WireGuard profile with its own private key; dns "" means no DNS line.
func profileText(key byte, dns string) string {
	text := "[Interface]\nPrivateKey=" + testKey(key) + "\nAddress=100.64.41.140/32\n"
	if dns != "" {
		text += "DNS=" + dns + "\n"
	}
	return text + "[Peer]\nPublicKey=" + testKey(2) + "\nAllowedIPs=0.0.0.0/0\nEndpoint=203.0.113.8:51820\n"
}

func addrs(in ...string) []netip.Addr {
	var out []netip.Addr
	for _, s := range in {
		out = append(out, netip.MustParseAddr(s))
	}
	return out
}

type tunnelEnv struct {
	s     *Service
	d     *mock.Device
	store *vpnprofiles.Service
}

func newTunnelEnv(t *testing.T) tunnelEnv {
	s, d, _ := splitService(t, "disabled")
	store := vpnprofiles.New(filepath.Join(t.TempDir(), "profiles.json"))
	s.profiles = store
	return tunnelEnv{s: s, d: d, store: store}
}

func (e tunnelEnv) importSelect(t *testing.T, key byte, dns string) {
	t.Helper()
	p, err := e.store.Import("p", profileText(key, dns))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.Select(p.ID); err != nil {
		t.Fatal(err)
	}
}

func (e tunnelEnv) resolvers(t *testing.T) []netip.Addr {
	t.Helper()
	network, err := e.d.Show(t.Context(), "network")
	if err != nil {
		t.Fatal(err)
	}
	dns, err := TunnelResolvers(network, e.store)
	if err != nil {
		t.Fatal(err)
	}
	return dns
}

func hasSplitRoute(t *testing.T, d *mock.Device, target string) bool {
	t.Helper()
	secs, err := d.Show(t.Context(), "network")
	if err != nil {
		t.Fatal(err)
	}
	for _, sec := range secs {
		if sec.Type == "route" && sec.Options["target"] == target {
			return true
		}
	}
	return false
}

// observingUCI reads network after every staged write, as a reconciler tick between two
// writes of an unlocked read would.
type observingUCI struct {
	device.UCI
	seen func([]device.Section)
}

func (o observingUCI) look(err error) error {
	if net, e := o.Show(context.Background(), "network"); e == nil {
		o.seen(net)
	}
	return err
}
func (o observingUCI) Set(ctx context.Context, c, s, k, v string) error {
	return o.look(o.UCI.Set(ctx, c, s, k, v))
}
func (o observingUCI) SetType(ctx context.Context, c, s, t string) error {
	return o.look(o.UCI.SetType(ctx, c, s, t))
}
func (o observingUCI) AddToList(ctx context.Context, c, s, k, v string) error {
	return o.look(o.UCI.AddToList(ctx, c, s, k, v))
}
func (o observingUCI) DeleteOption(ctx context.Context, c, s, k string) error {
	return o.look(o.UCI.DeleteOption(ctx, c, s, k))
}
func (o observingUCI) DeleteSection(ctx context.Context, c, s string) error {
	return o.look(o.UCI.DeleteSection(ctx, c, s))
}

// The captured wg0 configuration (testdata/device/axt1800-25.12.6/wireguard/PROVENANCE.md).
func capturedNetwork(t *testing.T, state string) *mock.Device {
	t.Helper()
	d := mock.New()
	loadCapture(t, d, cli.ParseShow, "network", "wireguard/"+state+"/uci-show-network-wg0.txt")
	// The stock firewall of the same device (testdata/device/axt1800-25.12.6/PROVENANCE.md).
	loadCapture(t, d, cli.ParseShow, "firewall", "uci-show-firewall.txt")
	// The captured dhcp with IPv6 turned off on the LAN, as Network → IPv6 leaves it: the
	// tunnel refuses to start beside active IPv6 (ipv6_test.go).
	loadCapture(t, d, cli.ParseExport, "dhcp", "dhcp/uci-export-dhcp.txt")
	for _, opt := range []string{"ra", "dhcpv6"} {
		if err := d.Set(t.Context(), "dhcp", "lan", opt, "disabled"); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Commit(t.Context(), "dhcp"); err != nil {
		t.Fatal(err)
	}
	return d
}

// loadCapture commits a verbatim capture of testdata/device/axt1800-25.12.6 into d.
func loadCapture(t *testing.T, d *mock.Device, parse func(config, out string) ([]device.Section, error), config, file string) {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/device/axt1800-25.12.6/" + file)
	if err != nil {
		t.Fatal(err)
	}
	secs, err := parse(config, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Load(t.Context(), config, secs); err != nil {
		t.Fatal(err)
	}
}

type stageOnly struct {
	d         *mock.Device
	probe     txn.Probe
	configs   []string
	pending   bool // another change waits for its answer
	confirmed []string
}

func (f *stageOnly) ShowSettled(ctx context.Context, config string) (txn.Settled, error) {
	sections, err := f.d.Show(ctx, config)
	return txn.Settled{Sections: sections, NoTransactionSince: func() (bool, error) { return !f.pending, nil }}, err
}

func (f *stageOnly) Confirm(id string) (txn.Status, error) {
	f.confirmed = append(f.confirmed, id)
	return txn.Status{State: txn.Confirmed}, nil
}

func (f *stageOnly) BeginWireGuard(ctx context.Context, summary string, stage func(context.Context) error, probe txn.Probe) (txn.Status, error) {
	return f.BeginWireGuardWith(ctx, summary, nil, stage, probe)
}

// BeginWireGuardWith mirrors txn: stage under one lock set, refuse an empty change, commit all.
func (f *stageOnly) BeginWireGuardWith(ctx context.Context, _ string, extra []string, stage func(context.Context) error, probe txn.Probe) (txn.Status, error) {
	configs := append([]string{"network"}, extra...)
	f.configs = configs
	revert := func() error {
		var errs []error
		for _, c := range configs {
			errs = append(errs, f.d.Revert(ctx, c))
		}
		return errors.Join(errs...)
	}
	if err := stage(ctx); err != nil {
		return txn.Status{}, errors.Join(err, revert())
	}
	changed := false
	for _, c := range configs {
		pending, _ := f.d.Pending(ctx, c)
		changed = changed || pending
	}
	if !changed {
		return txn.Status{}, txn.ErrNoChanges
	}
	f.probe = probe
	for _, c := range configs {
		if err := f.d.Commit(ctx, c); err != nil {
			return txn.Status{}, err
		}
	}
	return txn.Status{ID: "0123456789abcdef", State: txn.Pending}, nil
}

type selected struct{ cfg vpnprofiles.Config }

func (s selected) SelectedConfig() (vpnprofiles.Config, error) { return s.cfg, nil }

func (s selected) SelectedProfile() (string, vpnprofiles.Config, error) {
	return strings.Repeat("a", 32), s.cfg, nil
}

func (s selected) Config(id string) (vpnprofiles.Config, error) {
	if id != strings.Repeat("a", 32) {
		return vpnprofiles.Config{}, vpnprofiles.ErrNotFound
	}
	return s.cfg, nil
}

// uciKeys stages keys as plain options, like the real writer's end state.
type uciKeys struct{ d *mock.Device }

func (k uciKeys) SetWireGuardKey(ctx context.Context, section, option, value string) error {
	return k.d.Set(ctx, "network", section, option, value)
}

func splitService(t *testing.T, state string) (*Service, *mock.Device, *stageOnly) {
	d := capturedNetwork(t, state)
	txns := &stageOnly{d: d}
	p := &proofDevice{}
	cfg := vpnprofiles.Config{DNS: []netip.Addr{netip.MustParseAddr("198.18.0.1")}}
	return New(d, uciKeys{d}, p, p, p, p, selected{cfg}, txns, func() time.Time { return time.Unix(100, 0) }), d, txns
}

func peer(t *testing.T, d *mock.Device) device.Section {
	t.Helper()
	secs, _ := d.Show(t.Context(), "network")
	for _, s := range secs {
		if s.Type == peerType {
			return s
		}
	}
	t.Fatal("no peer")
	return device.Section{}
}

// handshakeAfterRestart swaps in a proof fake whose first handshake read (the baseline the
// stage records) is empty and whose later reads show key at the service's clock.
func handshakeAfterRestart(s *Service, key string) {
	p := &proofDevice{delayHandshake: true, routeCalls: 1, handshake: device.PeerHandshake{PublicKey: key, At: s.now()}}
	s.ubus, s.control, s.handshakes, s.routes = p, p, p, p
}

// capturedHandshakeKey is the peer in the connected `wg show wg0 latest-handshakes` capture
// (testdata/device/axt1800-25.12.6/wireguard/PROVENANCE.md), read through the real parser.
func capturedHandshakeKey(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/device/axt1800-25.12.6/wireguard/connected/wg-latest-handshakes.txt")
	if err != nil {
		t.Fatal(err)
	}
	wg := &cli.Device{Run: func(context.Context, string, ...string) (string, int, error) { return string(raw), 0, nil }}
	peers, err := wg.LatestHandshakes(t.Context(), iface)
	if err != nil || len(peers) != 1 {
		t.Fatalf("%v %v", peers, err)
	}
	return peers[0].PublicKey
}
