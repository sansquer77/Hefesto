#!/usr/bin/env bash
# HEFESTO cross-platform release builder.
#
# The default mode builds one target and embeds the already-exported frontend.
# `./build.sh --release` builds and packages all supported desktop/server targets.
#
# Environment variables:
#   HEFESTO_TARGET_OS=linux             One target OS in single-target mode.
#   HEFESTO_TARGET_ARCH=amd64           One target arch in single-target mode.
#   HEFESTO_TARGETS=linux/amd64,...     Comma-separated targets for multi-target mode.
#   HEFESTO_BUILD_VERSION=vX.Y.Z        Version embedded in the binary and archive name.
#   HEFESTO_OUTPUT=/path/to/hefesto       Explicit binary path in single-target mode.
#   HEFESTO_OUTPUT_DIR=dist             Directory for default binary paths.
#   HEFESTO_PACKAGE=1                   Create a zip archive for each target.
#   HEFESTO_PACKAGE_DIR=dist            Directory for release archives.
#   HEFESTO_COMPRESS=off                UPX mode: off, auto, or required.
#   HEFESTO_UPX_ARGS="--best --lzma"    Arguments passed to UPX.
#   HEFESTO_SKIP_FRONTEND=1             Reuse server/webui/dist (for CI artifact builds).
#   HEFESTO_SKIP_NPM_CI=1               Skip npm ci while rebuilding the frontend.
#   HEFESTO_GOSUMDB=sum.golang.org      Go checksum database.
set -euo pipefail

cd "$(cd "$(dirname "$0")" && pwd)"

info() { printf '\033[36m[*]\033[0m %s\n' "$*"; }
ok() { printf '\033[32m[+]\033[0m %s\n' "$*"; }
warn() { printf '\033[33m[!]\033[0m %s\n' "$*" >&2; }
die() { printf '\033[31m[x]\033[0m %s\n' "$*" >&2; exit 1; }

usage() {
  cat <<'EOF'
Usage:
  ./build.sh                         Build for the current OS and architecture
  ./build.sh --target linux/amd64   Build one specific target
  ./build.sh --release               Build and package all supported targets

Options:
  --release              Build the amd64/arm64 targets for Linux, macOS, and Windows, and generate zips
  --target OS/ARCH       Set a single target, e.g. windows/amd64
  --upx                  Force UPX compression of the binary (may affect compatibility on some Linux environments)
  --no-compress          No UPX; use only Go linker trimming and zip compression
  --help                 Show this help

The multi-target list can be overridden via HEFESTO_TARGETS, e.g.:
  HEFESTO_TARGETS=linux/amd64,windows/amd64 ./build.sh --release
EOF
}

RELEASE_TARGETS_DEFAULT="linux/amd64,linux/arm64,darwin/amd64,darwin/arm64,windows/amd64"
HEFESTO_RELEASE="${HEFESTO_RELEASE:-0}"
HEFESTO_COMPRESS="${HEFESTO_COMPRESS:-off}"
HEFESTO_PACKAGE="${HEFESTO_PACKAGE:-0}"

while [ "$#" -gt 0 ]; do
  case "$1" in
    --release)
      HEFESTO_RELEASE=1
      HEFESTO_PACKAGE=1
      shift
      ;;
    --target)
      [ "$#" -ge 2 ] || die "--target requires an OS/ARCH argument"
      target_arg="$2"
      case "$target_arg" in
        */*)
          HEFESTO_TARGET_OS="${target_arg%%/*}"
          HEFESTO_TARGET_ARCH="${target_arg##*/}"
          HEFESTO_TARGETS="$target_arg"
          ;;
        *) die "target must be OS/ARCH, e.g. linux/amd64" ;;
      esac
      shift 2
      ;;
    --no-compress)
      HEFESTO_COMPRESS=0
      shift
      ;;
    --upx)
      HEFESTO_COMPRESS=required
      shift
      ;;
    --help|-h)
      usage
      exit 0
      ;;
    *) die "unknown argument: $1 (use --help for usage)" ;;
  esac
done

command -v go >/dev/null 2>&1 || die "Go not detected (the project requires Go 1.26 or newer)"

HEFESTO_GOSUMDB="${HEFESTO_GOSUMDB:-sum.golang.org}"
if [ -z "${HEFESTO_BUILD_VERSION:-}" ]; then
  if command -v git >/dev/null 2>&1 && git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    HEFESTO_BUILD_VERSION="$(git describe --tags --always --dirty)"
  else
    HEFESTO_BUILD_VERSION="dev"
  fi
fi
# Release tags are commonly passed with a v prefix; keep the binary version consistent.
HEFESTO_BUILD_VERSION="${HEFESTO_BUILD_VERSION#v}"
HEFESTO_OUTPUT_DIR="${HEFESTO_OUTPUT_DIR:-dist}"
HEFESTO_PACKAGE_DIR="${HEFESTO_PACKAGE_DIR:-$HEFESTO_OUTPUT_DIR}"
HEFESTO_UPX_ARGS="${HEFESTO_UPX_ARGS:---best --lzma}"

if [ "${HEFESTO_RELEASE}" = "1" ]; then
  HEFESTO_TARGETS="${HEFESTO_TARGETS:-$RELEASE_TARGETS_DEFAULT}"
else
  HEFESTO_TARGET_OS="${HEFESTO_TARGET_OS:-$(GOSUMDB="$HEFESTO_GOSUMDB" go env GOOS)}"
  HEFESTO_TARGET_ARCH="${HEFESTO_TARGET_ARCH:-$(GOSUMDB="$HEFESTO_GOSUMDB" go env GOARCH)}"
  HEFESTO_TARGETS="${HEFESTO_TARGETS:-${HEFESTO_TARGET_OS}/${HEFESTO_TARGET_ARCH}}"
fi

if [ "${HEFESTO_SKIP_FRONTEND:-0}" = "1" ]; then
  [ -d server/webui/dist ] || die "HEFESTO_SKIP_FRONTEND=1 but server/webui/dist does not exist"
else
  command -v npm >/dev/null 2>&1 || die "npm not detected (building the frontend static assets requires Node.js/npm)"
  command -v rsync >/dev/null 2>&1 || die "rsync not detected"
  info "Building frontend static assets"
  if [ "${HEFESTO_SKIP_NPM_CI:-0}" != "1" ]; then
    (cd web && npm ci)
  fi
  (cd web && npm run build:static)
  info "Syncing frontend assets to server/webui/dist"
  mkdir -p server/webui/dist
  rsync -a --delete web/out/ server/webui/dist/
fi

compress_binary() {
  binary="$1"
  goos="$2"
  case "$HEFESTO_COMPRESS" in
    0|off|false|none)
      info "Skipping UPX: $binary"
      return 0
      ;;
    auto|required|true|1) ;;
    *) die "HEFESTO_COMPRESS must be off, auto, or required" ;;
  esac

  if ! command -v upx >/dev/null 2>&1; then
    if [ "$HEFESTO_COMPRESS" = "required" ]; then
      die "HEFESTO_COMPRESS=required but upx was not detected"
    fi
    warn "upx not detected; keeping the linker-compressed result: $binary"
    return 0
  fi

  before=$(wc -c < "$binary" | tr -d ' ')
  upx_args="$HEFESTO_UPX_ARGS"
  [ "$goos" = "darwin" ] && upx_args="$upx_args --force-macos"
  # shellcheck disable=SC2086
  if ! upx $upx_args -- "$binary"; then
    if [ "$HEFESTO_COMPRESS" = "required" ]; then
      die "UPX compression failed: $binary"
    fi
    warn "UPX does not support this target format; keeping the uncompressed binary: $binary"
    return 0
  fi
  after=$(wc -c < "$binary" | tr -d ' ')
  ok "UPX compression done: $binary (${before} -> ${after} bytes)"
}

package_binary() {
  binary="$1"
  goos="$2"
  goarch="$3"
  package_name="hefesto-${HEFESTO_BUILD_VERSION}-${goos}-${goarch}"
  package_root="${HEFESTO_PACKAGE_DIR}/${package_name}"
  archive="${HEFESTO_PACKAGE_DIR}/${package_name}.zip"

  command -v zip >/dev/null 2>&1 || die "packaging requires zip"
  rm -rf "$package_root" "$archive"
  mkdir -p "$package_root"
  cp "$binary" "$package_root/"
  # The guardian start script is the official entry point: the page's one-click
  # update relies on it to relaunch the process after it exits; running the hefesto
  # binary directly means it never comes back up after an update. Ship only the one
  # matching the target OS.
  if [ "$goos" = "windows" ]; then
    cp start.bat "$package_root/"
  else
    cp start.sh "$package_root/"
    chmod +x "$package_root/start.sh"
  fi
  cp -R skills "$package_root/"
  cp config.example.json "$package_root/"
  if [ -f README.md ]; then cp README.md "$package_root/"; fi
  (cd "$HEFESTO_PACKAGE_DIR" && zip -q -r -9 "$(basename "$archive")" "$(basename "$package_root")")
  rm -rf "$package_root"
  ok "Release archive: $archive"
}

build_target() {
  target="$1"
  case "$target" in
    */*) ;;
    *) die "invalid target: $target (must be OS/ARCH)" ;;
  esac
  goos="${target%%/*}"
  goarch="${target##*/}"
  case "$goos" in
    linux|darwin|windows) ;;
    *) die "unsupported OS: $goos (supported: linux, darwin, windows)" ;;
  esac

  binary_name="hefesto"
  [ "$goos" = "windows" ] && binary_name="hefesto.exe"
  if [ -n "${HEFESTO_OUTPUT:-}" ] && [ "$HEFESTO_RELEASE" != "1" ]; then
    output="$HEFESTO_OUTPUT"
  else
    output="${HEFESTO_OUTPUT_DIR}/hefesto-${goos}-${goarch}/${binary_name}"
  fi
  mkdir -p "$(dirname "$output")"

  info "Compiling ${goos}/${goarch}, version ${HEFESTO_BUILD_VERSION}"
  GOSUMDB="$HEFESTO_GOSUMDB" \
  CGO_ENABLED=0 \
  GOOS="$goos" \
  GOARCH="$goarch" \
  go build \
    -tags embedui \
    -trimpath \
    -ldflags "-s -w -buildid= -X main.version=${HEFESTO_BUILD_VERSION}" \
    -o "$output" \
    ./cmd/hefesto

  compress_binary "$output" "$goos"
  if command -v file >/dev/null 2>&1; then file "$output"; fi
  if [ "$HEFESTO_PACKAGE" = "1" ]; then package_binary "$output" "$goos" "$goarch"; fi
  ok "Build complete: $output"
}

write_checksums() {
  [ "$HEFESTO_PACKAGE" = "1" ] || return 0
  checksum_file="$HEFESTO_PACKAGE_DIR/SHA256SUMS"
  if command -v sha256sum >/dev/null 2>&1; then
    (cd "$HEFESTO_PACKAGE_DIR" && for archive in *.zip; do sha256sum "$archive"; done > "$(basename "$checksum_file")")
  elif command -v shasum >/dev/null 2>&1; then
    (cd "$HEFESTO_PACKAGE_DIR" && for archive in *.zip; do shasum -a 256 "$archive"; done > "$(basename "$checksum_file")")
  else
    warn "Neither sha256sum nor shasum detected; skipping SHA256SUMS"
    return 0
  fi
  ok "Checksum file: $checksum_file"
}

mkdir -p "$HEFESTO_OUTPUT_DIR"
if [ "$HEFESTO_PACKAGE" = "1" ]; then mkdir -p "$HEFESTO_PACKAGE_DIR"; fi

old_ifs="$IFS"
IFS=','
read -r -a targets <<< "$HEFESTO_TARGETS"
IFS="$old_ifs"
[ "${#targets[@]}" -gt 0 ] || die "HEFESTO_TARGETS must not be empty"
for target in "${targets[@]}"; do
  target="${target//[[:space:]]/}"
  [ -n "$target" ] || continue
  build_target "$target"
done

if [ "$HEFESTO_PACKAGE" = "1" ]; then
  write_checksums
  info "Release packages generated in: $HEFESTO_PACKAGE_DIR"
fi
