// Command travo is the on-router daemon.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/raydak-labs/travo/internal/adguard"
	"github.com/raydak-labs/travo/internal/api"
	"github.com/raydak-labs/travo/internal/app"
	"github.com/raydak-labs/travo/internal/auth"
	"github.com/raydak-labs/travo/internal/auth/epochfile"
	"github.com/raydak-labs/travo/internal/captive"
	"github.com/raydak-labs/travo/internal/connectivity"
	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/device/cli"
	"github.com/raydak-labs/travo/internal/dnslayer"
	"github.com/raydak-labs/travo/internal/guard"
	"github.com/raydak-labs/travo/internal/hook"
	"github.com/raydak-labs/travo/internal/lifecycle"
	"github.com/raydak-labs/travo/internal/reboot"
	"github.com/raydak-labs/travo/internal/static"
	"github.com/raydak-labs/travo/internal/syssettings"
	"github.com/raydak-labs/travo/internal/throughput"
	"github.com/raydak-labs/travo/internal/tlscert"
	"github.com/raydak-labs/travo/internal/trust"
	"github.com/raydak-labs/travo/internal/txn"
	"github.com/raydak-labs/travo/internal/updateapply"
	"github.com/raydak-labs/travo/internal/updatecheck"
	"github.com/raydak-labs/travo/internal/version"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:8081", "listen address")
	listenTLS := flag.String("listen-tls", "", "HTTPS listen address with a self-signed certificate; empty = off (ADR 0016)")
	useMock := flag.Bool("mock", false, "run against the mock device (no router needed)")
	firstRun := flag.Bool("mock-firstrun", false, "with --mock: start without a root password")
	hostAllow := flag.String("host-allow", "", "comma-separated extra Host names accepted (DNS-rebinding guard)")
	staticDir := flag.String("static-dir", "/www/travo", "directory with the built web UI")
	releaseSource := flag.String("release-source", updatecheck.DefaultSource, "GitHub release source OWNER/REPO or off")
	worker := flag.Bool("update-worker", false, "internal detached update worker")
	awaitAck := flag.Bool("update-await-ack", false, "internal worker activation handshake")
	proxyListen := flag.String("adguard-proxy-listen", "", "AdGuard Home proxy address; empty = --listen host on port 3001, off disables")
	recoverUpdate := flag.Bool("recover-update", false, "recover an interrupted update locally")
	bundlePin := flag.Bool("adguard-bundle-pin", false, "print the offline AdGuard Home bundle pin (sha256 and file name) and exit")
	posixTZ := flag.String("posix-timezone", "", "print the OpenWrt POSIX TZ string for an IANA zone name and exit")
	hookAction := flag.String("hook", "", "ask the running daemon to perform a hook action (cron jobs, button scripts) and exit")
	hookSocketPath := flag.String("hook-socket", hook.SocketPath, "hook socket the --hook client connects to")
	flag.Parse()
	if *hookAction != "" {
		os.Exit(runHook(*hookSocketPath, *hookAction))
	}
	if *bundlePin {
		os.Exit(printBundlePin(os.Stdout))
	}
	if *posixTZ != "" {
		os.Exit(printPOSIXTimezone(os.Stdout, *posixTZ))
	}
	if *worker || *recoverUpdate {
		if err := runUpdateCommand(*worker, *awaitAck); err != nil {
			slog.Error("update recovery", "err", err)
			os.Exit(1)
		}
		return
	}
	applyMemoryLimit(os.Getenv)
	dir := *staticDir
	if *useMock && !flagGiven("static-dir") {
		dir = "web/dist"
	}
	if err := run(*addr, *listenTLS, *proxyListen, *useMock, *firstRun, splitList(*hostAllow), dir, *releaseSource); err != nil {
		slog.Error("startup", "err", err)
		os.Exit(1)
	}
}

func runUpdateCommand(worker, awaitAck bool) error {
	if os.Geteuid() != 0 || runtime.GOOS != "linux" || runtime.GOARCH != "arm64" {
		return updateapply.ErrUnavailable
	}
	paths := app.RealPaths()
	svc := updateapply.New(guard.Dir{Path: paths.Guards, Now: time.Now}, cli.New(), nil, version.Version)
	if worker {
		return svc.Work(awaitAck)
	}
	return svc.RecoverLocal()
}

// printBundlePin prints the pin in sha256sum format for install.sh (ADR 0020); 1 when this
// build has none (a dev build, or a release without a bundle).
func printBundlePin(w io.Writer) int {
	if adguard.BundleSHA256 == "" || adguard.BundleName == "" {
		fmt.Fprintln(os.Stderr, "this build has no AdGuard Home bundle pin")
		return 1
	}
	if _, err := fmt.Fprintf(w, "%s  %s\n", adguard.BundleSHA256, adguard.BundleName); err != nil {
		return 1
	}
	return 0
}

// printPOSIXTimezone prints the OpenWrt POSIX TZ string for an IANA zone name for install.sh;
// 1 when the zone is unknown.
func printPOSIXTimezone(w io.Writer, name string) int {
	tz, ok := syssettings.POSIXTimezone(name)
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown time zone: %s\n", name)
		return 1
	}
	if _, err := fmt.Fprintln(w, tz); err != nil {
		return 1
	}
	return 0
}

func flagGiven(name string) bool {
	given := false
	flag.Visit(func(f *flag.Flag) { given = given || f.Name == name })
	return given
}

// uiHandler serves dir, or a 503 stub when it is missing. Missing or bad csp.json is logged
// and the policy then has no script hashes: the inline scripts, the app's bootstrap among them,
// are blocked (fails closed).
func uiHandler(dir string) http.Handler {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		slog.Warn("web UI directory missing: UI disabled", "dir", dir, "err", err)
		return static.Missing()
	}
	hashes, err := static.LoadHashes(dir)
	if err != nil {
		slog.Warn("csp.json unreadable: inline scripts will be blocked", "dir", dir, "err", err)
	}
	return static.Handler(dir, static.CSP(hashes))
}

// splitList splits a comma-separated flag, dropping blanks.
func splitList(s string) []string {
	var out []string
	for p := range strings.SplitSeq(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func run(addr, listenTLS, proxyListen string, useMock, firstRun bool, hostAllow []string, staticDir, releaseSource string) error {
	if !updatecheck.ValidSource(releaseSource) {
		return errors.New("invalid release source: expected OWNER/REPO or off")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	workers := lifecycle.New(context.Background())
	defer workers.Stop()

	deps, err := app.New(app.Options{Mock: useMock, FirstRun: firstRun, StopCheck: workers.Stopped})
	if err != nil {
		return err
	}
	defer func() {
		if err := deps.Close(); err != nil {
			slog.Warn("cleanup", "err", err)
		}
	}()
	slog.Info("adapters", "mock", deps.Mock, "packages", deps.Packages.Name())

	clock := auth.SystemClock{}
	var rebooter api.Rebooter
	var bootID func(context.Context) string
	if router, ok := deps.Device.(reboot.Router); ok {
		svc := reboot.New(router, deps.Guards, deps.Paths.RebootFile(), clock.Now, workers.Stopped)
		if err := svc.Settle(ctx); err != nil {
			slog.Warn("reboot settlement", "err", err)
		}
		rebooter = svc
		bootID = func(ctx context.Context) string {
			id, err := svc.BootID(ctx)
			if err != nil {
				return ""
			}
			return id
		}
	}

	// Actions may also be registered later (Register is safe while serving): the WiFi
	// schedule adds one pair per rule once the AP editor exists.
	var hooks *hook.Server
	startHooks(deps, workers, func(s *hook.Server) { hooks = s })

	sessions, err := startState(ctx, deps)
	if err != nil {
		return err
	}
	fw := startFirmware(ctx, deps, workers.Stopped)
	limiter, provider := auth.NewRateLimiter(), &trust.Provider{}
	workers.Go("rate-limit-sweep", lifecycle.Every(time.Minute, func(context.Context) { limiter.Sweep(clock.Now()) }))
	if deps.Txn != nil {
		workers.Go("txn-reap", lifecycle.Every(15*time.Second, deps.Txn.Reap))
	}
	workers.Go("session-sweep", lifecycle.Every(time.Minute, func(context.Context) { sessions.Sweep(clock.Now()) }))
	workers.Go("trust-refresh", lifecycle.Every(30*time.Second, func(c context.Context) {
		if err := provider.Refresh(c, deps.Device); err != nil && c.Err() == nil {
			slog.Warn("trust: keeping last LAN subnets", "err", err)
		}
	}))

	sampler := throughput.New()
	if counters, ok := deps.Device.(device.InterfaceCounterReader); ok {
		workers.Go("interface-throughput", func(ctx context.Context) { sampler.Run(ctx, counters, clock.Now) })
	}
	var connection api.ConnectivityReader
	var captiveAssist api.CaptiveAssist
	var captiveRenew api.CaptiveRenewer
	var captiveAccept api.CaptiveAcceptor
	// One DNS layer stack for every feature (ADR 0010); applies invalidate the shared probe.
	dnsLayers := &dnslayer.Service{Device: deps.Device, Guards: deps.Guards, Apply: deps.Txn,
		RecordPath: filepath.Join(deps.Paths.State, "dns-layers.json")}
	if routes, ok := deps.Device.(device.DefaultRouteReader); ok {
		probe := connectivity.NewHTTPProbe(connectivity.ProbeURL, 3*time.Second)
		if deps.Mock {
			probe = func(context.Context) connectivity.Result { return connectivity.Result{Internet: connectivity.Online} }
		}
		shared := connectivity.New(ctx, routes, deps.Device, probe, clock.Now)
		shared.Links, _ = deps.Device.(device.NetLinkReader)
		connection, dnsLayers.AfterApply = shared, shared.Invalidate
		bypass := captive.NewBypass(dnsLayers, deps.Device, routes, clock.Now)
		captiveAssist = bypass
		workers.Go("captive-dns-restore", lifecycle.Every(15*time.Second, bypass.Tick))
		var renewer captive.LeaseRenew // nil without a lease port: the walker never renews
		if lease, ok := deps.Device.(device.LeaseRenewer); ok {
			r := captive.NewRenewer(deps.Guards, deps.Device, lease, routes, shared, clock.Now, captive.Sleep)
			captiveRenew, renewer = r, r
		}
		captiveAccept = captive.NewAcceptor(shared, renewer, captive.KernelPortalEdge())
	}

	vpn := startVPN(deps, dnsLayers, workers, clock)
	wifiSvc := startWiFi(ctx, deps, workers, clock)
	updates := startUpdates(ctx, deps, workers, clock, useMock, releaseSource)
	defer updates.close()

	aghService := startAdGuard(ctx, deps, dnsLayers, workers, connection)
	exclusive := new(sync.Mutex) // failover and Tailscale exclude each other (docs/adr/0018)
	fo := startFailover(deps, connection, workers, exclusive)
	var tailscaleSvc api.Tailscale
	if svc := startTailscale(deps, dnsLayers, workers, connection, vpn.status, fo, exclusive); svc != nil {
		tailscaleSvc = svc
	}
	apiDeps := buildAPIDeps(apiWiring{
		ctx:           ctx,
		deps:          deps,
		workers:       workers,
		clock:         clock,
		sessions:      sessions,
		limiter:       limiter,
		provider:      provider,
		hostAllow:     hostAllow,
		staticDir:     staticDir,
		rebooter:      rebooter,
		bootID:        bootID,
		hooks:         hooks,
		fw:            fw,
		sampler:       sampler,
		connection:    connection,
		captiveAssist: captiveAssist,
		captiveRenew:  captiveRenew,
		captiveAccept: captiveAccept,
		vpn:           vpn,
		wifi:          wifiSvc,
		updates:       updates,
		agh:           aghService,
		fo:            fo,
		tailscale:     tailscaleSvc,
	})
	h, _ := api.New(apiDeps)
	var certs *tlscert.Source
	if listenTLS != "" {
		certs = certSource(deps.Paths.State, provider, hostAllow)
	}
	proxyAddr := adguardProxyAddr(proxyListen, addr, useMock)
	stopProxy := serveAdGuardProxy(proxyAddr, proxyTLSAddr(proxyAddr, listenTLS), certs, apiDeps)
	defer stopProxy()
	srv := newServer(addr, h)
	stopTLS := func() {}
	if certs != nil {
		stopTLS = serveBackground("https", newServer(listenTLS, h), certs)
	}

	drained := make(chan struct{})
	go func() {
		defer close(drained)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		stopTLS()
		_ = srv.Shutdown(shutdown) // HTTP drains first; workers stop after (deferred)
	}()
	slog.Info("listening", "addr", addr, "version", version.Version)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-drained
	return nil
}

// startState reports stale guards, recovers transactions and loads the session epoch.
func startState(ctx context.Context, deps app.Deps) (*auth.Store, error) {
	stale, err := deps.Guards.Stale()
	if err != nil {
		return nil, err
	}
	for _, g := range stale {
		slog.Warn("stale guard: the guarded feature stays off until cleared", "guard", g.Name, "since", g.Started)
	}
	if !deps.Mock { // mock mode has no watchdog scripts or /etc/config
		if _, err := deps.Txn.Recover(ctx, txn.ProcAlive); err != nil {
			return nil, err
		}
	}
	epoch, err := epochfile.Load(deps.Paths.EpochFile())
	if err != nil {
		return nil, err
	}
	s := auth.NewStore(rand.Reader)
	s.SetEpoch(epoch)
	return s, nil
}
