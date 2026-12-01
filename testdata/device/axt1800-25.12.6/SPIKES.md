# Spike results index: GL-AXT1800, OpenWrt 25.12.6

One line per spike or issue run on hardware: what was tested, result, where the fact now lives. Facts are in [docs/device-facts.md](../../../docs/device-facts.md) (DF), rules in [docs/invariants.md](../../../docs/invariants.md), run history in git. Layout used: radio0 = uplink STA `phy0-sta0` (wwan), radio1 = AP `phy1-ap0` (lan), caller on Ethernet. Release gate: the hardware playbook in [docs/testing.md](../../../docs/testing.md).

Flagged: on the test device the old Travo left the AdGuard admin API open on `0.0.0.0:3000` with `users: []`, so GET and POST `/control/*` answered 200 to any LAN client without auth. [ADR 0006](../../../docs/adr/0006-adguard-package-and-topology.md) binds AGH to loopback behind a Travo-gated proxy; do not reintroduce.

## Initial spikes S1 to S5 (ADR 0006 cites these)

| Id | Tested | Result | Fact lives in |
|---|---|---|---|
| S1 | AdGuard package `adguardhome` 0.107.79-r1 on the device | Runs in ujail, conffiles kept by sysupgrade, config and work dir paths recorded (`adguard/`) | DF §11 |
| S2 | Plain Go `httputil.ReverseProxy` in front of AGH with `users: []` | UI, JS and `/control/*` GET and POST work; AGH#7985 did not reproduce | DF §11, ADR 0006 |
| S3 | Caller payloads: `network.interface dump`, hostapd `get_clients`, `ip -j -4 neigh` | Pass; fixtures in this directory and `with-ap-client/` | DF §5 |
| S4 | Watchdog on hardware (`spikes/s4-*.log`): AP rename, restore, daemon death, reboot in window | Pass; restore plus STA re-association ~25 s end to end, so the UI keeps "restoring" that long | DF §2, §4 |
| S5 | DNS layer over AdGuard base (`spikes/s5-*.log`) | One real bug: `uci show` prints a one-element list like an option, restored as `option server` and dnsmasq dropped it. Fixed by reading `uci export`. Fail-open restored DNS in 0.13 s | DF §0, §11 |

## Issue results

| Issue | Tested | Result | Fact lives in |
|---|---|---|---|
| #108 | WireGuard rollback: explicit, probe failure, confirm timeout, killed watchdog, disabled baseline | Pass, 3.0 to 7.4 s; configs byte-identical afterwards | DF §1, invariants §1 |
| #87, #113 | WireGuard toggle and default-route rollback | Pass after #113: an unreachable endpoint rolled back in 80.5 s with the underlying default restored | DF §1 |
| #71, #115 | WiFi Join with fresh STA proof, API and browser | Pass: wrong key rejected after ~40 s without reaching Pending; valid key had carrier at ~17 s. WPA2 only | DF §2 |
| #89 | VPN kill switch firewall | Pass: wg0 needs a zone plus lan forwarding; REJECT rule sits before `accept_to_wan` | DF §1 |
| #90 | WireGuard split tunnel UCI shape | Pass: netifd accepts CIDR `target`; leaving full mode drops the uplink default | DF §1 |
| #87 follow-up | VPN zone on tunnel enable | Pass: zone-only re-add restores LAN egress without a wg0 restart | DF §1 |
| #130, #131 | Captive DNS bypass and wwan lease renew (`internal/captive/hardware_test.go`) | Pass; real portal still needs the simulator (testing.md) | DF §7 |
| #73 | STA recovery without `wifi`: `ifup wwan` vs self-recovery | `ifup wwan` heals sticky `DISCONNECT` in 6 to 8 s, AP unaffected | DF §2, ADR 0014 |
| #132, #133, #134 | AdGuard loopback migration, default DNS and fail-open, gated proxy | Pass; backoff after a failed migration is #164 | DF §11, ADR 0006 |
| #157, #158, #159 | DNS restore order, restore settling before the result, reconnect tick | Fixed and verified | DF §0, §4, ADR 0014 |
| #168 | 2.4 GHz clients could not join any AP after firstboot | Open: joins started working after a regulatory change on radio1 re-initialised the radio | needs-hardware, open |
| #74, #75, #99 | AP settings, guest AP, join AP reconcile, with a phone | Pass; the 5 GHz AP next to the STA is refused as `wifi_radio_in_use` | DF §3 |
| #73 | Reconnect cap with a phone hotspot | Pass: attempts 1 to 5 every 2 min, then `exhausted`, no `wifi`, APs stayed up | DF §2, ADR 0014 |
| #76 | Uplink MAC policy | Pass: factory MAC is universally administered; random and custom LAA MACs confirmed and rolled back | SPIKES.md (this row) |
| #89, #156 | VPN on the guest zone | Pass in config, nft and with a guest client; PR #156 is merged | invariants §11 |
| #81 | Signed update | Operator, needs a signed build; see testing.md | ADR 0007 |
| #65 | Reboot through the API | Pass: new `boot_id`, no stale guard | testing.md |
| #169 | AdGuard preinstalled without config after `firstboot` | Fixed: seeded loopback config in 2 s | DF §11 |
| #277 | Failover apply probe and live failover, wan to usbtether | Pass after fix: stale mangle base chains deleted on Enable; detection 16 to 17 s, failback 31 to 33 s; same-subnet uplinks refused (`failover_same_subnet`) | DF §9, ADR 0018 |
| #285 | Quiet 24 h memory soak with slabinfo and vmstat | Open | DF §11 |
| #337 | Dashboard uplink details against the router (GET-only, dev build of main, then 0.2.0 restored) | Pass: wwan signal -30 dBm = `iwinfo info` -30, band `5g` = STA radio (5745 MHz), gateway 10.0.1.1 on wwan = `ip route show default` (wan up but not the default route: gateway null), WAN protocol `dhcp` = `uci get network.wan.proto`; cards checked by the operator; UCI byte-identical after restore | docs/testing.md |
| #298 | Join displaces a duplicate AP (ADR 0035), main AP on both radios, dual-band WPA2 upstream (PR build `0.0.0-join298`) | Pass. WiFi caller on 5 GHz: STA on radio1 (2.4, ch 11), `default_radio1` off, caller kept its session (ping 8 to 14 ms), confirmed over WiFi. Ethernet caller: STA on radio0 (5 GHz, 5745 MHz), `default_radio0` off, lease in 13 s, default route via `phy0-sta0`; a 5 GHz client roamed to 2.4 GHz `Travo` in 3 s. Not confirmed: rollback re-enabled the AP, watchdog cycled `wan` once, default route back via `wan` ~85 s after start, configs byte-identical, no guard. Four earlier 5 GHz runs got no DHCP offer (association, EAPOL and RX fine) and rolled back cleanly before arming; the same single-reload AP-to-STA swap done by hand minutes later leased in 6 s, so the upstream DHCP server, not the swap (the runs alternated STA MACs for one lease). No ath11k crash | docs/testing.md |
| #302 | SQM essential settings on `phy0-sta0` (`0.0.0-sqm302` → `0.0.0-sqm302b`) | Pass after fix: `reload_config` never invokes `/etc/init.d/sqm` (`ubus call service list '{"name":"sqm"}'` has no triggers even while active). Adding explicit `ServiceAction("sqm", "restart")` after `txn.Apply` applied `qdisc cake ... bandwidth 10Mbit ... overhead 44` + `qdisc ingress`, preserved `sqm.eth1` and all unknown LuCI options, skipped commit on no-op PUT, removed `cake` back to `noqueue` on disable, and restored byte-identical with no guards left. Real-device `uci export sqm` matched `sqm/uci-export-sqm.txt` | DF §16, docs/testing.md |
| #313 | WiFi uplink disconnect and displaced AP restore (ADR 0037), release 0.15.0, Ethernet caller, dual-band WPA2 upstream, 2026-12-01 | Pass. (1) Join put the STA on radio0, `default_radio0` `disabled='1'` + `travo_displaced='1'`, join 19 to 20 s. (2) Disconnect 202 in 2.2 s; after confirm the STA is `disabled='1'` and absent from status, `default_radio0` enabled without the marker, `phy0-ap0` and `phy1-ap0` present and up, `network.wwan` unchanged, `uci changes` empty. (3) Second disconnect 409 `wifi_no_uplink`. (4) Rollback took 6.4 s; `/etc/config/wireless` byte-identical, default route via `phy0-sta0` again. No `wifi` call, no ath11k error | ADR 0037 |
| #314 | Join band swap restores the displaced AP (ADR 0037), same session; bands forced by BSSID on one dual-band upstream | Pass. 5 GHz join (16 to 17 s): STA radio0, `default_radio0` displaced. 2.4 GHz join (24 s): STA radio1, `default_radio0` enabled without the marker and `phy0-ap0` up, `default_radio1` displaced and absent from status, route via `phy1-sta0`. Swap back, then a 2.4 GHz join rolled back in 8.5 s; wireless byte-identical. `uci changes` empty, no `wifi` call | ADR 0037 |
| #285 | Captive DHCP renew, `wwan` variant, release 0.15.0, laptop simulator (`HotelSim` open, 2.4 GHz ch 6: the laptop cannot run a 5 GHz AP, so the STA ran on radio1 `phy1-sta0`), 2026-12-01 | Pass. With the AdGuard base and no DNS bypass the probe read `offline` (the probe name does not resolve), and `dhcp_renew` was `available`. Renew 200 in 3.0 s: `udhcpc: sending renew to server 10.66.0.1`, lease obtained again, no `wwan` down, no `wifi`, no ath11k error, route still via `phy1-sta0`, no guard left. On the home uplink while online: `not_applicable` and POST 409 `captive_renew_not_applicable`. Not run: the `wan`-variant negative check | DF §7 |
| #295 | Session cookie per scheme, release 0.15.0, curl parts (d) and (e), 2026-12-01 | Pass. HTTP login sets `tg_session` without `Secure`, HTTPS login sets `__Host-tg_session` with `Secure`. The HTTP token is refused as `tg_session` over HTTPS (401) and as `__Host-tg_session` over HTTP (401), and the AGH proxy on :3001 refuses it too (401). Each scheme's own session opens the AGH proxy (200). Browser (operator): sign-in over HTTPS, then HTTP, reload, and logout per scheme all worked. Not run on hardware: (f) and (g) (downgrade, root password removal); client tests cover the messages | ADR 0039 |
| #286 | 2.4 GHz client join, release 0.15.0, `default_radio1` ch 1 HE20 SAE-mixed, Linux laptop and the operator's phones, 2026-12-01 | No longer reproducible. Laptop: associated with `auth_alg=sae` in 6 s, DHCP lease, 5/5 pings at 4.6 ms, 144 Mbit/s MCS 15. Phones: `AP-STA-CONNECTED` with `auth_alg=sae` and `open`, both stayed associated over 3 min (172 Mbit/s HE-MCS 7, 52 Mbit/s MCS 5). No `did not acknowledge` | closed |
| #282 | Open and WPA3-only scan shapes, release 0.15.0, 2026-12-01 | Captured in `wifi-scan/security/`. Open: laptop AP, `"enabled": false`. WPA3-only: phone hotspot on both bands, `"wpa": [ 3 ], "authentication": [ "sae" ]`, which Travo labels `other` and Join refuses | wifi-scan/PROVENANCE.md |

Open `needs-hardware` issues: #199, #168, #131 (renew on a real portal), #97, #25 (portal detection and assist).
