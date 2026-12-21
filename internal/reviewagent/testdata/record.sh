# shellcheck shell=bash disable=SC2034 # the globals the eval'd bash reads
# record.sh — rewrites bash.txt from cases.txt, through bin/lib/build.sh's review_words,
# review_fast_forward, review_at_head, review_own_pane, review_moved, review_next and review_recheck as
# they are, with agent_name and worktree_for from bin/swarm.sh. Run it in a checkout whose build.sh
# still has their bash bodies: `bash internal/reviewagent/testdata/record.sh`.
#
# Each case runs in a fresh <root>: a project <root>/proj with a .git folder, board/stories/s.md and
# .swarm/reviews, and the worktree <root>/proj-wt/s. Its run line is `at <slug> <PR URL> [mode]`
# (review_at_head, then its three globals printed), `next <slug> <PR URL>` or `recheck <slug> <PR URL>
# <old head> <file:line>...`, under set -e as dispatch runs them. The rest of a case's keys set up the
# stand-ins, which athead_test.go's fakes copy:
#   no-story, review-story, no-worktree   the story file missing, a review-s.md beside it, no worktree
#   head-file <sha>, head-file-raw <sha>  .swarm/reviews/s.head, with a newline or with none
#   findings 1, round <line>              s.md holds "old findings"; each round line is one of s.round.md
#   herdr-pane <id>, secs <n>             HERDR_PANE_ID and SWARM_RECHECK_CI_SECONDS
#   repo-fail <text>                      repo_dir prints it and fails; else it prints <root>/proj
#   gh-head <v>...                        gh's headRefOid reads in turn, the last repeated; fail exits 1
#   prinfo <line>|fail                    gh's baseRefName,changedFiles read ("main 3" by default)
#   origin <url>                          git remote get-url origin (https://github.com/o/r.git)
#   record <rc> [<line>]                  _unreviewed record's exit and line (0)
#   at <sha>                              the worktree's HEAD, which a fast-forward moves to the head
#   dirty 1, have 0, fetch slow|fail      git status prints a change; cat-file fails; fetch exits 142 or 1
#   ancestor 0, nonmerge <sha>, ff fail   merge-base fails; rev-list prints it; merge fails
#   base-merged <sha>, pane <id>, list-fail 1   base_merged's sha; review-s's pane; herdr's list fails
#   rounds <round> <started>              review_rounds (1 0)
#   base <name>|fail                      base_for (main)
#   pass 1, named <why>, hunks <why>      review_pass passes; recheck_named and recheck_hunks fail with why
#   ci <rc>, ci-out <text>                ci_gate's exit (0) and output, printf %b's escapes read
# dropped_lines_cmd and review_round_line print fixed lines.
#
# A case's record is its exit, stdout, stderr, the stand-ins' calls in order and each file under
# .swarm/reviews with its lines indented, <root> standing for the case's root.
# The recorded bash.txt came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to
# add a case, and read the diff.
set -uo pipefail
export LC_ALL=C
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "${here}/../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

# fns <file> <name>... — the definitions of those functions in file, as they are.
fns() {
  local f="$1" n; shift
  for n in "$@"; do sed -n "/^${n}() {/,/^}/p" "${f}"; done
}
# eval, not source <(...), which bash 3.2 reads as empty.
eval "$(fns "${root}/bin/lib/build.sh" review_words review_fast_forward review_at_head review_own_pane \
  review_moved review_next review_recheck)"
eval "$(fns "${root}/bin/swarm.sh" agent_name worktree_for)"
eval "$(grep -E '^(REVIEW_FETCH_SECONDS|RECHECK_CI_SECONDS)=' "${root}/bin/lib/build.sh")"
AGENT_NAME_MAX=32
SHA_A="$(printf 'a%.0s' {1..40})"; SHA_B="$(printf 'b%.0s' {1..40})"; SHA_C="$(printf 'c%.0s' {1..40})"
SHA_D="$(printf 'd%.0s' {1..40})"; SHA_E="$(printf 'e%.0s' {1..40})"; SHA_F="$(printf 'f%.0s' {1..40})"

# sha <text> — text with @a to @f spelled out.
sha() {
  local v="$1"
  v="${v//@a/${SHA_A}}"; v="${v//@b/${SHA_B}}"; v="${v//@c/${SHA_C}}"
  v="${v//@d/${SHA_D}}"; v="${v//@e/${SHA_E}}"; v="${v//@f/${SHA_F}}"
  printf '%s' "${v}"
}
# kv <key> — the case's value for key, or nothing.
kv() { sha "$(sed -n "s/^$1 //p" "${C}" | head -1)"; }
log() { printf '%s\n' "$*" >> "${R}/calls"; }

die() { echo "swarm: $*" >&2; exit 1; }
fm() { :; }
repo_dir() {
  local f; log repo_dir
  f="$(kv repo-fail)"
  if [[ -n "${f}" ]]; then printf '%s\n' "${f}"; return 1; fi
  printf '%s\n' "${PROJECT_DIR}"
}
binary_run() {
  local v
  [[ "$1 $2" == "_unreviewed record" ]] || { echo "unexpected binary_run $*" >&2; return 99; }
  log "record $3 $4 $5 $6"
  v="$(kv record)"; v="${v:-0}"
  [[ "${v}" != *" "* ]] || printf '%s\n' "${v#* }"
  return "${v%% *}"
}
base_merged() { log "base_merged $1 $2"; [[ "$2" == "$(kv base-merged)" ]]; }
agent_field() { log "agent_field $1 $2"; kv pane; }
herdr() { log "herdr $*"; [[ -z "$(kv list-fail)" ]]; }
review_rounds() { local v; log "rounds $1"; v="$(kv rounds)"; printf '%s\n' "${v:-1 0}"; }
base_for() {
  local b; log "base_for $1"
  b="$(kv base)"; b="${b:-main}"
  [[ "${b}" != fail ]] || return 1
  printf '%s\n' "${b}"
}
dropped_lines_cmd() { printf 'swarm.sh dropped-lines %s %s %s\n' "$1" "$2" "$3"; }
review_round_line() { echo "This is review round $1 of the story."; }
review_pass() { log "pass $1 $2 $3"; [[ -n "$(kv pass)" ]]; }
recheck_named() {
  local w; log "named $1 $2 ${*:3}"
  w="$(kv named)"
  [[ -z "${w}" ]] || { printf '%s\n' "${w}"; return 1; }
}
recheck_hunks() {
  local w; log "hunks $1 $2 $3 ${*:4}"
  w="$(kv hunks)"
  [[ -z "${w}" ]] || { printf '%s\n' "${w}"; return 1; }
}
gate_bin() { echo ci_gate; }
ci_gate() {
  local rc; shift; log "ci_gate $*"
  printf '%b' "$(kv ci-out)"
  rc="$(kv ci)"; return "${rc:-0}"
}
within() { shift; "$@"; }
gh() {
  local n v; log "gh $*"
  case "$*" in
    *headRefOid*)
      n="$(cat "${R}/gh-n" 2>/dev/null || echo 1)"; echo $(( n + 1 )) > "${R}/gh-n"
      v="$(kv gh-head | cut -d' ' -f"${n}")"
      [[ -n "${v}" ]] || v="$(kv gh-head | awk '{ print $NF }')"
      [[ "${v}" != fail ]] || return 1
      printf '%s\n' "${v}" ;;
    *baseRefName*)
      v="$(kv prinfo)"; v="${v:-main 3}"
      [[ "${v}" != fail ]] || return 1
      printf '%s\n' "${v}" ;;
  esac
}
git() {
  local v; shift 2; log "git $*"
  case "$1" in
    remote) v="$(kv origin)"; printf '%s\n' "${v:-https://github.com/o/r.git}" ;;
    rev-parse) cat "${R}/at" ;;
    status) [[ -z "$(kv dirty)" ]] || echo " M f.txt" ;;
    cat-file) [[ "$(kv have)" != 0 ]] ;;
    fetch) case "$(kv fetch)" in slow) return 142 ;; fail) return 1 ;; esac ;;
    merge-base) [[ "$(kv ancestor)" != 0 ]] ;;
    rev-list) v="$(kv nonmerge)"; [[ -z "${v}" ]] || printf '%s\n' "${v}" ;;
    merge) [[ "$(kv ff)" != fail ]] || return 1; printf '%s\n' "$4" > "${R}/at" ;;
  esac
}

# setup — the case's root, from its keys.
setup() {
  rm -rf "${R}"; mkdir -p "${R}/proj/.git" "${R}/proj/board/stories" "${R}/proj/.swarm/reviews"
  PROJECT_DIR="${R}/proj"; BOARD="${PROJECT_DIR}/board"
  local rv="${PROJECT_DIR}/.swarm/reviews"
  [[ -n "$(kv no-story)" ]] || echo "kind: code" > "${BOARD}/stories/s.md"
  [[ -z "$(kv review-story)" ]] || echo "kind: code" > "${BOARD}/stories/review-s.md"
  [[ -n "$(kv no-worktree)" ]] || mkdir -p "${R}/proj-wt/s"
  printf '%s\n' "$(kv at)" > "${R}/at"
  [[ -z "$(kv head-file)" ]] || printf '%s\n' "$(kv head-file)" > "${rv}/s.head"
  [[ -z "$(kv head-file-raw)" ]] || printf '%s' "$(kv head-file-raw)" > "${rv}/s.head"
  [[ -z "$(kv findings)" ]] || echo "old findings" > "${rv}/s.md"
  if grep -qE '^round( |$)' "${C}"; then
    sha "$(sed -n -e 's/^round //p' -e 's/^round$//p' "${C}")" > "${rv}/s.round.md"
    echo >> "${rv}/s.round.md"
  fi
  : > "${R}/calls"
}

# run_form — the case's run line, as dispatch runs it.
run_form() {
  local -a a
  read -r -a a <<< "$(kv run)"
  HERDR_PANE_ID="$(kv herdr-pane)"; SWARM_RECHECK_CI_SECONDS="$(kv secs)"
  set -e
  case "${a[0]}" in
    at) review_at_head "${a[1]}" "${a[2]}" "${a[3]:-}"
        echo "src=${REVIEW_SRC} wt=${REVIEW_WT} head=${REVIEW_HEAD}" ;;
    next) review_next "${a[1]}" "${a[2]}" ;;
    recheck) review_recheck "${a[1]}" "${a[2]}" "${a[3]:-}" "${a[@]:4}" ;;
  esac
}

# show <file> — file's lines, with <root> for the case's root.
show() { awk 1 "$1" | sed "s|${R}|<root>|g"; }

R="${tmp}/r"
out="${here}/bash.txt"
: > "${out}"
while IFS= read -r name; do
  C="${tmp}/case"
  awk -v n="${name}" '/^=== / { on = ($2 == n); next } on && NF' "${here}/cases.txt" > "${C}"
  setup
  ( run_form ) < /dev/null > "${tmp}/stdout" 2> "${tmp}/stderr"
  rc=$?
  {
    echo "=== ${name}"
    echo "rc=${rc}"
    echo "--- stdout"; show "${tmp}/stdout"
    echo "--- stderr"; show "${tmp}/stderr"
    echo "--- calls"; show "${R}/calls"
    echo "--- files"
    for f in "${PROJECT_DIR}/.swarm/reviews"/*; do
      [[ -f "${f}" ]] || continue
      echo "${f##*/}"; show "${f}" | sed 's/^/  /'
    done
  } >> "${out}"
done < <(sed -n 's/^=== //p' "${here}/cases.txt")
