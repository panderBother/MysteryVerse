[CmdletBinding()]
param()

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$failures = New-Object System.Collections.Generic.List[string]

function Write-Check {
    param(
        [string]$Name,
        [string]$Status,
        [string]$Detail
    )
    Write-Host ("[{0}] {1}: {2}" -f $Status, $Name, $Detail)
}

$os = Get-CimInstance Win32_OperatingSystem
Write-Check -Name "Windows" -Status "INFO" `
    -Detail "$($os.Caption) build $($os.BuildNumber)"

$principal = New-Object Security.Principal.WindowsPrincipal(
    [Security.Principal.WindowsIdentity]::GetCurrent()
)
$isAdmin = $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
Write-Check -Name "Elevation" -Status "INFO" -Detail "IsAdmin=$isAdmin"

$wsl = Get-Command wsl.exe -ErrorAction SilentlyContinue
if ($wsl) {
    try {
        $distros = (& wsl.exe -l -q 2>$null) -split "`r?`n" | Where-Object { $_.Trim() }
        Write-Check -Name "WSL" -Status "PASS" `
            -Detail ("installed; distros=" + ($distros -join ","))
    }
    catch {
        Write-Check -Name "WSL" -Status "WARN" -Detail "wsl.exe exists but status is unreadable"
    }
}
else {
    Write-Check -Name "WSL" -Status "WARN" -Detail "wsl.exe not found"
}

$docker = Get-Command docker -ErrorAction SilentlyContinue
if (-not $docker) {
    Write-Check -Name "Docker CLI" -Status "FAIL" -Detail "docker command not found"
    $failures.Add("Docker CLI is unavailable.")
}
else {
    Write-Check -Name "Docker CLI" -Status "PASS" -Detail $docker.Source
    try {
        $version = (& docker --version 2>&1 | Out-String).Trim()
        Write-Check -Name "Docker version" -Status "PASS" -Detail $version
    }
    catch {
        Write-Check -Name "Docker version" -Status "FAIL" -Detail $_.Exception.Message
        $failures.Add("docker --version failed.")
    }

    try {
        $composeVersion = (& docker compose version 2>&1 | Out-String).Trim()
        Write-Check -Name "Compose plugin" -Status "PASS" -Detail $composeVersion
    }
    catch {
        Write-Check -Name "Compose plugin" -Status "FAIL" `
            -Detail "docker compose is unavailable"
        $failures.Add("Docker Compose plugin is unavailable.")
    }

    try {
        & docker info *> $null
        if ($LASTEXITCODE -ne 0) {
            throw "docker info exited with $LASTEXITCODE"
        }
        Write-Check -Name "Docker daemon" -Status "PASS" -Detail "reachable"
    }
    catch {
        Write-Check -Name "Docker daemon" -Status "FAIL" `
            -Detail $_.Exception.Message
        $failures.Add("Docker daemon is unavailable.")
    }
}

foreach ($port in @(3307, 6379, 8080, 5173)) {
    $listener = Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue |
        Select-Object -First 1
    if ($listener) {
        Write-Check -Name "Host port $port" -Status "WARN" `
            -Detail "already in use by process $($listener.OwningProcess)"
    }
    else {
        Write-Check -Name "Host port $port" -Status "PASS" -Detail "available"
    }
}

if (Test-Path -LiteralPath (Join-Path $Root ".env")) {
    Write-Check -Name ".env" -Status "PASS" -Detail "present"
}
else {
    Write-Check -Name ".env" -Status "INFO" `
        -Detail "not present; Compose development defaults will be used"
}

if ($docker -and -not $failures.Contains("Docker Compose plugin is unavailable.")) {
    Push-Location $Root
    try {
        & docker compose config --quiet
        if ($LASTEXITCODE -ne 0) {
            throw "docker compose config --quiet exited with $LASTEXITCODE"
        }
        $services = (& docker compose config --services 2>$null) -split "`r?`n" |
            Where-Object { $_.Trim() }
        $required = @("mysql", "redis", "migration", "db-seed", "api", "web")
        $missing = $required | Where-Object { $_ -notin $services }
        if ($missing) {
            throw "Compose is missing services: $($missing -join ', ')"
        }
        Write-Check -Name "Compose config" -Status "PASS" `
            -Detail ("services=" + ($required -join ","))
    }
    catch {
        Write-Check -Name "Compose config" -Status "FAIL" `
            -Detail $_.Exception.Message
        $failures.Add("Compose configuration validation failed.")
    }
    finally {
        Pop-Location
    }
}

if ($failures.Count -gt 0) {
    Write-Host ""
    Write-Host "Docker runtime is not ready:" -ForegroundColor Yellow
    $failures | ForEach-Object { Write-Host " - $_" -ForegroundColor Yellow }
    Write-Host ""
    Write-Host "Required owner/admin action:" -ForegroundColor Cyan
    Write-Host "1. In an elevated PowerShell run:"
    Write-Host "   winget install --id Docker.DockerDesktop -e --accept-package-agreements --accept-source-agreements"
    Write-Host "2. Start Docker Desktop and enable WSL integration for Ubuntu."
    Write-Host "3. Reopen the terminal, then run:"
    Write-Host "   ./scripts/docker-preflight.ps1"
    Write-Host "   docker compose up --build"
    Write-Host "   ./scripts/playable-smoke.ps1"
    exit 1
}

Write-Host "Docker runtime preflight passed." -ForegroundColor Green
