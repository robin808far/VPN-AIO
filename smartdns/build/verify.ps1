param([switch]$RequireNative)
$ErrorActionPreference = 'Stop'
$moduleRoot = Split-Path $PSScriptRoot -Parent
Push-Location $moduleRoot
try {
    $env:GOWORK = 'off'
    $env:GOTOOLCHAIN = 'local'
    $env:GOPROXY = 'off'
    $env:GOSUMDB = 'off'
    $env:GOVCS = '*:off'
    if ($RequireNative) {
        $native = go env -json GOOS GOARCH GOHOSTOS GOHOSTARCH CGO_ENABLED | ConvertFrom-Json
        if ($LASTEXITCODE -ne 0 -or $native.CGO_ENABLED -ne '1' -or
            $native.GOOS -ne 'linux' -or $native.GOARCH -notin @('amd64', 'arm64') -or
            $native.GOOS -ne $native.GOHOSTOS -or $native.GOARCH -ne $native.GOHOSTARCH) {
            throw 'BLOCKED: native acceptance requires Linux/amd64 or Linux/arm64 on the matching host, CGO_ENABLED=1 and a C compiler. Cross-build and Windows are not native lifecycle acceptance.'
        }
    }
    go test -mod=readonly -count=1 -timeout 2m ./...
    if ($LASTEXITCODE -ne 0) { throw 'SmartDNS tests failed' }
    go vet -mod=readonly ./...
    if ($LASTEXITCODE -ne 0) { throw 'SmartDNS vet failed' }
    go build -mod=readonly ./cmd/smartdnsd ./cmd/smartdnsctl
    if ($LASTEXITCODE -ne 0) { throw 'SmartDNS build failed' }
    if ((go env CGO_ENABLED) -ne '1') { Write-Output 'Native SQLite integration: BLOCKED (non-CGO build).' }
} finally { Pop-Location }
