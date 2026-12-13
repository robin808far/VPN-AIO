#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
export GOWORK=off GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off GOVCS='*:off'
if [ "${1:-}" = "--require-native" ]; then
    target_os=$(go env GOOS)
    target_arch=$(go env GOARCH)
    host_os=$(go env GOHOSTOS)
    host_arch=$(go env GOHOSTARCH)
    native_cgo=$(go env CGO_ENABLED)
    if [ "$native_cgo" != 1 ] || [ "$target_os" != linux ] ||
       [ "$target_os" != "$host_os" ] || [ "$target_arch" != "$host_arch" ]; then
        echo 'BLOCKED: native acceptance requires matching Linux host/target, CGO_ENABLED=1 and a C compiler. Cross-build and Windows are not native lifecycle acceptance.' >&2
        exit 3
    fi
    case "$target_arch" in
        amd64|arm64) ;;
        *) echo 'BLOCKED: native acceptance supports Linux/amd64 and Linux/arm64 only.' >&2; exit 3 ;;
    esac
fi
go test -mod=readonly -count=1 -timeout 2m ./...
go vet -mod=readonly ./...
go build -mod=readonly ./cmd/smartdnsd ./cmd/smartdnsctl
if [ "$(go env CGO_ENABLED)" != 1 ]; then
    echo 'Native SQLite integration: BLOCKED (non-CGO build).'
fi
