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

# Helper: build a signed release fixture under $FIXTURE_ROOT/v<ver>/
# Args: <ver> <key_id> [tamper_install=0] [with_bundle=1]
make_release() {
  ver=$1
  key_id=$2
  tamper_install=${3:-0}
  with_bundle=${4:-1}
  rdir=$FIXTURE_ROOT/v$ver
  pdir=$tmp/build-$ver-$key_id-$tamper_install
  rm -rf "$rdir" "$pdir"
  mkdir -p "$rdir" "$pdir/root/usr/bin"

  printf '%s\n' "$ver" >"$pdir/VERSION"
  printf '%s\n' "$key_id" >"$pdir/minisign.pub"

  bundle_name="adguardhome-0.107.0-r1-aarch64_cortex-a53.apk"
  printf 'ADBd stand-in bundle %s\n' "$ver" >"$rdir/$bundle_name"
  bsum=$(sha256sum "$rdir/$bundle_name")
  bsum=${bsum%% *}

  if [ "$with_bundle" = 1 ]; then
    cat >"$pdir/root/usr/bin/travo" <<EOF
#!/bin/sh
if [ "\${1:-}" = "--adguard-bundle-pin" ]; then
  printf '%s  %s\n' "$bsum" "$bundle_name"
  exit 0
fi
exit 1
EOF
  else
    cat >"$pdir/root/usr/bin/travo" <<'EOF'
#!/bin/sh
exit 1
EOF
  fi
  chmod +x "$pdir/root/usr/bin/travo"

  cat >"$pdir/install.sh" <<'EOF'
#!/bin/sh
set -eu
: "${TEST_INSTALL_LOG:?}"
{
  echo "VERSION=$(cat "$(dirname "$0")/VERSION")"
  for a in "$@"; do
    printf 'ARG=%s\n' "$a"
    if [ "${prev:-}" = "--adguard-bundle" ]; then
      [ -f "$a" ] && echo "BUNDLE_EXISTS=1" || echo "BUNDLE_EXISTS=0"
    fi
    prev=$a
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

make_release 0.16.0 key1 0 1
make_release 0.15.0 key1 0 1
make_release 0.17.0 key2 0 1
make_release 0.18.0 key1 1 1
printf '{"tag_name":"v0.16.0"}\n' >"$FIXTURE_ROOT/latest.json"

STATE_DIR=$tmp/state
mkdir -p "$STATE_DIR"
export TRAVO_STATE_DIR="$STATE_DIR"
export TRAVO_RELEASE_BASE_URL=$BASE_URL

# Snapshot existing /tmp/travo-bootstrap.* dirs to verify zero leaks.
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

step "bootstrap: explicit --version and --with-adguard and -- separator"
log=$tmp/run2.log
TEST_INSTALL_LOG=$log sh packaging/bootstrap.sh --version v0.15.0 --with-adguard -- --force --keep-lan
grep -qx 'VERSION=0.15.0' "$log" || fail "expected version 0.15.0"
grep -qx 'ARG=--force' "$log" || fail "--force after -- not forwarded"
grep -qx 'ARG=--keep-lan' "$log" || fail "--keep-lan after -- not forwarded"
grep -qx 'ARG=--adguard-bundle' "$log" || fail "--adguard-bundle not passed"
grep -qx 'BUNDLE_EXISTS=1' "$log" || fail "downloaded adguard bundle was not present when install.sh ran"
[ "$(count_boot_tmp)" = "$before_tmp" ] || fail "bootstrap left temp dirs behind after --with-adguard"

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

echo "ok: bootstrap and install.sh offline tests passed"
