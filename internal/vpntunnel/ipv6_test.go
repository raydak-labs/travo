package vpntunnel

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/cli"
	"github.com/raydak-labs/travo/internal/device/mock"
	"github.com/raydak-labs/travo/internal/ipv6settings"
	"github.com/raydak-labs/travo/internal/txn"
	"github.com/raydak-labs/travo/internal/vpnprofiles"
)

// The tunnel is IPv4 only: enabling it beside active IPv6 is refused before any write
// (invariants §7, §11), the reverse of ipv6settings.ErrVPNLeak.
func TestEnableRefusesActiveIPv6(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		lan  map[string]string
		want error
	}{
		"stock IPv6 on": {nil, ErrIPv6Enabled},
		"relay":         {map[string]string{"ra": "relay"}, ipv6settings.ErrForeign},
	} {
		t.Run(name, func(t *testing.T) {
			s, d, txns := stockService(t)
			for opt, value := range c.lan {
				if err := d.Set(ctx, "dhcp", "lan", opt, value); err != nil {
					t.Fatal(err)
				}
			}
			if err := d.Commit(ctx, "dhcp"); err != nil {
				t.Fatal(err)
			}
			before := snapshot(t, d)
			if _, err := s.Set(ctx, true); !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			if txns.configs != nil {
				t.Fatal("refusal started a transaction")
			}
			assertUntouched(t, d, before)
		})
	}
}

// A missing profile stays the first answer, whatever IPv6 does.
func TestEnableWithoutProfileIgnoresIPv6(t *testing.T) {
	s, _, _ := stockService(t)
	s.profiles = vpnprofiles.New(filepath.Join(t.TempDir(), "profiles.json"))
	if _, err := s.Set(context.Background(), true); !errors.Is(err, vpnprofiles.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

// The user's way out: the IPv6 card shows on wherever the tunnel refuses, and what its
// "Turn IPv6 off" writes is enough for the tunnel, also from a partial state LuCI left.
func TestEnableAfterIPv6TurnedOff(t *testing.T) {
	ctx := context.Background()
	for name, lan := range map[string]map[string]string{
		"stock":                      nil,
		"wan6 on, lan off":           {"ra": "disabled", "dhcpv6": "disabled"},
		"dhcpv6 server, ra disabled": {"ra": "disabled"},
	} {
		t.Run(name, func(t *testing.T) {
			s, d, txns := stockService(t)
			for opt, value := range lan {
				if err := d.Set(ctx, "dhcp", "lan", opt, value); err != nil {
					t.Fatal(err)
				}
			}
			if err := d.Commit(ctx, "dhcp"); err != nil {
				t.Fatal(err)
			}
			network, _ := d.Show(ctx, "network")
			dhcp, _ := d.Show(ctx, "dhcp")
			if v, err := ipv6settings.Read(network, dhcp); err != nil || !v.Enabled {
				t.Fatalf("the IPv6 card must offer Turn IPv6 off: %+v, %v", v, err)
			}
			if _, err := s.Set(ctx, true); !errors.Is(err, ErrIPv6Enabled) {
				t.Fatalf("before: err = %v", err)
			}
			writes, err := ipv6settings.Plan(network, dhcp, ipv6settings.Request{Enabled: false})
			if err != nil {
				t.Fatal(err)
			}
			if err := ipv6settings.Stage(ctx, d, writes); err != nil {
				t.Fatal(err)
			}
			for _, c := range ipv6settings.Configs {
				if err := d.Commit(ctx, c); err != nil {
					t.Fatal(err)
				}
			}
			network, _ = d.Show(ctx, "network")
			dhcp, _ = d.Show(ctx, "dhcp")
			if active, err := ipv6settings.Active(network, dhcp); err != nil || active {
				t.Fatalf("after off: active = %v, %v", active, err)
			}
			if st, err := s.Set(ctx, true); err != nil || st.State != txn.Pending {
				t.Fatalf("%+v %v", st, err)
			}
			if !slices.Equal(txns.configs, []string{"network", "firewall"}) {
				t.Fatalf("configs %v: the tunnel never stages dhcp", txns.configs)
			}
		})
	}
}

// An IPv6 change committed between the pre-check and the transaction's lock is caught in stage.
func TestEnableRechecksIPv6InStage(t *testing.T) {
	ctx := context.Background()
	s, d, txns := splitService(t, "disabled")
	s.profiles = enableProfile(t)
	racing := &ipv6OnBeforeStage{stageOnly: txns}
	s.txns = racing
	before := snapshot(t, d)
	if _, err := s.Set(ctx, true); !errors.Is(err, ErrIPv6Enabled) {
		t.Fatalf("err = %v", err)
	}
	if len(racing.stagedBeforeRefusal) != 0 {
		t.Fatalf("stage wrote %v before refusing", racing.stagedBeforeRefusal)
	}
	delete(before, "dhcp") // the concurrent IPv6 change
	assertUntouched(t, d, before)
}

// ipv6OnBeforeStage commits IPv6 on, as a concurrent IPv6 change that took the locks first.
type ipv6OnBeforeStage struct {
	*stageOnly
	stagedBeforeRefusal []string
}

func (f *ipv6OnBeforeStage) BeginWireGuardWith(ctx context.Context, summary string, extra []string, stage func(context.Context) error, probe txn.Probe) (txn.Status, error) {
	if err := f.d.Set(ctx, "dhcp", "lan", "ra", "server"); err != nil {
		return txn.Status{}, err
	}
	if err := f.d.Commit(ctx, "dhcp"); err != nil {
		return txn.Status{}, err
	}
	// The refusal must come before any tunnel write, not only be reverted after it.
	checked := func(ctx context.Context) error {
		err := stage(ctx)
		for _, c := range []string{"network", "firewall"} {
			if pending, _ := f.d.Pending(ctx, c); pending {
				f.stagedBeforeRefusal = append(f.stagedBeforeRefusal, c)
			}
		}
		return err
	}
	return f.stageOnly.BeginWireGuardWith(ctx, summary, extra, checked, probe)
}

func TestEnableNeedsReadableDHCP(t *testing.T) {
	s, d, txns := splitService(t, "disabled")
	s.profiles = enableProfile(t)
	s.uci = noDHCP{d}
	if _, err := s.Set(context.Background(), true); !errors.Is(err, errUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if txns.configs != nil {
		t.Fatal("started a transaction")
	}
}

// Show includes staged changes: a staged, unapplied IPv6 off must not pass for off.
func TestEnableRefusesStagedDHCP(t *testing.T) {
	ctx := context.Background()
	s, d, txns := stockService(t)
	if err := d.Set(ctx, "network", "wan6", "disabled", "1"); err != nil {
		t.Fatal(err)
	}
	if err := d.Commit(ctx, "network"); err != nil {
		t.Fatal(err)
	}
	for _, opt := range []string{"ra", "dhcpv6"} {
		if err := d.Set(ctx, "dhcp", "lan", opt, "disabled"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Set(ctx, true); !errors.Is(err, errUnavailable) || !errors.Is(err, txn.ErrForeignStaged) {
		t.Fatalf("err = %v", err)
	}
	if txns.configs != nil {
		t.Fatal("started a transaction")
	}
	if pending, _ := d.Pending(ctx, "dhcp"); !pending {
		t.Fatal("the foreign dhcp delta must stay staged")
	}
}

// An unrelated staged dhcp edit does not hide the actionable refusal.
func TestEnableRefusesActiveIPv6BesideStagedDHCP(t *testing.T) {
	ctx := context.Background()
	s, d, txns := stockService(t)
	if err := d.Set(ctx, "dhcp", "lan", "leasetime", "24h"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Set(ctx, true); !errors.Is(err, ErrIPv6Enabled) {
		t.Fatalf("err = %v", err)
	}
	if txns.configs != nil {
		t.Fatal("started a transaction")
	}
}

// An unreadable `uci changes dhcp` is unavailable, not proof of a foreign delta.
func TestEnableNeedsReadableDHCPChanges(t *testing.T) {
	s, d, _ := splitService(t, "disabled")
	s.profiles = enableProfile(t)
	s.uci = noDHCPChanges{d}
	_, err := s.Set(context.Background(), true)
	if !errors.Is(err, errUnavailable) || errors.Is(err, txn.ErrForeignStaged) {
		t.Fatalf("err = %v", err)
	}
}

type noDHCPChanges struct{ *mock.Device }

func (n noDHCPChanges) Pending(ctx context.Context, config string) (bool, error) {
	if config == "dhcp" {
		return false, errors.New("uci changes dhcp failed")
	}
	return n.Device.Pending(ctx, config)
}

type noDHCP struct{ *mock.Device }

func (n noDHCP) Show(ctx context.Context, config string) ([]device.Section, error) {
	if config == "dhcp" {
		return nil, errors.New("uci show dhcp failed")
	}
	return n.Device.Show(ctx, config)
}

// Turning the tunnel off never waits for IPv6.
func TestDisableIgnoresIPv6(t *testing.T) {
	ctx := context.Background()
	for name, ra := range map[string]string{"active": "server", "foreign": "relay"} {
		t.Run(name, func(t *testing.T) {
			s, d, _ := splitService(t, "disabled")
			s.profiles = enableProfile(t)
			if _, err := s.Set(ctx, true); err != nil {
				t.Fatal(err)
			}
			if err := d.Set(ctx, "dhcp", "lan", "ra", ra); err != nil {
				t.Fatal(err)
			}
			if err := d.Commit(ctx, "dhcp"); err != nil {
				t.Fatal(err)
			}
			if st, err := s.Set(ctx, false); err != nil || st.State != txn.Pending {
				t.Fatalf("%+v %v", st, err)
			}
		})
	}
}

// stockService is the stock router: IPv6 on (wan6 and odhcpd's ra/dhcpv6 server), the captured
// wg0 disabled, a profile selected.
func stockService(t *testing.T) (*Service, *mock.Device, *stageOnly) {
	t.Helper()
	d := mock.New()
	loadCapture(t, d, cli.ParseExport, "network", "wan/uci-export-network.txt")
	loadCapture(t, d, cli.ParseExport, "dhcp", "dhcp/uci-export-dhcp.txt")
	loadCapture(t, d, cli.ParseShow, "firewall", "uci-show-firewall.txt")
	txns := &stageOnly{d: d}
	p := &proofDevice{}
	return New(d, uciKeys{d}, p, p, p, p, enableProfile(t), txns, func() time.Time { return time.Unix(100, 0) }), d, txns
}

var tunnelConfigs = []string{"network", "firewall", "dhcp"}

func snapshot(t *testing.T, d *mock.Device) map[string][]device.Section {
	t.Helper()
	out := map[string][]device.Section{}
	for _, c := range tunnelConfigs {
		secs, err := d.Show(context.Background(), c)
		if err != nil {
			t.Fatal(err)
		}
		out[c] = secs
	}
	return out
}

// assertUntouched: nothing staged in any config, and the configs in before read the same.
func assertUntouched(t *testing.T, d *mock.Device, before map[string][]device.Section) {
	t.Helper()
	now := snapshot(t, d)
	for _, c := range tunnelConfigs {
		if pending, _ := d.Pending(context.Background(), c); pending {
			t.Errorf("%s has staged changes", c)
		}
		if want, ok := before[c]; ok && !reflect.DeepEqual(want, now[c]) {
			t.Errorf("%s changed", c)
		}
	}
}
