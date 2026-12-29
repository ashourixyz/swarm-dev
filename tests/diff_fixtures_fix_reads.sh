# shellcheck shell=bash
# diff_fixtures_fix_reads.sh — tests/diff_run.sh's body fixture for the readers of the red-main log and the
# helpers CI output goes through: the binary's _key-reds, _red-mains, _main-red, _main-key, _ci-data and
# _red-names-only (cmd/swarm/fix_reads.go). fx_fix_reads_body runs each entry, but in an older tree, one with
# a bin/lib, it calls that tree's own functions (key_reds, red_mains, main_key, and those of main_red, ci_data
# and red_names_only it has), so the two are compared on every case. It never runs swarm.sh.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what
# a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# FIX_READS_DONE: the line the body prints once every case gave what it should, its FX_EXPECT.
FIX_READS_DONE="fix reads body: done"

# FIX_READS_BODY: the body, as bash -c's program: <tree> <project> <binary> <done line>. In a tree
# with bin/lib it sources that in swarm.sh's order with what binary_run reads from swarm.sh. It then checks each
# function's output: `<case>: <output>` for each that exits 0 with the wanted text, and the done line. The first
# that does not says so on stderr, exit 1.
# shellcheck disable=SC2016 # the program's own $1 to $4 and names
FIX_READS_BODY='set -euo pipefail
PROJECT_DIR="$2"; SWARM_HOME="$1"; BOARD="$2/docs"; STATE_DIR="$2/.swarm/state"; AGENT_NAME_MAX=32
if [[ -e "$1/bin/lib/merge.sh" ]]; then for l in agents build board merge binary; do . "$1/bin/lib/$l.sh"; done; fi
die() { echo "swarm: $*" >&2; exit 1; }
board_rel() { echo docs/; }
declare -F key_reds > /dev/null || key_reds() { binary_run _key-reds "$@"; }
declare -F red_mains > /dev/null || red_mains() { binary_run _red-mains; }
declare -F main_key > /dev/null || main_key() { binary_run _main-key "$@"; }
declare -F main_red > /dev/null || main_red() { binary_run _main-red; }
declare -F ci_data > /dev/null || ci_data() { binary_run _ci-data; }
declare -F red_names_only > /dev/null || red_names_only() { binary_run _red-names-only "$1"; }
agent_name() { printf %s "$1"; }
DIE_FILE=""; DIE_LEVEL=-1; CONFIG_KEYS=""; BOARD_IN_REPO=1
export SWARMDEV_BIN="$3"
declare -F binary_run > /dev/null || binary_run() { SWARM_PROJECT="${PROJECT_DIR}" SWARMDEV_HOME="${SWARM_HOME}" "${SWARMDEV_BIN}" "$@"; }   # the binary builds its frame
want() { # <case> <text> <function> [args]
  local got name="$1" text="$2"; shift 2
  got="$("$@")" || { echo "${name}: $1 failed" >&2; exit 1; }
  [[ "${got}" == "${text}" ]] || { echo "${name}: got ${got}, not ${text}" >&2; exit 1; }
  echo "${name}: ${got}"
}
r1=1111111111111111111111111111111111111111; r2=2222222222222222222222222222222222222222
s1=3333333333333333333333333333333333333333; s2=4444444444444444444444444444444444444444
t1=5555555555555555555555555555555555555555; nl="
"
want "every red of a key" "${r1}${nl}${r2}" key_reds "o/r main"
want "the live reds of a key" "${r2}" key_reds "o/r main" live
want "a key with no red" "" key_reds "o/none main" live
want "the red bases, oldest first" "${r2} o/r main test (failure); lint (cancelled)${nl}${s2} o/s main test (failure)${nl}${t1} o/t main test (failure)" red_mains
want "the newest red with a fix to build" "${s2} o/s main test (failure)" main_red
want "a key" "own/repo Release/V1" main_key Own/Repo Release/V1
want "red checks, their URLs off" "test (linux) (failure); lint (cancelled)" red_names_only "test (linux) (failure) https://x.example/1; lint (cancelled) None"
want "CI output, fit to quote" "$(< "$2/ci.want")" ci_data < "$2/ci"
want "no CI output" "" ci_data < /dev/null
echo "$4"'

# fix_reads_row <command> <target> <outcome> — one more line in the body's events.tsv (FIX_READS_P).
fix_reads_row() { printf '2026-12-01T00:00:00Z\t%s\t%s\tw:me\t%s\n' "$@" >> "${FIX_READS_P}/.swarm/events.tsv"; }

# On o/r main, a red an older main-green (one naming no red) cleared, then a red whose row has a tail. On o/s
# main, a red, then one whose fix retired, superseded by the first's. On o/t main, the newest red, its fix
# escalated to the lead, so main_red takes the one before it. CI output holds control characters and a line of
# 301 characters.
fx_fix_reads_body() {
  local d r1 r2 s1 s2 t1 x
  FIX_READS_P="${ROOT}/proj"
  r1="$(printf '1%.0s' {1..40})"; r2="$(printf '2%.0s' {1..40})"; s1="$(printf '3%.0s' {1..40})"
  s2="$(printf '4%.0s' {1..40})"; t1="$(printf '5%.0s' {1..40})"; x="$(printf 'x%.0s' {1..300})"
  mkdir -p "${FIX_READS_P}/docs/stories" "${FIX_READS_P}/.swarm/state"
  for d in "${r2}" "${s2}"; do printf -- '---\nkind: code\nstatus: ready\n---\n' > "${FIX_READS_P}/docs/stories/fix-main-${d:0:7}.md"; done
  printf -- '---\nkind: lead\nstatus: ready\n---\n' > "${FIX_READS_P}/docs/stories/fix-main-${t1:0:7}.md"
  fix_reads_row main-red "${r1}" "o/r main test (failure)"
  fix_reads_row main-green "${t1}" "o/r main"
  fix_reads_row main-red "${r2}" "o/r main test (failure); lint (cancelled) ~~ version=0.48.3"
  fix_reads_row main-red "${s2}" "o/s main test (failure)"
  fix_reads_row main-red "${s1}" "o/s main test (failure)"
  fix_reads_row fix-main "fix-main-${s1:0:7}" "retired: superseded by fix-main-${s2:0:7}"
  fix_reads_row main-red "${t1}" "o/t main test (failure)"
  printf 'a\001b\033[31mc\td\177e\n%sy\nlast\n' "${x}" > "${FIX_READS_P}/ci"
  printf 'ab[31mcde\n%s\nlast\n' "${x}" > "${FIX_READS_P}/ci.want"
  FX_CWD="${FIX_READS_P}"; FX_CALLS=(); FX_EXPECT="${FIX_READS_DONE}"
  FX_CMD=(bash -c "${FIX_READS_BODY}" _ "${TREE}" "${FIX_READS_P}" "$(config_bin)" "${FIX_READS_DONE}")
}
