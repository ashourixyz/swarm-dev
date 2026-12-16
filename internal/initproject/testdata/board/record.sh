# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/lifecycle.sh's init_project and auto_mode_done, the bash
# the Go in board.go and claude.go replaces. Run it from anywhere in a clone whose lifecycle.sh still has
# them, with no argument: `bash internal/initproject/testdata/board/record.sh`.
#
# Each case in cases.txt gets a folder of its own, its root: p/ the project (a git repo with .claude/swarm/),
# home/ the plugin, whose templates/docs is a copy of templates/, and cc/ the user's Claude Code config dir
# (CLAUDE_CONFIG_DIR). Its steps run in order, one a line, fields split by " | ", each path under the root:
#   board | <dir>               the board, from p/: . for p/ itself, ../outside for a board outside the repo
#   write | <path> | <text>     <text> into <path>, \n and \r read as printf %b reads them, no newline added
#   copy | <from> | <path>      a file, @past naming past.base, a Board.base the plugin shipped before
#   rm | <path>, mkdir | <path>, fifo | <path>, symlink | <target> | <path>, chmod | <mode> | <path>
#   run | init                  init_project, from p/, with init_ci, init_hook and init_commit_step stubbed out
#   run | done                  auto_mode_done
# A run's row is <case> TAB run TAB <n> TAB <init|done> TAB <exit> TAB <stdout> TAB <die>: its stdout
# without init's last-step line, as $( ) gives it, and the text of the swarm: line on its stderr. After
# the case's steps, each path under the root but .git, home/, cc/ and p/.swarm/ (auto-mode-done aside)
# gets a row <case> TAB file TAB <path> TAB <kind> TAB <detail>: f and the file's sha256 (unreadable when
# it cannot be read; - for auto-mode-done, whose date the Go test checks), l and the link's target, d or
# p (a fifo) and -. Each root reads as <tmp>, and each text is Go-quoted without its quotes
# (\\ \" \t \n \r), as strconv.Unquote reads it. board_test.go replays the cases, so it needs no bash.
#
# init_claude's _merge-rule calls run the tree's own binary through bin/swarm.sh, as binary_run does.
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C, umask 022, as a user who
# cannot read a mode 000 file. Run it again only to add a case, and read the diff.
# DIE_FILE, DIE_LEVEL, PROJECT_DIR, BOARD, SWARM_HOME and AUTO_MODE_DONE are read by lifecycle.sh.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C
umask 022

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(cd "$(mktemp -d)" && pwd -P)"
trap 'chmod -R u+rwx "${tmp}"; rm -rf "${tmp}"' EXIT

die() { echo "swarm: $*" >&2; exit 1; }
DIE_FILE=""
DIE_LEVEL=-1
PROJECT_DIR="${tmp}/none"
SWARM_HOME="${tmp}/none"
# lifecycle.sh reads settings swarm.sh loads at its top level, which init never uses.
set +u
# shellcheck source=/dev/null
source "${root}/bin/lib/lifecycle.sh"
set -u
board_rel() { [[ "${BOARD}" == "${PROJECT_DIR}" ]] || echo "${BOARD#"${PROJECT_DIR}"/}/"; }
binary_run() { SWARM_PROJECT="${PROJECT_DIR}" bash "${root}/bin/swarm.sh" "$@"; }
init_ci() { :; }
init_hook() { :; }
init_commit_step() { :; }

# quote <text> — <text> Go-quoted without its quotes.
quote() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# start <name> — a new case's root, with the frame lifecycle.sh reads set for it.
start() {
  name="$1" n=0 board_dir=board dir="${tmp}/$1"
  mkdir -p "${dir}/p/.claude/swarm" "${dir}/home/templates" "${dir}/cc"
  cp -R "${here}/templates" "${dir}/home/templates/docs"
  git -C "${dir}/p" init -q
  PROJECT_DIR="${dir}/p" SWARM_HOME="${dir}/home" AUTO_MODE_DONE="${dir}/p/.swarm/auto-mode-done"
  export CLAUDE_CONFIG_DIR="${dir}/cc"
}

# step <line> — one of the case's steps.
step() {
  local op="${1%% | *}" rest="${1#* | }" a b=""
  a="${rest%% | *}"
  [[ "${rest}" != *" | "* ]] || b="${rest#* | }"
  case "${op}" in
    board) board_dir="${a}" ;;
    write) mkdir -p "$(dirname "${dir}/${a}")"; printf '%b' "${b}" > "${dir}/${a}" ;;
    copy) mkdir -p "$(dirname "${dir}/${b}")"
          if [[ "${a}" == @past ]]; then cp "${here}/past.base" "${dir}/${b}"; else cp "${dir}/${a}" "${dir}/${b}"; fi ;;
    rm) rm "${dir}/${a}" ;;
    mkdir) mkdir -p "${dir}/${a}" ;;
    fifo) mkdir -p "$(dirname "${dir}/${a}")"; mkfifo "${dir}/${a}" ;;
    symlink) mkdir -p "$(dirname "${dir}/${b}")"; ln -s "${a}" "${dir}/${b}" ;;
    chmod) chmod "${a}" "${dir}/${b}" ;;
    run) run "${a}" ;;
    *) die "${name}: unknown step: $1" ;;
  esac
}

# run init|done — the function, under set -e as dispatch runs it, and its row.
run() {
  local rc=0 out err
  n=$((n + 1))
  BOARD="${PROJECT_DIR}/${board_dir}"; [[ "${board_dir}" != . ]] || BOARD="${PROJECT_DIR}"
  set +e
  case "$1" in
    init) (set -e; cd "${PROJECT_DIR}"; init_project) > "${tmp}/out" 2> "${tmp}/err" < /dev/null ;;
    done) (set -e; auto_mode_done) > "${tmp}/out" 2> "${tmp}/err" < /dev/null ;;
  esac
  rc=$?
  set -e
  out="$(sed '/^Last step: /d' "${tmp}/out")"
  err="$(sed -n 's/^swarm: //p' "${tmp}/err" | tail -1)"
  printf '%s\trun\t%s\t%s\t%s\t%s\t%s\n' "${name}" "${n}" "$1" "${rc}" \
    "$(quote "${out//"${dir}"/<tmp>}")" "$(quote "${err//"${dir}"/<tmp>}")"
}

# snapshot — a row for each path under the case's root that the rows keep.
snapshot() {
  local f kind detail
  while IFS= read -r f; do
    case "${f}" in p/.swarm|p/.swarm/*) [[ "${f}" == p/.swarm/auto-mode-done ]] || continue ;; esac
    detail=-
    if [[ -L "${dir}/${f}" ]]; then kind=l; detail="$(readlink "${dir}/${f}")"
    elif [[ -d "${dir}/${f}" ]]; then kind=d
    elif [[ -p "${dir}/${f}" ]]; then kind=p
    else
      kind=f
      [[ "${f}" == p/.swarm/auto-mode-done ]] \
        || detail="$(shasum -a 256 2>/dev/null < "${dir}/${f}" | cut -c1-64)" || detail=unreadable
    fi
    printf '%s\tfile\t%s\t%s\t%s\n' "${name}" "$(quote "${f}")" "${kind}" "$(quote "${detail}")"
  done < <(cd "${dir}" && find . -mindepth 1 \( -name .git -o -path ./home -o -path ./cc \) -prune -o -print \
    | sed 's|^\./||' | LC_ALL=C sort)
}

name=""
{
  while IFS= read -r -u 3 line; do
    case "${line}" in
      "== "*" ==") [[ -z "${name}" ]] || snapshot; line="${line#== }"; start "${line% ==}" ;;
      ""|"#"*) ;;
      *) step "${line}" ;;
    esac
  done 3< "${here}/cases.txt"
  snapshot
} > "${here}/expected.tsv"
