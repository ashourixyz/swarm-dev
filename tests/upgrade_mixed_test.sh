#!/usr/bin/env bash
# upgrade_mixed_test.sh — two trees' upgrades share .swarm/upgrade.pid, over upgrade_fixture.sh's scene.
# The cases name commands, not code, so they hold whichever tree runs them in bash or in Go. OLD_SWARM
# names a second tree's bin/swarm.sh (this tree's when unset); a call through it runs that tree's own
# binary, built here once with go build, as pid_lock_mixed_test.sh builds it, and this tree's calls keep
# make test's SWARMDEV_BIN. Each case runs both ways round. (h) While one tree's upgrade e --foreground
# holds the pid file, b1 busy, the other's upgrade e starts nothing and names it (exit 0), its upgrade f
# says f was not moved (exit 1), and its status names the run, b1 still on an old version. (i) Once b1 is
# idle the holder moves every agent, ends on its tally and lets the file go, and the other tree's next
# upgrade starts at once. (j) A file naming a dead pid, or a pid that runs no upgrade now, is taken over.
# (k) A record another live upgrade wrote over the file while the first run held it is still there,
# exactly, once that run ends. claude, gh and herdr are stubs on PATH (upgrade_fixture.sh).
# shellcheck disable=SC2034,SC2153,SC2154 # upgrade_fixture.sh sets P, LOG, NEW and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
OLD="${SWARM}"
if [[ -n "${OLD_SWARM:-}" ]]; then OLD="$(cd "$(dirname "${OLD_SWARM}")/.." && pwd)/bin/swarm.sh"; fi
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
H="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${H}"' EXIT
export CLAUDE_CONFIG_DIR="${H}/claude-config" CLAUDE_PROJECTS_DIR="${H}/claude-config/projects"
# shellcheck source=upgrade_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/upgrade_fixture.sh"

OLD_BIN=""
if [[ "${OLD}" != "${SWARM}" ]]; then
  OLD_BIN="${H}/old-swarm"
  (cd "${OLD%/bin/swarm.sh}" && go build -o "${OLD_BIN}" ./cmd/swarm) || { echo "FAIL go build of ${OLD%/bin/swarm.sh}'s binary"; exit 1; }
fi
# Epic f has no agents: an upgrade f while e's runs is refused for its scope alone.
printf -- '---\nstatus: active\n---\n\n# f\n' > "${P}/docs/epics/f.md"
PIDF="${P}/.swarm/upgrade.pid"; ULOG="${P}/.swarm/upgrade-${NEW}.log"
BUSY="swarm.sh upgrade already runs here"

# up <old|new> <name> <arg>... — swarm.sh <arg>... from that tree in the project: its output in
# ${H}/<name>.out, its exit code in ${H}/<name>.rc once it ends.
up() {
  local s="${SWARM}" n="$2" env=()
  if [[ "$1" == old ]]; then s="${OLD}"; [[ -z "${OLD_BIN}" ]] || env=(SWARMDEV_BIN="${OLD_BIN}"); fi
  shift 2
  rm -f "${H}/${n}.out" "${H}/${n}.rc"
  (cd "${P}" && env "${ENVV[@]}" ${env[@]+"${env[@]}"} SWARM_UPGRADE_GRACE_MS=200 SWARM_UPGRADE_WAIT_MS=60000 \
    bash "${s}" "$@" > "${H}/${n}.out" 2>&1) && echo 0 > "${H}/${n}.rc" || echo $? > "${H}/${n}.rc"
}
got() { cat "${H}/$1.$2" 2>/dev/null || true; }
other() { if [[ "$1" == old ]]; then echo new; else echo old; fi; }
dead_pid() { sh -c 'exit 0' & local d=$!; wait "${d}" || true; echo "${d}"; }
# within <tenths> <command>... — true once <command> is, checked every tenth of a second.
within() { local i n="$1"; shift; for ((i = 0; i < n; i++)); do ! "$@" || return 0; sleep 0.1; done; "$@"; }
file_pid() { local p=""; read -r p _ < "${PIDF}" 2>/dev/null || true; echo "${p}"; }
# holding — the pid file names a live swarm.sh upgrade, and its run has said which agents it moves.
holding() { grep -q -- 'swarm.sh upgrade' <<< "$(ps -p "$(file_pid)" -o command= 2>/dev/null || true)" && grep -q '^will move:' "${H}/hold.out" 2>/dev/null; }
moved() { [[ "$(cat "${P}/.swarm/versions/$1")" == "${NEW}" ]]; }
# fresh — every agent of e back on 0.21.0, no pid file, and no inbox note from a run before.
fresh() { local n; for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done; rm -f "${PIDF}" "${P}/.swarm/inbox/conduct-e.md"; : > "${LOG}"; }
# hold <tree> — start that tree's upgrade e --foreground with b1 busy, and wait until it holds the file.
hold() {
  fresh; claude_list idle busy idle
  up "$1" hold upgrade e --foreground & hjob=$!
  within 300 holding || true
}
# done_line <name> — the run's tally, and whether its output names a running upgrade.
done_line() { echo "$(got "$1" rc)|$(tail -1 "${H}/$1.out" 2>/dev/null)|$(grep -c "${BUSY}" "${H}/$1.out" || true)"; }
DONE="0|upgrade done: 3 moved, 0 left (exit 0)|0"

for h in old new; do
  t="$(other "${h}")"
  hold "${h}"
  hpid="$(file_pid)"
  check "(h) ${h}'s upgrade e holds .swarm/upgrade.pid with b1 busy" "yes" "$(holding && echo yes || echo "no: pid file '$(cat "${PIDF}" 2>/dev/null)', out: $(got hold out)")"
  up "${t}" e upgrade e
  check "(h) ${t}'s upgrade e starts nothing, names ${h}'s run and exits 0" "0|yes" \
    "$(got e rc)|$(has "${BUSY} (pid ${hpid}, log ${ULOG}); this one started nothing" "$(got e out)")"
  up "${t}" f upgrade f
  check "(h) ${t}'s upgrade f says f was not moved and exits 1" "1|yes" \
    "$(got f rc)|$(has "${BUSY} for e (pid ${hpid}, log ${ULOG}): f was not moved; run it again once the running one ends" "$(got f out)")"
  within 300 moved b2 || true
  up "${t}" st status
  check "(h) ${t}'s status names ${h}'s run, b1 still on an old version" "yes|1" \
    "$(has "Upgrade of e running (pid ${hpid}, log ${ULOG})" "$(got st out)")|$(grep -cx '  still on an old version: conduct-e b1' "${H}/st.out" || true)"

  # (i) b1 goes idle: the holder moves it and the conductor, ends, and lets the file go.
  claude_list idle idle idle
  wait "${hjob}" || true
  check "(i) ${h}'s run moves every agent once b1 is idle, and ends on its tally" "${DONE}" "$(done_line hold)"
  check "(i) and its pid file is gone" "no" "$([[ -e "${PIDF}" ]] && echo yes || echo no)"
  fresh; up "${t}" next upgrade e --foreground
  check "(i) ${t}'s next upgrade starts at once and moves every agent" "${DONE}" "$(done_line next)"
done

for t in old new; do
  # (j) a dead holder's file, and one whose pid runs something else now, are taken over.
  fresh; echo "$(dead_pid) e ${ULOG}" > "${PIDF}"
  up "${t}" j upgrade e --foreground
  check "(j) ${t} takes over a pid file naming a dead pid" "${DONE}|no" "$(done_line j)|$([[ -e "${PIDF}" ]] && echo yes || echo no)"
  fresh; sleep 300 & spid=$!; echo "${spid} e ${ULOG}" > "${PIDF}"
  up "${t}" j upgrade e --foreground
  check "(j) ${t} takes over a pid file whose pid runs no upgrade now" "${DONE}|no" "$(done_line j)|$([[ -e "${PIDF}" ]] && echo yes || echo no)"
  kill "${spid}" 2>/dev/null || true; wait "${spid}" 2>/dev/null || true
done

for h in old new; do
  # (k) while h's run holds the file, another live upgrade's record goes over it: h's end leaves it.
  hold "${h}"
  check "(k) ${h}'s upgrade e holds .swarm/upgrade.pid" "yes" "$(holding && echo yes || echo no)"
  bash -c 'sleep 300; :' 'swarm.sh upgrade' & spid=$!
  rec="${spid} e ${ULOG}"; echo "${rec}" > "${PIDF}"
  claude_list idle idle idle
  wait "${hjob}" || true
  check "(k) ${h}'s run ends, and leaves the record it does not own as it was" "${DONE}|${rec}" "$(done_line hold)|$(cat "${PIDF}" 2>/dev/null)"
  kill "${spid}" 2>/dev/null || true; wait "${spid}" 2>/dev/null || true
done

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
