#!/bin/sh
set -eu
cd /src
mix=/tmp/pgo-mix.txt
cat testdata/*.txt > "$mix"
if [ -d /corpus/export/large ]; then
	cat /corpus/export/large/0.txt /corpus/export/medium/1*.txt >> "$mix"
fi
MIZAN_BENCH_FILE="$mix" go test -run xxx -bench 'BenchmarkFile|Micro|Stream' -benchtime 3s -cpuprofile /tmp/mizan.pgo -o /tmp/mizan.test .
for d in cmd/mizan cmd/mizan-bench cmd/wasm; do
	cp /tmp/mizan.pgo "$d/default.pgo"
done
ls -l cmd/*/default.pgo
