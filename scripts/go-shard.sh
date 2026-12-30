#!/usr/bin/env bash
# go-shard.sh i/N — the -run pattern of shard i of N of cmd/swarm's tests, for go.yml and macos.yml:
#   go test -run "$(scripts/go-shard.sh 2/4)" ./cmd/swarm
# The shard takes every Nth test of `go test -list`, so a new test lands in a shard with no list to update.
# A shard with no test, or a list that cannot be read, fails: an empty -run pattern would run every test.
# tests/go_shard_test.sh holds that the shards together run each listed test once.
set -euo pipefail

shard="${1:-}"
if ! [[ "${shard}" =~ ^([0-9]+)/([0-9]+)$ ]]; then
  echo "usage: go-shard.sh i/N" >&2
  exit 2
fi
i="${BASH_REMATCH[1]}" n="${BASH_REMATCH[2]}"
if [ "${i}" -lt 1 ] || [ "${i}" -gt "${n}" ]; then
  echo "go-shard.sh: shard ${shard} is not i/N with 1 <= i <= N" >&2
  exit 2
fi

cd "$(dirname "${BASH_SOURCE[0]}")/.." || exit 1
list="$(go test -list . ./cmd/swarm)"
# Benchmarks never run without -bench; a name is a plain identifier, so the pattern needs no quoting.
names="$(grep -E '^(Test|Example|Fuzz)[A-Za-z0-9_]*$' <<<"${list}" | awk -v i="${i}" -v n="${n}" 'NR % n == i % n' | paste -sd'|' -)"
if [ -z "${names}" ]; then
  echo "go-shard.sh: shard ${shard} has no test" >&2
  exit 1
fi
echo "^(${names})\$"
