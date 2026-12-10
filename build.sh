#!/usr/bin/env bash
# Cross-compile shebang.exe from Linux/macOS (or build it natively on Windows
# via Git Bash). Use build.ps1 on a Windows host.
set -euo pipefail

cd "$(dirname "$0")"

VERSION="${VERSION:-0.1.0}"
OUT="${OUT:-dist}"
mkdir -p "$OUT"

export CGO_ENABLED=0
export GOOS=windows

for arch in amd64 arm64; do
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
        -o "${OUT}/shebang-windows-${arch}.exe" .
done

cp "${OUT}/shebang-windows-amd64.exe" "${OUT}/shebang.exe"
ls -lh "$OUT"
