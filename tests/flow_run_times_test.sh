#!/usr/bin/env bash
# flow_run_times_test.sh — flow's run_times section, on a fixture run-times.tsv: per command, its
# runs, median and p90 (nearest rank) seconds and the share over 60 s in the window, torn rows and
# rows outside it left out; a line with no row in the window, and one with no log. After it, the
# by-load block: per command and 1-minute load band (<10, 10-20, 20+, -), its runs and median, with
# loads just below, at and just above 10 and 20 each in its band. A dash row, which a log may hold
# from before dash was deleted, counts nowhere. Then status and next each append one row to
# .swarm/run-times.tsv (start, command, seconds, load) and no events.tsv line, in a small fixture
# project A (one active epic, one ready story; herdr and gh stubbed to fail). _step and wait --lead 0
# append none. A run that cannot write its row still exits as it would and says nothing of it. TZ is UTC.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
export TZ=UTC

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0
check() { # <name> <output> <exact expected output>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}

# The claude stub goes first on PATH, so no run here reaches the real claude; herdr and gh fail. No global or system git config (hooksPath,
# signing): the same git here and in CI.
mkdir -p "${ROOT}/stub-bin" "${ROOT}/tmp"
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${ROOT}/stub-bin/claude"
for b in herdr gh; do printf '#!/bin/sh\nexit 1\n' > "${ROOT}/stub-bin/${b}"; done
chmod +x "${ROOT}/stub-bin/"*
export PATH="${ROOT}/stub-bin:${PATH}" TMPDIR="${ROOT}/tmp" CLAUDE_PROJECTS_DIR="${ROOT}/projects"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
unset COLUMNS LINES HERDR_ENV HERDR_PANE_ID

# The section, on a fixture log: next takes 1 to 10 s, status 30, 61 and 90 s; a status row the day
# before the window, dash rows, a torn row (no newline) and rows that do not parse count nowhere.
P="${ROOT}/flow"
mkdir -p "${P}/.swarm"
git -C "${P}" init -q
section() { (cd "${P}" && env -u SWARM_PROJECT SWARM_FLOW_SECTIONS=run_times bash "${SWARM}" flow "$@" | grep -v '^## run_times$'); }
check "with no log it says so" "$(section)" "no run times logged: no ${P}/.swarm/run-times.tsv yet (status and next write it)"
{
  for s in 7 1 10 3 5 2 9 4 8 6; do printf '2026-10-02T09:00:00Z\tnext\t%s.000\t1.50\n' "${s}"; done
  printf '2026-10-02T10:00:00Z\tstatus\t%s\t-\n' 30.000 61.000 90.000
  printf '2026-10-01T23:59:59Z\tstatus\t500.000\t2.00\n'
  printf '2026-10-02T09:30:00Z\tdash\t3.000\t2.00\n'
  printf '2026-10-02T11:00:00Z\tdash\t%s\t2.00\n' slow nan inf -5.000
  printf '2026-10-02T11:00:00Z\tstatus \t1.000\t2.00\n'
  printf '2026-10-02T11:00:00Z\tdash\t1.000\n'
  printf 'yesterday\tdash\t1.000\t2.00\n'
  printf '2026-10-02T12:00:00Z\tdash\t2.000\t2.00'
} > "${P}/.swarm/run-times.tsv"
check "per command: runs, median and p90 seconds, the share over 60 s; then the by-load block" "$(section --since 2026-10-02)" \
  "$(printf 'command\truns\tmedian_s\tp90_s\tover_60s\nnext\t10\t5.50\t9.00\t0%%\nstatus\t3\t61.00\t90.00\t67%%\n\ncommand\tload\truns\tmedian_s\nnext\t<10\t10\t5.50\nstatus\t-\t3\t61.00')"
check "a row the day before the window counts once the window holds it" "$(section --since 2026-10-01 | sed '/^$/,$d' | grep '^status')" \
  "$(printf 'status\t4\t75.50\t500.00\t75%%')"
check "with no row in the window it says so" "$(section --since 2026-10-03)" "no run times logged in the window (2026-10-03 to 9999-12-30)"

# The by-load block, on status runs at loads 4, 12, 25 and -, two per band, and a dash row, which counts
# in neither: the first table is as it was before the block, then one row per command and band, in band
# order.
{
  printf '2026-10-02T09:00:00Z\tstatus\t%s\t4.00\n' 100.000 106.000
  printf '2026-10-02T09:00:00Z\tstatus\t%s\t12.00\n' 270.000 288.000
  printf '2026-10-02T09:00:00Z\tstatus\t%s\t25.00\n' 1100.000 1146.000
  printf '2026-10-02T09:00:00Z\tstatus\t%s\t-\n' 40.000 50.000
  printf '2026-10-02T09:00:00Z\tdash\t3.000\t25.00\n'
} > "${P}/.swarm/run-times.tsv"
out="$(section)"
check "the first table is unchanged by the block" "$(sed '/^$/,$d' <<< "${out}")" \
  "$(printf 'command\truns\tmedian_s\tp90_s\tover_60s\nstatus\t8\t188.00\t1146.00\t75%%')"
check "by load: per command and band, its runs and median" "$(sed '1,/^$/d' <<< "${out}")" \
  "$(printf 'command\tload\truns\tmedian_s\nstatus\t<10\t2\t103.00\nstatus\t10-20\t2\t279.00\nstatus\t20+\t2\t1123.00\nstatus\t-\t2\t45.00')"
# One row at <load>: the band its by-load row names.
band_of() {
  printf '2026-10-02T09:00:00Z\tstatus\t5.000\t%s\n' "$1" > "${P}/.swarm/run-times.tsv"
  section | sed '1,/^$/d' | awk -F'\t' '$1 == "status" { print $2 }'
}
check "a load of 9.99 is <10" "$(band_of 9.99)" "<10"
check "a load of 10.00 is 10-20" "$(band_of 10.00)" "10-20"
check "a load of 10.01 is 10-20" "$(band_of 10.01)" "10-20"
check "a load of 19.99 is 10-20" "$(band_of 19.99)" "10-20"
check "a load of 20.00 is 20+" "$(band_of 20.00)" "20+"
check "a load of 20.01 is 20+" "$(band_of 20.01)" "20+"

project() { # <dir> — a swarm project: config, board, one active epic, one ready story, one event, a commit
  mkdir -p "$1/.claude/swarm" "$1/.swarm" "$1/board/stories" "$1/board/epics"
  echo "board_dir = board" > "$1/.claude/swarm/config"
  echo "# Stories" > "$1/board/stories/README.md"
  printf -- '---\nstatus: active\n---\n\n# Core\n' > "$1/board/epics/core.md"
  printf -- '---\nstatus: ready\nkind: code\nepic: core\n---\n\n# Add the cache\n' > "$1/board/stories/s-a.md"
  printf '2026-10-01T00:00:00Z\tinit\t-\t-\tok\n' > "$1/.swarm/events.tsv"
  git -C "$1" init -q -b main
  git -C "$1" add -A && git -C "$1" -c user.name=t -c user.email=t@example.com commit -qm board
}
A="${ROOT}/alpha"
project "${A}"
sw() { (cd "${A}" && bash "${SWARM}" "$@" > /dev/null 2>&1) || true; }
times_a="${A}/.swarm/run-times.tsv"
rows() { if [[ -f "$1" ]]; then cut -f2 "$1" | tr '\n' ' '; fi; }
events_before="$(cat "${A}/.swarm/events.tsv")"

sw status
sw next
check "status and next each leave one row, in that order" "$(rows "${times_a}")" "status next "
check "they leave no events.tsv line" "$(cat "${A}/.swarm/events.tsv")" "${events_before}"
iso='^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$'
IFS=$'\t' read -r at cmd secs load <<< "$(head -1 "${times_a}")"
check "a row is a UTC start, the command, seconds to the millisecond and the load" \
  "$([[ ${at} =~ ${iso} && ${cmd} == status && ${secs} =~ ^[0-9]+\.[0-9]{3}$ && ${load} =~ ^[0-9]+(\.[0-9]+)?$ ]] && echo yes)" yes

: > "${times_a}"
sw _step
sw wait --lead 0
check "_step and wait --lead 0 leave no row" "$(rows "${times_a}")" ""

# A log no run can write to (a folder in its place): next still exits 0 with its step, and prints nothing of it.
sw_out() { (cd "${A}" && bash "${SWARM}" next 2>&1); }
want="$(sw_out)" || true
rm -f "${times_a}"; mkdir "${times_a}"
rc=0; out="$(sw_out)" || rc=$?
check "with a log it cannot write, next exits 0 and prints what it did before" "${rc}|${out}" "0|${want}"
check "and the step it printed is there" "$([[ -n "${want}" ]] && echo step)" step

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
