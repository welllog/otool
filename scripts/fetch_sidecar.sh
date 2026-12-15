#!/usr/bin/env bash
set -e

# Prepares sidecar binaries under build/sidecar/<os>-<arch>/ for offline bundling.
#
# Expected layout:
#   build/sidecar/darwin-arm64/rclone
#   build/sidecar/darwin-amd64/rclone
#   build/sidecar/windows-amd64/rclone.exe
#   build/sidecar/windows-amd64/winfsp.msi   (enables offline WinFsp install)
#   build/sidecar/windows-arm64/rclone.exe
#   build/sidecar/windows-arm64/winfsp.msi   (same multi-arch WinFsp MSI)
#   build/sidecar/linux-amd64/rclone
#   build/sidecar/linux-arm64/rclone
#
# Usage:
#   1. Download directly (defaults to official rclone v1.76.1 + WinFsp v2.2):
#      ./scripts/fetch_sidecar.sh --download
#      ./scripts/fetch_sidecar.sh --download darwin-arm64 windows-amd64
#      (Override mirror/proxy if needed: RCLONE_MIRROR_BASE=... WINFSP_MSI_URL=... HTTPS_PROXY=...)
#
#   2. Import from local downloaded archives:
#      ./scripts/fetch_sidecar.sh --import-dir /path/to/downloads
#
#   3. Check current sidecar readiness:
#      ./scripts/fetch_sidecar.sh --status

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SIDECAR_DIR="$ROOT_DIR/build/sidecar"
RCLONE_VERSION="${RCLONE_VERSION:-v1.76.1}"
RCLONE_MIRROR_BASE="${RCLONE_MIRROR_BASE:-https://downloads.rclone.org/${RCLONE_VERSION}}"
WINFSP_VERSION="${WINFSP_VERSION:-v2.2}"
WINFSP_MSI_NAME="${WINFSP_MSI_NAME:-winfsp-2.2.26323.msi}"
WINFSP_MSI_URL="${WINFSP_MSI_URL:-https://github.com/winfsp/winfsp/releases/download/${WINFSP_VERSION}/${WINFSP_MSI_NAME}}"
WINFSP_DEFAULT_SHA256="36ce01f9eedbbe6842b7fb4bedc79d7d4f71983e8aceb6877b46a07b331c7e19"

ALL_TARGETS=(
    "darwin-arm64"
    "darwin-amd64"
    "windows-amd64"
    "windows-arm64"
    "linux-amd64"
    "linux-arm64"
)

print_status() {
    echo "==> Sidecar inventory (${SIDECAR_DIR})"
    for target in \
        "darwin-arm64/rclone" \
        "darwin-amd64/rclone" \
        "windows-amd64/rclone.exe" \
        "windows-amd64/winfsp.msi" \
        "windows-arm64/rclone.exe" \
        "windows-arm64/winfsp.msi" \
        "linux-amd64/rclone" \
        "linux-arm64/rclone"; do
        local full="$SIDECAR_DIR/$target"
        if [ -f "$full" ]; then
            local size
            size="$(du -h "$full" | awk '{print $1}')"
            echo "  [OK]   $target ($size)"
        else
            echo "  [MISS] $target"
        fi
    done
}

verify_sha256() {
    local file="$1"
    local expected="$2"
    local actual=""
    if command -v shasum >/dev/null 2>&1; then
        actual="$(shasum -a 256 "$file" | awk '{print tolower($1)}')"
    elif command -v sha256sum >/dev/null 2>&1; then
        actual="$(sha256sum "$file" | awk '{print tolower($1)}')"
    else
        return 0
    fi
    if [ "$actual" != "$expected" ]; then
        echo "Error: SHA256 mismatch for $file (got $actual, want $expected)" >&2
        return 1
    fi
}

extract_rclone_zip() {
    local zip_path="$1"
    local dest_dir="$2"
    local bin_name="$3"

    local tmp_dir
    tmp_dir="$(mktemp -d)"

    if ! unzip -q "$zip_path" -d "$tmp_dir"; then
        rm -rf "$tmp_dir"
        return 1
    fi
    local found
    found="$(find "$tmp_dir" -type f -name "$bin_name" | head -n 1)"
    if [ -z "$found" ]; then
        echo "Error: $bin_name not found inside $zip_path" >&2
        rm -rf "$tmp_dir"
        return 1
    fi

    mkdir -p "$dest_dir"
    cp "$found" "$dest_dir/$bin_name"
    if [ "$bin_name" = "rclone" ]; then
        chmod +x "$dest_dir/$bin_name"
    fi
    rm -rf "$tmp_dir"
    echo "  -> Installed $dest_dir/$bin_name"
}

import_from_dir() {
    local src_dir="$1"
    if [ ! -d "$src_dir" ]; then
        echo "Error: import directory not found: $src_dir" >&2
        exit 1
    fi

    echo "==> Importing sidecar artifacts from ${src_dir}..."
    local pairs=(
        "osx-arm64:darwin-arm64:rclone"
        "osx-amd64:darwin-amd64:rclone"
        "windows-amd64:windows-amd64:rclone.exe"
        "windows-arm64:windows-arm64:rclone.exe"
        "linux-amd64:linux-amd64:rclone"
        "linux-arm64:linux-arm64:rclone"
    )

    for entry in "${pairs[@]}"; do
        IFS=':' read -r archive_tag target_dir bin_name <<< "$entry"
        local zip_file
        zip_file="$(find "$src_dir" -maxdepth 2 -type f -name "rclone-*-${archive_tag}.zip" | head -n 1)"
        if [ -n "$zip_file" ]; then
            extract_rclone_zip "$zip_file" "$SIDECAR_DIR/$target_dir" "$bin_name"
        fi
    done

    local msi_file
    msi_file="$(find "$src_dir" -maxdepth 2 -type f -name "winfsp*.msi" | head -n 1)"
    if [ -n "$msi_file" ]; then
        for win_arch in "windows-amd64" "windows-arm64"; do
            mkdir -p "$SIDECAR_DIR/$win_arch"
            cp "$msi_file" "$SIDECAR_DIR/$win_arch/winfsp.msi"
            echo "  -> Installed $SIDECAR_DIR/$win_arch/winfsp.msi"
        done
    fi

    print_status
}

download_targets() {
    local targets=("$@")
    if [ "${#targets[@]}" -eq 0 ]; then
        targets=("${ALL_TARGETS[@]}")
    fi

    local base="${RCLONE_MIRROR_BASE%/}"
    local tmp_dl
    tmp_dl="$(mktemp -d)"
    trap 'rm -rf "$tmp_dl"' EXIT

    local win_targets=()
    for target in "${targets[@]}"; do
        local archive_tag bin_name
        case "$target" in
            darwin-arm64)  archive_tag="osx-arm64";     bin_name="rclone" ;;
            darwin-amd64)  archive_tag="osx-amd64";     bin_name="rclone" ;;
            windows-amd64) archive_tag="windows-amd64"; bin_name="rclone.exe"; win_targets+=("windows-amd64") ;;
            windows-arm64) archive_tag="windows-arm64"; bin_name="rclone.exe"; win_targets+=("windows-arm64") ;;
            linux-amd64)   archive_tag="linux-amd64";   bin_name="rclone" ;;
            linux-arm64)   archive_tag="linux-arm64";   bin_name="rclone" ;;
            *)
                echo "Unsupported target: $target (supported: ${ALL_TARGETS[*]})" >&2
                exit 1
                ;;
        esac

        local zip_name="rclone-${RCLONE_VERSION}-${archive_tag}.zip"
        local url="${base}/${zip_name}"
        echo "==> Downloading ${zip_name} from ${url}..."
        curl -fL --retry 3 --connect-timeout 15 "$url" -o "$tmp_dl/$zip_name"
        extract_rclone_zip "$tmp_dl/$zip_name" "$SIDECAR_DIR/$target" "$bin_name"
    done

    if [ "${#win_targets[@]}" -gt 0 ] && [ "${SKIP_WINFSP:-0}" != "1" ]; then
        echo "==> Downloading ${WINFSP_MSI_NAME} from ${WINFSP_MSI_URL}..."
        local msi_tmp="$tmp_dl/winfsp.msi"
        curl -fL --retry 3 --connect-timeout 15 "$WINFSP_MSI_URL" -o "$msi_tmp"
        if [ "$WINFSP_MSI_NAME" = "winfsp-2.2.26323.msi" ] && [ "$WINFSP_VERSION" = "v2.2" ]; then
            verify_sha256 "$msi_tmp" "$WINFSP_DEFAULT_SHA256"
        fi
        for win_arch in "${win_targets[@]}"; do
            mkdir -p "$SIDECAR_DIR/$win_arch"
            cp "$msi_tmp" "$SIDECAR_DIR/$win_arch/winfsp.msi"
            echo "  -> Installed $SIDECAR_DIR/$win_arch/winfsp.msi"
        done
    fi

    print_status
}

case "${1:---status}" in
    --status)
        print_status
        ;;
    --import-dir)
        shift
        import_from_dir "${1:-}"
        ;;
    --download)
        shift
        download_targets "$@"
        ;;
    *)
        echo "Usage: $0 [--status | --import-dir <dir> | --download [darwin-arm64|darwin-amd64|windows-amd64|windows-arm64|linux-amd64|linux-arm64 ...]]"
        exit 1
        ;;
esac
