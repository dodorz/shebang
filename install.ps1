#Requires -Version 5.1
[CmdletBinding()]
param(
    [string]$Exe,
    [string]$InstallDir = (Join-Path $env:LOCALAPPDATA "shebang"),
    [switch]$AddToUserPath,
    [string[]]$AssociateExtensions = @(),
    [switch]$ForceAssoc,
    [switch]$ForceConfig
)

$ErrorActionPreference = "Stop"
$scriptRoot = Split-Path -Parent $MyInvocation.MyCommand.Path

if (-not $Exe) {
    $Exe = Join-Path $scriptRoot "dist\shebang.exe"
}
if (-not (Test-Path -LiteralPath $Exe)) {
    throw "找不到可执行文件: $Exe（请先运行 build.ps1）"
}

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
$target = Join-Path $InstallDir "shebang.exe"
Copy-Item -LiteralPath $Exe -Destination $target -Force
Write-Host "已安装: $target"
& $target --version

$configPath = Join-Path $InstallDir "shebang.yaml"
$example = Join-Path $scriptRoot "config.example.yaml"
if ((Test-Path -LiteralPath $configPath) -and -not $ForceConfig) {
    Write-Host "保留已有配置: $configPath"
} elseif (Test-Path -LiteralPath $example) {
    Copy-Item -LiteralPath $example -Destination $configPath -Force
    Write-Host "已写入配置模板: $configPath"
}

if ($AddToUserPath) {
    $current = [Environment]::GetEnvironmentVariable("Path", "User")
    $parts = @($current -split ';' | Where-Object { $_ -ne '' })
    if ($parts -notcontains $InstallDir) {
        $newPath = ($parts + $InstallDir) -join ';'
        [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
        Write-Host "已把 $InstallDir 加入用户 PATH（新开终端后生效）"
    } else {
        Write-Host "用户 PATH 中已包含 $InstallDir"
    }
}

if ($AssociateExtensions.Count -gt 0) {
    $className = "ShebangScript"
    $commandKey = "HKCU:\Software\Classes\$className\shell\open\command"
    New-Item -Path $commandKey -Force | Out-Null
    Set-Item -Path $commandKey -Value "`"$target`" `"%1`""
    Write-Host "已注册文件类型 $className"

    foreach ($ext in $AssociateExtensions) {
        $normalized = if ($ext.StartsWith('.')) { $ext } else { ".$ext" }
        $extKey = "HKCU:\Software\Classes\$normalized"
        $existing = $null
        if (Test-Path -LiteralPath $extKey) {
            $existing = (Get-ItemProperty -LiteralPath $extKey -ErrorAction SilentlyContinue).'(default)'
        }
        if ($existing -and $existing -ne $className -and -not $ForceAssoc) {
            Write-Warning "跳过 $normalized（当前关联为 '$existing'；如需覆盖请加 -ForceAssoc）"
            continue
        }
        New-Item -Path $extKey -Force | Out-Null
        Set-Item -Path $extKey -Value $className
        Write-Host "已关联 $normalized -> $className"
    }
}

Write-Host ""
Write-Host "下一步:"
Write-Host "  shebang --list                    # 查看配置与解释器"
Write-Host "  shebang --which .\script.sh       # 只解析，不执行"
Write-Host "  shebang .\script.sh               # 运行脚本"
