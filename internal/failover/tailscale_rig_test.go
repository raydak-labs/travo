package failover

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/cli"
	"github.com/raydak-labs/travo/internal/device/mock"
	"github.com/raydak-labs/travo/internal/tailscale"
)

var twoUplinks = []string{"wan", "wwan"}

// tailscaleRig is a router with mwan3 and Tailscale installed, on the package's own config.
func tailscaleRig(t *testing.T, enabled, running bool) *rig {
	t.Helper()
	r := newRig(t, true)
	b, err := os.ReadFile("../../testdata/device/axt1800-25.12.6/tailscale/uci-tailscale.txt")
	if err != nil {
		t.Fatal(err)
	}
	secs, err := cli.ParseExport(tailscale.Config, "package tailscale\n\n"+string(b))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.d.Load(t.Context(), tailscale.Config, secs); err != nil {
		t.Fatal(err)
	}
	if err := r.pm.Install(t.Context(), tailscale.Package); err != nil {
		t.Fatal(err)
	}
	r.d.SetService(tailscale.Package, enabled, running)
	return r
}

// loggedInRig also has tailscaled running and connected.
func loggedInRig(t *testing.T) *rig {
	t.Helper()
	r := tailscaleRig(t, true, true)
	if err := r.tsCLI.Up(t.Context(), tailscale.LoginArgs(tailscale.Desired{})); err != nil && !errors.Is(err, tailscale.ErrUpTimeout) {
		t.Fatal(err)
	}
	if state := r.state(t); state != tailscale.StateRunning {
		t.Fatalf("mock login did not complete: %s", state)
	}
	return r
}

func (r *rig) state(t *testing.T) string {
	t.Helper()
	_, _ = r.ts.State(t.Context())
	state, err := r.ts.State(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func (r *rig) mode(t *testing.T) tailscale.FirewallMode {
	t.Helper()
	m, ok, err := r.s.firewallMode(t.Context())
	if err != nil || !ok {
		t.Fatalf("firewall mode: %v %v", ok, err)
	}
	return m
}

func (r *rig) kmod(t *testing.T) bool {
	t.Helper()
	v, _ := r.pm.Version(t.Context(), tailscale.ModeKmod)
	return v != ""
}

func (r *rig) noGuards(t *testing.T) {
	t.Helper()
	if held, err := r.s.Guards.Stale(); err != nil || len(held) != 0 {
		t.Fatalf("guards left: %+v, %v", held, err)
	}
}

func (r *rig) tailscaled(t *testing.T) bool {
	t.Helper()
	running, err := r.d.ServiceRunning(t.Context(), tailscale.Package)
	if err != nil {
		t.Fatal(err)
	}
	return running
}

var (
	stock    = tailscale.FirewallMode{Mode: tailscale.ModeNFTables}
	switched = tailscale.FirewallMode{Mode: tailscale.ModeIPTables, Marked: true}
)

// loggedMangle notes the mangle reads in the mock's service log, so one list shows the order.
type loggedMangle struct {
	device.MangleCleaner
	d *mock.Device
}

func (l loggedMangle) NftRuleset(ctx context.Context, family string) (string, error) {
	if family == "ip" {
		l.d.ServiceActions = append(l.d.ServiceActions, "read mangle")
	}
	return l.MangleCleaner.NftRuleset(ctx, family)
}

// faultyTailnet overrides single answers of the real service.
type faultyTailnet struct {
	Tailnet
	// after is the state once tailscaled was started again.
	after    string
	startErr error
	stopErr  error
	started  bool
	// readErr fails the named read: "running", "exit" or "state".
	readErr string
	// exitAfter is the exit node once tailscaled was started again.
	exitAfter string
}

func (f *faultyTailnet) fail(read string) error {
	if f.readErr == read {
		return errors.New(read + ": ubus timeout")
	}
	return nil
}

func (f *faultyTailnet) Running(ctx context.Context) (bool, error) {
	on, err := f.Tailnet.Running(ctx)
	return on, errors.Join(f.fail("running"), err)
}

func (f *faultyTailnet) ExitNode(ctx context.Context) (string, error) {
	if f.started && f.exitAfter != "" {
		return f.exitAfter, nil
	}
	exit, err := f.Tailnet.ExitNode(ctx)
	return exit, errors.Join(f.fail("exit"), err)
}

func (f *faultyTailnet) State(ctx context.Context) (string, error) {
	if f.started && f.after != "" {
		return f.after, nil
	}
	state, err := f.Tailnet.State(ctx)
	return state, errors.Join(f.fail("state"), err)
}

func (f *faultyTailnet) Stop(ctx context.Context) error {
	if err := errors.Join(f.stopErr, ctx.Err()); err != nil {
		return err
	}
	return f.Tailnet.Stop(ctx)
}

// ctxServices fails service actions of a cancelled ctx, which the mock device ignores.
type ctxServices struct{ *mock.Device }

func (c ctxServices) ServiceAction(ctx context.Context, name, action string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return c.Device.ServiceAction(ctx, name, action)
}

func (f *faultyTailnet) Start(ctx context.Context) error {
	f.started = true
	if err := errors.Join(f.startErr, ctx.Err()); err != nil { // the mock device ignores ctx
		return err
	}
	return f.Tailnet.Start(ctx)
}
