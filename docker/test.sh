#!/bin/sh
set -eu
cd /src
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	echo "gofmt needed:" "$unformatted"
	exit 1
fi
go vet ./...
GOOS=js GOARCH=wasm go vet ./cmd/wasm
go test ./...
go test -run xxx -fuzz FuzzRoundTrip -fuzztime 30s .
go test -run xxx -fuzz FuzzDecompress -fuzztime 30s .
go test -run xxx -fuzz FuzzPreprocess -fuzztime 15s ./internal/codec
go test -run xxx -bench . -benchmem .
