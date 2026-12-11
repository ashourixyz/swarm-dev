# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/board.sh, the bash the Go in stage.go replaces. Run it
# from anywhere, with no argument: `bash internal/next/testdata/stage/record.sh`.
#
# It builds one project for each line of cases, as stage_test.go builds them. Each is a git repo made
# by one fast-import: an empty commit on main and one on side after it, each tag of the line on the
# first, each side tag on the second, and refs/remotes/origin/<base> (origin/main for a base of -) on
# the first; then, unless base is -, refs/remotes/origin/HEAD names it. Each gets board/ as its board
# (the line's dropped epics removed), an empty .swarm/board-state, and a folder <project>-wt/<name> for
# each of the line's worktrees. In each it sources board.sh as bin/swarm.sh does (with die, worktree_for
# from bin/swarm.sh, a binary_run that runs a swarm binary built from this tree, and next_step's stage
# arm as stage_step), and prints one row per call:
# <case> TAB <function> TAB <argument> TAB <output>. stage_pr_open's output is true or false, and
# stage_due_git's is how many git processes stage_due started, counted by a git shim on PATH. Both the
# argument and the output are Go-quoted without their quotes (\\ \" \t \n \r), as strconv.Unquote reads
# them. stage_test.go reads the rows, so it needs no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a fixture, and read the diff.
# DIE_FILE, DIE_LEVEL, PROJECT_DIR, BOARD, BOARD_IN_REPO and BOARD_STATE_DIR are read by board.sh.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
(cd "${root}" && go build -o "${tmp}/swarm" ./cmd/swarm)
who="stage <stage@example.com> 1704067200 +0000"

# The git shim: it logs one line for each git started, then runs the real git.
mkdir "${tmp}/shim"
# shellcheck disable=SC2016 # the shim expands them when it runs, not here
printf '#!/bin/sh\necho git >> "$GIT_COUNT_LOG"\nexec '"'"'%s'"'"' "$@"\n' "$(command -v git)" > "${tmp}/shim/git"
chmod +x "${tmp}/shim/git"

# items <value> — a cases column's comma-separated items, one a line; nothing for -.
items() { [[ "$1" == - ]] || tr , '\n' <<< "$1"; }

# make_project <dir> <base> <tags> <side tags> <worktrees> <dropped epics> — one project, as above.
make_project() {
  local t
  mkdir -p "$1/.swarm/board-state"
  git init -q --template= -b main "$1"
  cp -R "${here}/board" "$1/board"
  {
    printf 'commit refs/heads/main\nmark :1\ncommitter %s\ndata 0\n\n' "${who}"
    printf 'commit refs/heads/side\nmark :2\ncommitter %s\ndata 0\nfrom :1\n\n' "${who}"
    while IFS= read -r t; do printf 'reset refs/tags/%s\nfrom :1\n\n' "${t}"; done < <(items "$3")
    while IFS= read -r t; do printf 'reset refs/tags/%s\nfrom :2\n\n' "${t}"; done < <(items "$4")
    if [[ "$2" == - ]]; then t=main; else t="$2"; fi
    printf 'reset refs/remotes/origin/%s\nfrom :1\n\n' "${t}"
  } | git -C "$1" fast-import --quiet
  [[ "$2" == - ]] || git -C "$1" symbolic-ref refs/remotes/origin/HEAD "refs/remotes/origin/$2"
  while IFS= read -r t; do mkdir -p "$1-wt/${t}"; done < <(items "$5")
  while IFS= read -r t; do rm "$1/board/epics/${t}.md"; done < <(items "$6")
}

die() { echo "swarm: $*" >&2; exit 1; }
binary_run() {
  SWARMDEV_HOME="${tmp}/home" SWARMDEV_PROJECT="${PROJECT_DIR}" SWARMDEV_BOARD="${BOARD}" \
    SWARMDEV_BOARD_IN_REPO="${BOARD_IN_REPO}" "${tmp}/swarm" "$@"
}
DIE_FILE=""
DIE_LEVEL=-1
# board.sh reads them as it loads; each project sets them again below.
PROJECT_DIR="${tmp}"
BOARD="${tmp}/board"
BOARD_IN_REPO=0
# shellcheck source=/dev/null
source "${root}/bin/lib/board.sh"
eval "$(grep -E '^worktree_for\(\) ' "${root}/bin/swarm.sh")"
arm="$(sed -n '/read -r stage when base slug/,/^  fi$/p' "${root}/bin/lib/board.sh")"
[[ -n "${arm}" ]] || die "record.sh: next_step's stage arm is not in bin/lib/board.sh"
eval "stage_step() { ${arm}
}"

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# row <case> <function> <argument> <output> — one expected row.
row() { printf '%s\t%s\t%s\t%s\n' "$1" "$2" "$(q "$3")" "$(q "$4")"; }

# tf <command>... — true or false, by its status.
tf() { if "$@"; then echo true; else echo false; fi; }

# git_calls — how many git processes stage_due starts.
git_calls() {
  : > "${tmp}/git.log"
  (PATH="${tmp}/shim:${PATH}" GIT_COUNT_LOG="${tmp}/git.log" && export PATH GIT_COUNT_LOG && stage_due > /dev/null)
  wc -l < "${tmp}/git.log" | tr -d ' '
}

while read -r c in_repo base tags side wts drop; do
  [[ -n "${c}" && "${c}" != \#* ]] || continue
  PROJECT_DIR="${tmp}/${c}"
  BOARD="${PROJECT_DIR}/board"
  BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state"
  BOARD_IN_REPO="${in_repo}"
  make_project "${PROJECT_DIR}" "${base}" "${tags}" "${side}" "${wts}" "${drop}"
  epics=()
  while IFS= read -r f; do epics+=("${f}"); done < <(board epics)
  row "${c}" staged_draft - "$(staged_draft "${epics[@]}")"
  row "${c}" stage_due - "$(stage_due)"
  row "${c}" stage_step - "$(stage_step)"
  row "${c}" stage_due_git - "$(git_calls)"
  for v in 0.9.0 0.10.0; do row "${c}" stage_pr_open "${v}" "$(tf stage_pr_open "${v}")"; done
  row "${c}" stage_worktrees - "$(stage_worktrees)"
  for f in "${BOARD}"/hld/*.md; do row "${c}" hld_blocked "hld/${f##*/}" "$(hld_blocked "${f}")"; done
done < "${here}/cases" > "${here}/expected.tsv"
