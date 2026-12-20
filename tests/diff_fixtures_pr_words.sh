# shellcheck shell=bash
# diff_fixtures_pr_words.sh — tests/diff_run.sh's body fixture for the binary's _pr-words entry
# (cmd/swarm/pr_words.go), which bash's pr_words (bin/lib/lifecycle.sh) runs to split a story's prs: value
# for review --head and upgrade. fx_pr_words_body runs the rule alone, on the values pr_words_cases records,
# for tests/nopy_test.sh. Each tree runs its own pr_words, cut out of its bin/lib/lifecycle.sh, so the two
# are compared on each value. A tree with the entry's marker (bin/ported/_pr-words) gets a binary_run that
# runs its binary straight, never through swarm.sh, whose own start runs awk; the entry needs no frame.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# PR_WORDS_DONE: the line the body prints once every value split as recorded, its FX_EXPECT.
PR_WORDS_DONE="pr words body: done"

# PR_WORDS_CHECK: the body's check, as bash -c's program after a pr_words function that sets PR_WORDS from
# its argument. Its words are PR_WORDS_DONE, then a prs: value and the PR_WORDS it gives, for each case. It
# prints `<value> -> <PR_WORDS>` for each, then PR_WORDS_DONE; else it says which value failed on stderr
# and exits 1.
# shellcheck disable=SC2016 # the program's own $1, $2 and names
PR_WORDS_CHECK='done_line="$1"; shift
while [[ $# -gt 0 ]]; do
  PR_WORDS=unset
  pr_words "$1" || { echo "$1: the run failed" >&2; exit 1; }
  [[ "${PR_WORDS}" == "$2" ]] || { echo "$1: got ${PR_WORDS:-no URL}, not ${2:-no URL}" >&2; exit 1; }
  echo "$1 -> ${PR_WORDS:-no URL}"; shift 2
done
echo "${done_line}"'

# Each recorded value, through the tree's pr_words: one line over the binary, or an older tree's loop.
fx_pr_words_body() {
  local fn a=https://github.com/o/r/pull/1 b=https://github.com/o/r/pull/2 odd=https://GitHub.com/O/r/pull/007
  FX_CALLS=(); FX_EXPECT="${PR_WORDS_DONE}"
  fn="$(sed -n -e '/^pr_words() {.*}$/p' -e '/^pr_words() {$/,/^}/p' "${TREE}/bin/lib/lifecycle.sh")"
  [[ -n "${fn}" ]] || { echo "pr words body: no pr_words() in ${TREE}/bin/lib/lifecycle.sh" >&2; return 1; }
  if [[ -f "${TREE}/bin/ported/_pr-words" ]]; then
    FX_ENV=("PR_WORDS_BIN=$(config_bin)")
    # shellcheck disable=SC2016 # the program expands PR_WORDS_BIN and $@
    fn+=$'\n''binary_run() { "${PR_WORDS_BIN}" "$@"; }'
  fi
  FX_CMD=(bash -c "${fn}"$'\n'"${PR_WORDS_CHECK}" _ "${PR_WORDS_DONE}"
    "${a}" "${a}" "[${a}]" "${a}" "${a},${b}" "${a} ${b}" "${a} ${b}" "${a} ${b}" "${b}"$'\t'"${a}" "${b} ${a}"
    "[\"${a}\", '${b}']" "${a} ${b}"   # vacuous-test: ok, a prs: list in YAML, not JSON
    "${odd}" "${odd}" "${a}"$'\xff' "${a}"$'\xff' "" "" "[]" "" " , " "")
}
