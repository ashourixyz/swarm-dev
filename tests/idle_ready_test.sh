#!/usr/bin/env bash
# idle_ready_test.sh — next's idle ready line (internal/touchesrows' Idle): a ready story an agent builds,
# with no build started, ready past queue_minutes and clashing by part with no running build, gets
# `idle: <story> is ready with no build, exit: ...`, naming its running conductor's note, else
# swarm.sh story --strict; and commands/swarm.md quotes the line the check prints.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0
OLD=202001010000                               # touch -t: long past queue_minutes
NOW="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# board — a fresh project in CASE: story a, ready, touching x.sh:f run, its file dated OLD.
board() {
  CASE="$(mktemp -d "${ROOT}/case.XXXXXX")"
  mkdir -p "${CASE}/docs/stories" "${CASE}/docs/epics" "${CASE}/.swarm/board-state/stories" "${CASE}/repos"
  story a "status: ready" "touches: [x.sh:f run]"
}

# story <slug> <front-matter line>... — write a story file dated OLD.
story() {
  local f="${CASE}/docs/stories/$1.md"; shift
  { echo "---"; printf '%s\n' "$@"; echo "kind: code"; printf -- '---\n\n# story\n'; } > "${f}"   # a kind: given wins
  touch -t "${OLD}" "${f}"
}

# event <command> <target> [time] — an ok events.tsv line, dated 2020 unless a time is given.
event() { printf '%s\t%s\t%s\t-\tok\n' "${3:-2020-01-01T00:00:00Z}" "$1" "$2" >> "${CASE}/.swarm/events.tsv"; }

# idle — the stories' idle: lines as next prints them: the binary's `_next-form idle-warned`, which
# next's idle lines and status read, run as make test's binary (SWARMDEV_BIN) with the frame swarm.sh
# would hand it for CASE (its docs/ board, repos/ as repos_dir, queue_minutes 30, swarm.sh's agent
# kinds, and conduct-backlog as the backlog conductor's name, as older logs have it). Not through
# swarm.sh, whose own git reads a hanging git below would stop. The epics' idle lines are left out:
# this test is about the stories'.
idle() {
  SWARMDEV_PROJECT="${CASE}" SWARMDEV_BOARD="${CASE}/docs" SWARMDEV_CFG_repos_dir="${CASE}/repos" \
    SWARMDEV_CFG_queue_minutes=30 SWARMDEV_AGENT_KINDS="code docs chore" SWARMDEV_BACKLOG_CONDUCTOR=conduct-backlog \
    SWARMDEV_EVENTS_LOG="${CASE}/.swarm/events.tsv" "${SWARMDEV_BIN}" _next-form idle-warned | grep -v '^idle: epic ' || true
}
[[ -x "${SWARMDEV_BIN:-}" ]] || { echo "FAIL SWARMDEV_BIN names no binary: run this through make test, which builds one"; exit 1; }
LINE="idle: a is ready with no build, exit: swarm.sh story --strict a"

board
check "a ready story with no build past queue_minutes gives the line" "${LINE}" "$(idle)"
board; story a "status: ready" "held_by: a review" "touches: [x.sh:f run]"
check "a ready story with held_by: gives no line" "" "$(idle)"
board; story a "status: ready" "kind: lead" "touches: [x.sh:f run]"
check "a ready kind: lead story gives no line" "" "$(idle)"

board; story b "status: review" "touches: [x.sh:f]"
check "a ready story clashing by part with a story in review gives no line" "" "$(idle)"
board; story b "status: review" "touches: [x.sh:f]"; story a "status: ready" "depends_on: [b]" "touches: [x.sh:f run]"
check "a story stacked on the clashing story in review leaves the line" "${LINE}" "$(idle)"
board; story b "status: review" "touches: [x.sh:g]"
check "a story in review on another part of the file leaves the line" "${LINE}" "$(idle)"
board; story b "status: ready" "touches: [x.sh:f]"; mkdir -p "${CASE}-wt/b"
check "a ready story clashing with a ready one whose build started gives no line" "" "$(idle)"
board; story b "status: blocked" "held_by: a review" "touches: [x.sh:f]"; mkdir -p "${CASE}-wt/b"
check "a ready story clashing with a held stacked story whose worktree exists gives no line" "" "$(idle)"
board; story b "status: ready" "touches: [x.sh:f]"; touch "${CASE}/docs/stories/b.md"   # b: under queue_minutes
check "a clashing ready story whose build has not started leaves the line" "${LINE}" "$(idle)"

board; touch "${CASE}/docs/stories/a.md"
check "a story readied under queue_minutes ago gives no line" "" "$(idle)"
board; event unblock a "${NOW}"
check "a story unblocked under queue_minutes ago gives no line" "" "$(idle)"

board; mkdir -p "${CASE}-wt/a"
check "a story whose worktree exists (its build started) gives no line" "" "$(idle)"
board; story a "status: ready" "repo: $(basename "${CASE}")" "touches: [x.sh:f run]"; mkdir -p "${CASE}/repos/$(basename "${CASE}")-wt/a"
check "in a project with no git repo, a story's repo of the project's name is under repos_dir" "" "$(idle)"
board; git -C "${CASE}" init -q && git -C "${CASE}" -c user.name=t -c user.email=t -c commit.gpgsign=false commit -q --allow-empty -m init \
  && git -C "${CASE}" branch story/a
check "a story whose story/<slug> branch is left (build_exists) gives no line" "" "$(idle)"
# A git that hangs: the branch read gives up once, after GIT_WAIT (5 s), and counts every branch as there.
# SWARM_FORBID_PROJECT is empty for the call: the binary checks a frame it is handed against it with a git read of its own, bounded at 30 s.
board; mkdir -p "${CASE}/bin"; printf '#!/bin/sh\nexec sleep 30\n' > "${CASE}/bin/git"; chmod +x "${CASE}/bin/git"
story b "status: ready" "repo: other" "touches: [y.sh]"   # a second story, in a second checkout
start=${SECONDS}; got="$(SWARM_FORBID_PROJECT="" PATH="${CASE}/bin:${PATH}" idle)"
check "a git read that hangs gives no line, within one wait for two stories in two checkouts" "|yes" "${got}|$( (( SECONDS - start < 10 )) && echo yes)"
board; event story a "${NOW}"
check "a story with a story event since it went ready gives no line" "" "$(idle)"

board; story a "status: ready" "epic: gone" "touches: [x.sh:f run]"
check "a story whose epic: has no file gives no line" "" "$(idle)"
board; story a "status: ready" "epic: e" "touches: [x.sh:f run]"
printf -- '---\nstatus: draft\n---\n\n# e\n' > "${CASE}/docs/epics/e.md"
check "a story of an epic not yet active gives no line" "" "$(idle)"
printf -- '---\nstatus: active\n---\n\n# e\n' > "${CASE}/docs/epics/e.md"
check "a story of an active epic with no conductor running names swarm.sh story --strict" "${LINE}" "$(idle)"
event conduct e
check "a story of an active epic whose conductor runs names a note to it" \
  "idle: a is ready with no build, exit: swarm.sh tell conduct-e note <file>" "$(idle)"
touch -t "${OLD}" "${CASE}/.swarm/conduct-e.report.md"
check "a conductor whose report file is there is not running, however old the file" "${LINE}" "$(idle)"
rm "${CASE}/.swarm/conduct-e.report.md"
event close conduct-e
check "a conductor closed since its start is not running" "${LINE}" "$(idle)"

event report e "2021-01-01T00:00:00Z"; event conduct e "2021-01-01T00:00:00Z"
check "a report and a restart in the same second leave the restarted conductor running" \
  "idle: a is ready with no build, exit: swarm.sh tell conduct-e note <file>" "$(idle)"

board; event conduct --backlog
check "a story with no epic names a note to the running backlog conductor" \
  "idle: a is ready with no build, exit: swarm.sh tell conduct-backlog note <file>" "$(idle)"

# swarm.md's next idle list quotes the line next prints, with <story> for the slug: compared with
# the line itself, as printed with no conductor running, not with LINE above.
board
# shellcheck disable=SC2016 # backticks are the Markdown's, never expanded
# `|| true`: with no such quote, grep's exit 1 under pipefail would end the script with no FAIL line.
quoted="$(grep -o '`idle: <story> is ready with no build[^`]*`' "${REPO}/commands/swarm.md" | head -1 | tr -d '`' || true)"
if [[ -z "${quoted}" ]]; then echo "FAIL commands/swarm.md quotes the line next prints: no \`idle: <story> is ready with no build ...\` quote in it"; fails=$((fails + 1))
else check "commands/swarm.md quotes the line next prints" "$(idle)" "${quoted//<story>/a}"; fi

[[ "${fails}" -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
