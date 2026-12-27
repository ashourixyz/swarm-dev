# shellcheck shell=bash
# diff_fixtures_clean_env.sh — tests/diff_run.sh's fixture for clean_env (bin/lib/agents.sh): the agent's
# own ZDOTDIR made afresh, and the launch wrapper typed into its pane, once more after a run herdr refused.
# fx_clean_env_body runs the binary's _clean-env (cmd/swarm/clean_env.go) on the tree's binary directly,
# with the frame set here, never through swarm.sh, whose own start runs awk (bin/swarm.sh's
# SWARM_SLEEP_SCALE check), so tests/nopy_list.txt can bar python3, awk, sed and perl for it. A tree with
# no bin/ported/_clean-env runs its own bash clean_env, sourced from bin/lib/agents.sh alone. The two
# trees' herdr calls, the wrapper each typed (the herdr stub keeps a copy) and the ZDOTDIR's files are
# compared byte for byte. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The body: clean_env w:1 s FX_TOKEN try, in project ROOT/proj, with start_herdr_stub's herdr
# (diff_fixtures_start.sh) refusing the first pane run and missing the second try's marker. So it naps,
# types try 2's wrapper (exporting FX_TOKEN, and SWARM_PROJECT, set relative, as the project's absolute
# path), waits for try 2's marker, removes both wrappers and prints why the pane's shell did not take
# the environment, exiting 0. The ZDOTDIR holds a file an earlier agent left, which is gone after.
fx_clean_env_body() {
  local p bin
  P="${ROOT}/proj" H="${ROOT}/h"
  mkdir -p "${P}/.swarm/zdotdir/s" "${H}"
  p="$(cd "${P}" && pwd -P)"
  echo "export PLANTED=1" > "${p}/.swarm/zdotdir/s/.zshrc"
  start_herdr_stub "${ROOT}/herdr-stub" "${H}"
  echo 1 > "${H}/run-fail"; echo 1 > "${H}/mark-fail"
  FX_HERDR="${ROOT}/herdr-stub"
  # The gh shim's variables as swarm.sh's run has them, the shim ahead of diff_run.sh's own: the start writes them
  # into the agent's files, and a binary from before internal/ghenv takes them from its caller.
  FX_ENV=(FX_TOKEN=fx SWARM_PROJECT=proj SWARM_SLEEP_SCALE=0.01
    "SWARM_GH_LOG=${p}/.swarm/gh-calls.tsv" "SWARM_GH_VIA=swarm.sh clean-env")
  FX_EXPECT="s: the pane's shell did not take the agent's environment: {\"error\":{\"code\":\"timeout\",\"message\":\"no match before the timeout\"}}"
  FX_CALLS=("herdr pane run w:1" "herdr pane wait-output w:1")
  if [[ ! -f "${TREE}/bin/ported/_clean-env" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands $1 and $2
    FX_CMD=(bash -c 'PATH="$1/bin/gh-shim:${PATH}"; PROJECT_DIR="$2"; . "$1/bin/lib/agents.sh" && clean_env w:1 s FX_TOKEN try && printf "%s\n" "${CLEAN_ENV_ERR}"' _ "${TREE}" "${p}")
    return 0
  fi
  bin="$(reader_plugin_bin)"
  FX_ENV+=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs")
  # shellcheck disable=SC2016 # the inner bash expands $1, $@ and PATH
  FX_CMD=(bash -c 'PATH="$1:${PATH}"; shift; exec "$@"' _ "${TREE}/bin/gh-shim" "${bin}" _clean-env 4242 w:1 s FX_TOKEN try)
}
