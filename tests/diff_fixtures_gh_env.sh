# shellcheck shell=bash
# diff_fixtures_gh_env.sh — tests/diff_run.sh's fixture for the variables a run hands every gh it starts
# (mainGhEnv in cmd/swarm/main_gh_env.go, internal/ghenv; bin/swarm.sh's exports before them). fx_gh_env's gh
# stub appends what it sees to a file: PATH's first entry, how many entries are the tree's gh-shim,
# SWARM_GH_LOG, SWARM_GH_VIA and SWARM_WORKFLOW_CACHE, each `unset` when it is. The command prints that
# line after each run's exit code:
#   - `swarm.sh _ci-gate methods o/r`, which makes one gh call, with the via unset, set and set empty, with
#     the cache unset, set empty and set, and with the shim already on PATH, last.
#   - the same entry of the binary, which needs no frame, run straight with no project, as a hook runs one:
#     it sets none of them.
# A tree from before the cache's variable (v0.47.2) gets the default from the fixture where a run leaves it unset.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# GH_ENV_RUNS: $1 the tree, $2 its binary, $3 the stub's file, $4 the cache's default on a tree that sets none. Each case is a label, then env's words.
# shellcheck disable=SC2016 # the inner bash expands its own variables
GH_ENV_RUNS='tree="$1" bin="$2" seen="$3" cache="$4"
seen() { echo "$1: exit=$2"; cat "${seen}"; rm -f "${seen}"; }
sw() { local l="$1" rc=0; shift; env -u SWARM_GH_VIA -u SWARM_WORKFLOW_CACHE ${cache:+"SWARM_WORKFLOW_CACHE=${cache}"} "$@" bash "${tree}/bin/swarm.sh" _ci-gate methods o/r || rc=$?; seen "${l}" "${rc}"; }
sw "nothing set"
sw "via set" "SWARM_GH_VIA=swarm.sh merge"
sw "via empty" SWARM_GH_VIA=
sw "cache empty" SWARM_WORKFLOW_CACHE=
sw "cache set" SWARM_WORKFLOW_CACHE=/elsewhere
sw "shim last on PATH" "PATH=${PATH}:${tree}/bin/gh-shim"
rc=0; env -u SWARM_GH_VIA -u SWARM_WORKFLOW_CACHE "${bin}" _ci-gate methods o/r || rc=$?
seen "no project" "${rc}"'

fx_gh_env() {
  local cache=""
  mkdir -p "${ROOT}/proj/.claude/swarm"
  git -C "${ROOT}/proj" init -q
  : > "${ROOT}/proj/.claude/swarm/config"
  grep -rqs SWARM_WORKFLOW_CACHE "${TREE}/bin/swarm.sh" "${TREE}/internal/ghenv" \
    || cache="$(cd "${ROOT}/proj" && pwd -P)/.swarm/workflow-cache"
  {
    printf '#!/usr/bin/env bash\nSEEN=%q SHIM=%q\n' "${ROOT}/seen" "${TREE}/bin/gh-shim"
    cat <<'GH_ENV_STUB'
n=0; IFS=: read -r -a dirs <<< "${PATH}"
for d in "${dirs[@]}"; do [[ "${d}" != "${SHIM}" ]] || n=$((n + 1)); done
printf '  first=%s shims=%s log=%s via=%s cache=%s\n' "${PATH%%:*}" "${n}" "${SWARM_GH_LOG-unset}" "${SWARM_GH_VIA-unset}" \
  "${SWARM_WORKFLOW_CACHE-unset}" >> "${SEEN}"
echo '{"squashMergeAllowed":true,"mergeCommitAllowed":true,"rebaseMergeAllowed":true}'
GH_ENV_STUB
  } > "${ROOT}/gh-env-gh"
  chmod +x "${ROOT}/gh-env-gh"
  FX_GH="${ROOT}/gh-env-gh"
  FX_CWD="${ROOT}/proj"
  FX_CALLS=("gh repo view")
  FX_CMD=(bash -c "${GH_ENV_RUNS}" _ "${TREE}" "$(config_bin)" "${ROOT}/seen" "${cache}")
}
