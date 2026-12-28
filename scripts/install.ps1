<#
.SYNOPSIS
    TulparOS 1-Line Smart Installer for Windows Server / Windows 10 / 11 (amd64)
.EXAMPLE
    irm https://raw.githubusercontent.com/ysfkarakaya/tulparos/main/scripts/install.ps1 | iex
.EXAMPLE
    $env:TULPAR_PROFILE="web"; $env:TULPAR_PORT="8443"; irm https://raw.githubusercontent.com/ysfkarakaya/tulparos/main/scripts/install.ps1 | iex
#>
$ErrorActionPreference = 'Stop'

$Repo           = if ($env:TULPAR_REPO)          { $env:TULPAR_REPO }          else { 'ysfkarakaya/tulparos' }
$Profile        = if ($env:TULPAR_PROFILE)       { $env:TULPAR_PROFILE }       else { 'full' }
$Port           = if ($env:TULPAR_PORT)          { [int]$env:TULPAR_PORT }     else { 8443 }
$BindHost       = if ($env:TULPAR_HOST)          { $env:TULPAR_HOST }          else { '127.0.0.1' }
$ExposePanel    = ($env:TULPAR_EXPOSE_PANEL -eq '1') -or ($BindHost -eq '0.0.0.0')
$EnableTLS      = ($env:TULPAR_TLS -eq '1')
$OpenPorts      = if ($env:TULPAR_OPEN_PORTS)    { $env:TULPAR_OPEN_PORTS }    else { '' }
$NoFirewall     = ($env:TULPAR_NO_FIREWALL -eq '1')
$RootDir        = if ($env:TULPAR_ROOT)          { $env:TULPAR_ROOT }          else { 'C:\TulparOS' }
$Version        = if ($env:TULPAR_VERSION)       { $env:TULPAR_VERSION }       else { 'latest' }
$NonInteractive = ($env:TULPAR_NON_INTERACTIVE -eq '1') -or [bool]$env:CI -or (-not [Environment]::UserInteractive)

$identity  = [Security.Principal.WindowsIdentity]::GetCurrent()
$principal = New-Object Security.Principal.WindowsPrincipal($identity)
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    Write-Error "Administrator privileges are required. Please open PowerShell as Administrator and re-run."
    exit 1
}

if (-not $NonInteractive) {
    Write-Host ""
    Write-Host "=== TulparOS Ilk Kurulum Sihirbazi / Setup Wizard ===" -ForegroundColor Cyan
    Write-Host "  1) Tek Tikla Onerilen Kurulum ($Profile profil, 127.0.0.1:${Port} + SSH tuneli)"
    Write-Host "  2) Ozellestirilebilir Kurulum (dizin, profil, port, dis erisim, HTTPS/TLS, firewall)"
    $wizMode = (Read-Host "Kurulum modu (1 veya 2) [1]").Trim().ToLowerInvariant()
    if ($wizMode -and $wizMode -ne '1' -and $wizMode -ne 'fast' -and $wizMode -ne 'hizli') {
        $rootIn = (Read-Host "Kurulum dizini [$RootDir]").Trim()
        if ($rootIn) { $RootDir = $rootIn }

        Write-Host "  1) core     - Sadece TulparOS paneli"
        Write-Host "  2) minimal  - Panel + Caddy Web + PHP"
        Write-Host "  3) web      - Minimal + MariaDB + phpMyAdmin + Restic"
        Write-Host "  4) full     - Tam Yigin (+ Webmail, Stalwart Mail, SFTPGo, CoreDNS)"
        $pIn = (Read-Host "Kurulum profili (core/minimal/web/full) [$Profile]").Trim().ToLowerInvariant()
        switch ($pIn) {
            '1' { $Profile = 'core' }
            'core' { $Profile = 'core' }
            '2' { $Profile = 'minimal' }
            'minimal' { $Profile = 'minimal' }
            '3' { $Profile = 'web' }
            'web' { $Profile = 'web' }
            '4' { $Profile = 'full' }
            'full' { $Profile = 'full' }
        }

        while ($true) {
            $portIn = (Read-Host "Panel portu (1-65535) [$Port]").Trim()
            if (-not $portIn) { break }
            $parsed = 0
            if ([int]::TryParse($portIn, [ref]$parsed) -and $parsed -ge 1 -and $parsed -le 65535) {
                $Port = $parsed
                break
            }
            Write-Warning "Gecersiz port: $portIn"
        }

        Write-Host "Panel Erisim Modu: Hayir (n) = Sadece 127.0.0.1 | Evet (y) = 0.0.0.0 + Firewall acik"
        $expDef = if ($ExposePanel) { 'y' } else { 'n' }
        $expIn = (Read-Host "Panel portu dis erisime ve Windows Firewall'a acilsin mi? (y/n) [$expDef]").Trim().ToLowerInvariant()
        if (-not $expIn) { $expIn = $expDef }
        if ($expIn -in @('y','yes','e','evet','1')) {
            $ExposePanel = $true
            $BindHost = '0.0.0.0'
            $tlsIn = (Read-Host "Dis erisimde otomatik HTTPS/TLS (--tls) aktif edilsin mi? (Y/n) [y]").Trim().ToLowerInvariant()
            $EnableTLS = -not ($tlsIn -in @('n','no','h','hayir','0'))
        } else {
            $ExposePanel = $false
            if ($BindHost -eq '0.0.0.0') { $BindHost = '127.0.0.1' }
        }

        $fwDef = if ($NoFirewall) { 'n' } else { 'y' }
        $fwIn = (Read-Host "Servis portlari (Web 80/443, Mail, SFTP, DNS) Firewall'da otomatik acilsin mi? (y/n) [$fwDef]").Trim().ToLowerInvariant()
        if (-not $fwIn) { $fwIn = $fwDef }
        $NoFirewall = ($fwIn -in @('n','no','h','hayir','0'))

        if (-not $NoFirewall) {
            $extraIn = (Read-Host "Ekstra acilacak ozel TCP portlari (orn: 22,3306 - bos = yok) [$OpenPorts]").Trim()
            if ($extraIn) { $OpenPorts = $extraIn }
        }
    } else {
        Write-Host "[  OK  ] Tek tikla guvenli varsayilan kurulum secildi ($Profile, 127.0.0.1:${Port})." -ForegroundColor Green
    }
    Write-Host ""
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

    Write-Host "[TulparOS] Running installer (profile=$Profile, host=$BindHost, port=$Port, expose=$ExposePanel, root=$RootDir)..." -ForegroundColor Cyan
    $InstallArgs = @('install', '--profile', $Profile, '--host', $BindHost, '--port', "$Port", '--root', $RootDir)
    if ($ExposePanel) { $InstallArgs += '--expose-panel' }
    if ($EnableTLS) { $InstallArgs += '--tls' }
    if ($NoFirewall) {
        $InstallArgs += '--no-firewall'
    } elseif ($OpenPorts) {
        $InstallArgs += @('--open-ports', ($OpenPorts -replace '\s+', ''))
    }
    & $BinPath @InstallArgs
    if ($LASTEXITCODE -ne 0) {
        throw "tulpar install exited with code $LASTEXITCODE"
    }

    $ServerIP = '127.0.0.1'
    $Scheme = if ($EnableTLS) { 'https' } else { 'http' }
    if ($ExposePanel) {
        Write-Host "Panel exposed on ${Scheme}://0.0.0.0:$Port (configure custom domain & Stealth Path before production traffic)."
    } else {
        Write-Host "Use the local browser or an SSH tunnel (ssh -N -L ${Port}:127.0.0.1:${Port} user@server). Configure HTTPS before external access."
    }
    Write-Host ""
    Write-Host "==================================================================" -ForegroundColor Green
    Write-Host "  TulparOS installation completed!" -ForegroundColor Green
    Write-Host "  Panel URL   : ${Scheme}://${ServerIP}:${Port}"
    Write-Host "  Webmail URL : ${Scheme}://${ServerIP}:${Port}/webmail"
    Write-Host "  Profile     : $Profile"
    Write-Host "  Install Dir : $RootDir"
    Write-Host "  Setup Token : Printed above (or read $RootDir\data\setup.token)"
    Write-Host ""
    Write-Host "  Update anytime       : $RootDir\bin\tulpar.exe update --latest --restart"
    Write-Host "  Zero-Trace uninstall : $RootDir\bin\tulpar.exe uninstall --yes"
    Write-Host "==================================================================" -ForegroundColor Green
} finally {
    Remove-Item -Path $TmpDir -Recurse -Force -ErrorAction SilentlyContinue
}
