# shellcheck shell=bash
# diff_fixtures_flow_features.sh — tests/diff_run.sh's fixtures for flow's features section
# (internal/sections/flow_features.go, once bin/lib/flow_features.py). features_scene reaches each rule
# of the section; fx_flow_features runs it through swarm.sh flow, and fx_flow_features_body runs it
# alone through flow_body. fx_flow_features_fails makes the section fail through flow's runner.
# Only fx_flow_features calls gh, in outcomes' PR reads for its builds, which no stub answers; the
# section itself makes no call, so FX_CALLS names none.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# FEATURES_NOW: 2026-11-20T12:00:00Z in epoch seconds, as SWARM_DASH_NOW takes it, so today is
# 2026-11-20 and the last 30 days start on 2026-10-21. The window is in the past, so no run reads
# the real day. TZ puts the local day eight hours behind UTC in November and seven in October, so a
# line at 03:00Z falls on the day before.
FEATURES_NOW=1795176000
FEATURES_SINCE=2026-10-01
FEATURES_UNTIL=2026-11-10
FEATURES_BODY_UNTIL=2026-11-17
FEATURES_TZ=America/Los_Angeles

# features_scene — diff_fixtures_cmds.sh's empty project, with a git history, a board, logs and a
# docs/features.tsv that reach each rule of the section. The features file is the project's own, so
# its repo is the project. Each line below says what it shows.
features_scene() {
  diff_empty_project
  local t=$'\t' P="${ROOT}/proj"
  fg() { git -C "${P}" -c user.name=t -c user.email=t@t -c commit.gpgsign=false "$@"; }
  fc() { GIT_COMMITTER_DATE="$1T12:00:00Z" fg commit -q --allow-empty "${@:2}"; }
  mkdir -p "${P}/docs/epics"
  # #2 merged in 2020 and a later commit names (#2) only in its body; #7 merged five days ago, and a
  # subject that does not end with (#N) is no merge. old-epic left the board in 2020, gone-epic two
  # days ago; some-epic is still on it.
  touch "${P}/docs/epics/old-epic.md" "${P}/docs/epics/gone-epic.md"
  fg add -A
  fc 2020-01-01 -m "Old feature (#2)"
  fg rm -q docs/epics/old-epic.md
  fc 2020-01-01 -m "old-epic is done"
  fc 2026-11-15 -m "A later fix" -m "It follows up on (#2)"
  fc 2026-11-15 -m "New feature (#7)"
  fc 2026-11-16 -m "Name (#8) mid-subject only"
  fg rm -q docs/epics/gone-epic.md
  fc 2026-11-18 -m "gone-epic is done"
  mkdir -p "${P}/docs/epics"
  echo "# Some epic" > "${P}/docs/epics/some-epic.md"
  echo 'board_dir = docs' > "${P}/.claude/swarm/config"
  printf '%s\n' "feature${t}landed${t}metric${t}baseline${t}uses" \
    "used${t}2020-01-01${t}flow: stacked${t}0 (flow)${t}event:story" \
    "stale${t}2020-01-01${t}flow: stacked${t}0 (flow)${t}event:drop" \
    "fresh${t}2026-11-01${t}flow: stacked${t}0 (flow)${t}event:drop" \
    "unmeasured${t}2020-01-01${t} ${t}0 (flow)${t}event:story" \
    "by-hand${t}2020-01-01${t}flow: builds${t}0 (flow)${t}unlogged: read by hand" \
    "others${t}2020-01-01${t}cost: total${t}0 (cost)${t}role:code agent:conduct-e reviewer:codex" \
    "tells${t}2020-01-01${t}flow: x${t}0${t}event:tell" \
    "edge${t}2020-01-01${t}flow: x${t}0${t}event:edgecmd" \
    "old-pr${t}#2${t}flow: x${t}0${t}event:stacked" \
    "new-pr${t}#7${t}flow: x${t}0${t}event:stacked" \
    "mid-pr${t}#8${t}flow: x${t}0${t}event:stacked" \
    "on-board${t}some-epic${t}flow: x${t}0${t}event:stacked" \
    "old-gone${t}old-epic${t}flow: x${t}0${t}event:stacked" \
    "new-gone${t}gone-epic${t}flow: x${t}0${t}event:stacked" \
    "never${t}no-such-epic${t}flow: x${t}0${t}event:stacked" \
    "bad-date${t}2026-02-30${t}flow: x${t}0${t}event:stacked" \
    "quoted${t}it's here${t}flow: x${t}0${t}event:stacked" \
    "stall${t}2020-01-01${t}flow features: stalls${t}0${t}effect:stall" \
    "fresh-stall${t}2026-11-01${t}flow features: stalls${t}0${t}effect:stall" \
    "goal${t}2020-01-01${t}flow features: met${t}0${t}effect:goal" \
    "unknown${t}2020-01-01${t}flow features: x${t}0${t}effect:no such" \
    "${t}2020-01-01${t}no feature, so no row${t}0${t}event:story" \
    "short${t}2020-01-01" > "${P}/docs/features.tsv"
  # story and drop uses in the window and in the last 30 days; an interrupted line and a bad time are
  # no use; a naive time reads in TZ; tell:nudge counts for event:tell. edgecmd's line at 03:00Z on the
  # 30 days' first day is the day before locally, so in the window and not in the 30 days.
  printf '%s\n' "2026-10-05T10:00:00Z${t}story${t}a1${t}w:1${t}ok" \
    "2026-11-15T10:00:00Z${t}story${t}b1${t}w:1${t}ok" \
    "2026-10-08T10:00:00${t}story${t}c1${t}w:1${t}ok" \
    "2026-10-02T03:00:00Z${t}drop${t}x1${t}w:1${t}ok (gone)" \
    "2026-10-06T00:00:00Z${t}story${t}c2${t}w:1${t}interrupted" \
    "not-a-time${t}story${t}c3${t}w:1${t}ok" \
    "2026-10-21T03:00:00Z${t}edgecmd${t}-${t}w:1${t}ok" \
    "2026-10-07T09:00:00Z${t}tell:nudge${t}a1${t}w:1${t}ok" \
    "2026-10-07T09:20:00Z${t}pr-opened${t}a1${t}w:1${t}ok ~~ url=https://github.com/o/r/pull/1" \
    "2026-10-07T10:00:00Z${t}incident${t}a2${t}w:1${t}stalled: working 31 min with no commit ~~ slug=a2" \
    "2026-11-16T09:00:00Z${t}nudge${t}b1${t}w:1${t}ok" \
    "2026-11-16T09:00:00Z${t}codex-review${t}main${t}w:1${t}ok ~~ slug=b1 codex=reviewed" \
    "2026-11-16T10:00:00Z${t}restart${t}b1${t}w:1${t}ok (fresh on opus: no session to resume)" \
    "2026-11-16T10:05:00Z${t}nudge${t}b1${t}w:1${t}ok" \
    "2026-11-16T11:00:00Z${t}first-green${t}b1${t}w:1${t}ok ~~ sha=abc" \
    "2026-10-09T11:00:00Z${t}close:met${t}a1${t}w:1${t}ok" \
    "2026-10-09T11:00:00Z${t}close:bound${t}a2${t}w:1${t}ok" > "${P}/.swarm/events.tsv"
  printf '%s\n' "2026-10-05${t}code${t}a1${t}claude${t}opus${t}high${t}-" \
    "2026-10-05${t}conduct${t}conduct-e${t}claude${t}opus${t}high${t}-" \
    "2026-11-16${t}code${t}b1${t}claude${t}opus${t}high${t}-" > "${P}/.swarm/agents.tsv"
  printf '%s\n' "2026-10-05${t}nit${t}o/r#1${t}t${t}declined${t}codex" > "${P}/.swarm/findings.tsv"
}

# swarm.sh flow with features alone over the scene, goal on, so both effects print what they did.
fx_flow_features() {
  features_scene
  echo 'goal = 3' >> "${ROOT}/proj/.claude/swarm/config"
  FX_ENV=(SWARM_FLOW_SECTIONS=features "TZ=${FEATURES_TZ}" "SWARM_DASH_NOW=${FEATURES_NOW}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FEATURES_SINCE}" --until "${FEATURES_UNTIL}")
}

# The section alone, through flow_body, over the same scene with no --since, so the window is the 30
# days up to FEATURES_BODY_UNTIL, which holds b1's two builds and their nudges. A head with the marker
# runs the Go and starts no python3, which tests/nopy_list.txt's flow_features_body line checks. Goal
# is off, and outcomes' rows give the stall effect its builds.
fx_flow_features_body() {
  features_scene
  local t=$'\t'
  FX_ENV=("TZ=${FEATURES_TZ}" "SWARM_DASH_NOW=${FEATURES_NOW}" "SWARM_ROWS=date${t}slug
2026-10-05${t}a1
2026-11-01${t}x1
2026-11-16${t}b1")
  flow_body features 0000-00-00 "${FEATURES_BODY_UNTIL}"
}

# A failing section through flow's runner: the features file's repo holds a config with a byte that is
# not UTF-8, which open() reads as strict UTF-8, so the section raises before it prints its header.
# The byte is in a comment line, which swarm.sh's own read of the config skips, so the head's
# `swarm.sh _section` reaches the section. Both trees print `error: features: 'utf-8' codec can't decode byte 0xff in position 13: invalid start
# byte` on stdout and exit 1; the Python base also prints a traceback on stderr.
fx_flow_features_fails() {
  diff_empty_project
  mkdir -p "${ROOT}/proj/docs"
  printf 'feature\tlanded\tmetric\tbaseline\tuses\n' > "${ROOT}/proj/docs/features.tsv"
  printf '# not UTF-8: \xff\nboard_dir = docs\n' > "${ROOT}/proj/.claude/swarm/config"
  FX_ENV=("TZ=${FEATURES_TZ}" "SWARM_DASH_NOW=${FEATURES_NOW}")
  flow_runner features -- "${FEATURES_SINCE}" "${FEATURES_UNTIL}"
}
