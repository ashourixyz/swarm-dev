# shellcheck shell=bash
# diff_fixtures_flow_throughput.sh — tests/diff_run.sh's fixtures for flow's throughput section
# (internal/sections/flow_throughput.go, once bin/lib/flow_throughput.py). fx_flow_throughput runs it
# through swarm.sh flow over flow_rows_scene, fx_flow_throughput_body runs it alone through flow_body
# over the same project, and fx_flow_throughput_fails makes it fail through flow_runner.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# tp_cached <n> <createdAt> — PR n's createdAt in the project's gh cache, as gh_cache.py writes it.
tp_cached() {
  local d="${ROOT}/proj/.swarm/gh-cache/o--r/created"
  mkdir -p "${d}"
  printf '"%s"' "$2" > "${d}/$1.json"
}

# throughput_scene — flow_rows_scene's project, with what throughput reads added to it, and
# TZ=Asia/Tokyo, so a log-less build starts at local midnight and an event's local day is not its UTC
# day. gh-tp answers #11's createdAt and fails every other read; the gh cache holds the createdAt of
# every other PR the window's builds name, so each run makes one createdAt read, whose order cannot
# differ (Python read its set of PRs in its hash order). events.tsv adds a close for omega's first
# build, so its retry ends at its log's end, a close:passed for psi, a review-agent line for omega's #11
# and a tell for psi's #12 (a proxy wait), stacked lines in and before the window, and lines that do
# not count: not ok, and a close whose time does not parse.
throughput_scene() {
  local P="${ROOT}/proj" t=$'\t'
  flow_rows_scene "${ROOT}/bin/gh-tp"
  tp_cached 1 2026-11-02T12:00:00Z
  tp_cached 2 2026-11-04T12:00:00Z
  tp_cached 3 2026-11-07T10:00:00Z
  tp_cached 4 2026-11-08T11:00:00Z
  tp_cached 5 2026-11-11T10:00:00Z
  tp_cached 12 2026-11-13T09:30:00Z
  printf '%s\n' "2026-11-12T10:20:00Z${t}review-agent${t}omega${t}w:1${t}ok" \
    "2026-11-12T10:30:00Z${t}close${t}omega${t}w:1${t}ok" \
    "2026-11-12T10:45:00Z${t}review-agent${t}psi${t}w:1${t}swarm: psi has no PR" \
    "2026-11-13T08:00:00Z${t}stacked${t}psi${t}w:1${t}ok (on omega)" \
    "2026-11-13T10:00:00Z${t}tell${t}psi${t}w:1${t}ok" \
    "2026-11-13T11:30:00Z${t}close:passed${t}psi${t}w:1${t}ok" \
    "2026-10-20T08:00:00Z${t}stacked${t}gamma${t}w:1${t}ok (on delta)" \
    "soon${t}close${t}delta${t}w:1${t}ok" >> "${P}/.swarm/events.tsv"
  # shellcheck disable=SC2016 # the stub's own shell expands $*
  printf '%s\n' '#!/bin/sh' 'case "$*" in' \
    "  'pr view ${OUTCOMES_PR}/11 --json createdAt --jq .createdAt') echo 2026-11-12T10:00:00Z ;;" \
    "  *) echo 'error connecting to api.github.com' >&2; exit 1 ;;" 'esac' > "${ROOT}/bin/gh-tp"
  chmod +x "${ROOT}/bin/gh-tp"
  FX_ENV+=(TZ=Asia/Tokyo "SWARM_GH_CACHE=${P}/.swarm/gh-cache")
}

# flow's throughput over throughput_scene, its rows as outcomes builds them: #11's createdAt is read
# from gh and cached, and every other PR's from the cache.
fx_flow_throughput() {
  throughput_scene
  FX_CALLS+=("gh pr view ${OUTCOMES_PR}/11")
  FX_ENV+=(SWARM_FLOW_SECTIONS=throughput)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}

# throughput alone, over the same project, with rows of its own, a row to each builder line: alpha
# before the window; beta's sonnet build with no PR; gamma's first build log-less, so it starts at
# local midnight and ends at its archived log's last line; delta's two builds on #14, whose createdAt
# gh fails to read, so it waits on nothing; the long slug's PR as o/r#5, which is not read; omega's
# retry on a PR of its own, #13, so #11 takes omega's lines before #13 opened (a review-agent) and #13
# the tell after it (a proxy wait); psi's proxy wait. #11 and #13 are cached too, so the one gh call
# is #14's. SWARM_DEPS chains delta, gamma, beta and alpha, and psi on omega.
fx_flow_throughput_body() {
  local t=$'\t' u="${OUTCOMES_PR}"
  throughput_scene
  tp_cached 11 2026-11-12T10:00:00Z
  tp_cached 13 2026-11-12T10:50:00Z
  printf '%s\n' "2026-11-12T11:00:00Z${t}tell${t}omega${t}w:1${t}ok" >> "${ROOT}/proj/.swarm/events.tsv"
  FX_CALLS=("gh pr view ${u}/14")
  FX_ENV+=("SWARM_ROWS=date${t}slug${t}epic${t}pr${t}started
2026-10-30${t}alpha${t}e1${t}${u}/1${t}2026-10-30T10:00:00Z
2026-11-04${t}beta${t}e1${t}${t}2026-11-04T09:00:00Z
2026-11-04${t}beta${t}e1${t}${u}/2${t}2026-11-04T11:00:00Z
2026-11-06${t}gamma${t}e2${t}${t}
2026-11-07${t}gamma${t}e2${t}${u}/3${t}2026-11-07T09:00:00Z
2026-11-08${t}delta${t}e2${t}${u}/14${t}2026-11-08T09:00:00Z
2026-11-11${t}${OUTCOMES_LONG}${t}e2${t}o/r#5${t}2026-11-11T09:00:00Z
2026-11-16${t}delta${t}e2${t}${u}/14${t}2026-11-16T09:00:00Z
2026-11-16${t}${OUTCOMES_LONG}${t}e2${t}o/r#5${t}
2026-11-12${t}omega${t}all${t}${u}/11${t}2026-11-12T09:00:00Z
2026-11-12${t}omega${t}all${t}${u}/13${t}2026-11-12T10:40:00Z
2026-11-13${t}psi${t}all${t}${u}/12${t}2026-11-13T09:00:00Z" "SWARM_DEPS=delta${t}gamma
gamma${t}beta
beta${t}alpha
psi${t}omega")
  flow_body throughput "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}"
}

# throughput through flow's section runner, with rows that have no started column and one builder line
# to pair with its row, so the section reads started and fails: stdout holds `## throughput` and
# `error: throughput: 'started'` on both trees, and the exit is 1. Python's KeyError also printed a
# traceback on stderr, which scripts/allow/stage-2/flowr-tp-switch.md names.
fx_flow_throughput_fails() {
  diff_empty_project
  local t=$'\t'
  printf '%s\n' "2026-11-12${t}code${t}omega${t}claude${t}opus${t}high${t}-" > "${ROOT}/proj/.swarm/agents.tsv"
  FX_ENV=(TZ=UTC "SWARM_ROWS=date${t}slug${t}epic${t}pr
2026-11-12${t}omega${t}all${t}")
  flow_runner throughput -- 2026-11-01 2026-11-19
}
