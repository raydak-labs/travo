#!/bin/sh
# Offline unit tests for packaging/bootstrap.sh and install.sh CLI validation (no Docker).
# Uses local fixtures served via a mock wget/uclient-fetch and a mock usign verifier.
# Run: mise run test:bootstrap
set -eu
cd "$(dirname "$0")/.."

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

step() {
  echo "==> $*"
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Provide sha256sum on macOS where only shasum exists.
mockbin=$tmp/bin
mkdir -p "$mockbin"
if ! command -v sha256sum >/dev/null 2>&1; then
  cat >"$mockbin/sha256sum" <<'EOF'
#!/bin/sh
exec shasum -a 256 "$@"
EOF
  chmod +x "$mockbin/sha256sum"
fi

# Mock wget: maps http://fixture.test/<path> to $FIXTURE_ROOT/<path>.
cat >"$mockbin/wget" <<'EOF'
#!/bin/sh
set -eu
out=
url=
while [ "$#" -gt 0 ]; do
  case "$1" in
    -q) ;;
    -O) shift; out=$1 ;;
    -O*) out=${1#-O} ;;
    *) url=$1 ;;
  esac
  shift
done
rel=${url#http://fixture.test/}
[ "$rel" != "$url" ] || { echo "mock wget: unexpected url $url" >&2; exit 1; }
src=$FIXTURE_ROOT/$rel
[ -f "$src" ] || exit 1
cp "$src" "$out"
EOF
chmod +x "$mockbin/wget"

# Mock usign: verifies that the signature file contains "VALID:<key-content>:<sha256(msg)>".
cat >"$mockbin/usign" <<'EOF'
#!/bin/sh
set -eu
key= msg= sig=
while [ "$#" -gt 0 ]; do
  case "$1" in
    -V|-q) ;;
    -p) shift; key=$1 ;;
    -m) shift; msg=$1 ;;
    -x) shift; sig=$1 ;;
    *) exit 1 ;;
  esac
  shift
done
[ -f "$key" ] && [ -f "$msg" ] && [ -f "$sig" ] || exit 1
kval=$(cat "$key")
msum=$(sha256sum "$msg")
msum=${msum%% *}
want="VALID:${kval}:${msum}"
got=$(cat "$sig")
[ "$got" = "$want" ]
EOF
chmod +x "$mockbin/usign"

export PATH="$mockbin:$PATH"
FIXTURE_ROOT=$tmp/fixtures
export FIXTURE_ROOT
BASE_URL=http://fixture.test

make_release() {
  ver=$1
  key_id=$2
  tamper_install=${3:-0}
  rdir=$FIXTURE_ROOT/v$ver
  pdir=$tmp/build-$ver-$key_id-$tamper_install
  rm -rf "$rdir" "$pdir"
  mkdir -p "$rdir" "$pdir/root/usr/bin"

  printf '%s\n' "$ver" >"$pdir/VERSION"
  printf '%s\n' "$key_id" >"$pdir/minisign.pub"

  cat >"$pdir/root/usr/bin/travo" <<'EOF'
#!/bin/sh
exit 1
EOF
  chmod +x "$pdir/root/usr/bin/travo"

  cat >"$pdir/install.sh" <<'EOF'
#!/bin/sh
set -eu
: "${TEST_INSTALL_LOG:?}"
{
  echo "VERSION=$(cat "$(dirname "$0")/VERSION")"
  for a in "$@"; do
    printf 'ARG=%s\n' "$a"
  done
} >"$TEST_INSTALL_LOG"
EOF
  chmod +x "$pdir/install.sh"

  (cd "$pdir" && sha256sum ./VERSION ./minisign.pub ./install.sh ./root/usr/bin/travo >checksums.txt)
  csum=$(sha256sum "$pdir/checksums.txt")
  csum=${csum%% *}
  printf 'VALID:%s:%s\n' "$key_id" "$csum" >"$rdir/checksums.txt.sig"

  if [ "$tamper_install" = 1 ]; then
    printf '\n# tampered\n' >>"$pdir/install.sh"
  fi

  (cd "$pdir" && tar -czf "$rdir/travo-$ver-aarch64.tar.gz" .)
}

make_release 0.16.0 key1 0
make_release 0.15.0 key1 0
make_release 0.17.0 key2 0
make_release 0.18.0 key1 1
printf '{"tag_name":"v0.16.0"}\n' >"$FIXTURE_ROOT/latest.json"

STATE_DIR=$tmp/state
mkdir -p "$STATE_DIR"
export TRAVO_STATE_DIR="$STATE_DIR"
export TRAVO_RELEASE_BASE_URL=$BASE_URL

count_boot_tmp() {
  find /tmp -maxdepth 1 -name 'travo-bootstrap.*' 2>/dev/null | wc -l | tr -d ' '
}
before_tmp=$(count_boot_tmp)

step "bootstrap: latest release, flag forwarding (with spaces) and cleanup"
log=$tmp/run1.log
TEST_INSTALL_LOG=$log sh packaging/bootstrap.sh --force --wifi --wifi-name "My Travel WiFi" --timezone Europe/Berlin --password
grep -qx 'VERSION=0.16.0' "$log" || fail "expected version 0.16.0: $(cat "$log")"
grep -qx 'ARG=--force' "$log" || fail "--force not forwarded"
grep -qx 'ARG=--wifi' "$log" || fail "--wifi not forwarded"
grep -qx 'ARG=My Travel WiFi' "$log" || fail "spaced --wifi-name not preserved: $(cat "$log")"
grep -qx 'ARG=--timezone' "$log" || fail "--timezone not forwarded"
grep -qx 'ARG=Europe/Berlin' "$log" || fail "timezone value not forwarded"
grep -qx 'ARG=--password' "$log" || fail "--password not forwarded"
[ "$(count_boot_tmp)" = "$before_tmp" ] || fail "bootstrap left temp dirs behind"

step "bootstrap: explicit --version and -- separator"
log=$tmp/run2.log
TEST_INSTALL_LOG=$log sh packaging/bootstrap.sh --version v0.15.0 -- --force --keep-lan
grep -qx 'VERSION=0.15.0' "$log" || fail "expected version 0.15.0"
grep -qx 'ARG=--force' "$log" || fail "--force after -- not forwarded"
grep -qx 'ARG=--keep-lan' "$log" || fail "--keep-lan after -- not forwarded"
[ "$(count_boot_tmp)" = "$before_tmp" ] || fail "bootstrap left temp dirs behind"

step "bootstrap: fails closed on wrong signature without running install.sh"
log=$tmp/run3.log
rm -f "$log"
printf 'VALID:wrong:0000\n' >"$FIXTURE_ROOT/v0.16.0/checksums.txt.sig.bak"
mv "$FIXTURE_ROOT/v0.16.0/checksums.txt.sig" "$FIXTURE_ROOT/v0.16.0/checksums.txt.sig.orig"
mv "$FIXTURE_ROOT/v0.16.0/checksums.txt.sig.bak" "$FIXTURE_ROOT/v0.16.0/checksums.txt.sig"
if TEST_INSTALL_LOG=$log sh packaging/bootstrap.sh --force --version 0.16.0 2>"$tmp/err3"; then
  fail "bad signature was not refused"
fi
mv "$FIXTURE_ROOT/v0.16.0/checksums.txt.sig.orig" "$FIXTURE_ROOT/v0.16.0/checksums.txt.sig"
[ ! -e "$log" ] || fail "install.sh ran despite bad signature"
grep -q 'signature check failed' "$tmp/err3" || fail "unexpected error: $(cat "$tmp/err3")"
[ "$(count_boot_tmp)" = "$before_tmp" ] || fail "bootstrap leaked temp dir on signature failure"

step "bootstrap: fails closed on tampered install.sh before executing it"
log=$tmp/run4.log
rm -f "$log"
if TEST_INSTALL_LOG=$log sh packaging/bootstrap.sh --force --version 0.18.0 2>"$tmp/err4"; then
  fail "tampered install.sh was not refused"
fi
[ ! -e "$log" ] || fail "tampered install.sh was executed"
grep -q 'checksum verification failed' "$tmp/err4" || fail "unexpected error: $(cat "$tmp/err4")"
[ "$(count_boot_tmp)" = "$before_tmp" ] || fail "bootstrap leaked temp dir on checksum failure"

step "bootstrap: fails closed on missing signature, --insecure bypasses"
log=$tmp/run5.log
rm -f "$log"
mv "$FIXTURE_ROOT/v0.16.0/checksums.txt.sig" "$FIXTURE_ROOT/v0.16.0/checksums.txt.sig.orig"
if TEST_INSTALL_LOG=$log sh packaging/bootstrap.sh --force --version 0.16.0 2>"$tmp/err5"; then
  fail "missing signature was not refused"
fi
[ ! -e "$log" ] || fail "install.sh ran despite missing signature"
TEST_INSTALL_LOG=$log sh packaging/bootstrap.sh --force --insecure --version 0.16.0 2>"$tmp/err5b"
grep -qx 'ARG=--insecure' "$log" || fail "--insecure was not forwarded to install.sh"
mv "$FIXTURE_ROOT/v0.16.0/checksums.txt.sig.orig" "$FIXTURE_ROOT/v0.16.0/checksums.txt.sig"

step "bootstrap: installed key mismatch refused without --rotate-key, allowed with it"
printf 'key1\n' >"$STATE_DIR/minisign.pub"
log=$tmp/run6.log
rm -f "$log"
if TEST_INSTALL_LOG=$log sh packaging/bootstrap.sh --force --version 0.17.0 2>"$tmp/err6"; then
  fail "different signing key was not refused"
fi
[ ! -e "$log" ] || fail "install.sh ran despite key mismatch"
grep -q 'differs from the installed key' "$tmp/err6" || fail "unexpected error: $(cat "$tmp/err6")"
TEST_INSTALL_LOG=$log sh packaging/bootstrap.sh --force --rotate-key --version 0.17.0
grep -qx 'VERSION=0.17.0' "$log" || fail "--rotate-key did not install v0.17.0"
grep -qx 'ARG=--rotate-key' "$log" || fail "--rotate-key not forwarded"
rm -f "$STATE_DIR/minisign.pub"

step "bootstrap: uclient-fetch fallback when wget is absent"
ucbin=$tmp/ucbin
mkdir -p "$ucbin"
cp "$mockbin/wget" "$ucbin/uclient-fetch"
cp "$mockbin/usign" "$ucbin/usign"
[ ! -e "$mockbin/sha256sum" ] || cp "$mockbin/sha256sum" "$ucbin/sha256sum"
# Minimal PATH without wget so bootstrap.sh falls back to uclient-fetch (gzip needed by GNU tar on Linux).
for tool in sh tar gzip sed head grep cp rm chmod mkdir cat cmp uname id tr wc find mktemp dirname; do
  p=$(command -v "$tool")
  ln -sf "$p" "$ucbin/$tool"
done
if command -v shasum >/dev/null 2>&1; then
  ln -sf "$(command -v shasum)" "$ucbin/shasum"
fi
if command -v sha256sum >/dev/null 2>&1 && [ ! -e "$ucbin/sha256sum" ]; then
  ln -sf "$(command -v sha256sum)" "$ucbin/sha256sum"
fi
log=$tmp/run7.log
PATH="$ucbin" TEST_INSTALL_LOG=$log sh packaging/bootstrap.sh --force --version 0.16.0
grep -qx 'VERSION=0.16.0' "$log" || fail "uclient-fetch fallback failed"

link_runtime() {
  dest=$1
  mkdir -p "$dest"
  for tool in sh tar gzip sed head grep cp rm chmod mkdir cat cmp uname id tr wc find mktemp dirname readlink; do
    p=$(command -v "$tool")
    ln -sf "$p" "$dest/$tool"
  done
  if command -v shasum >/dev/null 2>&1; then
    ln -sf "$(command -v shasum)" "$dest/shasum"
  fi
  if command -v sha256sum >/dev/null 2>&1 && [ ! -e "$dest/sha256sum" ]; then
    ln -sf "$(command -v sha256sum)" "$dest/sha256sum"
  fi
  [ ! -e "$mockbin/sha256sum" ] || cp "$mockbin/sha256sum" "$dest/sha256sum"
  cp "$mockbin/usign" "$dest/usign"
}

step "bootstrap: plain wget does not run curl"
plainbin=$tmp/plainbin
mkdir -p "$plainbin"
cat >"$plainbin/curl" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >>"$CURL_LOG"
echo "curl invoked" >&2
exit 1
EOF
chmod +x "$plainbin/curl"
CURL_LOG=$tmp/curl-plain.log
: >"$CURL_LOG"
export CURL_LOG
log=$tmp/run-plain.log
PATH="$plainbin:$PATH" TEST_INSTALL_LOG=$log sh packaging/bootstrap.sh --force --version 0.16.0
grep -qx 'VERSION=0.16.0' "$log" || fail "plain wget download failed"
[ ! -s "$CURL_LOG" ] || fail "curl ran for a wget that is not uclient-fetch: $(cat "$CURL_LOG")"

step "bootstrap: uclient-fetch wget uses curl for release downloads"
ubin=$tmp/ubin
link_runtime "$ubin"
cat >"$ubin/uclient-fetch" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >>"$UCLIENT_LOG"
echo "uclient-fetch started" >&2
exit 1
EOF
chmod +x "$ubin/uclient-fetch"
ln -s uclient-fetch "$ubin/wget"
cat >"$ubin/curl" <<'EOF'
#!/bin/sh
set -eu
printf '%s\n' "$*" >>"$CURL_LOG"
out=
url=
fail=0
location=0
while [ "$#" -gt 0 ]; do
  arg=$1
  shift
  case "$arg" in
    --fail) fail=1 ;;
    --location) location=1 ;;
    --silent|--show-error) ;;
    --output)
      [ "$#" -gt 0 ] || exit 1
      out=$1
      shift
      ;;
    --output=*) out=${arg#--output=} ;;
    --*) echo "curl mock: unknown option $arg" >&2; exit 1 ;;
    -*)
      flags=${arg#-}
      while [ -n "$flags" ]; do
        c=$(printf '%.1s' "$flags")
        flags=${flags#?}
        case "$c" in
          f) fail=1 ;;
          L) location=1 ;;
          s|S) ;;
          o)
            if [ -n "$flags" ]; then
              out=$flags
              flags=
            else
              [ "$#" -gt 0 ] || exit 1
              out=$1
              shift
            fi
            ;;
          *) echo "curl mock: unknown flag -$c" >&2; exit 1 ;;
        esac
      done
      ;;
    *) url=$arg ;;
  esac
done
[ "$fail" = 1 ] || { echo "curl mock: missing --fail" >&2; exit 1; }
[ "$location" = 1 ] || { echo "curl mock: missing --location" >&2; exit 1; }
[ -n "$out" ] || { echo "curl mock: missing output file" >&2; exit 1; }
rel=${url#http://fixture.test/}
[ "$rel" != "$url" ] || { echo "mock curl: unexpected url $url" >&2; exit 1; }
src=$FIXTURE_ROOT/$rel
[ -f "$src" ] || exit 1
cp "$src" "$out"
EOF
chmod +x "$ubin/curl"
UCLIENT_LOG=$tmp/uclient.log
CURL_LOG=$tmp/curl-uclient.log
: >"$UCLIENT_LOG"
: >"$CURL_LOG"
export UCLIENT_LOG CURL_LOG
log=$tmp/run-uclient-curl.log
PATH="$ubin" TEST_INSTALL_LOG=$log sh packaging/bootstrap.sh --force
grep -qx 'VERSION=0.16.0' "$log" || fail "curl download failed: $(cat "$log")"
[ ! -s "$UCLIENT_LOG" ] || fail "uclient-fetch was started: $(cat "$UCLIENT_LOG")"
[ "$(wc -l <"$CURL_LOG" | tr -d ' ')" -ge 3 ] || fail "curl did not perform the release downloads: $(cat "$CURL_LOG")"

step "bootstrap: failed curl prints its stderr and does not start uclient-fetch"
fbin=$tmp/failcurl
link_runtime "$fbin"
cp "$ubin/uclient-fetch" "$fbin/uclient-fetch"
ln -s uclient-fetch "$fbin/wget"
cat >"$fbin/curl" <<'EOF'
#!/bin/sh
echo "curl: (28) Operation timed out" >&2
exit 1
EOF
chmod +x "$fbin/curl"
UCLIENT_LOG=$tmp/uclient-fail.log
: >"$UCLIENT_LOG"
export UCLIENT_LOG
if PATH="$fbin" sh packaging/bootstrap.sh --force --version 0.16.0 2>"$tmp/err-curl"; then
  fail "failing curl was not refused"
fi
grep -q 'failed to download' "$tmp/err-curl" || fail "missing download error: $(cat "$tmp/err-curl")"
grep -q 'curl: (28) Operation timed out' "$tmp/err-curl" || fail "curl stderr missing: $(cat "$tmp/err-curl")"
[ ! -s "$UCLIENT_LOG" ] || fail "uclient-fetch started after curl failed: $(cat "$UCLIENT_LOG")"
[ "$(count_boot_tmp)" = "$before_tmp" ] || fail "bootstrap leaked temp dir on curl failure"

step "bootstrap: failed wget prints its stderr"
wbin=$tmp/failwget
mkdir -p "$wbin"
cat >"$wbin/wget" <<'EOF'
#!/bin/sh
echo "wget: fixture download failed" >&2
exit 1
EOF
chmod +x "$wbin/wget"
if PATH="$wbin:$PATH" sh packaging/bootstrap.sh --force --version 0.16.0 2>"$tmp/err-wget"; then
  fail "failing wget was not refused"
fi
grep -q 'failed to download' "$tmp/err-wget" || fail "missing download error: $(cat "$tmp/err-wget")"
grep -q 'wget: fixture download failed' "$tmp/err-wget" || fail "wget stderr missing: $(cat "$tmp/err-wget")"
[ "$(count_boot_tmp)" = "$before_tmp" ] || fail "bootstrap leaked temp dir on wget failure"

step "bootstrap: invalid --version rejected"
for bad_ver in '../evil' '1.0/2' '-1.0' 'notaversion'; do
  if sh packaging/bootstrap.sh --force --version "$bad_ver" 2>/dev/null; then
    fail "invalid version '$bad_ver' was not rejected"
  fi
done

step "install.sh: invalid --timezone and incompatible --uninstall flags exit 2"
for bad_tz in '' '-UTC' '../etc/passwd' 'Europe Berlin' '/UTC' 'UTC/' 'a;b'; do
  set +e
  sh packaging/install.sh --timezone "$bad_tz" 2>/dev/null
  rc=$?
  set -e
  [ "$rc" -eq 2 ] || fail "invalid --timezone '$bad_tz' exited $rc, want 2"
done
for bad_combo in "--uninstall --password" "--uninstall --timezone UTC"; do
  set +e
  # shellcheck disable=SC2086 # intentional word split for flag pair
  sh packaging/install.sh $bad_combo 2>/dev/null
  rc=$?
  set -e
  [ "$rc" -eq 2 ] || fail "'$bad_combo' exited $rc, want 2"
done

step "removed AdGuard bundle flags are unknown options"
log=$tmp/run-bundle.log
rm -f "$log"
set +e
TEST_INSTALL_LOG=$log sh packaging/bootstrap.sh --with-adguard 2>"$tmp/err-with-adguard"
rc=$?
set -e
[ "$rc" -eq 2 ] || fail "--with-adguard exited $rc, want 2"
grep -q 'usage: bootstrap.sh' "$tmp/err-with-adguard" || fail "unexpected --with-adguard error: $(cat "$tmp/err-with-adguard")"
[ ! -e "$log" ] || fail "--with-adguard ran install.sh"
[ "$(count_boot_tmp)" = "$before_tmp" ] || fail "--with-adguard left temp dirs behind"
set +e
sh packaging/install.sh --adguard-bundle /tmp/travo-bundle/adguardhome.apk 2>"$tmp/err-bundle"
rc=$?
set -e
[ "$rc" -eq 2 ] || fail "--adguard-bundle exited $rc, want 2"
grep -q 'usage: install.sh' "$tmp/err-bundle" || fail "unexpected --adguard-bundle error: $(cat "$tmp/err-bundle")"
if grep -q 'adguard-bundle' "$tmp/err-bundle"; then
  fail "--adguard-bundle is still in the usage"
fi

echo "ok: bootstrap and install.sh offline tests passed"
