# Build SlideShoot.exe (no console window)
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

Write-Host "==> go fmt" -ForegroundColor Cyan
gofmt -w .

Write-Host "==> go vet (informational)" -ForegroundColor Cyan
# Win32 returns pointers as uintptr, which vet's unsafeptr check flags; that is
# expected here, so vet must not fail the build.
$prev = $ErrorActionPreference
$ErrorActionPreference = "Continue"
go vet ./... 2>&1 | Out-Null
$ErrorActionPreference = $prev

# Windows resources: application icon + DPI/manifest. rsrc is optional; the
# generated rsrc.syso is committed so a plain `go build` also gets the icon.
$rsrc = (Get-Command rsrc -ErrorAction SilentlyContinue).Source
if (-not $rsrc) {
    $candidate = Join-Path (go env GOPATH) "bin\rsrc.exe"
    if (Test-Path $candidate) { $rsrc = $candidate }
}
if ($rsrc) {
    Write-Host "==> rsrc (icon + manifest)" -ForegroundColor Cyan
    & $rsrc -ico assets\logo.ico -manifest assets\SlideShoot.manifest -o rsrc.syso
    if ($LASTEXITCODE -ne 0) { throw "rsrc failed" }
} elseif (-not (Test-Path rsrc.syso)) {
    Write-Host "==> rsrc not found and rsrc.syso missing: the exe will have no icon" -ForegroundColor Yellow
}

Write-Host "==> go build" -ForegroundColor Cyan
go build -trimpath -ldflags "-s -w -H=windowsgui" -o SlideShoot.exe .
if ($LASTEXITCODE -ne 0) { throw "build failed" }

$size = [math]::Round((Get-Item SlideShoot.exe).Length / 1MB, 2)
Write-Host "==> OK: SlideShoot.exe ($size MB)" -ForegroundColor Green
Write-Host "    run .\SlideShoot.exe --selftest to verify capture/stitch/gif"
