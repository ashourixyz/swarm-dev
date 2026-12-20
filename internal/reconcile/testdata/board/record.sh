# shellcheck shell=bash disable=SC2034,SC2329 # the globals and stubs the eval'd bash reads and calls
# record.sh — rewrites expected.tsv from bin/lib/board.sh's reconcile_board, the bash board.go ports. Run it
# from anywhere, with no argument: `/bin/bash internal/reconcile/testdata/board/record.sh`.
#
# It cuts reconcile_board, and board, pr_key and set_status which it runs in the shell, out of board.sh, and
# runs each row of cases.tsv over a fresh board. A row is, tab-separated, the case's name and any
# <key>=<value> that is not the default below. PRs are numbers, for https://github.com/o/r/pull/<n>; any
# other word is a URL as it is. Lists are separated by ;.
#   items=s review 1   the board: "<slug> <status> <PR>..." a story, or an epic when <slug> starts epics/
#   prs=1 MERGED       what pr_state reads of each PR: "<PR> <state>"; one not named cannot be read
#   branch=            what branch_merged reads of a story's branch: "<slug> <PR>", or "<slug> unread"
#   build=             what kept_build finds: "<slug> dirty", or "<slug> unread"; else the build may go
#   into=              what _combined-into reads of a closed PR: "<PR> <n>" or "<PR> unread"; else none
#   builder=           builder_state: "<slug> open" or "<slug> unknown"; else none
#   pane=              the slugs whose builder's pane merged_build could not close
#   upstream=1, behind=0, in_repo=1    has_upstream, behind_upstream, BOARD_IN_REPO
#   pull=ok            pull_board_repo: ok, or fail
#   gone=, done=       the stories whose file the pull deletes, or marks done
#   untracked=         the stories whose file git does not track
#   restack=0, green=0 the exit codes of restack_children and green_mains
#   die=               the step that dies: clear_build, merged_build, state_set, state_drop, delete_item
#                      or drop_gone
# Everything reconcile_board runs but those four functions is a stub, which writes a "> " line to stdout
# when it is called, so a row holds the calls in their order among the lines the bash printed.
#
# Each expected.tsv row is <case> TAB <exit> TAB <stdout> TAB <stderr>, the last two Go-quoted without their
# quotes, with the case's root written ROOT. board_test.go reads the rows.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add a case,
# and read the diff.
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
out="${here}/expected.tsv"

# cut_fn <function> — the function's definition from board.sh, one line or to the first `}` alone.
cut_fn() { awk -v f="$1() {" 'index($0, f) == 1 { on = 1 } on { print } on && (/^}$/ || (index($0, f) == 1 && /}$/)) { exit }' "${repo}/bin/lib/board.sh"; }
for fn in reconcile_board board pr_key set_status; do eval "$(cut_fn "${fn}")"; done

# url <PR>; look <list> <word> — the rest of the list's entry that starts with <word>; has <list> <word>.
url() { if [[ "$1" =~ ^[0-9]+$ ]]; then echo "https://github.com/o/r/pull/$1"; else echo "$1"; fi; }
look() {
  local e
  while IFS= read -r e; do
    if [[ "${e%% *}" == "$2" || "$(url "${e%% *}")" == "$2" ]]; then echo "${e#* }"; return 0; fi
  done <<< "${1//;/$'\n'}"
}
has() { [[ ";$1;" == *";$2;"* ]]; }
called() { echo "> $*" >&3; }
slug_of() { basename "$1" .md; }
die() { echo "swarm: $*" >&2; exit 1; }
dies() { [[ "${C_die}" != "$1" ]] || die "$1 died"; }

fm() { [[ ! -f "$1" ]] || sed -n "s/^$2: *//p" "$1" | head -1; }
reconcile_reads() { :; }
pr_batch() { called pr_batch; PR_STATES=batch; BRANCH_ASKED=batch; }
pr_state() {
  local st
  called "pr_state $1"; st="$(look "${C_prs}" "$1")"
  [[ -n "${st}" ]] || return 1
  echo "${st}"
}
branch_merged() {
  local pr
  called "branch_merged $(slug_of "$1")"; pr="$(look "${C_branch}" "$(slug_of "$1")")"
  [[ "${pr}" != unread ]] || return 1
  [[ -z "${pr}" ]] || url "${pr}"
}
kept_build() {
  called "kept_build $(slug_of "$1")"
  case "$(look "${C_build}" "$(slug_of "$1")")" in
    dirty) echo "/wt/$(slug_of "$1") has uncommitted changes" ;;
    unread) return 2 ;;
    *) return 1 ;;
  esac
}
binary_run() {
  local into
  [[ "$1" == _combined-into ]] || { echo "unexpected binary_run $*" >&2; exit 99; }
  called "combined $2"; into="$(look "${C_into}" "$2")"
  case "${into}" in unread) return 2 ;; "") echo none; return 1 ;; *) echo "combined ${into}" ;; esac
}
builder_state() { local st; called "builder_state $1"; st="$(look "${C_builder}" "$1")"; echo "${st:-none}"; }
clear_build() { called "clear_build $1|$2|$3"; dies clear_build; }
merged_build() {
  called "merged_build $1"; dies merged_build
  CLOSE_PANE_KEPT=""; ! has "${C_pane}" "$1" || CLOSE_PANE_KEPT=1
}
state_set() { local f="$1"; shift; called "state_set $(slug_of "${f}")$(printf '|%s' "$@")"; dies state_set; }
state_drop() { called "state_drop $(slug_of "$1")"; dies state_drop; }
delete_item() { called "delete_item $(slug_of "$1")"; dies delete_item; echo "deleted: $1"; }
record_event() { called "event $1 $2 $3"; }
restack_children() { called "restack $*"; return "${C_restack}"; }
has_upstream() { called has_upstream; [[ "${C_upstream}" == 1 ]]; }
behind_upstream() { called behind_upstream; [[ "${C_behind}" == 1 ]]; }
pull_board_repo() {
  local f
  called pull
  [[ "${C_pull}" == ok ]] || { PULL_WHY="cannot fetch; pull it by hand"; return 1; }
  for f in ${C_gone//;/ }; do rm "${BOARD}/stories/${f}.md"; done
  for f in ${C_done//;/ }; do echo "status: done" > "${BOARD}/stories/${f}.md"; done
}
git() {
  [[ "$1 $2 $3 $4 $5" == "-C ${PROJECT_DIR} ls-files --error-unmatch --" ]] || { echo "unexpected git $*" >&2; exit 99; }
  called "tracked $(slug_of "$6")"; ! has "${C_untracked}" "$(slug_of "$6")"
}
green_mains() { called green_mains; return "${C_green}"; }
drop_gone_state() { called "drop_gone ${PR_STATES}${BRANCH_ASKED}"; dies drop_gone; }

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"
  printf '%s' "${v}"
}

: > "${out}"
while IFS= read -r row; do
  IFS=$'\t' read -r -a fields <<< "${row}"
  name="${fields[0]}"
  C_items="s review 1" C_prs="1 MERGED" C_branch="" C_build="" C_into="" C_builder="" C_pane="" C_upstream=1
  C_behind=0 C_in_repo=1 C_pull=ok C_gone="" C_done="" C_untracked="" C_restack=0 C_green=0 C_die=""
  for kv in ${fields[@]+"${fields[@]:1}"}; do printf -v "C_${kv%%=*}" '%s' "${kv#*=}"; done
  case_root="${tmp}/${name}"; PROJECT_DIR="${case_root}/project"; BOARD="${PROJECT_DIR}/board"
  BOARD_IN_REPO="${C_in_repo}"; CLOSE_PANE_KEPT=""; PULL_WHY=""; PR_STATES=""; BRANCH_ASKED=""
  mkdir -p "${BOARD}/stories" "${BOARD}/epics"
  printf 'status: review\nprs: %s\n' "$(url 1)" > "${BOARD}/stories/README.md"
  while read -r item status prs; do
    [[ -n "${item}" ]] || continue
    [[ "${item}" == epics/* ]] || item="stories/${item}"
    line=""; for pr in ${prs}; do line+="${line:+ }$(url "${pr}")"; done
    { echo "status: ${status}"; [[ -z "${line}" ]] || echo "prs: ${line}"; } > "${BOARD}/${item}.md"
  done <<< "${C_items//;/$'\n'}"
  set +e; ( set -e; reconcile_board ) > "${tmp}/out" 2> "${tmp}/err" 3>&1 < /dev/null; rc=$?; set -e
  got="$(cat "${tmp}/out"; printf x)"; got="${got%x}"; got="${got//${case_root}/ROOT}"
  err="$(cat "${tmp}/err"; printf x)"; err="${err%x}"; err="${err//${case_root}/ROOT}"
  printf '%s\t%s\t%s\t%s\n' "${name}" "${rc}" "$(q "${got}")" "$(q "${err}")" >> "${out}"
done < "${here}/cases.tsv"
