# GoTrade installer for Windows.
# Builds GoTrade.exe, adds it to the user PATH, records the source checkout for
# `GoTrade upgrade`, and copies .env into the per-user config directory.
$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $Root

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    Write-Host "GoTrade needs Go 1.22 or newer." -ForegroundColor Red
    Write-Host "Install Go from https://go.dev/dl/, then run: .\install.ps1"
    exit 1
}

$InstallDir = Join-Path $env:LOCALAPPDATA "GoTrade\bin"
$ConfigDir = Join-Path $env:APPDATA "gotrade"
$Bin = Join-Path $InstallDir "GoTrade.exe"
$Tmp = Join-Path $InstallDir ".GoTrade.build.exe"
New-Item -ItemType Directory -Force $InstallDir | Out-Null
New-Item -ItemType Directory -Force $ConfigDir | Out-Null

Write-Host "Building GoTrade..." -ForegroundColor DarkGray
if (Test-Path $Tmp) { Remove-Item -Force $Tmp }
& go build -trimpath -ldflags "-s -w" -o $Tmp ./cmd/gotrade
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
& $Tmp --version | Out-Null
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Move-Item -Force $Tmp $Bin

# Record the source checkout and installed path for `GoTrade upgrade`.
$InstallInfo = [ordered]@{
    source_dir = $Root
    bin_path   = $Bin
}
$Json = $InstallInfo | ConvertTo-Json
$Utf8NoBom = New-Object System.Text.UTF8Encoding($false)
[System.IO.File]::WriteAllText((Join-Path $ConfigDir "install.json"), $Json, $Utf8NoBom)

# Copy the key into the per-user config without printing its contents.
$SourceEnv = Join-Path $Root ".env"
$TargetEnv = Join-Path $ConfigDir ".env"
if ((Test-Path $SourceEnv) -and -not (Test-Path $TargetEnv)) {
    Copy-Item $SourceEnv $TargetEnv
    Write-Host "Copied .env to $TargetEnv"
} elseif (-not (Test-Path $TargetEnv)) {
    Write-Host ""
    Write-Host "No .env found yet. Create $TargetEnv with:" -ForegroundColor Yellow
    Write-Host "  FINNHUB_API_KEY=your_free_key"
}

# Add to the user PATH once. New terminals pick it up automatically.
$UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
$Parts = @()
if (-not [string]::IsNullOrWhiteSpace($UserPath)) {
    $Parts = $UserPath.Split(";") | Where-Object { $_ -ne "" }
}
if ($Parts -notcontains $InstallDir) {
    $NewPath = if ($Parts.Count -eq 0) { $InstallDir } else { ($Parts -join ";") + ";" + $InstallDir }
    [Environment]::SetEnvironmentVariable("Path", $NewPath, "User")
    $env:Path = $env:Path + ";" + $InstallDir
    Write-Host "Added $InstallDir to your user PATH."
    Write-Host "Open a new terminal to use the single command: GoTrade"
}

Write-Host ""
Write-Host "Installed: $Bin" -ForegroundColor Green
Write-Host "Run now:     `"$Bin`""
Write-Host "After a new terminal: GoTrade"
Write-Host ""
Write-Host "Verify the key: GoTrade --check"
Write-Host "Upgrade later:  GoTrade upgrade"
