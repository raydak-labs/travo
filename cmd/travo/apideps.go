package main

import (
	"context"
	"net/http"
	"path/filepath"
	"time"

	"github.com/raydak-labs/travo/internal/adguard"
	"github.com/raydak-labs/travo/internal/api"
	"github.com/raydak-labs/travo/internal/apitokens"
	"github.com/raydak-labs/travo/internal/app"
	"github.com/raydak-labs/travo/internal/auth"
	"github.com/raydak-labs/travo/internal/auth/epochfile"
	"github.com/raydak-labs/travo/internal/datausage"
	"github.com/raydak-labs/travo/internal/device"
	"github.com/raydak-labs/travo/internal/dhcpserver"
	"github.com/raydak-labs/travo/internal/diagnostics"
	"github.com/raydak-labs/travo/internal/factoryreset"
	"github.com/raydak-labs/travo/internal/failover"
	"github.com/raydak-labs/travo/internal/firmware"
	"github.com/raydak-labs/travo/internal/hook"
	"github.com/raydak-labs/travo/internal/ifrestart"
	"github.com/raydak-labs/travo/internal/lanaddress"
	"github.com/raydak-labs/travo/internal/lifecycle"
	"github.com/raydak-labs/travo/internal/netview"
	"github.com/raydak-labs/travo/internal/portfwd"
	"github.com/raydak-labs/travo/internal/sqm"
	"github.com/raydak-labs/travo/internal/sshkeys"
	"github.com/raydak-labs/travo/internal/syssettings"
	"github.com/raydak-labs/travo/internal/systemlog"
	"github.com/raydak-labs/travo/internal/throughput"
	"github.com/raydak-labs/travo/internal/trust"
	"github.com/raydak-labs/travo/internal/uplinkview"
	"github.com/raydak-labs/travo/internal/version"
	"github.com/raydak-labs/travo/internal/wol"
)

type apiWiring struct {
	ctx           context.Context
	deps          app.Deps
	workers       *lifecycle.Group
	clock         auth.SystemClock
	sessions      *auth.Store
	limiter       *auth.RateLimiter
	provider      *trust.Provider
	hostAllow     []string
	staticDir     string
	rebooter      api.Rebooter
	bootID        func(context.Context) string
	hooks         *hook.Server
	fw            *firmware.Service
	sampler       *throughput.Sampler
	connection    api.ConnectivityReader
	captiveAssist api.CaptiveAssist
	captiveRenew  api.CaptiveRenewer
	captiveAccept api.CaptiveAcceptor
	vpn           vpnServices
	wifi          wifiServices
	updates       updateServices
	agh           *adguard.Service
	fo            *failover.Service
	tailscale     api.Tailscale
}

func buildAPIDeps(w apiWiring) api.Deps {
	backup, _ := w.deps.Device.(device.ConfigBackupper)
	var adguardSvc api.AdGuard
	var adguardDoH api.AdGuardDoH
	var adguardTopology api.AdGuardTopology
	if w.agh != nil {
		adguardSvc = w.agh
		adguardTopology = w.agh
		adguardDoH = &adguard.Upstreams{Client: &http.Client{Timeout: 15 * time.Second}, Base: adguard.AdminURL, Idle: w.agh.Idle}
	}
	var failoverSvc api.Failover
	if w.fo != nil {
		failoverSvc = w.fo
	}
	apiDeps := api.Deps{
		DaemonContext:   w.ctx,
		VPNProfiles:     w.vpn.profiles,
		VPNStatus:       w.vpn.status,
		VPNTunnel:       w.vpn.tunnel,
		VPNSplit:        w.vpn.split,
		VPNKillSwitch:   w.vpn.kill,
		VPNDNS:          w.vpn.dns,
		UpdateApply:     w.updates.apply,
		UpdateStage:     w.updates.stage,
		Rebooter:        w.rebooter,
		BootID:          w.bootID,
		Backup:          backup,
		Updates:         w.updates.check,
		Connectivity:    w.connection,
		Captive:         w.captiveAssist,
		CaptiveRenew:    w.captiveRenew,
		CaptiveAccept:   w.captiveAccept,
		WiFi:            w.wifi.wireless,
		WiFiJoin:        w.wifi.join,
		WiFiProfiles:    w.wifi.profiles,
		AdGuard:         adguardSvc,
		AdGuardDoH:      adguardDoH,
		AdGuardTopology: adguardTopology,
		Tailscale:       w.tailscale,
		WiFiReconnect:   w.wifi.reconnect,
		WiFiAPs:         w.wifi.aps,
		WiFiGuest:       w.wifi.guest,
		WiFiMAC:         w.wifi.mac,
		WiFiDisconnect:  w.wifi.disconnect,
		USBTether:       newUSBTether(w.deps),
		Failover:        failoverSvc,
		UplinkPriority:  newUplinkPriority(w.deps, w.fo),
		Throughput:      w.sampler,
		Version:         version.Version, Accounts: w.deps.Accounts, Ubus: w.deps.Device, Txns: w.deps.Txn,
		Sessions: w.sessions, Limiter: w.limiter, Clock: w.clock,
		Tokens:    apitokens.New(filepath.Join(w.deps.Paths.State, "api-tokens.json")),
		Trusted:   w.provider.Allowed,
		RouterIPs: w.provider.RouterIPs, HostAllow: w.hostAllow,
		SaveEpoch: func(n uint64) error { return epochfile.Save(w.deps.Paths.EpochFile(), n) },
		UI:        uiHandler(w.staticDir),
	}
	cron := cronService(w.deps)
	if svc := startWiFiSchedule(w.ctx, w.deps, cron, w.hooks, w.wifi.aps); svc != nil {
		apiDeps.WiFiSchedule = svc
	}
	if svc := startLEDs(w.deps, cron, w.hooks); svc != nil {
		apiDeps.LEDs = svc
	}
	if svc := startButtons(w.ctx, w.deps, w.hooks, w.vpn.tunnel, w.wifi.guest); svc != nil {
		apiDeps.Buttons = svc
	}
	var usage *datausage.Service
	settings := &syssettings.Service{UCI: w.deps.Device, Apply: w.deps.Txn}
	if history := startStatsHistory(w.deps, w.workers); history != nil {
		followTimezone(w.ctx, settings, history)
		apiDeps.StatsHistory = history
		usage = &datausage.Service{History: history, Path: filepath.Join(w.deps.Paths.State, "data-budget.json"), Now: time.Now}
		apiDeps.DataUsage = usage
	}
	apiDeps.SystemSettings = settings
	apiDeps.OpenWrtUpdates = newOpenWrtUpdates(w.deps)
	apiDeps.Alerts = newAlerts(w.deps, w.agh, w.wifi.reconnect, usage, w.fw, w.wifi.aps)
	if f, ok := w.deps.Device.(sshkeys.File); ok {
		apiDeps.SSHKeys = &sshkeys.Service{File: f}
	}
	if r, ok := w.deps.Device.(factoryreset.Resetter); ok {
		apiDeps.FactoryReset = &factoryreset.Service{Device: r, Guards: w.deps.Guards, Stopped: w.workers.Stopped}
	}
	if w.fw != nil {
		apiDeps.Firmware = w.fw
	}
	if r, ok := w.deps.Device.(systemlog.Reader); ok {
		apiDeps.SystemLog = &systemlog.Service{Log: r}
	}
	apiDeps.Clients = newClients(w.deps)
	apiDeps.NetworkView = &netview.Service{UCI: w.deps.Device, Ubus: w.deps.Device}
	uplinks := &uplinkview.Service{Ubus: w.deps.Device, UCI: w.deps.Device}
	if links, ok := w.deps.Device.(device.NetLinkReader); ok {
		uplinks.Links = links
	}
	if routes, ok := w.deps.Device.(device.DefaultRouteReader); ok {
		uplinks.Routes = routes
	}
	if w.fo != nil {
		uplinks.Failover = w.fo
	}
	apiDeps.Uplinks = uplinks
	if r, ok := w.deps.Device.(device.InterfaceRestarter); ok {
		apiDeps.InterfaceRestart = &ifrestart.Service{Device: r, Ubus: w.deps.Device, Guards: w.deps.Guards, Lockout: w.wifi.staLockout,
			Now: w.clock.Now, Sleep: ifrestart.SleepContext, Wait: ifrestart.DefaultWait, Poll: ifrestart.DefaultPoll}
	}
	if d, ok := w.deps.Device.(device.Diagnoser); ok {
		apiDeps.Diagnostics = &diagnostics.Service{Device: d}
	}
	if w.deps.Txn != nil {
		leases, _ := w.deps.Device.(device.DHCPLeaseReader)
		apiDeps.DHCP = &dhcpserver.Service{UCI: w.deps.Device, Leases: leases, Reload: w.deps.Device, Txns: w.deps.Txn}
		apiDeps.WAN = newWAN(w.deps)
		apiDeps.IPv6 = newIPv6(w.deps)
		apiDeps.DDNS = newDDNS(w.deps, w.connection)
		apiDeps.Catalog = newCatalog(w.deps, w.connection)
		sqmServices, _ := w.deps.Device.(device.Services)
		apiDeps.SQM = &sqm.Service{UCI: w.deps.Device, Packages: w.deps.Packages, Services: sqmServices, Apply: w.deps.Txn}
		apiDeps.PortForwards = &portfwd.Service{UCI: w.deps.Device, Txns: w.deps.Txn}
		apiDeps.LAN = &lanaddress.Service{UCI: w.deps.Device, Ubus: w.deps.Device, Txns: w.deps.Txn, Now: time.Now,
			OnMoved: func(c context.Context) { _ = w.provider.Refresh(c, w.deps.Device) }}
	}
	if wolSender, ok := w.deps.Device.(device.WakeSender); ok {
		apiDeps.WakeOnLAN = &wol.Service{Ubus: w.deps.Device, Sender: wolSender}
	}
	return apiDeps
}
