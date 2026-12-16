<#
.SYNOPSIS
    TulparOS 1-Line Smart Installer for Windows Server / Windows 10 / 11 (amd64)
.EXAMPLE
    irm https://raw.githubusercontent.com/ysfkarakaya/tulparos/main/scripts/install.ps1 | iex
.EXAMPLE
    $env:TULPAR_PROFILE="standard"; $env:TULPAR_PORT="8443"; irm https://raw.githubusercontent.com/ysfkarakaya/tulparos/main/scripts/install.ps1 | iex
#>
$ErrorActionPreference = 'Stop'

$Repo    = if ($env:TULPAR_REPO)    { $env:TULPAR_REPO }    else { 'ysfkarakaya/tulparos' }
$Profile = if ($env:TULPAR_PROFILE) { $env:TULPAR_PROFILE } else { 'full' }
$Port    = if ($env:TULPAR_PORT)    { [int]$env:TULPAR_PORT } else { 8443 }
$RootDir = if ($env:TULPAR_ROOT)    { $env:TULPAR_ROOT }    else { 'C:\TulparOS' }
$Version = if ($env:TULPAR_VERSION) { $env:TULPAR_VERSION } else { 'latest' }

$identity  = [Security.Principal.WindowsIdentity]::GetCurrent()
$principal = New-Object Security.Principal.WindowsPrincipal($identity)
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    Write-Error "Administrator privileges are required. Please open PowerShell as Administrator and re-run."
    exit 1
}

[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$AssetName = 'tulpar-windows-amd64.exe'
if ($Version -eq 'latest') {
    $BaseUrl = "https://github.com/$Repo/releases/latest/download"
} else {
    $BaseUrl = "https://github.com/$Repo/releases/download/$Version"
}

$TmpDir = Join-Path $env:TEMP ("tulparos-install-" + [Guid]::NewGuid().ToString("N").Substring(0, 8))
New-Item -ItemType Directory -Path $TmpDir -Force | Out-Null

try {
    $BinPath  = Join-Path $TmpDir $AssetName
    $SumsPath = Join-Path $TmpDir 'SHA256SUMS.txt'

    Write-Host "[TulparOS] Downloading $AssetName and SHA256SUMS.txt..." -ForegroundColor Cyan
    Invoke-WebRequest -Uri "$BaseUrl/$AssetName" -OutFile $BinPath -UseBasicParsing
    Invoke-WebRequest -Uri "$BaseUrl/SHA256SUMS.txt" -OutFile $SumsPath -UseBasicParsing

    Write-Host "[TulparOS] Verifying SHA-256 cryptographic checksum..." -ForegroundColor Cyan
    $ExpectedSha = $null
    foreach ($line in Get-Content $SumsPath) {
        $trimmed = $line.Trim()
        if (-not $trimmed -or $trimmed.StartsWith('#')) { continue }
        $parts = $trimmed -split '\s+'
        if ($parts.Length -ge 2) {
            $name = $parts[1].TrimStart('*')
            if ($name.StartsWith('./')) { $name = $name.Substring(2) }
            if ($name -eq $AssetName) {
                $ExpectedSha = $parts[0].ToLowerInvariant()
                break
            }
        }
    }
    if (-not $ExpectedSha) {
        throw "Could not find $AssetName inside SHA256SUMS.txt"
    }
    $ActualSha = (Get-FileHash -Path $BinPath -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($ExpectedSha -ne $ActualSha) {
        throw "SHA-256 mismatch! expected=$ExpectedSha actual=$ActualSha"
    }
    Write-Host "[  OK  ] SHA-256 verified: $ActualSha" -ForegroundColor Green

    Write-Host "[TulparOS] Running installer (profile=$Profile, port=$Port, root=$RootDir)..." -ForegroundColor Cyan
    & $BinPath install --profile $Profile --port $Port --root $RootDir
    if ($LASTEXITCODE -ne 0) {
        throw "tulpar install exited with code $LASTEXITCODE"
    }

    $ServerIP = '127.0.0.1'
    try {
        $ServerIP = (Invoke-RestMethod -Uri 'https://api.ipify.org' -TimeoutSec 4).Trim()
    } catch { }

    Write-Host ""
    Write-Host "==================================================================" -ForegroundColor Green
    Write-Host "  TulparOS installation completed!" -ForegroundColor Green
    Write-Host "  Panel URL   : http://${ServerIP}:${Port}"
    Write-Host "  Webmail URL : http://${ServerIP}:${Port}/webmail"
    Write-Host "  Profile     : $Profile"
    Write-Host "  Install Dir : $RootDir"
    Write-Host "  Setup Token : Printed above (or read $RootDir\data\setup.token)"
    Write-Host ""
    Write-Host "  Update anytime       : $RootDir\bin\tulpar.exe update --latest"
    Write-Host "  Zero-Trace uninstall : $RootDir\bin\tulpar.exe uninstall --yes"
    Write-Host "==================================================================" -ForegroundColor Green
} finally {
    Remove-Item -Path $TmpDir -Recurse -Force -ErrorAction SilentlyContinue
}
