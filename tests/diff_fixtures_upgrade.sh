# shellcheck shell=bash
# diff_fixtures_upgrade.sh — tests/speed_run.sh's fixtures for swarm.sh upgrade, detached and with
# --foreground, and status's Upgrade lines. Each runs the tree's own swarm.sh on the scene
# tests/upgrade_fixture.sh builds under ${ROOT}/h (epic e's conductor and builders b1 and b2 on 0.21.0,
# in a project whose path holds a space, and its herdr, claude and gh stubs), sourced as it stands and
# never copied, with the sleeps scaled and the wait short, as tests/upgrade_test.sh runs it. The command
# is upg_cmd's wrapper, which prints what each run printed and what it wrote, masked. speed_run.sh
# sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a
# fixture sets.
# shellcheck disable=SC2016,SC2034,SC2154 # the wrapper's hook lines expand when it runs them; speed_run.sh reads the FX_ settings; upgrade_fixture.sh sets P, H, ENVV and the rest

UPG_FIXTURE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/upgrade_fixture.sh"

# upg_scene — upgrade_fixture.sh's scene for the tree under test, its stubs as herdr and gh and its
# claude stub first on PATH. The stubs count every call of the command as the case's own run (run 1).
# gh answers the tag reads: this version's release, and 0.21.0's, which the agents already have. No
# lead note is read: CLAUDE_CONFIG_DIR is the fixture's own, set here too for a build that does not set
# it (tests/speed_run.sh's). Its git reads no user config and its
# commits are dated, so each commit's sha is the same on every run. The command is upgrade e --foreground.
upg_scene() {
  REPO="${TREE}" SWARM="${TREE}/bin/swarm.sh" H="${ROOT}/h"
  mkdir -p "${H}"
  export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_DATE="2026-10-20T09:00:00Z" GIT_COMMITTER_DATE="2026-10-20T09:00:00Z"
  export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"; export CLAUDE_PROJECTS_DIR="${CLAUDE_CONFIG_DIR}/projects"
  # shellcheck source=tests/upgrade_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
  . "${UPG_FIXTURE}"
  echo 1 > "${H}/run"
  upg_tags "v${NEW} tnew" "v0.21.0 told"
  upg_release tnew 9 "upgrade prints what changed"
  upg_cmd
  upg_runs "upgrade e --foreground"
  FX_CWD="${P}"; FX_HERDR="${H}/bin/herdr"; FX_GH="${H}/bin/gh"
  FX_ENV=("${ENVV[@]}" CLAUDE_PROJECTS_DIR="${CLAUDE_PROJECTS_DIR}" UPGRADE_TEST_RUN=1
    SWARM_UPGRADE_GRACE_MS=200 SWARM_UPGRADE_WAIT_MS=60000 SWARM_UPGRADE_STOP_MS=600000)
  FX_CALLS=("herdr agent list")
}

# upg_tags "<tag> <sha>"... — gh's answer to the tag reads, newest first.
upg_tags() {
  local t l=""
  for t in "$@"; do l+="${l:+,}{\"name\":\"${t% *}\",\"commit\":{\"sha\":\"${t#* }\"}}"; done
  echo "[${l}]" > "${H}/gh/tags"
}
# upg_release <sha> <pr> <line> — the release PR merged as <sha>: its body's upgrade section holds <line>.
upg_release() {
  printf '[{"html_url":"https://github.com/o/r/pull/%s","merge_commit_sha":"%s","body":"Release.\\n\\n## What every project gets on upgrade\\n\\n- %s\\n\\n## Docs\\n\\nnone\\n"}]\n' \
    "$2" "$1" "$3" > "${H}/gh/pulls-$1"
}
# upg_runs "[NAME=value...] <swarm.sh args>"... — the command: each a swarm.sh run, in turn, with those
# variables set for it alone.
upg_runs() { FX_CMD=(bash "${H}/run.sh" "$@"); }

# upg_cmd — ${H}/run.sh "[NAME=value...] <swarm.sh args>"...: for each argument in turn it sources
# ${H}/before-<n>.sh, runs the tree's swarm.sh with the argument's words (its NAME=value words set for
# that run), and prints the run's stdout, its stderr (to stderr) and, with more than one run, a line
# with its words and exit; then it sources ${H}/after.sh, and prints herdr's call log
# (the stubs' ${H}/herdr.log), each agent's .swarm/versions record, the handover files' names and each
# .swarm/inbox/*.upgrade. Dates, a time of day, the run's temp folder, the project path and ${H} are
# masked (speed_run.sh masks the tree's version), and so are --seq values and how long a state read went unanswered. The log and each run's
# output files are removed once printed, and it exits as the last run did.
# A line that ends `child setpgid (<pid> to <pid>): Operation not permitted` is dropped: bash says it, on
# macOS at times, of the child upgrade_group starts under set -m, when that child and its parent both set
# the child's process group at once. It is the shell's line and no line of upgrade's: one run in many
# holds it, and the binary says none.
upg_cmd() {
  { printf '#!/usr/bin/env bash\nP=%q H=%q SWARM=%q NEW=%q\n' "${P}" "${H}" "${SWARM}" "${NEW}"
    cat <<'RUN'
mask() { sed -E -e "s#${P}#<project>#g" -e "s#${H}#<h>#g" -e 's/[0-9]{4}-[0-9]{2}-[0-9]{2}( [0-9]{2}:[0-9]{2}:[0-9]{2})?/<date>/g' \
  -e 's/swarm-upgrade-run\.[A-Za-z0-9]+/swarm-upgrade-run.<tmp>/g' -e 's/--seq [0-9]+/--seq <seq>/g' \
  -e 's/(no answer [0-9]+ times in a row, over )[0-9]+s/\1<n>s/g' \
  -e '/child setpgid \([0-9]+ to [0-9]+\): Operation not permitted$/d'; }
rc=0 n=0 runs=$#
for run in "$@"; do
  rc=0 n=$((n + 1)) vars=()
  [ ! -f "${H}/before-${n}.sh" ] || . "${H}/before-${n}.sh"
  # shellcheck disable=SC2086 # each run's words split on spaces
  set -- ${run}
  while [[ "${1:-}" == *=* ]]; do vars+=("$1"); shift; done
  env ${vars[@]+"${vars[@]}"} bash "${SWARM}" "$@" > "${H}/upgrade.out" 2> "${H}/upgrade.err" || rc=$?
  mask < "${H}/upgrade.out"
  mask < "${H}/upgrade.err" >&2
  [ "${runs}" -eq 1 ] || echo "--- swarm.sh ${run}: exit ${rc}"
done
[ ! -f "${H}/after.sh" ] || . "${H}/after.sh"
echo "--- herdr log"
[ ! -f "${H}/herdr.log" ] || mask < "${H}/herdr.log"
echo "--- versions"
for f in "${P}"/.swarm/versions/*; do [ ! -f "${f}" ] || echo "${f##*/}: $(cat "${f}")"; done
echo "--- handovers"
for f in "${P}"/.swarm/handover-*.md; do [ ! -f "${f}" ] || echo "${f##*/}" | mask; done
echo "--- inbox"
for f in "${P}"/.swarm/inbox/*.upgrade; do [ ! -f "${f}" ] || echo "${f##*/}: $(mask < "${f}")"; done
rm -f "${H}/herdr.log" "${H}/upgrade.out" "${H}/upgrade.err"
exit "${rc}"
RUN
  } > "${H}/run.sh"
  chmod +x "${H}/run.sh"
}

# The fixtures. speed_run_test.sh builds and runs each file's first fixture, so this file's is the quickest.

# A conductor and two idle builders of e: the conductor's handover, then each builder's ctrl+c, start
# and prompt, the conductor last, and the tally.
fx_upgrade_move() { upg_scene; }
