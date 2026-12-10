# shellcheck shell=bash
# diff_fixtures_storyprs.sh — tests/diff_run.sh's body fixture for pr_stories and stories_prs
# (bin/lib/board.sh), which run the binary's _reader pr-stories and _reader stories-prs. The public
# fixtures that run them through swarm.sh are grants-fixtures' story PRs (diff_fixtures_grants.sh),
# graph-fixtures' costs holds (diff_fixtures_graph.sh) and the merge fixtures. diff_run.sh sources this
# file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings, and sets ROOT and TREE

# The body: both forms on a board of two stories, run as the tree's binary (reader_plugin_bin, in
# diff_fixtures_plugin.sh) with the frame set here, never through swarm.sh, whose own start runs awk
# (bin/swarm.sh's SWARM_SLEEP_SCALE check), so tests/nopy_list.txt can bar awk, sed and perl for it.
# Story a lists the PR in another spelling and b another PR. Its stdout, stderr and exit status are
# dropped, and it exits 1 unless pr-stories prints a alone and stories-prs prints a row for each story.
# A tree with no cmd/swarm/reader_storyprs.go has neither form and runs nothing, so both trees match
# and the run shows only whether the forms start a program they must not.
fx_reader_storyprs_body() {
  local p
  diff_empty_project
  if [[ ! -f "${TREE}/cmd/swarm/reader_storyprs.go" ]]; then FX_CMD=(true); return 0; fi
  p="$(cd "${ROOT}/proj" && pwd -P)"
  mkdir -p "${p}/docs/stories"
  printf -- '---\nstatus: review\nprs: ["https://GitHub.com/O/r/pull/007"]\n---\n' > "${p}/docs/stories/a.md"
  printf -- '---\nstatus: review\nprs: https://github.com/o/r/pull/8\n---\n' > "${p}/docs/stories/b.md"
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs")
  # shellcheck disable=SC2016 # the inner bash expands $1, s and r
  FX_CMD=(bash -c 's="$("$1" _reader pr-stories https://github.com/o/r/pull/7 2> /dev/null)" && [ "${s}" = a ] &&
    r="$("$1" _reader stories-prs 2> /dev/null)" && [ "${r}" = "a [\"https://GitHub.com/O/r/pull/007\"]
b https://github.com/o/r/pull/8" ]' _ "$(reader_plugin_bin)")
}
