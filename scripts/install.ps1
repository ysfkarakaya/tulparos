#Requires -RunAsAdministrator
<#
.SYNOPSIS
    TulparOS 1-Click Installer for Windows (Zero-Trace Manifest Managed)
.EXAMPLE
    irm https://raw.githubusercontent.com/ysfkarakaya/tulparos/main/scripts/install.ps1 | iex
#>
param(
    [string]$Version = "latest",
    [string]$Repo = "ysfkarakaya/tulparos",
    [string]$RootDir = "C:\TulparOS",
    [int]$Port = 8443
)

$ErrorActionPreference = "Stop"

Write-Host "==> TulparOS Windows Installer" -ForegroundColor Cyan

$arch = if ([Environment]::Is64BitOperatingSystem) { "amd64" } else { throw "TulparOS requires 64-bit Windows." }
$assetName = "tulpar-windows-$arch.exe"
$checksumsName = "SHA256SUMS.txt"

if ($Version -eq "latest") {
    $baseUrl = "https://github.com/$Repo/releases/latest/download"
} else {
    $baseUrl = "https://github.com/$Repo/releases/download/$Version"
}

$tmpDir = Join-Path $env:TEMP ("tulparos-install-" + [Guid]::NewGuid().ToString("N").Substring(0, 8))
New-Item -ItemType Directory -Path $tmpDir -Force | Out-Null

try {
    $binPath = Join-Path $tmpDir $assetName
    $sumPath = Join-Path $tmpDir $checksumsName

    Write-Host "==> Downloading $assetName..."
    Invoke-WebRequest -Uri "$baseUrl/$assetName" -OutFile $binPath -UseBasicParsing
    Write-Host "==> Downloading SHA-256 checksums..."
    Invoke-WebRequest -Uri "$baseUrl/$checksumsName" -OutFile $sumPath -UseBasicParsing

    $expectedLine = Get-Content $sumPath | Where-Object { $_ -match $assetName } | Select-Object -First 1
    if (-not $expectedLine) {
        throw "Could not find SHA-256 entry for $assetName in $checksumsName"
    }
    $expectedHash = ($expectedLine -split '\s+')[0].ToLower()
    $actualHash = (Get-FileHash -Path $binPath -Algorithm SHA256).Hash.ToLower()

    if ($actualHash -ne $expectedHash) {
        throw "SHA-256 verification FAILED! Expected $expectedHash, got $actualHash"
    }
    Write-Host "==> SHA-256 verified: $actualHash" -ForegroundColor Green

    & $binPath doctor
    & $binPath install --root $RootDir --port $Port
}
finally {
    Remove-Item -LiteralPath $tmpDir -Recurse -Force -ErrorAction SilentlyContinue
}
