#!/usr/bin/env bash
set -e

# Project root directory
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"
trap 'rm -f "$ROOT_DIR"/rsrc_windows_*.syso' EXIT

BIN_DIR="$ROOT_DIR/bin"
SIDECAR_DIR="$ROOT_DIR/build/sidecar"
REQUIRE_SIDECAR="${REQUIRE_SIDECAR:-0}"
SKIP_SIDECAR="${SKIP_SIDECAR:-0}"
mkdir -p "$BIN_DIR"

ARGS=()
for arg in "$@"; do
    case "$arg" in
        --no-sidecar|--skip-sidecar)
            SKIP_SIDECAR="1"
            ;;
        *)
            ARGS+=("$arg")
            ;;
    esac
done
set -- "${ARGS[@]}"

if [ "$SKIP_SIDECAR" = "1" ] && [ "$REQUIRE_SIDECAR" = "1" ]; then
    echo "Error: SKIP_SIDECAR=1 (--no-sidecar) and REQUIRE_SIDECAR=1 cannot be used together" >&2
    exit 1
fi

COMMAND="${1:-app}"

resolve_version() {
    local raw
    raw="$(sed -nE 's/^[[:space:]]*var[[:space:]]+AppVersion[[:space:]]*=[[:space:]]*"([^"]+)".*/\1/p' internal/app/app.go | head -n 1)"
    if [ -z "$raw" ]; then
        echo "Error: failed to resolve AppVersion from internal/app/app.go" >&2
        exit 1
    fi
    PLIST_VERSION="${raw#v}"
    APP_VERSION="v${PLIST_VERSION}"
}


handle_missing_sidecar() {
    local label="$1"
    local expected="$2"
    if [ "$REQUIRE_SIDECAR" = "1" ]; then
        echo "Error: missing required sidecar ${label} at ${expected}" >&2
        echo "Run 'make download-sidecar' or './scripts/build.sh download-sidecar' first." >&2
        exit 1
    fi
    echo "  -> [warn] Sidecar ${label} not found at ${expected}; skipping bundle (set REQUIRE_SIDECAR=1 to enforce)"
}

resolve_version

build_macos_app() {
    local arch="${1:-${GOARCH:-arm64}}"
    local dist_dir="$BIN_DIR/otool-darwin-${arch}"
    local app_path="$dist_dir/otool.app"
    echo "==> Building macOS Application Bundle (otool.app ${APP_VERSION}, darwin-${arch})..."
    rm -rf "$dist_dir"

    mkdir -p "$app_path/Contents/MacOS"
    mkdir -p "$app_path/Contents/Resources"

    # 1. Compile binary
    echo "  -> Compiling binary (Metal GPU accelerated, pure Go)..."
    GOOS=darwin GOARCH="$arch" go build -ldflags "-s -w" -o "$app_path/Contents/MacOS/otool" .

    # 2. Copy App Icon
    if [ -f "build/icon.icns" ]; then
        echo "  -> Embedding icon (build/icon.icns)..."
        cp "build/icon.icns" "$app_path/Contents/Resources/icon.icns"
    fi

    # 3. Copy Info.plist and sync version from AppVersion
    if [ -f "build/darwin/Info.plist" ]; then
        echo "  -> Injecting metadata (build/darwin/Info.plist, version ${PLIST_VERSION})..."
        cp "build/darwin/Info.plist" "$app_path/Contents/Info.plist"
        if [ -x "/usr/libexec/PlistBuddy" ]; then
            /usr/libexec/PlistBuddy -c "Set :CFBundleVersion ${PLIST_VERSION}" "$app_path/Contents/Info.plist"
            /usr/libexec/PlistBuddy -c "Set :CFBundleShortVersionString ${PLIST_VERSION}" "$app_path/Contents/Info.plist"
        fi
    fi

    # 4. Bundle sidecar rclone into Contents/Resources/rclone
    if [ "$SKIP_SIDECAR" = "1" ]; then
        echo "  -> [info] Skipping sidecar rclone (SKIP_SIDECAR=1)"
    else
        local rclone_src="$SIDECAR_DIR/darwin-${arch}/rclone"
        if [ -f "$rclone_src" ]; then
            echo "  -> Bundling sidecar rclone (${rclone_src})..."
            cp "$rclone_src" "$app_path/Contents/Resources/rclone"
            chmod +x "$app_path/Contents/Resources/rclone"
        else
            handle_missing_sidecar "rclone (darwin-${arch})" "$rclone_src"
        fi
    fi

    # 5. Ad-hoc code signing (includes embedded sidecar via --deep)
    if command -v codesign >/dev/null 2>&1; then
        echo "  -> Applying ad-hoc codesign..."
        codesign --force --deep --sign - "$app_path"
    fi

    echo "✅ Success! macOS app bundle created at:"
    echo "   $app_path"
}

build_windows_exe() {
    local arch="${1:-${GOARCH:-amd64}}"
    local dist_dir="$BIN_DIR/otool-windows-${arch}"
    local syso_src="build/windows/rsrc_windows_${arch}.syso"
    local syso_tmp="./rsrc_windows_${arch}.syso"
    echo "==> Building Windows distribution (${APP_VERSION}, windows-${arch})..."

    # Regenerate the icon resource when icon.ico is newer than the committed .syso.
    if command -v go-winres >/dev/null 2>&1; then
        if [ ! -f "$syso_src" ] || [ "build/icon.ico" -nt "$syso_src" ]; then
            echo "  -> icon.ico updated; regenerating rsrc_windows_${arch}.syso (go-winres)..."
            (cd build/windows && go-winres simply --icon ../icon.ico --arch "$arch" --manifest gui)
        fi
    fi

    if [ -f "$syso_src" ]; then
        cp "$syso_src" "$syso_tmp"
    else
        echo "  -> [info] ${syso_src} not found; building without embedded Windows icon/manifest (install go-winres to generate)"
    fi

    rm -rf "$dist_dir"
    mkdir -p "$dist_dir"

    GOOS=windows GOARCH="$arch" go build -ldflags "-H windowsgui -s -w" -o "$dist_dir/otool.exe" .

    rm -f "$syso_tmp"

    # Bundle sidecar rclone.exe and optional winfsp.msi
    if [ "$SKIP_SIDECAR" = "1" ]; then
        echo "  -> [info] Skipping sidecar rclone.exe & winfsp.msi (SKIP_SIDECAR=1)"
    else
        local rclone_src="$SIDECAR_DIR/windows-${arch}/rclone.exe"
        if [ -f "$rclone_src" ]; then
            mkdir -p "$dist_dir/bin"
            echo "  -> Bundling sidecar rclone.exe (${rclone_src})..."
            cp "$rclone_src" "$dist_dir/bin/rclone.exe"
        else
            handle_missing_sidecar "rclone.exe (windows-${arch})" "$rclone_src"
        fi

        local winfsp_src="$SIDECAR_DIR/windows-${arch}/winfsp.msi"
        if [ -f "$winfsp_src" ]; then
            mkdir -p "$dist_dir/bin"
            echo "  -> Bundling sidecar winfsp.msi (${winfsp_src})..."
            cp "$winfsp_src" "$dist_dir/bin/winfsp.msi"
        else
            handle_missing_sidecar "winfsp.msi (windows-${arch})" "$winfsp_src"
        fi
    fi

    echo "✅ Success! Windows distribution created at:"
    echo "   $dist_dir"
}

build_linux_dist() {
    local arch="${1:-${GOARCH:-amd64}}"
    local dist_dir="$BIN_DIR/otool-linux-${arch}"
    echo "==> Building Linux distribution (${APP_VERSION}, linux-${arch})..."

    rm -rf "$dist_dir"
    mkdir -p "$dist_dir"

    GOOS=linux GOARCH="$arch" go build -ldflags "-s -w" -o "$dist_dir/otool" .
    chmod +x "$dist_dir/otool"

    if [ "$SKIP_SIDECAR" = "1" ]; then
        echo "  -> [info] Skipping sidecar rclone (SKIP_SIDECAR=1)"
    else
        local rclone_src="$SIDECAR_DIR/linux-${arch}/rclone"
        if [ -f "$rclone_src" ]; then
            mkdir -p "$dist_dir/bin"
            echo "  -> Bundling sidecar rclone (${rclone_src})..."
            cp "$rclone_src" "$dist_dir/bin/rclone"
            chmod +x "$dist_dir/bin/rclone"
        else
            handle_missing_sidecar "rclone (linux-${arch})" "$rclone_src"
        fi
    fi

    echo "✅ Success! Linux distribution created at:"
    echo "   $dist_dir"
}

case "$COMMAND" in
    app)
        if [ -n "${GOARCH:-}" ]; then
            build_macos_app "$GOARCH"
        else
            build_macos_app arm64
            build_macos_app amd64
        fi
        ;;
    windows|win)
        if [ -n "${GOARCH:-}" ]; then
            build_windows_exe "$GOARCH"
        else
            build_windows_exe amd64
            build_windows_exe arm64
        fi
        ;;
    linux)
        if [ -n "${GOARCH:-}" ]; then
            build_linux_dist "$GOARCH"
        else
            build_linux_dist amd64
            build_linux_dist arm64
        fi
        ;;
    all)
        build_macos_app arm64
        build_macos_app amd64
        build_windows_exe amd64
        build_windows_exe arm64
        build_linux_dist amd64
        build_linux_dist arm64
        ;;
    download-sidecar|fetch-sidecar)
        shift
        "$ROOT_DIR/scripts/fetch_sidecar.sh" --download "$@"
        ;;
    clean)
        echo "Cleaning bin/..."
        rm -rf "$BIN_DIR"
        ;;
    *)
        echo "Usage: $0 [--no-sidecar] [app|windows|linux|all|download-sidecar [targets...]|clean]"
        exit 1
        ;;
esac
