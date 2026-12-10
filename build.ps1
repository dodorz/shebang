#Requires -Version 5.1
[CmdletBinding()]
param(
    [string]$Version,
    [string]$OutputDir = (Join-Path $PSScriptRoot "dist"),
    [switch]$AllArchitectures
)

$ErrorActionPreference = "Stop"

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw "未找到 go，请先安装 Go 1.21+ 并加入 PATH"
}

if (-not $Version) {
    $Version = (Get-Content -LiteralPath (Join-Path $PSScriptRoot "VERSION") -Raw).Trim()
}

Push-Location $PSScriptRoot
try {
    New-Item -ItemType Directory -Force -Path $OutputDir | Out-Null
    $env:CGO_ENABLED = "0"
    $env:GOOS = "windows"

    $architectures = if ($AllArchitectures) {
        @("amd64", "arm64", "386")
    } else {
        @((& go env GOARCH).Trim())
    }

    foreach ($arch in $architectures) {
        $env:GOARCH = $arch
        $name = switch ($arch) {
            "amd64" { "shebang.exe" }
            "arm64" { "shebang-windows-arm64.exe" }
            "386" { "shebang-windows-386.exe" }
            default { "shebang-windows-$arch.exe" }
        }
        $out = Join-Path $OutputDir $name
        & go build -trimpath -ldflags "-s -w -X main.version=$Version" -o $out .
        if ($LASTEXITCODE -ne 0) {
            throw "构建失败: GOARCH=$arch"
        }
        $buildInfo = (& go version -m $out | Out-String)
        if ($buildInfo -notmatch "GOARCH=$arch") {
            throw "构建产物架构不匹配: $out 不是 GOARCH=$arch"
        }
        Write-Host "已生成 $out"
    }
} finally {
    Pop-Location
}
