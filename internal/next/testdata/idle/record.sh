# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/board.sh, the bash the Go in idle.go replaces. Run it from anywhere, with no argument: `bash internal/next/testdata/idle/record.sh`.
#
# It builds four projects from this folder, as idle_test.go builds them, each a git checkout with no
# commit holding board/ as its board (BOARD_IN_REPO=1), swarm/ as its .swarm/ (findings.tsv), and a
# folder <project>-wt/<name> for each name in worktrees (an open plan board PR's worktree):
#   build          the board as it is: s-oneoff is a buildable story.
#   nobuild        the board less s-oneoff, so no story is buildable.
#   build-fail     build, with the idle rows' script failing.
#   nobuild-fail   nobuild, with the idle rows' script failing.
# In each it sources board.sh as bin/swarm.sh does (with die, agent_kind from build.sh, worktree_for
# from bin/swarm.sh, and a binary_exe and binary_run that run a swarm binary built from this tree, whose
# _out-of-scope-findings idle_lines reads), and prints one row per call:
# <project> TAB <function> TAB <argument> TAB <stdout> TAB <stderr> TAB <exit status>. idle_warned's
# argument is <tail>|<step>; a step of - is no step. Every field but the status is Go-quoted without
# its quotes (\\ \" \t \n \r), as strconv.Unquote reads them. idle_test.go reads the rows, so it needs
# no bash.
#
# Four reads idle.go takes as IdleDeps' funcs are stand-ins here, as they are in idle_test.go:
#   touches_rows.py --idle  a script under a stand-in SWARM_HOME that prints idle-rows, or fails;
#   staged_draft            "<slug> 0.1.0 0.0.0" for each epic file whose slug is in staged;
#   has_records             true for a label in records;
#   epic_built              false: no epic was built (it reads the board's history, and there is none).
#
# The findings are dated 2099, so they stay inside _out-of-scope-findings' 30 days back from today
# whenever the script and the test run; one dated 2000 stays outside.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a fixture, and read the diff.
# DIE_FILE, DIE_LEVEL, PROJECT_DIR, BOARD, BOARD_IN_REPO, BOARD_STATE_DIR, REPOS_DIR and
# CFG_queue_minutes are read by board.sh.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
(cd "${root}" && go build -o "${tmp}/swarm" ./cmd/swarm)

# The stand-in touches_rows.py: idle-rows' lines, or exit 1 while ${tmp}/fail exists.
SWARM_HOME="${tmp}/home"
mkdir -p "${SWARM_HOME}/bin/lib"
cat > "${SWARM_HOME}/bin/lib/touches_rows.py" <<PYEOF
import os, sys
if os.path.exists("${tmp}/fail"):
    sys.exit(1)
sys.stdout.write(open("${here}/idle-rows").read())
PYEOF

# make_project <dir> — one of the projects above.
make_project() {
  local s
  mkdir -p "$1/.swarm/board-state"
  git init -q "$1"
  cp -R "${here}/board" "$1/board"
  cp -R "${here}/swarm/." "$1/.swarm/"
  while IFS= read -r s; do mkdir -p "$1-wt/${s}"; done < "${here}/worktrees"
  case "${1##*/}" in nobuild*) rm "$1/board/stories/s-oneoff.md" ;; esac
}

die() { echo "swarm: $*" >&2; exit 1; }
binary_exe() { echo "${tmp}/swarm"; }
binary_run() {
  SWARMDEV_HOME="${tmp}/home" SWARMDEV_PROJECT="${PROJECT_DIR}" SWARMDEV_BOARD="${BOARD}" \
    SWARMDEV_BOARD_IN_REPO="${BOARD_IN_REPO}" "${tmp}/swarm" "$@"
}
DIE_FILE=""
DIE_LEVEL=-1
# board.sh reads them as it loads; each project sets them again below.
PROJECT_DIR="${tmp}"
BOARD="${tmp}/board"
BOARD_IN_REPO=1
CFG_queue_minutes=30
# shellcheck source=/dev/null
source "${root}/bin/lib/board.sh"
eval "$(sed -n '/^AGENT_KINDS=/,/^}/p' "${root}/bin/lib/build.sh")"
eval "$(grep -E '^FINDINGS_LOG_NAME=' "${root}/bin/lib/reports.sh")"
eval "$(grep -E '^worktree_for\(\) ' "${root}/bin/swarm.sh")"
conductor_name() { echo "conduct-$1"; }
epic_built() { return 1; }
has_records() { grep -qx -- "$1" "${here}/records"; }
staged_draft() {
  local f s
  for f in "$@"; do
    s="$(basename "${f}" .md)"
    if grep -qx -- "${s}" "${here}/staged"; then echo "${s} 0.1.0 0.0.0"; fi
  done
}

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# call <project> <function> <argument> <command>... — one row: the command's stdout, stderr and status.
call() {
  local p="$1" fn="$2" arg="$3" out err rc=0
  shift 3
  out="$("$@" 2> "${tmp}/err")" || rc=$?
  err="$(cat "${tmp}/err")"
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "${p}" "${fn}" "$(q "${arg}")" "$(q "${out}")" "$(q "${err}")" "${rc}"
}

# step <arg> — a row's step: - is none.
step() { if [[ "$1" == - ]]; then echo ""; else echo "$1"; fi; }

for p in build nobuild build-fail nobuild-fail; do
  PROJECT_DIR="${tmp}/${p}"
  BOARD="${PROJECT_DIR}/board"
  BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state"
  REPOS_DIR="${PROJECT_DIR}/repos"
  rm -f "${tmp}/fail"
  case "${p}" in *-fail) : > "${tmp}/fail" ;; esac
  make_project "${PROJECT_DIR}"
  case "${p}" in
    build)
      call "${p}" idle_stage - idle_stage
      for e in act-built act-free act-named act-pr act-rec; do
        call "${p}" plan_pr_open "${e}" plan_pr_open "${e}"
      done
      for s in - "plan-epic act-named" "plan-epic act-named after a space" "plan-epic" "conduct act-named"; do
        call "${p}" idle_epic_lines "${s}" idle_epic_lines "$(step "${s}")"
      done ;;
  esac
  for s in - "plan-epic act-named"; do
    call "${p}" idle_now "${s}" idle_now "$(step "${s}")"
  done
  call "${p}" idle_warned "|-" idle_warned "" ""
  call "${p}" idle_warned "the tail|plan-epic act-named" idle_warned "the tail" "plan-epic act-named"
  for s in "gate dr-go" "done" "escalated" "release" "retro v1.2.0" "conduct act-free" "plan-epic act-named" "gated x"; do
    call "${p}" idle_lines "${s}" idle_lines "${s}"
  done
done > "${here}/expected.tsv"
