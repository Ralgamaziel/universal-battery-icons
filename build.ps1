param(
    # x.y.z; defaults to the version currently in versioninfo.json
    [string]$Version
)

$ErrorActionPreference = "Stop"
Set-Location -LiteralPath $PSScriptRoot

$versionInfoPath = Join-Path $PSScriptRoot "versioninfo.json"
$versionInfoOriginal = [System.IO.File]::ReadAllText($versionInfoPath)
$versionInfo = $versionInfoOriginal | ConvertFrom-Json

if ([string]::IsNullOrEmpty($Version)) {
    $Version = $versionInfo.StringFileInfo.ProductVersion
}
if ($Version -notmatch '^\d+\.\d+\.\d+$') {
    throw "Version must be in format x.y.z (e.g., 1.0.0)"
}
$major, $minor, $patch = $Version -split '\.' | ForEach-Object { [int]$_ }

$outputDir = Join-Path $PSScriptRoot "bin"
$outputExe = Join-Path $outputDir "universal-battery-icons.exe"

Write-Host "Building Universal Battery Icons v$Version" -ForegroundColor Cyan

# Pure Go: no C compiler needed.
$env:CGO_ENABLED = "0"

Write-Host "Running tests..." -ForegroundColor Yellow
go test ./...
if ($LASTEXITCODE -ne 0) { throw "tests failed" }

if (!(Get-Command goversioninfo -ErrorAction SilentlyContinue)) {
    $gobin = go env GOBIN
    if ([string]::IsNullOrEmpty($gobin)) { $gobin = Join-Path (go env GOPATH) "bin" }
    $env:PATH = "$gobin;$env:PATH"
    if (!(Get-Command goversioninfo -ErrorAction SilentlyContinue)) {
        Write-Host "Installing goversioninfo..." -ForegroundColor Yellow
        go install github.com/josephspurrier/goversioninfo/cmd/goversioninfo@latest
        if ($LASTEXITCODE -ne 0) { throw "Could not install goversioninfo" }
    }
}

$buildCompleted = $false
try {
    foreach ($v in @($versionInfo.FixedFileInfo.FileVersion, $versionInfo.FixedFileInfo.ProductVersion)) {
        $v.Major = $major; $v.Minor = $minor; $v.Patch = $patch; $v.Build = 0
    }
    $versionInfo.StringFileInfo.FileVersion = "$Version.0"
    $versionInfo.StringFileInfo.ProductVersion = $Version
    $json = $versionInfo | ConvertTo-Json -Depth 10
    [System.IO.File]::WriteAllText($versionInfoPath, $json, (New-Object System.Text.UTF8Encoding($false)))

    Write-Host "Generating Windows version resources..." -ForegroundColor Yellow
    goversioninfo -64 -icon "icon.ico" -manifest "manifest.xml" -o "resource.syso"
    if ($LASTEXITCODE -ne 0) { throw "goversioninfo failed" }

    New-Item -ItemType Directory -Path $outputDir -Force | Out-Null
    Write-Host "Building $outputExe..." -ForegroundColor Yellow
    go build -ldflags="-H=windowsgui -s -w -buildid= -X main.version=$Version" -trimpath -buildvcs=false -o $outputExe .
    if ($LASTEXITCODE -ne 0) { throw "go build failed (if the app is running, quit it first)" }

    $size = [math]::Round((Get-Item -LiteralPath $outputExe).Length / 1MB, 2)
    Write-Host "`nv$Version built successfully!" -ForegroundColor Green
    Write-Host "Output: $outputExe ($size MB)" -ForegroundColor Cyan
    $buildCompleted = $true
}
finally {
    if (-not $buildCompleted) {
        [System.IO.File]::WriteAllText($versionInfoPath, $versionInfoOriginal, (New-Object System.Text.UTF8Encoding($false)))
    }
}
