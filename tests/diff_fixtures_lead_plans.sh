# shellcheck shell=bash
# diff_fixtures_lead_plans.sh — tests/diff_run.sh's body fixtures for the binary's two entries behind
# wait --lead's stop and plan lines (cmd/swarm/lead_plans.go): _stop-lines (the stopped: lines)
# and _plan-lines (the planned:, plan-missing: and plan-stalled: lines). They are for
# tests/nopy_test.sh, which bars python3, awk, sed, perl and curl for them. Each runs the tree's binary
# straight, with the frame the tree's swarm.sh hands that entry, never through swarm.sh, whose own start
# runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check). Its stdin is a herdr agent list. SWARMDEV_HOME names a
# stub plugin root whose swarm.sh starts no program and fails every call, but for the two an older tree's
# binary asks, _lead-reads conductor (conduct-e for every story) and label-record (every record its
# label's): this tree's reads both in process, off the project's own files. Each fixture
# runs its entry on non-empty work, checks its exit and that its output is the lines it must print there,
# then prints LPL_DONE, which its FX_EXPECT names. A tree with no marker for the entry (bin/ported/<entry>)
# prints LPL_DONE alone, so a --base run against a tree from before the switch matches;
# tests/diff_fixtures_lead_prs.sh compares the real lines through wait --lead on both trees. No fixture
# makes a gh or herdr call.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a
# fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# LPL_DONE: the line each body prints once its entry did its work.
LPL_DONE="lead plans body: done"
# LPL_URL*: two PRs of o/r. LPL_OLD: a touch -t time long before any grace or stall.
LPL_URL1=https://github.com/o/r/pull/21
LPL_URL2=https://github.com/o/r/pull/22
LPL_OLD=202001010000

# LPL_CHECK: the body's command, as bash -c's program: run <binary> <entry> [arg...] and print LPL_DONE when
# it exits 0 and prints <want>, else say what it did on stderr and exit 1. Its words: <binary> <entry>
# <want> <done line> [arg...]. stdin goes to the entry.
# shellcheck disable=SC2016 # the program's own $1 to $4 and names
LPL_CHECK='bin="$1" entry="$2" want="$3" done="$4"; shift 4
out="$("${bin}" "${entry}" "$@")" && rc=0 || rc=$?
if [[ ${rc} -ne 0 || "${out}" != "${want}" ]]; then
  printf "%s exited %s and printed:\n%s\nnot:\n%s\n" "${entry}" "${rc}" "${out}" "${want}" >&2; exit 1
fi
printf "%s\n" "${done}"'

# lpl_bin — the tree's binary, as its swarm.sh finds it under diff_run.sh, which passes make test's
# SWARMDEV_BIN on only for a tree with no .git: that one, else the one binary_path builds from the tree.
# Run in the fixture's build, which keeps the real programs.
lpl_bin() {
  local drop=()
  [[ ! -e "${TREE}/.git" ]] || drop=(-u SWARMDEV_BIN)
  # shellcheck disable=SC2016 # the inner bash expands $1
  env ${drop[@]+"${drop[@]}"} bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")"
}

# lpl_item <dir> <slug> <front-matter line>... — a story or epic file in the board's <dir>.
lpl_item() { { echo ---; printf '%s\n' "${@:3}"; echo ---; echo; echo "# $2"; } > "${P}/docs/$1/$2.md"; }

# lpl_project [config line]... — the project the bodies read, with those config lines and an empty seen
# file, then the stub plugin root.
lpl_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/docs/epics" "${P}/.swarm/lead" "${P}/.swarm/reviews" \
    "${P}/.swarm/state" "${ROOT}/stub-home/bin" "${ROOT}/claude-config/projects"
  git -C "${P}" init -q
  printf '%s\n' "$@" > "${P}/.claude/swarm/config"
  : > "${P}/.swarm/lead/seen"
  # shellcheck disable=SC2016 # the stub's own $1, $2, $# and $*
  printf '%s\n' 'case "$1 $2" in' \
    '  "_lead-reads conductor") shift 2; for s in "$@"; do printf "conductor\t%s\tconduct-e\n" "${s}"; done; exit 0 ;;' \
    '  "_lead-reads label-record") shift 3; for f in "$@"; do printf "label-record\t%s\t0\n" "${f}"; done; exit 0 ;;' \
    'esac' \
    'printf "stub swarm.sh: no answer for %s\n" "$*" >&2; exit 1' > "${ROOT}/stub-home/bin/swarm.sh"
}

# lpl_body <entry> <want> [arg...] — the body's command: <entry> as the tree's binary, with [arg...], whose
# output must be <want>. Its frame is the one the tree's swarm.sh hands the binary for <entry> in the
# project, read in the build through a stand-in binary: it passes every other call (such as _settings-load)
# to the real one, and for <entry> writes its SWARMDEV_ names alone and exits; the file goes once read.
# So the run gets every setting and log path swarm.sh would give it, and no other name of the build's.
# SWARMDEV_BIN is left out, and SWARMDEV_HOME is the stub plugin root.
# That swarm.sh runs in the build with diff_run.sh's CLAUDE_CONFIG_DIR, ${ROOT}/claude-config, and none
# of the caller's names that move a frame path (CLAUDE_PROJECTS_DIR, SWARM_GH_CACHE), so the frame names
# the fixture's own Claude projects folder and gh cache, never the caller's session logs. A tree with no
# marker for <entry> prints LPL_DONE alone.
lpl_body() {
  local entry="$1" want="$2" bin line
  shift 2
  FX_CALLS=(); FX_EXPECT="${LPL_DONE}"
  if ! tree_runs "${TREE}" "${entry}"; then
    # shellcheck disable=SC2016 # the inner bash expands $1
    FX_CMD=(bash -c 'printf "%s\n" "$1"' _ "${LPL_DONE}")
    return 0
  fi
  bin="$(lpl_bin)"
  # The stand-in writes the frame's own names alone, never the rest of the build's environment, which
  # holds the caller's: a token exported there must not land in a file.
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" = %q ] || exec %q "$@"\nenv | grep "^SWARMDEV_" > %q\n' "${entry}" "${bin}" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  env -u CLAUDE_PROJECTS_DIR -u SWARM_GH_CACHE CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
    SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${P}" bash "${TREE}/bin/swarm.sh" "${entry}" < /dev/null > /dev/null
  FX_ENV=("SWARMDEV_HOME=${ROOT}/stub-home")
  while IFS= read -r line; do
    case "${line}" in SWARMDEV_BIN=*|SWARMDEV_HOME=*) ;; SWARMDEV_*) FX_ENV+=("${line}") ;; esac
  done < "${ROOT}/frame.env"
  rm -f "${ROOT}/frame.env" "${ROOT}/frame-dump"
  FX_CWD="${P}"
  FX_CMD=(bash -c "${LPL_CHECK}" _ "${bin}" "${entry}" "${want}" "${LPL_DONE}" "$@")
}

# lpl_stop_line <slug> — the stopped: line of <slug>'s stop note, which conduct-e has not.
lpl_stop_line() {
  printf 'stopped: %s (%s), exit: act on its why as conduct-e'"'"'s review rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor> note %s' \
    "$1" "the review of $1 stopped" "${P}/.swarm/reviews/$1.stop.md"
}

# _stop-lines under merge = agent, with herdr listing no agent: five review agents' stop notes. lpl-a's
# story is ready and lpl-t's in review with a PR that waits on nothing: their stopped: lines. lpl-m's PR
# costs money and lpl-h's merge was held for the user, so both wait on the user's merge, and lpl-n's note
# is inside the grace: no line for those. Every story is in epic e.
fx_stop_lines_body() {
  local s
  lpl_project "merge = agent"
  lpl_item epics e "status: active"
  lpl_item stories lpl-a "kind: code" "status: ready" "epic: e"
  lpl_item stories lpl-t "kind: code" "status: review" "epic: e" "prs: ${LPL_URL1}"
  lpl_item stories lpl-m "kind: code" "status: review" "epic: e" "prs: ${LPL_URL2}" "costs: money"
  lpl_item stories lpl-h "kind: code" "status: review" "epic: e"
  lpl_item stories lpl-n "kind: code" "status: ready" "epic: e"
  for s in lpl-a lpl-t lpl-m lpl-h lpl-n; do echo "the review of ${s} stopped" > "${P}/.swarm/reviews/${s}.stop.md"; done
  touch -t "${LPL_OLD}" "${P}/.swarm/reviews"/lpl-[athm].stop.md
  printf '2026-12-01T00:00:00Z\tmerge\tlpl-h\t-\theld: the user merges it\n' > "${P}/.swarm/events.tsv"
  echo '{"result":{"agents":[]}}' > "${ROOT}/stdin"
  FX_STDIN="${ROOT}/stdin"
  lpl_body _stop-lines "$(lpl_stop_line lpl-a)
$(lpl_stop_line lpl-t)"
}

# _plan-lines: epic e's plan swarm, its scope-e record listing survey-e, critic-e and skeptic-e, each marked
# long ago. survey wrote its output; herdr lists critic-e idle with no session (so no background task),
# which ended without its output, and skeptic-e working with nothing written since its mark, so stalled.
# Epic f's swarm wrote every output: its planned: line.
fx_plan_lines_body() {
  local e
  lpl_project
  for e in e f; do lpl_item epics "${e}" "status: active"; mkdir -p "${P}/.swarm/${e}/started"; done
  printf 'w:p1 survey-e\nw:p2 critic-e\nw:p3 skeptic-e\n' > "${P}/.swarm/state/scope-e"
  printf 'w:p4 survey-f\n' > "${P}/.swarm/state/scope-f"
  touch "${P}/.swarm/e/started/survey-e" "${P}/.swarm/e/started/critic-e" "${P}/.swarm/e/started/skeptic-e"
  touch -t "${LPL_OLD}" "${P}/docs/epics/e.md" "${P}/docs/epics/f.md"
  touch -t 202001010100 "${P}/.swarm/e/started"/*
  echo '{"summary":"s","facts":[]}' > "${P}/.swarm/e/survey.json"
  echo '{"summary":"s","facts":[]}' > "${P}/.swarm/f/survey.json"
  echo '{"result":{"agents":[{"name":"critic-e","agent_status":"idle","pane_id":"w:p2"},{"name":"skeptic-e","agent_status":"working","pane_id":"w:p3"}]}}' > "${ROOT}/stdin"
  FX_STDIN="${ROOT}/stdin"
  lpl_body _plan-lines "plan-missing: e critic ended without its output, exit: /swarm-dev:plan-epic e (it starts that agent again)
plan-stalled: e skeptic (output unchanged 60 min, working), exit: herdr pane close w:p3, then /swarm-dev:plan-epic e (it starts that agent again from its .partial)
planned: f (survey done), exit: /swarm-dev:plan-epic f" --start-grace 600
}
