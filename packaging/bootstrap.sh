#!/bin/sh
# Downloads, verifies and installs travo directly on an online OpenWrt router.
# Usage:
#   wget -qO- https://raw.githubusercontent.com/raydak-labs/travo/main/packaging/bootstrap.sh | sh
#   wget -qO /tmp/bootstrap.sh https://raw.githubusercontent.com/raydak-labs/travo/main/packaging/bootstrap.sh && \
#     sh /tmp/bootstrap.sh [--version vX.Y.Z] [--with-adguard] [-- <install.sh flags...>]
#
# Flags handled by bootstrap.sh:
#   --version TAG    install a specific release tag (default: latest GitHub release)
#   --with-adguard   also download the release's offline AdGuard Home bundle and pass --adguard-bundle
#   --help, -h       show this usage message
# All other flags (including --force, --insecure, --rotate-key, --wifi, --password, --timezone, ...)
# are forwarded verbatim to install.sh.
#
# Test hooks:
#   TRAVO_REPO             GitHub OWNER/REPO (default: raydak-labs/travo)
#   TRAVO_RELEASE_BASE_URL local/mirror base URL serving <tag>/<asset> and latest.json
#   TRAVO_RELEASE_API_URL  override the latest-release JSON endpoint
#   TRAVO_STATE_DIR        override /etc/travo for installed minisign.pub lookup
set -eu

REPO=${TRAVO_REPO:-raydak-labs/travo}
STATE_DIR=${TRAVO_STATE_DIR:-/etc/travo}

die() {
  echo "bootstrap.sh: $*" >&2
  exit 1
}

usage() {
  cat >&2 <<'EOF'
usage: bootstrap.sh [--version TAG] [--with-adguard] [-- <install.sh flags...>]
  --version TAG   release tag to install (e.g. v0.16.0; default: latest release)
  --with-adguard  download the release's offline AdGuard Home bundle too
  --help, -h      show this help
Any other options are forwarded to install.sh (e.g. --wifi, --password, --timezone TZ, --lan CIDR).
EOF
}

valid_version() {
  [ -n "$1" ] || return 1
  case "$1" in
    -*|*..*|*/*|*[!A-Za-z0-9._-]*) return 1 ;;
    [0-9]*) return 0 ;;
    *) return 1 ;;
  esac
}

detect_downloader() {
  if command -v wget >/dev/null 2>&1; then
    downloader=wget
  elif command -v uclient-fetch >/dev/null 2>&1; then
    downloader=uclient-fetch
  else
    die "neither wget nor uclient-fetch found"
  fi
}

fetch() {
  url=$1
  out=$2
  if [ "$downloader" = wget ]; then
    wget -q -O "$out" "$url"
  else
    uclient-fetch -q -O "$out" "$url"
  fi
}

check_prereqs() {
  detect_downloader
  command -v tar >/dev/null 2>&1 || die "tar not found"
  command -v sha256sum >/dev/null 2>&1 || die "sha256sum not found"
  if [ "$insecure" = 0 ]; then
    command -v usign >/dev/null 2>&1 || die "usign not found (needed to verify release signatures)"
  fi
  if [ "$force" = 0 ]; then
    arch=$(uname -m)
    [ "$arch" = aarch64 ] || die "architecture $arch is not supported, need aarch64 (use --force)"
  fi
}

resolve_latest_tag() {
  if [ -n "${TRAVO_RELEASE_API_URL:-}" ]; then
    api_url=$TRAVO_RELEASE_API_URL
  elif [ -n "${TRAVO_RELEASE_BASE_URL:-}" ]; then
    api_url="${TRAVO_RELEASE_BASE_URL%/}/latest.json"
  else
    api_url="https://api.github.com/repos/$REPO/releases/latest"
  fi
  fetch "$api_url" "$tmpdir/latest.json" || die "could not fetch latest release info from $api_url"
  tag=$(sed -n 's/.*"tag_name"[ 	]*:[ 	]*"\([^"]*\)".*/\1/p' "$tmpdir/latest.json" | head -n 1)
  [ -n "$tag" ] || die "could not read tag_name from $api_url"
  version=${tag#v}
  valid_version "$version" || die "invalid release tag '$tag' from $api_url"
  tag="v$version"
}

verify_package() {
  pkg=$1
  [ -f "$pkg/install.sh" ] && [ ! -L "$pkg/install.sh" ] || die "install.sh missing or not a regular file"
  [ -f "$pkg/checksums.txt" ] && [ ! -L "$pkg/checksums.txt" ] || die "checksums.txt missing"
  if [ "$insecure" = 1 ]; then
    return 0
  fi
  [ -f "$pkg/checksums.txt.sig" ] || die "checksums.txt.sig missing (refusing unsigned install)"
  key=$pkg/minisign.pub
  installed=$STATE_DIR/minisign.pub
  if [ -f "$installed" ]; then
    key=$installed
    if [ -f "$pkg/minisign.pub" ] && ! cmp -s "$installed" "$pkg/minisign.pub"; then
      [ "$rotate" = 1 ] || die "tarball key differs from the installed key; re-run with --rotate-key if this rotation is intended"
      key=$pkg/minisign.pub
    fi
  fi
  [ -f "$key" ] || die "minisign.pub missing (refusing unsigned install)"
  usign -V -q -p "$key" -m "$pkg/checksums.txt" -x "$pkg/checksums.txt.sig" || die "signature check failed"
  grep -qE '^[0-9a-f]{64}  \./install\.sh$' "$pkg/checksums.txt" || die "install.sh checksum missing"
  (cd "$pkg" && sha256sum -c checksums.txt >/dev/null) || die "checksum verification failed"
}

version=
tag=
with_adguard=0
force=0
insecure=0
rotate=0
after_ddash=0

# Parse bootstrap flags while preserving all forwarded install.sh arguments verbatim in "$@".
n=$#
while [ "$n" -gt 0 ]; do
  arg=$1
  shift
  n=$((n - 1))
  if [ "$after_ddash" = 1 ]; then
    case "$arg" in
      --force) force=1 ;;
      --insecure) insecure=1 ;;
      --rotate-key) rotate=1 ;;
    esac
    set -- "$@" "$arg"
    continue
  fi
  case "$arg" in
    -h|--help)
      usage
      exit 0
      ;;
    --version)
      [ "$n" -gt 0 ] || { usage; exit 2; }
      raw=$1
      shift
      n=$((n - 1))
      version=${raw#v}
      valid_version "$version" || die "invalid version '$raw'"
      tag="v$version"
      ;;
    --with-adguard)
      with_adguard=1
      ;;
    --)
      after_ddash=1
      ;;
    --force)
      force=1
      set -- "$@" "$arg"
      ;;
    --insecure)
      insecure=1
      set -- "$@" "$arg"
      ;;
    --rotate-key)
      rotate=1
      set -- "$@" "$arg"
      ;;
    *)
      set -- "$@" "$arg"
      ;;
  esac
done

check_prereqs

tmpdir=$(mktemp -d /tmp/travo-bootstrap.XXXXXX) || die "could not create temporary directory in /tmp"
chmod 700 "$tmpdir"
cleanup() {
  [ -n "${tmpdir:-}" ] && rm -rf "$tmpdir"
}
trap cleanup EXIT HUP INT TERM

if [ -z "$tag" ]; then
  resolve_latest_tag
fi

if [ -n "${TRAVO_RELEASE_BASE_URL:-}" ]; then
  download_base="${TRAVO_RELEASE_BASE_URL%/}/$tag"
else
  download_base="https://github.com/$REPO/releases/download/$tag"
fi

tarball="travo-${version}-aarch64.tar.gz"
echo "Downloading Travo $tag ($tarball)..."
fetch "$download_base/$tarball" "$tmpdir/$tarball" || die "failed to download $tarball from $download_base"

if ! fetch "$download_base/checksums.txt.sig" "$tmpdir/checksums.txt.sig"; then
  rm -f "$tmpdir/checksums.txt.sig"
  if [ "$insecure" = 1 ]; then
    echo "bootstrap.sh: WARNING: could not download checksums.txt.sig; continuing due to --insecure" >&2
  else
    die "failed to download checksums.txt.sig from $download_base (use --insecure to bypass)"
  fi
fi

mkdir -p "$tmpdir/pkg"
tar -xzf "$tmpdir/$tarball" -C "$tmpdir/pkg" || die "failed to extract $tarball"
if [ -f "$tmpdir/checksums.txt.sig" ]; then
  cp "$tmpdir/checksums.txt.sig" "$tmpdir/pkg/checksums.txt.sig"
fi

verify_package "$tmpdir/pkg"

if [ "$with_adguard" = 1 ]; then
  bin=$tmpdir/pkg/root/usr/bin/travo
  [ -f "$bin" ] && [ ! -L "$bin" ] || die "travo binary missing in $tarball"
  pin=$("$bin" --adguard-bundle-pin) || die "release $tag has no AdGuard Home bundle pin"
  bundle_name=${pin#*  }
  case "$bundle_name" in
    ""|*/*|*..*) die "invalid AdGuard Home bundle name '$bundle_name'" ;;
  esac
  echo "Downloading AdGuard Home bundle ($bundle_name)..."
  fetch "$download_base/$bundle_name" "$tmpdir/$bundle_name" || die "failed to download $bundle_name from $download_base"
  set -- "$@" --adguard-bundle "$tmpdir/$bundle_name"
fi

sh "$tmpdir/pkg/install.sh" "$@"
