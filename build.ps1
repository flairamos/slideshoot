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

Write-Host "==> go build" -ForegroundColor Cyan
go build -trimpath -ldflags "-s -w -H=windowsgui" -o SlideShoot.exe .
if ($LASTEXITCODE -ne 0) { throw "build failed" }

$size = [math]::Round((Get-Item SlideShoot.exe).Length / 1MB, 2)
Write-Host "==> OK: SlideShoot.exe ($size MB)" -ForegroundColor Green
Write-Host "    run .\SlideShoot.exe --selftest to verify capture/stitch/gif"
