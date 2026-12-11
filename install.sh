#!/usr/bin/env bash
# OpenVPN Panel - bootstrap installer for Linux.
#
#   wget -O install.sh https://raw.githubusercontent.com/andresrobinson/openvpn-panel/master/install.sh
#   less install.sh            # read it first
#   sudo bash install.sh
#
# It downloads the source, builds it with a TEMPORARY Go/Node toolchain (nothing is
# installed system-wide except git/curl if missing), then starts the guided installer.
# It never edits or restarts OpenVPN; the guided installer asks before every change.
#
# Options:  --ref <branch|tag>   source version to build (default: latest tag, else master)
#           --repo <owner/name>  source repository
#           --update             build the latest source and run the guided UPDATE
#           --detect             build, run the read-only detection report, change nothing
#           --keep-build         keep the build directory
set -euo pipefail

REPO="andresrobinson/openvpn-panel"
REF=""
MODE="install"
KEEP=0
GO_MIN="1.22"
GO_FALLBACK="1.22.12"
NODE_VERSION="20.18.1"

while [ $# -gt 0 ]; do
  case "$1" in
    --ref) REF="${2:?}"; shift 2 ;;
    --repo) REPO="${2:?}"; shift 2 ;;
    --update) MODE="update"; shift ;;
    --detect) MODE="detect"; shift ;;
    --keep-build) KEEP=1; shift ;;
    -h|--help) sed -n '2,17p' "$0"; exit 0 ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
done

say()  { printf '\033[1m==> %s\033[0m\n' "$*"; }
die()  { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

[ "$(uname -s)" = "Linux" ] || die "this installer is for Linux"
[ "$(id -u)" -eq 0 ] || die "run as root: sudo bash install.sh"
command -v systemctl >/dev/null || die "systemd is required"
[[ "$REPO" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]] || die "invalid --repo"

case "$(uname -m)" in
  x86_64|amd64)  GOARCH=amd64; NODEARCH=x64 ;;
  aarch64|arm64) GOARCH=arm64; NODEARCH=arm64 ;;
  *) die "unsupported CPU: $(uname -m)" ;;
esac

# --- minimal system packages (only what is missing) -----------------------------------
need=()
for c in git curl tar xz sha256sum; do command -v "$c" >/dev/null || need+=("$c"); done
if [ "${#need[@]}" -gt 0 ]; then
  say "Installing missing tools: ${need[*]}"
  if   command -v apt-get >/dev/null; then apt-get update -qq && apt-get install -y -qq git curl ca-certificates tar xz-utils coreutils
  elif command -v dnf     >/dev/null; then dnf install -y -q git curl ca-certificates tar xz coreutils
  elif command -v yum     >/dev/null; then yum install -y -q git curl ca-certificates tar xz coreutils
  elif command -v apk     >/dev/null; then apk add --no-cache git curl ca-certificates tar xz coreutils bash
  else die "install these first: ${need[*]}"; fi
fi

BUILD="$(mktemp -d /tmp/ovpn-panel-build.XXXXXX)"
cleanup() { [ "$KEEP" -eq 1 ] && echo "Build kept in $BUILD" || rm -rf "$BUILD"; }
trap cleanup EXIT
cd "$BUILD"

fetch() { curl -fsSL --retry 3 --proto '=https' --tlsv1.2 "$@"; }

# --- Go (temporary, checksum-verified against go.dev) ---------------------------------
ver_ge() { [ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | head -n1)" = "$2" ]; }
GO_BIN=""
if command -v go >/dev/null && ver_ge "$(go env GOVERSION | sed 's/^go//')" "$GO_MIN"; then
  GO_BIN="$(command -v go)"; say "Using system Go $(go env GOVERSION)"
else
  say "Downloading Go $GO_FALLBACK (temporary, removed afterwards)"
  f="go${GO_FALLBACK}.linux-${GOARCH}.tar.gz"
  fetch -o "$f" "https://go.dev/dl/$f"
  # each file is one flat JSON object; flatten, split per object, pick the one for our file
  want="$(fetch "https://go.dev/dl/?mode=json&include=all" | tr -d ' \n\t' | tr '}' '\n' \
          | grep "\"filename\":\"$f\"" | head -n1 | sed 's/.*"sha256":"\([0-9a-f]\{64\}\)".*/\1/')"
  [[ "$want" =~ ^[0-9a-f]{64}$ ]] || want=""
  [ -n "$want" ] || die "could not look up the Go checksum"
  got="$(sha256sum "$f" | cut -d' ' -f1)"
  [ "$got" = "$want" ] || die "Go download failed its checksum (expected $want, got $got, $(stat -c %s "$f") bytes)"
  tar -C "$BUILD" -xzf "$f" && rm -f "$f"
  GO_BIN="$BUILD/go/bin/go"
fi

# --- Node (temporary, checksum-verified against nodejs.org) ---------------------------
NODE_BIN_DIR=""
if command -v node >/dev/null && [ "$(node -p 'process.versions.node.split(".")[0]')" -ge 18 ] && command -v npm >/dev/null; then
  say "Using system Node $(node -v)"
else
  say "Downloading Node $NODE_VERSION (temporary, removed afterwards)"
  f="node-v${NODE_VERSION}-linux-${NODEARCH}.tar.xz"
  fetch -o "$f" "https://nodejs.org/dist/v${NODE_VERSION}/$f"
  fetch -o SHASUMS256.txt "https://nodejs.org/dist/v${NODE_VERSION}/SHASUMS256.txt"
  grep " $f\$" SHASUMS256.txt | sha256sum -c - >/dev/null || die "Node download failed its checksum"
  tar -C "$BUILD" -xJf "$f" && rm -f "$f"
  NODE_BIN_DIR="$BUILD/node-v${NODE_VERSION}-linux-${NODEARCH}/bin"
fi
[ -z "$NODE_BIN_DIR" ] || export PATH="$NODE_BIN_DIR:$PATH"

# --- source ---------------------------------------------------------------------------
URL="https://github.com/${REPO}.git"
if [ -z "$REF" ]; then
  REF="$(git ls-remote --tags --refs --sort=-v:refname "$URL" 2>/dev/null | head -n1 | sed 's#.*refs/tags/##' || true)"
  [ -n "$REF" ] || REF="master"
fi
say "Fetching source ($REPO @ $REF)"
git clone --quiet --depth 1 --branch "$REF" "$URL" src || die "could not fetch $REF from $REPO"
cd src
COMMIT="$(git rev-parse --short HEAD)"
VERSION="$REF"; [ "$REF" = "master" ] && VERSION="dev-$COMMIT"

# --- build ----------------------------------------------------------------------------
say "Building the web interface"
( cd web && npm ci --no-audit --no-fund --loglevel=error && npm run build >/dev/null )
mkdir -p cmd/server/webdist && cp -r web/dist/* cmd/server/webdist/

say "Building the panel ($VERSION)"
export GOFLAGS=-mod=mod GOTOOLCHAIN=local CGO_ENABLED=0 GOPATH="$BUILD/gopath" GOCACHE="$BUILD/gocache"
"$GO_BIN" build -trimpath -ldflags "-s -w -X main.Version=${VERSION}" -o "$BUILD/ovpn-panel" ./cmd/server
chmod 755 "$BUILD/ovpn-panel"
"$BUILD/ovpn-panel" -version >/dev/null || die "the built binary does not run"
say "Built $("$BUILD/ovpn-panel" -version)"
SUM="$(sha256sum "$BUILD/ovpn-panel" | cut -d' ' -f1)"

# --- hand over to the guided installer ------------------------------------------------
case "$MODE" in
  detect)
    say "Read-only detection (nothing is changed)"
    "$BUILD/ovpn-panel" -detect ;;
  update)
    say "Starting the guided update"
    "$BUILD/ovpn-panel" -install-update -update-file "$BUILD/ovpn-panel" -update-sha256 "$SUM" \
      -update-repo "$REPO" -update-allow-unsigned ;;
  install)
    say "Starting the guided installer. Nothing is changed until you approve the plan."
    "$BUILD/ovpn-panel" -install ;;
esac
