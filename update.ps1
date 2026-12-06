# Fast-forward the GoTrade checkout and rebuild GoTrade.exe.
# If the target executable is running (including `GoTrade upgrade` itself), a
# detached helper waits for the process to exit and then replaces the binary.
param(
    [string]$SourceRoot = "",
    [string]$BinPath = "",
    [int]$CurrentPID = 0
)

$ErrorActionPreference = "Stop"
$ScriptRoot = Split-Path -Parent $MyInvocation.MyCommand.Path

if ([string]::IsNullOrWhiteSpace($SourceRoot)) { $SourceRoot = $ScriptRoot }
if ([string]::IsNullOrWhiteSpace($BinPath)) {
    $InfoPath = Join-Path $env:APPDATA "gotrade\install.json"
    if (Test-Path $InfoPath) {
        try {
            $Info = Get-Content -Raw $InfoPath | ConvertFrom-Json
            if (-not [string]::IsNullOrWhiteSpace($Info.bin_path)) { $BinPath = $Info.bin_path }
        } catch { }
    }
    if ([string]::IsNullOrWhiteSpace($BinPath)) {
        $BinPath = Join-Path $env:LOCALAPPDATA "GoTrade\bin\GoTrade.exe"
    }
}

if ([string]::IsNullOrWhiteSpace($BinPath)) {
    Write-Host "Could not determine the installed GoTrade binary; pass -BinPath." -ForegroundColor Red
    exit 1
}

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    Write-Host "GoTrade upgrade needs Go 1.22 or newer." -ForegroundColor Red
    exit 1
}
if (-not (Get-Command git -ErrorAction SilentlyContinue)) {
    Write-Host "GoTrade upgrade needs git." -ForegroundColor Red
    exit 1
}

$SourceRoot = (Resolve-Path $SourceRoot).Path
Set-Location $SourceRoot

if (-not (Test-Path (Join-Path $SourceRoot ".git"))) {
    Write-Host "Not a Git checkout: $SourceRoot" -ForegroundColor Red
    exit 1
}

$null = & git remote get-url origin 2>$null
if ($LASTEXITCODE -ne 0) {
    Write-Host "No origin remote configured in $SourceRoot" -ForegroundColor Red
    exit 1
}

$Dirty = & git status --porcelain
if ($LASTEXITCODE -ne 0) { exit 1 }
if ($Dirty) {
    Write-Host "Local changes are present. Commit or stash them before upgrading:" -ForegroundColor Yellow
    & git status --short
    exit 1
}

Write-Host "Fetching origin..." -ForegroundColor DarkGray
& git fetch --prune --quiet
if ($LASTEXITCODE -ne 0) { exit 1 }

$Upstream = (& git rev-parse --abbrev-ref --symbolic-full-name '@{u}' 2>$null)
if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($Upstream)) {
    foreach ($Candidate in @("origin/main", "origin/master")) {
        & git rev-parse --verify --quiet $Candidate >$null 2>&1
        if ($LASTEXITCODE -eq 0) { $Upstream = $Candidate; break }
    }
}
if ([string]::IsNullOrWhiteSpace($Upstream)) {
    Write-Host "No upstream branch found; set one with git branch --set-upstream-to." -ForegroundColor Red
    exit 1
}

$Local = (& git rev-parse HEAD).Trim()
$Remote = (& git rev-parse $Upstream).Trim()
if ($Local -eq $Remote) {
    Write-Host "Already up to date ($($Local.Substring(0, 7)))."
    if (Test-Path $BinPath) { exit 0 }
    Write-Host "Installed binary is missing; rebuilding..."
} else {
    & git merge-base --is-ancestor $Local $Remote
    if ($LASTEXITCODE -eq 0) {
        Write-Host "Updating $($Local.Substring(0, 7)) -> $($Remote.Substring(0, 7))..."
        & git merge --ff-only --quiet $Upstream
        if ($LASTEXITCODE -ne 0) { exit 1 }
    } else {
        & git merge-base --is-ancestor $Remote $Local
        if ($LASTEXITCODE -eq 0) {
            Write-Host "Local branch is ahead of $Upstream; rebuilding from the local checkout."
        } else {
            Write-Host "Local branch has diverged from $Upstream." -ForegroundColor Yellow
            Write-Host "Merge or rebase first; refusing to discard work."
            exit 1
        }
    }
}

$BinDir = Split-Path -Parent $BinPath
New-Item -ItemType Directory -Force $BinDir | Out-Null
$NewBin = "$BinPath.new.exe"
if (Test-Path $NewBin) { Remove-Item -Force $NewBin }

Write-Host "Building GoTrade..." -ForegroundColor DarkGray
& go build -trimpath -ldflags "-s -w" -o $NewBin ./cmd/gotrade
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
& $NewBin --version | Out-Null
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$Moved = $false
try {
    Move-Item -Force $NewBin $BinPath -ErrorAction Stop
    $Moved = $true
} catch {
    $Moved = $false
}

if ($Moved) {
    Write-Host "Upgraded: $BinPath" -ForegroundColor Green
    & $BinPath --version
    exit 0
}

if ($CurrentPID -le 0) {
    Write-Host "The binary is in use. Close GoTrade and run the updater again." -ForegroundColor Yellow
    Write-Host "Staged build: $NewBin"
    exit 1
}

# The running executable is locked. Stage a helper that replaces it after exit.
$Helper = Join-Path $env:TEMP ("gotrade-update-" + [guid]::NewGuid().ToString("N") + ".cmd")
$Lines = @(
    '@echo off',
    'setlocal',
    ':wait',
    ('tasklist /FI "PID eq ' + $CurrentPID + '" 2>nul | find /I "GoTrade.exe" >nul'),
    'if not errorlevel 1 (',
    '  timeout /t 1 /nobreak >nul',
    '  goto wait',
    ')',
    ('move /Y "' + $NewBin + '" "' + $BinPath + '" >nul'),
    'del "%~f0" >nul 2>&1'
)
[System.IO.File]::WriteAllLines($Helper, $Lines)
Start-Process -FilePath $env:ComSpec -ArgumentList @("/c", "`"$Helper`"") -WindowStyle Hidden
Write-Host "Update staged." -ForegroundColor Green
Write-Host "The running GoTrade will be replaced after it exits. Run GoTrade again."
exit 0
