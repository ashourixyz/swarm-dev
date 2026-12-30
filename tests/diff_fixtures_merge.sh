# shellcheck shell=bash
# diff_fixtures_merge.sh — tests/speed_run.sh's merge fixtures: each runs the tree under test's own
# swarm.sh merge on a project merge_fixture.sh builds (fresh, its gh, herdr and claude stubs), with
# every stub answer fixed. Not merge_fixture.sh's merge(), which runs the harness checkout's swarm.sh
# and folds stderr into stdout: the command here is the tree's, with merge()'s env (SWARM_MERGE_POLL=0
# and the zero waits), so no poll count follows the clock. speed_run.sh sources this file, and every
# other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2154 # speed_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and the rest

DIFF_MERGE_FIXTURE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/merge_fixture.sh"

# diff_merge_project [config line]... — merge_fixture.sh's project under ${ROOT}, fresh with these
# config lines: story s in review on ${URL}, head ${H1} green, no merge queue, and CI on the merge
# commit ${M} green. The command runs in the project, with the stubs as gh and herdr and the
# claude stub first on PATH.
diff_merge_project() {
  export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
  # shellcheck source=tests/merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
  . "${DIFF_MERGE_FIXTURE}"
  fresh "$@"
  FX_CWD="${P}"; FX_GH="${ROOT}/bin/gh"; FX_HERDR="${ROOT}/bin/herdr"
  # merge()'s env, and merge_fixture.sh's git config for tags. Every CI wait ends on its first read,
  # so the CI limit only bounds a slow machine.
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" SWARM_MERGE_POLL=0 SWARM_MERGE_READ_WAIT=0 SWARM_MERGE_CI_GRACE=0
    SWARM_MERGE_CI_SECONDS=60 SWARM_RELEASE_WAIT=0 "GIT_CONFIG_COUNT=${GIT_CONFIG_COUNT}"
    "GIT_CONFIG_KEY_0=${GIT_CONFIG_KEY_0}" "GIT_CONFIG_VALUE_0=${GIT_CONFIG_VALUE_0}"
    "GIT_CONFIG_KEY_1=${GIT_CONFIG_KEY_1}" "GIT_CONFIG_VALUE_1=${GIT_CONFIG_VALUE_1}")
}
# diff_merge <args>... — the command: the tree's swarm.sh merge <args>.
diff_merge() { FX_CMD=(bash "${TREE}/bin/swarm.sh" merge "$@"); }

# A direct merge: squash at ${H1}, CI green on ${M}, reconcile finishes s.
fx_merge_direct() { diff_merge_project; diff_merge "${URL}"; FX_EXPECT="main-ci: ok"; }
