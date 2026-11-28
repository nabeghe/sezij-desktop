$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $root

$outDir = Join-Path $root "build"
New-Item -ItemType Directory -Force -Path $outDir | Out-Null

# 1. Compile Windows PE resources (.rc -> .syso) for both binaries.
$windres = Get-Command windres -ErrorAction SilentlyContinue
if (-not $windres) {
    throw "windres not found on PATH. Install MinGW-w64 (or Strawberry Perl) to compile .rc resources."
}

Write-Host "Compiling Windows resources..."
& $windres.Source -i "resources/app.rc" -O coff -F pe-x86-64 -o "cmd/sezji/resource_windows_amd64.syso"
if ($LASTEXITCODE -ne 0) { throw "windres failed for resources/app.rc" }

& $windres.Source -i "resources/setup.rc" -O coff -F pe-x86-64 -o "cmd/setup/resource_windows_amd64.syso"
if ($LASTEXITCODE -ne 0) { throw "windres failed for resources/setup.rc" }

# 2. Build pure-Go Windows GUI executables (CGO_ENABLED=0).
$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"

$sezjiExe = Join-Path $outDir "sezji.exe"
$setupExe = Join-Path $outDir "setup.exe"

Write-Host "Building sezji.exe..."
go build -trimpath -ldflags="-s -w -H windowsgui -buildid=" -o $sezjiExe ./cmd/sezji
if ($LASTEXITCODE -ne 0) { throw "go build failed for sezji.exe" }

Write-Host "Building setup.exe..."
go build -trimpath -ldflags="-s -w -H windowsgui -buildid=" -o $setupExe ./cmd/setup
if ($LASTEXITCODE -ne 0) { throw "go build failed for setup.exe" }

# 3. Compress executables with UPX before appending the overlay (if upx is available).
$upxPath = $null
$upxCmd = Get-Command upx -ErrorAction SilentlyContinue
if ($upxCmd) {
    $upxPath = $upxCmd.Source
} else {
    $wingetLink = Join-Path $env:LOCALAPPDATA "Microsoft\WinGet\Links\upx.exe"
    if (Test-Path $wingetLink) {
        $upxPath = $wingetLink
    } else {
        $pkgUpx = Get-ChildItem (Join-Path $env:LOCALAPPDATA "Microsoft\WinGet\Packages") -Filter "upx.exe" -Recurse -ErrorAction SilentlyContinue | Select-Object -First 1
        if ($pkgUpx) { $upxPath = $pkgUpx.FullName }
    }
}
if ($upxPath) {
    Write-Host "Compressing executables with UPX..."
    & $upxPath --best --lzma --force-overwrite $sezjiExe
    if ($LASTEXITCODE -ne 0) { throw "upx failed for sezji.exe" }
    & $upxPath --best --lzma --force-overwrite $setupExe
    if ($LASTEXITCODE -ne 0) { throw "upx failed for setup.exe" }
} else {
    Write-Warning "upx not found; skipping binary compression."
}

# 4. Append sezji.exe payload overlay to setup.exe:
#    [sezji.exe bytes][magic "SEZJIPY1"][uint64le payload size]
Write-Host "Appending sezji.exe payload overlay to setup.exe..."
$payloadBytes = [System.IO.File]::ReadAllBytes($sezjiExe)
$setupBytes = [System.IO.File]::ReadAllBytes($setupExe)
$magicBytes = [System.Text.Encoding]::ASCII.GetBytes("SEZJIPY1")

$keep = $setupBytes.Length
if ($setupBytes.Length -ge 16) {
    $isMagic = $true
    for ($i = 0; $i -lt 8; $i++) {
        if ($setupBytes[$setupBytes.Length - 16 + $i] -ne $magicBytes[$i]) {
            $isMagic = $false
            break
        }
    }
    if ($isMagic) {
        $prevSize = [System.BitConverter]::ToUInt64($setupBytes, $setupBytes.Length - 8)
        if ($prevSize -le [uint64]($keep - 16)) {
            $keep = $keep - 16 - [int]$prevSize
        }
    }
}

$sizeBytes = [System.BitConverter]::GetBytes([uint64]$payloadBytes.Length)
$stream = [System.IO.File]::Open($setupExe, [System.IO.FileMode]::Create, [System.IO.FileAccess]::Write)
try {
    $stream.Write($setupBytes, 0, $keep)
    $stream.Write($payloadBytes, 0, $payloadBytes.Length)
    $stream.Write($magicBytes, 0, $magicBytes.Length)
    $stream.Write($sizeBytes, 0, $sizeBytes.Length)
} finally {
    $stream.Dispose()
}

Write-Host "Build complete:"
Get-Item $sezjiExe, $setupExe | Format-Table Name, Length, LastWriteTime
