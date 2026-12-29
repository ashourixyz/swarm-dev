# shellcheck shell=bash
# diff_fixtures_policy.sh — tests/diff_run.sh's fixtures for swarm.sh policy <role>, the model and
# effort each role runs on, which the binary's policy entry prints on a tree with bin/ported/policy and
# bin/swarm.sh's policy() on an older one. Each runs on diff_fixtures_cmds.sh's empty project and makes
# no gh or herdr call, so FX_CALLS names none. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# POLICY_ROLES_CMD: the run fx_policy_roles makes, with the tree's swarm.sh as $1, in the project. For
# each config (none, then risky_effort, fallback_reviewer and min_model set), it writes the config,
# prints `policy no-such-role`'s die line, then `policy <role>` and its exit status for every role that
# line names, so a role either tree drops or adds shows. Builtins only between the runs.
# shellcheck disable=SC2016 # the inner bash expands its own variables
POLICY_ROLES_CMD='s="$1"
for cfg in "" "risky_effort = high
fallback_reviewer = claude-opus-4-1
min_model = haiku"; do
  printf "%s\n" "${cfg}" > .claude/swarm/config
  echo "== config"; printf "%s\n" "${cfg}"
  out="$(bash "${s}" policy no-such-role 2>&1)" && echo "no-such-role: exit 0" || echo "no-such-role: exit $?"
  printf "%s\n" "${out}"
  roles="${out##*\(}"; roles="${roles%\)}"
  for r in ${roles}; do
    out="$(bash "${s}" policy "${r}" 2>&1)" && echo "${r}: ${out}" || echo "${r}: exit $?: ${out}"
  done
done'

# Every role, then an unknown one, with the settings policy reads unset and then set.
fx_policy_roles() { diff_empty_project; FX_CMD=(bash -c "${POLICY_ROLES_CMD}" _ "${TREE}/bin/swarm.sh"); }

# policy_bin — the tree's binary, as its swarm.sh finds it under diff_run.sh, which passes make test's
# SWARMDEV_BIN on only for a tree with no .git: that one, else the one binary_path builds from the
# tree. Run in the fixture's build, which keeps the real programs.
policy_bin() {
  local drop=()
  [[ ! -e "${TREE}/.git" ]] || drop=(-u SWARMDEV_BIN)
  # shellcheck disable=SC2016 # the inner bash expands $1
  env ${drop[@]+"${drop[@]}"} bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")"
}

# POLICY_BODY_CMD: the body's run, the binary and `policy` as its arguments: the roles its unknown-role
# line names, then each
# role's line, failing on a role that exits non-zero or prints nothing, or on no roles at all. It
# prints code's line alone, which FX_EXPECT names. Builtins only between the runs.
# shellcheck disable=SC2016 # the inner bash expands its own variables
POLICY_BODY_CMD='n=0
out="$("$@" no-such-role 2>&1)" && exit 1
roles="${out##*\(}"; roles="${roles%\)}"
for r in ${roles}; do
  out="$("$@" "${r}" 2>/dev/null)" && [[ -n "${out}" ]] || exit 1
  [[ "${r}" != code ]] || echo "code: ${out}"
  n=$((n + 1))
done
[[ ${n} -gt 0 ]]'

# The body: the tree's binary's policy entry for every role, run directly with the frame bin/swarm.sh
# would hand it, never through swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE
# check), so tests/nopy_list.txt can bar awk, sed and perl for it. A tree with no bin/ported/policy
# prints FX_EXPECT itself, so both trees match while the entry works.
fx_policy_body() {
  local bin
  diff_empty_project
  FX_CALLS=()
  FX_EXPECT="code: claude opus high"
  if tree_runs "${TREE}" policy; then
    bin="$(policy_bin)"
    FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${ROOT}/proj" "SWARMDEV_BOARD=${ROOT}/proj/docs"
      SWARMDEV_CFG_min_model=sonnet SWARMDEV_CFG_risky_effort=xhigh SWARMDEV_CFG_fallback_reviewer=)
    FX_CMD=(bash -c "${POLICY_BODY_CMD}" _ "${bin}" policy)
  else
    FX_CMD=(printf '%s\n' "${FX_EXPECT}")
  fi
}
