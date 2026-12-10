#!/usr/bin/env bash
# Cross-compile shebang.exe from Linux/macOS (or build it natively on Windows
# via Git Bash). Use build.ps1 on a Windows host.
set -euo pipefail

cd "$(dirname "$0")"

VERSION="${VERSION:-$(tr -d '[:space:]' < VERSION)}"
OUT="${OUT:-dist}"
ARCHS="${ARCHS:-amd64 arm64 i386}"
mkdir -p "$OUT"

export CGO_ENABLED=0
export GOOS=windows

for arch in $ARCHS; do
    case "$arch" in
        i386 | 386) goarch="386" ;;
        *) goarch="$arch" ;;
    esac

    out="${OUT}/shebang-windows-${arch}.exe"
    GOARCH="$goarch" go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
        -o "$out" .

    # Guard against silently building for the host architecture.
    if ! go version -m "$out" | grep -q "GOARCH=${goarch}"; then
        echo "ERROR: $out was not built for GOARCH=${goarch}" >&2
        exit 1
    fi
done

# Convenience copy for the common 64-bit build.
if [ -f "${OUT}/shebang-windows-amd64.exe" ]; then
    cp "${OUT}/shebang-windows-amd64.exe" "${OUT}/shebang.exe"
fi

ls -lh "$OUT"
