package tailscale

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/raydak-labs/travo/internal/device/cli"
	"github.com/raydak-labs/travo/internal/device/mock"
	"github.com/raydak-labs/travo/internal/guard"
	"github.com/raydak-labs/travo/internal/pkgmgr"
	"github.com/raydak-labs/travo/internal/runner"
)

type rig struct {
	svc  *Service
	dev  *mock.Device
	pkgs *pkgmgr.Mock
	cli  *Mock
}

func newRig(t *testing.T) *rig {
	t.Helper()
	dev := mock.New()
	dev.SetService(Package, false, false)
	for _, c := range []string{"network", "firewall"} {
		secs, err := cli.ParseShow(c, string(fixture(t, "../uci-show-"+c+".txt")))
		if err != nil {
			t.Fatal(err)
		}
		if err := dev.Load(t.Context(), c, secs); err != nil {
			t.Fatal(err)
		}
	}
	pkgs := pkgmgr.NewMock()
	ts := NewMock()
	svc := &Service{
		CLI: ts, Packages: pkgs, Services: dev, UCI: dev,
		Guards:    guard.Dir{Path: filepath.Join(t.TempDir(), "guards"), Now: time.Now},
		FreeBytes: func() (uint64, error) { return 60 << 20, nil },
		Online:    func(context.Context) bool { return true },
		Every:     time.Millisecond,
	}
	return &rig{svc: svc, dev: dev, pkgs: pkgs, cli: ts}
}

func (r *rig) installed(t *testing.T) {
	t.Helper()
	if err := r.pkgs.Install(t.Context(), Package); err != nil {
		t.Fatal(err)
	}
	r.dev.SetService(Package, true, true)
}

func (r *rig) held(t *testing.T, name string) bool {
	t.Helper()
	held, err := r.svc.guardHeld(name)
	if err != nil {
		t.Fatal(err)
	}
	return held
}

func TestStatusAbsentPackageIsNotAnError(t *testing.T) {
	r := newRig(t)
	st, err := r.svc.Status(t.Context())
	if err != nil || st.Installed || st.Running {
		t.Fatalf("%+v %v", st, err)
	}
	if st.ExitNodes == nil || st.Health == nil || st.Self.IPs == nil || st.Prefs.AdvertiseRoutes == nil {
		t.Fatalf("null collections: %+v", st)
	}
}

func TestInstallPinsDNSOffAndReleasesGuard(t *testing.T) {
	r := newRig(t)
	if err := r.svc.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	// DNS is pinned off while it runs, then Tailscale stays off until the user switches it on.
	want := []string{"tailscale restart", "tailscale stop", "tailscale disable"}
	if !slices.Equal(r.dev.ServiceActions, want) {
		t.Fatalf("actions %v", r.dev.ServiceActions)
	}
	if len(r.cli.Calls) != 1 || !slices.Equal(r.cli.Calls[0], []string{"set", "--accept-dns=false"}) {
		t.Fatalf("calls %v", r.cli.Calls)
	}
	st, err := r.svc.Status(t.Context())
	if err != nil || !st.Installed || st.Running || st.Busy {
		t.Fatalf("%+v %v", st, err)
	}
}

// stoppingDaemon behaves like the router right after `stop`: procd still lists tailscaled
// for a few reads, and the CLI can no longer reach it.
type stoppingDaemon struct {
	*mock.Device
	stopped   bool
	lingering int
}

func (d *stoppingDaemon) ServiceAction(ctx context.Context, name, action string) error {
	if action == "stop" {
		d.stopped, d.lingering = true, 3
	}
	return d.Device.ServiceAction(ctx, name, action)
}

func (d *stoppingDaemon) ServiceRunning(ctx context.Context, name string) (bool, error) {
	if d.lingering > 0 {
		d.lingering--
		return true, nil
	}
	return d.Device.ServiceRunning(ctx, name)
}

// stoppingCLI is the CLI against that daemon.
type stoppingCLI struct {
	*Mock
	daemon *stoppingDaemon
}

func (c stoppingCLI) Status(ctx context.Context) ([]byte, error) {
	if c.daemon.stopped {
		return nil, errors.New("failed to connect to local tailscaled")
	}
	return c.Mock.Status(ctx)
}

func TestInstallReturnsOnceTailscaledIsGone(t *testing.T) {
	r := newRig(t)
	d := &stoppingDaemon{Device: r.dev}
	r.svc.Services, r.svc.CLI = d, stoppingCLI{Mock: r.cli, daemon: d}
	if err := r.svc.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	st, err := r.svc.Status(t.Context())
	if err != nil || !st.Installed || st.Running {
		t.Fatalf("status right after install: %+v %v", st, err)
	}
}

// failingStop is a procd whose `stop` fails while broken is set.
type failingStop struct {
	*mock.Device
	broken bool
}

func (d *failingStop) ServiceAction(ctx context.Context, name, action string) error {
	if d.broken && action == "stop" {
		return errors.New("procd down")
	}
	return d.Device.ServiceAction(ctx, name, action)
}

func TestInstallRetryFinishesAnInterruptedInstall(t *testing.T) {
	r := newRig(t)
	d := &failingStop{Device: r.dev, broken: true}
	r.svc.Services = d
	if err := r.svc.Install(t.Context()); err == nil {
		t.Fatal("want error")
	}
	st, err := r.svc.Status(t.Context())
	if err != nil || !st.Installed || !st.Running || !st.InstallUnfinished {
		t.Fatalf("after the failure: %+v %v", st, err)
	}
	d.broken, r.dev.ServiceActions = false, nil
	if err := r.svc.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	st, err = r.svc.Status(t.Context())
	if err != nil || st.Running || st.Busy || st.InstallUnfinished {
		t.Fatalf("after the retry: %+v %v", st, err)
	}
	want := []string{"tailscale restart", "tailscale stop", "tailscale disable"}
	if !slices.Equal(r.dev.ServiceActions, want) {
		t.Fatalf("retry actions %v", r.dev.ServiceActions)
	}
	r.dev.ServiceActions = nil
	if err := r.svc.Install(t.Context()); err != nil || len(r.dev.ServiceActions) != 0 {
		t.Fatalf("a finished install must stay untouched: %v %v", err, r.dev.ServiceActions)
	}
}

func TestSetRunningSwitchesTheDaemonAndKeepsTheLogin(t *testing.T) {
	r := newRig(t)
	r.installed(t)
	st, err := r.svc.SetRunning(t.Context(), false)
	if err != nil || st.Running {
		t.Fatalf("off: %+v %v", st, err)
	}
	if !slices.Equal(r.dev.ServiceActions, []string{"tailscale stop", "tailscale disable"}) {
		t.Fatalf("off actions %v", r.dev.ServiceActions)
	}
	r.dev.ServiceActions = nil
	st, err = r.svc.SetRunning(t.Context(), true)
	if err != nil || !st.Running {
		t.Fatalf("on: %+v %v", st, err)
	}
	if !slices.Equal(r.dev.ServiceActions, []string{"tailscale enable", "tailscale start"}) {
		t.Fatalf("on actions %v", r.dev.ServiceActions)
	}
	// Switching is not a logout: no CLI write touched the login.
	for _, c := range r.cli.Calls {
		if len(c) > 0 && c[0] == "logout" {
			t.Fatalf("switching logged out: %v", r.cli.Calls)
		}
	}
	if r.held(t, ChangeGuard) {
		t.Fatal("change guard left after a clean switch")
	}
}

func TestSetRunningRefusesWhenAbsentOrInstalling(t *testing.T) {
	r := newRig(t)
	if _, err := r.svc.SetRunning(t.Context(), true); !errors.Is(err, pkgmgr.ErrNotInstalled) {
		t.Fatalf("absent: %v", err)
	}
	r.installed(t)
	if err := r.svc.Guards.Acquire(InstallGuard); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.SetRunning(t.Context(), true); !errors.Is(err, ErrBusy) {
		t.Fatalf("installing: %v", err)
	}
	if len(r.dev.ServiceActions) != 0 {
		t.Fatalf("refusal wrote: %v", r.dev.ServiceActions)
	}
}

func TestSetRunningFailureKeepsTheChangeGuard(t *testing.T) {
	r := newRig(t)
	r.installed(t)
	r.dev.ServiceErr = errors.New("procd down")
	if _, err := r.svc.SetRunning(t.Context(), false); err == nil {
		t.Fatal("want error")
	}
	if !r.held(t, ChangeGuard) {
		t.Fatal("a failed switch must keep the change guard")
	}
	if st, err := r.svc.Status(t.Context()); err != nil || !st.Busy || !st.Blocked {
		t.Fatalf("a failed switch must read as unfinished: %+v %v", st, err)
	}
	r.dev.ServiceErr = nil
	st, err := r.svc.SetRunning(t.Context(), false)
	if err != nil || r.held(t, ChangeGuard) || st.Busy || st.Blocked {
		t.Fatalf("retry: %v held=%v %+v", err, r.held(t, ChangeGuard), st)
	}
}

func TestLoginRetriesAfterAnInterruptedChange(t *testing.T) {
	r := newRig(t)
	r.installed(t)
	if err := r.svc.Guards.Acquire(ChangeGuard); err != nil { // the daemon died mid-change
		t.Fatal(err)
	}
	if st, err := r.svc.Status(t.Context()); err != nil || !st.Blocked {
		t.Fatalf("interrupted: %+v %v", st, err)
	}
	if st, err := r.svc.Login(t.Context()); err != nil || st.Busy || st.Blocked {
		t.Fatalf("retry: %+v %v", st, err)
	}
}

// silentCLI is the CLI while tailscaled does not answer.
type silentCLI struct{ *Mock }

func (silentCLI) Status(context.Context) ([]byte, error) {
	return nil, errors.New("failed to connect to local tailscaled")
}

func TestSilentDaemonDoesNotHideAnInterruptedChange(t *testing.T) {
	r := newRig(t)
	r.installed(t)
	r.svc.CLI, r.svc.Txns = silentCLI{r.cli}, &stageNow{}
	if _, err := r.svc.Status(t.Context()); err == nil {
		t.Fatal("without a kept guard a silent daemon is an error")
	}
	if err := r.svc.Guards.Acquire(ChangeGuard); err != nil {
		t.Fatal(err)
	}
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer slog.SetDefault(previous)
	st, err := r.svc.Status(t.Context())
	if err != nil || !st.Installed || !st.Running || !st.Blocked || st.State != "" {
		t.Fatalf("%+v %v", st, err)
	}
	if !strings.Contains(logged.String(), "failed to connect to local tailscaled") {
		t.Fatalf("the cause is not logged: %q", logged.String())
	}
	if _, err := r.svc.ApplyFirewall(t.Context()); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("the firewall must not be staged from unread settings: %v", err)
	}
}

// pausedStop is a procd whose `stop` waits, so a test can look at a running change.
type pausedStop struct {
	*mock.Device
	entered, resume chan struct{}
}

func (d *pausedStop) ServiceAction(ctx context.Context, name, action string) error {
	if action == "stop" {
		d.entered <- struct{}{}
		<-d.resume
	}
	return d.Device.ServiceAction(ctx, name, action)
}

func TestStatusTellsARunningChangeFromAnInterruptedOne(t *testing.T) {
	for name, run := range map[string]func(*rig, context.Context) error{
		"install": func(r *rig, ctx context.Context) error { return r.svc.Install(ctx) },
		"switch": func(r *rig, ctx context.Context) error {
			_, err := r.svc.SetRunning(ctx, false)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			if name == "switch" {
				r.installed(t)
			}
			d := &pausedStop{Device: r.dev, entered: make(chan struct{}), resume: make(chan struct{})}
			r.svc.Services = d
			done := make(chan error, 1)
			go func() { done <- run(r, t.Context()) }()
			<-d.entered
			st, err := r.svc.Status(t.Context())
			close(d.resume)
			if runErr := <-done; runErr != nil {
				t.Fatal(runErr)
			}
			if err != nil || !st.Busy || st.Blocked {
				t.Fatalf("while running: %+v %v", st, err)
			}
			if st, err := r.svc.Status(t.Context()); err != nil || st.Busy || st.Blocked {
				t.Fatalf("after success: %+v %v", st, err)
			}
		})
	}
}

func TestInstallRefusesBeforeAnyWrite(t *testing.T) {
	for name, tc := range map[string]struct {
		mod  func(*Service)
		want error
	}{
		"offline":  {func(s *Service) { s.Online = func(context.Context) bool { return false } }, ErrOffline},
		"no space": {func(s *Service) { s.FreeBytes = func() (uint64, error) { return 40 << 20, nil } }, ErrNoSpace},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			tc.mod(r.svc)
			if err := r.svc.Install(t.Context()); !errors.Is(err, tc.want) {
				t.Fatalf("got %v", err)
			}
			if _, err := r.pkgs.Version(t.Context(), Package); !errors.Is(err, pkgmgr.ErrNotInstalled) {
				t.Fatal("package installed")
			}
			if r.held(t, InstallGuard) {
				t.Fatal("guard left behind")
			}
		})
	}
}

func TestInstallFailureKeepsGuardAndRetryClearsIt(t *testing.T) {
	r := newRig(t)
	r.dev.ServiceErr = errors.New("procd down")
	if err := r.svc.Install(t.Context()); err == nil || !r.held(t, InstallGuard) {
		t.Fatalf("err %v, guard held %v", err, r.held(t, InstallGuard))
	}
	st, _ := r.svc.Status(t.Context())
	if !st.Busy || !st.Blocked || !st.InstallUnfinished {
		t.Fatal("kept guard not reported as unfinished")
	}
	r.dev.ServiceErr = nil
	if err := r.svc.Install(t.Context()); err != nil {
		t.Fatal(err) // already installed: the retry finishes the setup
	}
	if r.held(t, InstallGuard) {
		t.Fatal("retry kept the guard")
	}
}

func TestInstallRetryThatCannotStartDropsTheGuardOfAnAbsentPackage(t *testing.T) {
	for name, tc := range map[string]struct {
		mod  func(*Service)
		want error
	}{
		"offline":  {func(s *Service) { s.Online = func(context.Context) bool { return false } }, ErrOffline},
		"no space": {func(s *Service) { s.FreeBytes = func() (uint64, error) { return 40 << 20, nil } }, ErrNoSpace},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			// A failed download leaves the guard; kept, it would block the WiFi join that
			// gets the router online again.
			if err := r.svc.Guards.Acquire(InstallGuard); err != nil {
				t.Fatal(err)
			}
			tc.mod(r.svc)
			if err := r.svc.Install(t.Context()); !errors.Is(err, tc.want) {
				t.Fatalf("got %v", err)
			}
			if r.held(t, InstallGuard) {
				t.Fatal("guard kept")
			}
		})
	}
}

func TestRefusedRetryKeepsTheUnfinishedMarker(t *testing.T) {
	r := newRig(t)
	r.installed(t)
	for _, g := range []string{InstallGuard, "reboot-in-progress"} {
		if err := r.svc.Guards.Acquire(g); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.svc.Install(t.Context()); !errors.Is(err, guard.ErrActive) {
		t.Fatalf("got %v", err)
	}
	if !r.held(t, InstallGuard) || len(r.dev.ServiceActions) != 0 {
		t.Fatalf("guard held %v, actions %v", r.held(t, InstallGuard), r.dev.ServiceActions)
	}
}

func TestStatusOffersTheRetryWhileTailscaledIsSilent(t *testing.T) {
	r := newRig(t)
	r.installed(t)
	r.svc.CLI = stoppingCLI{Mock: r.cli, daemon: &stoppingDaemon{Device: r.dev, stopped: true}}
	if _, err := r.svc.Status(t.Context()); err == nil {
		t.Fatal("a silent daemon after a finished install is an error")
	}
	if err := r.svc.Guards.Acquire(InstallGuard); err != nil {
		t.Fatal(err)
	}
	st, err := r.svc.Status(t.Context())
	if err != nil || !st.Installed || !st.Running || !st.InstallUnfinished {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestLoginReturnsAuthURLThenRuns(t *testing.T) {
	r := newRig(t)
	r.installed(t)
	st, err := r.svc.Login(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if st.State != StateNeedsLogin || st.AuthURL == "" || r.held(t, ChangeGuard) {
		t.Fatalf("%+v", st)
	}
	up := r.cli.Calls[0]
	if up[0] != "up" || up[1] != "--reset" || !slices.Contains(up, "--accept-dns=false") {
		t.Fatalf("up %v", up)
	}
	st, _ = r.svc.Status(t.Context())
	if st.State != StateRunning || !st.MagicDNS.Enabled {
		t.Fatalf("%+v", st)
	}
	if st, err = r.svc.Logout(t.Context()); err != nil || st.State != StateNeedsLogin {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestLoginKeepsTravoPrefs(t *testing.T) {
	r := newRig(t)
	r.installed(t)
	if err := r.cli.Set(t.Context(), []string{"--ssh=true", "--advertise-routes=192.168.8.0/24"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Login(t.Context()); err != nil {
		t.Fatal(err)
	}
	up := r.cli.Calls[len(r.cli.Calls)-1]
	if !slices.Contains(up, "--ssh=true") || !slices.Contains(up, "--advertise-routes=192.168.8.0/24") {
		t.Fatalf("up %v", up)
	}
}

func TestChangeNeedsPackageAndDaemon(t *testing.T) {
	r := newRig(t)
	if _, err := r.svc.Login(t.Context()); !errors.Is(err, pkgmgr.ErrNotInstalled) {
		t.Fatalf("got %v", err)
	}
	r.installed(t)
	r.dev.SetService(Package, true, false)
	if _, err := r.svc.Logout(t.Context()); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("got %v", err)
	}
	if len(r.cli.Calls) != 0 {
		t.Fatalf("calls %v", r.cli.Calls)
	}
}

type failingUp struct{ *Mock }

func (failingUp) Up(context.Context, []string) error { return errors.New("backend error") }

func TestFailedLoginKeepsGuardUntilRetry(t *testing.T) {
	r := newRig(t)
	r.installed(t)
	r.svc.CLI = failingUp{r.cli}
	if _, err := r.svc.Login(t.Context()); err == nil || !r.held(t, ChangeGuard) {
		t.Fatalf("err %v", err)
	}
	r.svc.CLI = r.cli
	if _, err := r.svc.Login(t.Context()); err != nil || r.held(t, ChangeGuard) {
		t.Fatalf("retry: %v", err)
	}
}

func TestInstallRefusedAfterAnInterruptedChangeOfAPresentPackage(t *testing.T) {
	r := newRig(t)
	r.installed(t)
	if err := r.svc.Guards.Acquire(ChangeGuard); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.Install(t.Context()); !errors.Is(err, ErrBusy) || !r.held(t, ChangeGuard) {
		t.Fatalf("got %v, guard %v", err, r.held(t, ChangeGuard))
	}
}

func TestInstallClearsAnInterruptedChangeOfARemovedPackage(t *testing.T) {
	r := newRig(t)
	if err := r.svc.Guards.Acquire(ChangeGuard); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st, err := r.svc.Status(t.Context()); err != nil || !st.Installed || st.Busy {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestCommandMapsUpTimeout(t *testing.T) {
	var got []string
	run := func(_ context.Context, name string, args ...string) (string, int, error) {
		got = append([]string{name}, args...)
		return "", 1, &runner.CommandError{Name: name, Args: args, Err: errors.New("exit status 1"),
			Stderr: strings.TrimSpace(string(fixture(t, "up-timeout.err")))}
	}
	err := Command{Run: run}.Up(t.Context(), []string{"--reset"})
	if !errors.Is(err, ErrUpTimeout) {
		t.Fatalf("got %v", err)
	}
	if !slices.Equal(got, []string{"tailscale", "up", "--reset", "--timeout=10s"}) {
		t.Fatalf("argv %v", got)
	}
	other := func(_ context.Context, name string, args ...string) (string, int, error) {
		return "", 1, &runner.CommandError{Name: name, Args: args, Err: errors.New("exit status 1"), Stderr: string(fixture(t, "up-revert.txt"))}
	}
	if err := (Command{Run: other}).Up(t.Context(), nil); err == nil || errors.Is(err, ErrUpTimeout) {
		t.Fatalf("revert error mapped to %v", err)
	}
}
