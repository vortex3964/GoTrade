# GoTrade launcher for Windows: build only when needed, then run.
$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $Root

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    Write-Host "GoTrade needs Go 1.22 or newer." -ForegroundColor Red
    Write-Host "Install Go from https://go.dev/dl/, then run: .\run.ps1"
    exit 1
}

$OutDir = Join-Path $Root ".gotrade"
$Bin = Join-Path $OutDir "GoTrade.exe"
New-Item -ItemType Directory -Force $OutDir | Out-Null

$NeedBuild = -not (Test-Path $Bin)
if (-not $NeedBuild) {
    $BinTime = (Get-Item $Bin).LastWriteTimeUtc
    $newer = Get-ChildItem cmd, internal -Recurse -File |
        Where-Object { $_.LastWriteTimeUtc -gt $BinTime } |
        Select-Object -First 1
    if ($newer) { $NeedBuild = $true }
    if ((Get-Item go.mod).LastWriteTimeUtc -gt $BinTime) { $NeedBuild = $true }
}

if ($NeedBuild) {
    Write-Host "Building GoTrade..." -ForegroundColor DarkGray
    & go build -trimpath -o $Bin ./cmd/gotrade
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}

& $Bin @args
exit $LASTEXITCODE
