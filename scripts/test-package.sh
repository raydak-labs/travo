#!/bin/sh
# Installs the release tarball into a booted OpenWrt container (procd as PID 1), then checks
# health, listeners, reboot survival and uninstall, plus the signature cases of docs/adr/0007.
# Signs with throwaway minisign keys only (never the release key). Needs Docker and minisign.
# Run: mise run test:package
set -eu
cd "$(dirname "$0")/.."

# shellcheck source=scripts/lib/openwrt-images.sh
. scripts/lib/openwrt-images.sh
IMAGE=$OPENWRT_ARM64_IMAGE
PLATFORM=linux/aarch64_generic
NAME=${CONTAINER_NAME:-travo-pkgtest-$$}
VERSION=${VERSION:-0.0.0-dev}
export VERSION

# shellcheck source=scripts/lib/openwrt-container.sh
. scripts/lib/openwrt-container.sh

# sign_to <secret key> <out>: legacy-format signature of dist/checksums.txt as the router's
# usign reads it (the first two lines of the minisign file).
sign_to() {
  minisign -S -l -s "$1" -m dist/checksums.txt -x "$tmp/full.minisig" >/dev/null
  head -n 2 "$tmp/full.minisig" >"$2"
}

# build_pkg <public key> <dir>: package with that key shipped, extracted into <dir>.
build_pkg() {
  PUBKEY=$1 mise run package
  mkdir "$2"
  tar -xzf "$tarball" -C "$2"
}

step "build the tarball"
tmp=$(mktemp -d)
trap 'cleanup; rm -rf "$tmp"' EXIT
tarball=dist/travo-$VERSION-aarch64.tar.gz
minisign -G -W -p "$tmp/k1.pub" -s "$tmp/k1.key" >/dev/null
minisign -G -W -p "$tmp/k2.pub" -s "$tmp/k2.key" >/dev/null
# A stand-in offline AdGuard bundle: only its hash matters to install.sh (docs/adr/0020).
printf 'ADBd stand-in bundle\n' >"$tmp/adguardhome-0.0-r0-test.apk"
ADGUARD_BUNDLE=$tmp/adguardhome-0.0-r0-test.apk build_pkg "$tmp/k1.pub" "$tmp/pkg"
[ -f "$tarball" ] || fail "$tarball missing"
cmp dist/checksums.txt "$tmp/pkg/checksums.txt" || fail "dist/checksums.txt differs from the one in the tarball"
cmp "$tmp/k1.pub" "$tmp/pkg/minisign.pub" || fail "tarball minisign.pub is not the key given to PUBKEY"
grep -q ' \./minisign.pub$' dist/checksums.txt || fail "minisign.pub not listed in checksums.txt"
# before copying the .sig into pkg: variants that share pkg's files
cp -R "$tmp/pkg" "$tmp/pkg-nosig"
sign_to "$tmp/k1.key" "$tmp/pkg/checksums.txt.sig"
cp -R "$tmp/pkg" "$tmp/pkg-tampered"
echo "0000000000000000000000000000000000000000000000000000000000000000  ./tampered" >>"$tmp/pkg-tampered/checksums.txt"
cp -R "$tmp/pkg" "$tmp/pkg-wrongsig"
sign_to "$tmp/k2.key" "$tmp/pkg-wrongsig/checksums.txt.sig"
# validly signed, plus a file under root/ that checksums.txt does not list
cp -R "$tmp/pkg" "$tmp/pkg-extra"
mkdir -p "$tmp/pkg-extra/root/etc/rc.d"
printf '#!/bin/sh\n' >"$tmp/pkg-extra/root/etc/rc.d/S00evil"
# validly signed, but the listed binary replaced by a symlink to an identical copy outside root/
cp -R "$tmp/pkg" "$tmp/pkg-link"
mv "$tmp/pkg-link/root/usr/bin/travo" "$tmp/pkg-link/binary-copy"
ln -s /tmp/tg-link/binary-copy "$tmp/pkg-link/root/usr/bin/travo"

step "tarball entries equal root/ plus the manifest"
(cd "$tmp/pkg" && find root -type f | sed 's|^root||' | LC_ALL=C sort) >"$tmp/on-disk.txt"
tar -tzf "$tarball" | grep -v '/$' | grep '^root/' | sed 's|^root||' | LC_ALL=C sort >"$tmp/listed.txt"
cmp "$tmp/on-disk.txt" "$tmp/listed.txt" || fail "tar listing differs from extracted files"
cmp "$tmp/listed.txt" "$tmp/pkg/manifest.txt" || fail "manifest.txt differs from the files under root/"
tar -tzf "$tarball" | LC_ALL=C sort >"$tmp/all.txt"
for f in install.sh port80.sh VERSION manifest.txt checksums.txt minisign.pub; do
  grep -qx "$f" "$tmp/all.txt" || fail "$f missing from the tarball"
done
echo "ok: $(wc -l <"$tmp/pkg/manifest.txt" | tr -d ' ') manifest paths"

step "boot the container"
docker rm -f "$NAME" >/dev/null 2>&1 || true
docker run -d --name "$NAME" --platform "$PLATFORM" "$IMAGE" /sbin/init >/dev/null
wait_boot
for d in tg:pkg tg-nosig:pkg-nosig tg-tampered:pkg-tampered tg-wrongsig:pkg-wrongsig tg-extra:pkg-extra tg-link:pkg-link; do
  dx "mkdir -p /tmp/${d%%:*}"
  docker cp "$tmp/${d##*:}/." "$NAME:/tmp/${d%%:*}/"
done

step "verify the release package through the updater adapter"
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go test -tags integration -c -o "$tmp/stage.test" ./internal/updatestage
dx 'mkdir /tmp/stage-fixture'
docker cp "$tmp/stage.test" "$NAME:/tmp/stage.test"
docker cp "$tarball" "$NAME:/tmp/stage-fixture/release.tar.gz"
for f in checksums.txt checksums.txt.sig minisign.pub; do
  docker cp "$tmp/pkg/$f" "$NAME:/tmp/stage-fixture/$f"
done
docker cp "$tmp/pkg-wrongsig/checksums.txt.sig" "$NAME:/tmp/stage-fixture/bad.sig"
docker exec -e TRAVO_STAGE_PACKAGE_FIXTURE=/tmp/stage-fixture -e TRAVO_STAGE_PACKAGE_VERSION="$VERSION" \
  "$NAME" /tmp/stage.test -test.run '^TestRealReleasePackage$' -test.v

# Self-update runs the INSTALLED release's stager on the new tarball (#287, docs/adr/0032).
step "the previous release's stager accepts this package"
prev=$(git ls-remote --tags origin 'v*' | sed -n 's|.*refs/tags/\(v[0-9][0-9.]*\)$|\1|p' | sort -V | tail -n 1)
[ -n "$prev" ] || fail "no previous release tag on origin"
# Tags before v0.11.0 are the old Travo code, which never self-updates into this one.
if [ "$(printf '%s\n' "$prev" v0.11.0 | sort -V | head -n 1)" != v0.11.0 ]; then
  echo "skip: $prev predates the rewrite (v0.11.0)"
else
  git rev-parse -q --verify "refs/tags/$prev" >/dev/null || git fetch -q --depth=1 origin tag "$prev"
  mkdir "$tmp/prev"
  git archive "$prev" | tar -x -C "$tmp/prev"
  (cd "$tmp/prev" && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go test -tags integration -c -o "$tmp/stage-prev.test" ./internal/updatestage)
  docker cp "$tmp/stage-prev.test" "$NAME:/tmp/stage-prev.test"
  stage_prev() {
    docker exec -e TRAVO_STAGE_PACKAGE_FIXTURE=/tmp/stage-fixture -e TRAVO_STAGE_PACKAGE_VERSION="$VERSION" \
      "$NAME" /tmp/stage-prev.test -test.run '^TestRealReleasePackage$' -test.v
  }
  # Known one-time breaks, by previous release, with their ADR: that release's stager refuses this
  # package by design and its installs re-run install.sh once. Drop an entry once the previous
  # release no longer matches it, so later releases are checked normally again.
  known_break=
  case "$prev" in
    v0.15.*) known_break=0042 ;;
  esac
  if [ -n "$known_break" ]; then
    if stage_prev >/dev/null 2>&1; then
      fail "$prev stages this package, but ADR $known_break lists it as a known break: drop the entry"
    fi
    echo "ok: $prev refuses this package, the one-time break of ADR $known_break (re-run install.sh)"
  else
    stage_prev || fail "$prev cannot stage this package: self-update from $prev would break"
    echo "ok: $prev stages it"
  fi
  dx 'rm /tmp/stage-prev.test'
fi
dx 'rm -r /tmp/stage-fixture /tmp/stage.test'

step "refusals before the real install"
dx 'cp /etc/openwrt_release /tmp/openwrt_release.real'
out=$(dx "sed -i \"s/^DISTRIB_RELEASE=.*/DISTRIB_RELEASE='24.10.8'/\" /etc/openwrt_release; sh /tmp/tg/install.sh 2>&1; echo rc=\$?")
dx 'cp /tmp/openwrt_release.real /etc/openwrt_release'
echo "$out" | grep -qx 'rc=1' || fail "old release not refused with exit 1: $out"
echo "$out" | grep -q '24.10.8' || fail "refusal does not name the release: $out"
echo "ok: 24.10.8 refused: $(echo "$out" | head -n 1)"
out=$(docker exec -u 65534 "$NAME" sh -c 'sh /tmp/tg/install.sh 2>&1; echo rc=$?')
echo "$out" | grep -qx 'rc=1' || fail "non-root install not refused with exit 1: $out"
echo "$out" | grep -q 'root' || fail "non-root refusal has no reason: $out"
echo "ok: non-root refused: $(echo "$out" | head -n 1)"
for bad_host in -bad bad- bad.host ''; do
  out=$(dx "sh /tmp/tg/install.sh --hostname '$bad_host' 2>&1; echo rc=\$?")
  echo "$out" | grep -qx 'rc=2' || fail "invalid --hostname '$bad_host' not refused with exit 2: $out"
done
out=$(dx 'sh /tmp/tg/install.sh --uninstall --keep-hostname 2>&1; echo rc=$?')
echo "$out" | grep -qx 'rc=2' || fail "--uninstall --keep-hostname not refused with exit 2: $out"
for bad_tz in -UTC ../etc/passwd /UTC UTC/ 'Europe Berlin'; do
  out=$(dx "sh /tmp/tg/install.sh --timezone '$bad_tz' 2>&1; echo rc=\$?")
  echo "$out" | grep -qx 'rc=2' || fail "invalid --timezone '$bad_tz' not refused with exit 2: $out"
done
for bad_combo in "--uninstall --password" "--uninstall --timezone UTC"; do
  out=$(dx "sh /tmp/tg/install.sh $bad_combo 2>&1; echo rc=\$?")
  echo "$out" | grep -qx 'rc=2' || fail "'$bad_combo' not refused with exit 2: $out"
done
out=$(docker exec -e TRAVO_ROOT_PASSWORD="short77" "$NAME" sh -c 'sh /tmp/tg/install.sh 2>&1; echo rc=$?')
echo "$out" | grep -qx 'rc=1' || fail "short TRAVO_ROOT_PASSWORD not refused with exit 1: $out"
echo "$out" | grep -q '8 to 128' || fail "short password refusal has no length message: $out"
out=$(dx 'sh /tmp/tg/install.sh --timezone Mars/Olympus 2>&1; echo rc=$?')
echo "$out" | grep -qx 'rc=1' || fail "unknown --timezone Mars/Olympus not refused with exit 1: $out"
echo "$out" | grep -q 'unknown time zone' || fail "unknown timezone refusal has no reason: $out"
echo "ok: invalid hostname, timezone and short root password flags refused"
dx '[ ! -e /usr/bin/travo ]' || fail "a refused install left files behind"

# Signature cases 1 and 2 (3 is the install below). Each runs install.sh and prints rc=<exit code>.
step "signature: no .sig refuses"
out=$(dx 'sh /tmp/tg-nosig/install.sh 2>&1; echo rc=$?')
echo "$out" | grep -qx 'rc=1' || fail "install without .sig not refused with exit 1: $out"
echo "$out" | grep -q -e '--insecure' || fail "refusal does not mention --insecure: $out"
dx '[ ! -e /usr/bin/travo ]' || fail "a refused install left files behind"
echo "ok: refused: $(echo "$out" | head -n 1)"

step "signature: --insecure installs without writing the key"
dx 'sh /tmp/tg-nosig/install.sh --insecure --keep-lan --keep-hostname'
# shellcheck disable=SC2016 # expands in the container
dx '[ "$(uci -q get network.lan.ipaddr)" = 192.168.1.1/24 ]' || fail "--keep-lan changed the LAN address"
# shellcheck disable=SC2016 # expands in the container
dx '[ "$(uci -q get system.@system[0].hostname)" = OpenWrt ]' || fail "--keep-hostname changed the hostname"
dx '[ -x /usr/bin/travo ]' || fail "--insecure install did not install"
dx '[ ! -e /etc/travo/minisign.pub ]' || fail "--insecure install wrote the trusted key"
dx 'sh /tmp/tg-nosig/install.sh --uninstall --purge'
dx '[ ! -e /usr/bin/travo ] && [ ! -e /etc/travo ]' || fail "uninstall/purge left files"
echo "ok: --insecure installed, no key written, --keep-hostname kept OpenWrt"

step "install"
listeners >"$tmp/listeners-before.txt"
# OpenWrt's factory WiFi (testdata/device/axt1800-25.12.6/factory-default/uci-show-wireless.txt);
# the container has no radios, so only the staged UCI is checked, not a live AP.
# shellcheck disable=SC2016 # expands in the container
dx 'for r in 0:5g 1:2g; do printf "config wifi-device radio%s\n\toption band %s\n\nconfig wifi-iface default_radio%s\n\toption device radio%s\n\toption network lan\n\toption mode ap\n\toption ssid OpenWrt\n\toption encryption none\n\toption disabled 1\n\n" "${r%:*}" "${r#*:}" "${r%:*}" "${r%:*}"; done > /etc/config/wireless'
[ "$(dx 'uci -q get network.lan.ipaddr')" = 192.168.1.1/24 ] || fail "container LAN is not the factory address"
[ "$(dx 'uci -q get system.@system[0].hostname')" = OpenWrt ] || fail "container hostname is not the factory default"
docker exec -e TRAVO_WIFI_PASSWORD="it's a test" "$NAME" sh /tmp/tg/install.sh
[ "$(dx 'uci -q get network.lan.ipaddr')" = 192.168.50.1/24 ] || fail "first install did not move the LAN to 192.168.50.1/24"
[ "$(dx 'uci -q get system.@system[0].hostname')" = travo ] || fail "first install did not set the hostname to travo"
for r in 0 1; do
  [ "$(dx "uci -q get wireless.default_radio$r.ssid") $(dx "uci -q get wireless.default_radio$r.encryption") $(dx "uci -q get wireless.default_radio$r.disabled")" = "Travo sae-mixed 0" ] ||
    fail "first install did not set up default_radio$r"
  [ "$(dx "uci -q get wireless.default_radio$r.key")" = "it's a test" ] || fail "WiFi key of default_radio$r differs"
done
dx 'uci changes' | grep -q . && fail "first install left uncommitted UCI changes"
echo "ok: first install moved the LAN to 192.168.50.1/24, set hostname to travo and set up WiFi Travo on both radios"
# The detached reload restarts travo once (new certificate for the new address); wait for it.
pid=$(dx 'pidof travo')
attempts=0
while [ "$(dx 'pidof travo' || true)" = "$pid" ]; do
  attempts=$((attempts + 1))
  [ "$attempts" -le 60 ] || fail "travo was not restarted after the network reload"
  sleep 1
done
wait_health "after install" 80
dx 'cat /etc/travo/minisign.pub' | cmp - "$tmp/k1.pub" || fail "signed install did not store the tarball key"
echo "ok: signed install stored the key"
listeners >"$tmp/listeners-after.txt"
while IFS= read -r l; do
  case "$l" in *:80|*:443) continue ;; esac
  grep -qxF "$l" "$tmp/listeners-after.txt" || fail "listener $l disappeared after install"
done <"$tmp/listeners-before.txt"
grep -q ':80$' "$tmp/listeners-after.txt" || fail "nothing listens on :80"
grep -q ':8080$' "$tmp/listeners-after.txt" || fail "nothing listens on :8080"
echo "ok: LuCI moved and the other pre-install listeners are still present"
[ "$(dx 'uci -q get travo.main.listen_tls')" = :443 ] || fail "install did not enable HTTPS on :443"
attempts=0
until dx 'wget --no-check-certificate -T 2 -qO- https://127.0.0.1/api/health' 2>/dev/null | grep -q '"status"'; do
  attempts=$((attempts + 1))
  [ "$attempts" -lt 15 ] || fail "no HTTPS health answer on :443"
  sleep 1
done
dx '[ -s /etc/travo/tls/cert.pem ] && ls -l /etc/travo/tls/key.pem | grep -q "^-rw-------"' ||
  fail "self-signed certificate not stored with a private key file"
echo "ok: HTTPS answers on :443 with the generated certificate"
dx '[ -L /etc/rc.d/S99travo ] && [ -L /etc/rc.d/K10travo ]' || fail "boot links missing"
dx '[ ! -e /etc/uci-defaults/90-travo ]' || fail "uci-defaults script not consumed"
# BusyBox tr has no [:upper:] class: it once turned OpenWrt into wenrt.lan
# shellcheck disable=SC2018,SC2019 # same ASCII-only mapping as the script under test
want=$(dx 'uci -q get system.@system[0].hostname' | tr 'A-Z' 'a-z').lan
got=$(dx 'uci -q get travo.main.host_allow')
[ "$got" = "$want" ] || fail "host_allow is '$got', want '$want'"
dx 'sysupgrade -l 2>/dev/null' | grep -q travo || fail "sysupgrade -l lists no travo path"

step "offline AdGuard bundle: a foreign file is refused, the pinned one is staged in RAM"
docker cp "$tmp/adguardhome-0.0-r0-test.apk" "$NAME:/tmp/agh-good.apk"
dx 'printf "other\n" >/tmp/agh-bad.apk'
out=$(dx 'sh /tmp/tg/install.sh --adguard-bundle /tmp/agh-bad.apk 2>&1; echo rc=$?')
echo "$out" | grep -qx 'rc=1' || fail "foreign bundle not refused: $out"
echo "$out" | grep -q 'does not match this release' || fail "refusal does not name the mismatch: $out"
dx '[ ! -e /tmp/travo-bundle/adguardhome.apk ]' || fail "a refused bundle was staged"
dx 'sh /tmp/tg/install.sh --adguard-bundle /tmp/agh-good.apk'
dx 'cmp /tmp/agh-good.apk /tmp/travo-bundle/adguardhome.apk' || fail "pinned bundle not staged"
dx 'ls -ld /tmp/travo-bundle' | grep -q '^drwx------' || fail "bundle dir is not root-only"
echo "ok: bundle pin enforced by install.sh"

step "reinstall drops UI files the release does not list, keeps the rest"
dx 'mkdir -p /www/travo/app/immutable/chunks /www/travo/app/immutable/stale
touch /www/travo/old-AbCd1234.js /www/travo/..old.js /www/travo/app/immutable/chunks/Old12345.js \
  /www/travo/app/immutable/stale/Old12345.js /www/luci-stale-check'
dx 'sh /tmp/tg/install.sh'
dx '[ ! -e /www/travo/old-AbCd1234.js ] && [ ! -e /www/travo/..old.js ]' || fail "stale UI asset survived a reinstall"
dx '[ ! -e /www/travo/app/immutable/chunks/Old12345.js ]' || fail "stale nested UI asset survived a reinstall"
dx '[ ! -e /www/travo/app/immutable/stale ]' || fail "an emptied UI folder survived a reinstall"
dx '[ -e /www/luci-stale-check ]' || fail "a file outside the UI directory was removed"
dx 'rm -f /www/luci-stale-check'
on_disk=$(dx 'find /www/travo ! -type d | wc -l')
listed=$(dx 'grep -c "^/www/travo/" /etc/travo/manifest.txt')
[ "$on_disk" = "$listed" ] || fail "UI directory has $on_disk files, manifest lists $listed"
echo "ok: UI directory equals the manifest"

step "restart the container (boot link)"
docker restart "$NAME" >/dev/null
wait_boot
wait_health "after reboot" 80

# Signature case 4: the installed key (k1) is trusted; a tarball with another key needs --rotate-key.
step "signature: key rotation"
build_pkg "$tmp/k2.pub" "$tmp/pkg2"
sign_to "$tmp/k2.key" "$tmp/pkg2/checksums.txt.sig"
dx 'mkdir -p /tmp/tg2'
docker cp "$tmp/pkg2/." "$NAME:/tmp/tg2/"
out=$(dx 'sh /tmp/tg2/install.sh 2>&1; echo rc=$?')
echo "$out" | grep -qx 'rc=1' || fail "different key not refused with exit 1: $out"
echo "$out" | grep -q 'differs from the installed key' || fail "refusal does not say the key differs: $out"
dx 'cat /etc/travo/minisign.pub' | cmp - "$tmp/k1.pub" || fail "refused rotation changed the installed key"
dx 'sh /tmp/tg2/install.sh --rotate-key'
dx 'cat /etc/travo/minisign.pub' | cmp - "$tmp/k2.pub" || fail "--rotate-key did not store the new key"
wait_health "after key rotation" 80
echo "ok: different key refused, --rotate-key stored it"

step "uninstall keeps config and ignores foreign manifest paths"
# A tampered manifest must not reach files the package does not own.
dx 'printf "%s\n" /etc/config/network /etc /www/travo/../../etc/config/firewall >> /etc/travo/manifest.txt'
dx 'sh /tmp/tg/install.sh --uninstall'
dx '[ -f /etc/config/network ] && [ -f /etc/config/firewall ] && [ -d /etc ]' || fail "uninstall followed a foreign manifest path"
while IFS= read -r p; do
  # the manifest copy lives under /etc/travo/ and is not in the manifest
  dx "[ ! -e '$p' ]" || fail "$p still exists after uninstall"
done <"$tmp/pkg/manifest.txt"
dx '[ ! -e /etc/rc.d/S99travo ] && [ ! -e /etc/rc.d/K10travo ]' || fail "boot links remain"
dx '[ -e /etc/config/travo ]' || fail "uninstall removed /etc/config/travo"
dx '[ ! -e /www/travo ]' || fail "/www/travo remains"
echo "ok: uninstalled, config kept"

step "uninstall --purge"
dx 'sh /tmp/tg/install.sh --uninstall --purge'
dx '[ ! -e /etc/config/travo ] && [ ! -e /etc/travo ]' || fail "purge left config or state"
echo "ok: purge removed config and state"

# Signature cases 5 and 6 run on the clean container left by the purge: the tarball key is used.
step "signature: .sig from another key refuses"
out=$(dx 'sh /tmp/tg-wrongsig/install.sh 2>&1; echo rc=$?')
echo "$out" | grep -qx 'rc=1' || fail "wrong-key .sig not refused with exit 1: $out"
echo "$out" | grep -q 'signature check failed' || fail "refusal is not 'signature check failed': $out"
dx '[ ! -e /usr/bin/travo ]' || fail "a refused install left files behind"
echo "ok: refused: $(echo "$out" | head -n 1)"

step "signature: tampered checksums.txt refuses"
out=$(dx 'sh /tmp/tg-tampered/install.sh 2>&1; echo rc=$?')
echo "$out" | grep -qx 'rc=1' || fail "tampered checksums.txt not refused with exit 1: $out"
echo "$out" | grep -q 'signature check failed' || fail "refusal is not 'signature check failed': $out"
dx '[ ! -e /usr/bin/travo ] && [ ! -e /etc/travo ]' || fail "a refused install left files behind"
echo "ok: refused: $(echo "$out" | head -n 1)"

step "signature: unlisted file under root/ refuses"
out=$(dx 'sh /tmp/tg-extra/install.sh 2>&1; echo rc=$?')
echo "$out" | grep -qx 'rc=1' || fail "unlisted file not refused with exit 1: $out"
echo "$out" | grep -q 'not all listed' || fail "refusal does not name the unlisted files: $out"
dx '[ ! -e /etc/rc.d/S00evil ] && [ ! -e /usr/bin/travo ]' || fail "a refused install left files behind"
echo "ok: refused: $(echo "$out" | head -n 1)"

step "signature: symlink under root/ refuses"
out=$(dx 'sh /tmp/tg-link/install.sh 2>&1; echo rc=$?')
echo "$out" | grep -qx 'rc=1' || fail "symlink not refused with exit 1: $out"
echo "$out" | grep -q 'other than regular files' || fail "refusal does not name the symlink: $out"
dx '[ ! -e /usr/bin/travo ]' || fail "a refused install left files behind"
echo "ok: refused: $(echo "$out" | head -n 1)"

step "hostname: custom hostname preserved and --hostname overrides factory"
dx 'uci set system.@system[0].hostname=my-router && uci commit system'
dx 'sh /tmp/tg/install.sh --keep-lan'
[ "$(dx 'uci -q get system.@system[0].hostname')" = my-router ] || fail "first install overwrote custom hostname"
[ "$(dx 'uci -q get travo.main.host_allow')" = my-router.lan ] || fail "host_allow did not match custom hostname"
dx 'uci changes' | grep -q . && fail "custom hostname install left uncommitted UCI changes"
dx 'sh /tmp/tg/install.sh --uninstall --purge'
dx 'uci set system.@system[0].hostname=OpenWrt && uci commit system'
out=$(dx 'sh /tmp/tg/install.sh --keep-lan --hostname TravelBox')
echo "$out" | grep -q 'Hostname: TravelBox\.' || fail "install summary did not report the new hostname: $out"
[ "$(dx 'uci -q get system.@system[0].hostname')" = TravelBox ] || fail "--hostname did not set TravelBox"
[ "$(dx 'uci -q get travo.main.host_allow')" = travelbox.lan ] || fail "host_allow did not update to travelbox.lan"
dx 'uci changes' | grep -q . && fail "--hostname install left uncommitted UCI changes"
wait_health "after hostname-only first install" 80
dx 'sh /tmp/tg/install.sh --uninstall --purge'
echo "ok: custom hostname preserved and --hostname applied without dropping SSH"

step "root password and timezone setup"
out=$(docker exec -e TRAVO_ROOT_PASSWORD="TestPassword123!" "$NAME" sh /tmp/tg/install.sh --keep-lan --keep-hostname --timezone Europe/Berlin)
echo "$out" | grep -q 'Root password updated\.' || fail "install summary did not report root password update: $out"
echo "$out" | grep -q 'Timezone: Europe/Berlin\.' || fail "install summary did not report timezone: $out"
[ "$(dx 'uci -q get system.@system[0].zonename')" = Europe/Berlin ] || fail "--timezone did not set zonename"
[ "$(dx 'uci -q get system.@system[0].timezone')" = "CET-1CEST,M3.5.0,M10.5.0/3" ] || fail "--timezone did not set POSIX timezone"
dx 'uci changes' | grep -q . && fail "--timezone install left uncommitted UCI changes"
# shellcheck disable=SC2016 # expands in the container
dx '[ -n "$(awk -F: '\''$1=="root"{print $2}'\'' /etc/shadow)" ]' || fail "root password hash not written to /etc/shadow"
dx 'ubus call session login '\''{"username":"root","password":"TestPassword123!","timeout":1}'\'' >/dev/null' || fail "rpcd login failed with password set by install.sh"
dx 'sh /tmp/tg/install.sh --timezone UTC'
[ "$(dx 'uci -q get system.@system[0].zonename')" = UTC ] || fail "reinstall --timezone UTC did not update zonename"
[ "$(dx 'uci -q get system.@system[0].timezone')" = GMT0 ] || fail "reinstall --timezone UTC did not update POSIX timezone"
dx 'ubus call session login '\''{"username":"root","password":"TestPassword123!","timeout":1}'\'' >/dev/null' || fail "reinstall without --password altered root password"
dx 'sh /tmp/tg/install.sh --uninstall --purge'
echo "ok: root password and timezone applied and verified via rpcd"

step "attendedsysupgrade: enabled on first install, preserved on reinstall, skipped when absent"
dx 'rm -f /etc/config/attendedsysupgrade'
dx 'sh /tmp/tg/install.sh --keep-lan --keep-hostname'
dx '[ ! -e /etc/config/attendedsysupgrade ]' || fail "install created /etc/config/attendedsysupgrade when absent"
dx 'uci changes' | grep -q . && fail "install without attendedsysupgrade left uncommitted UCI changes"
dx 'sh /tmp/tg/install.sh --uninstall --purge'
dx 'printf "config server '\''server'\''\n\toption url '\''https://sysupgrade.openwrt.org'\''\n\nconfig client '\''client'\''\n\toption upgrade_packages '\''1'\''\n" > /etc/config/attendedsysupgrade'
out=$(dx 'sh /tmp/tg/install.sh --keep-lan --keep-hostname')
echo "$out" | grep -q 'OpenWrt updates: automatic check on LuCI login enabled' ||
  fail "install did not log attendedsysupgrade enablement: $out"
[ "$(dx 'uci -q get attendedsysupgrade.client.login_check_for_upgrades')" = 1 ] ||
  fail "first install did not enable attendedsysupgrade.client.login_check_for_upgrades"
dx 'uci changes' | grep -q . && fail "attendedsysupgrade first install left uncommitted UCI changes"
dx 'uci set attendedsysupgrade.client.login_check_for_upgrades=0 && uci commit attendedsysupgrade'
dx 'sh /tmp/tg/install.sh --keep-lan --keep-hostname'
[ "$(dx 'uci -q get attendedsysupgrade.client.login_check_for_upgrades')" = 0 ] ||
  fail "reinstall overwrote attendedsysupgrade.client.login_check_for_upgrades=0"
dx 'uci changes' | grep -q . && fail "reinstall after disabling attendedsysupgrade left uncommitted UCI changes"
dx 'sh /tmp/tg/install.sh --uninstall --purge'
dx 'rm -f /etc/config/attendedsysupgrade'
echo "ok: attendedsysupgrade enabled on first install, kept at 0 on reinstall, skipped when absent"

step "package test passed"
