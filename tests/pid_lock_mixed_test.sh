#!/usr/bin/env bash
# pid_lock_mixed_test.sh — the takers of pid_lock's pid files, run from two trees: wait --lead's
# .swarm/lead/pid and upgrade --foreground's .swarm/upgrade.pid. The cases name commands, not code, so
# they hold whichever tree runs them in bash or in Go. OLD_SWARM names a second tree's bin/swarm.sh (this
# tree's when unset); a call through it runs that tree's own binary, built here once with go build, and
# this tree's calls keep make test's SWARMDEV_BIN. Each wait --lead case runs both ways round.
# (a) A newer run stops the older: the older prints one replaced: line and exits 143, the newer says it
# stopped it and holds the pid file. (b) A holder stuck in a slow herdr read is killed: exit 137, no
# line, and the newer holds the file. (c) A pid file naming a dead pid is taken over at once. (d) A held
# .reclaim beside a dead holder's file ends the run with its die and one wait-failed: exit 1 line.
# (e) With review-<slug>.restart.lock held, a poll whose restart is due starts no review agent.
# upgrade --foreground: (f) an unwritable .swarm exits 1 with `cannot write`; (g) a held
# .swarm/upgrade.pid.reclaim beside a dead holder's file exits 1 with its die. Its callers read a plain
# 1 from upgrade_lock as a held lock and exit 0, so these pin that pid_lock dies.
# upgrade_mixed_test.sh holds (h) to (k), two trees' upgrades sharing .swarm/upgrade.pid, over
# upgrade_fixture.sh's scene, whose stubs cannot sit beside wait_lead_fixture.sh's here.
# gh, herdr, ln and ps are stubs on PATH (wait_lead_fixture.sh); ${ROOT}/slow-bin's herdr stalls its
# agent list until ${ROOT}/release.
# shellcheck disable=SC2034,SC2153,SC2154 # wait_lead_fixture.sh uses lpid and tpid, and sets P, FX and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
OLD="${SWARM}"
if [[ -n "${OLD_SWARM:-}" ]]; then OLD="$(cd "$(dirname "${OLD_SWARM}")/.." && pwd)/bin/swarm.sh"; fi
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
lpid=""; tpid=""
trap 'touch "${ROOT}/release"; fix_stop; stop_test_group; chmod -R u+w "${ROOT}" 2>/dev/null; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=wait_lead_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/wait_lead_fixture.sh"

OLD_BIN=""
if [[ "${OLD}" != "${SWARM}" ]]; then
  OLD_BIN="${ROOT}/old-swarm"
  (cd "${OLD%/bin/swarm.sh}" && go build -o "${OLD_BIN}" ./cmd/swarm) || { echo "FAIL go build of ${OLD%/bin/swarm.sh}'s binary"; exit 1; }
fi

mkdir -p "${ROOT}/slow-bin"
printf '#!/bin/sh\nR="%s"\n' "${ROOT}" > "${ROOT}/slow-bin/herdr"
cat >> "${ROOT}/slow-bin/herdr" <<'STUB'
if [ "$1 $2" = "agent list" ]; then
  touch "$R/stalled"; i=0
  while [ ! -e "$R/release" ] && [ "$i" -lt 600 ]; do sleep 0.1; i=$((i + 1)); done
fi
exec "$R/bin/herdr" "$@"
STUB
chmod +x "${ROOT}/slow-bin/herdr"

# swarm <old|new> <name> <arg>... — swarm.sh from that tree in the project, inside herdr, polling every
# second: stdout in ${ROOT}/<name>.out, stderr in .err, its exit code in .rc once it ends. SLOW=1 puts
# slow-bin's herdr first on PATH.
swarm() {
  local s="${SWARM}" n="$2" env=()
  if [[ "$1" == old ]]; then s="${OLD}"; [[ -z "${OLD_BIN}" ]] || env=(SWARMDEV_BIN="${OLD_BIN}"); fi
  shift 2
  rm -f "${ROOT}/${n}.out" "${ROOT}/${n}.err" "${ROOT}/${n}.rc"
  (cd "${P}" && env -u SWARM_PROJECT PATH="${SLOW:+${ROOT}/slow-bin:}${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me \
    SWARM_LEAD_POLL=1 ${env[@]+"${env[@]}"} bash "${s}" "$@" > "${ROOT}/${n}.out" 2> "${ROOT}/${n}.err") \
    && echo 0 > "${ROOT}/${n}.rc" || echo $? > "${ROOT}/${n}.rc"
}
# within <tenths> <command>... — true once <command> is, checked every tenth of a second.
within() { local i n="$1"; shift; for ((i = 0; i < n; i++)); do ! "$@" || return 0; sleep 0.1; done; "$@"; }
ended() { [[ -e "${ROOT}/$1.rc" ]]; }
got() { cat "${ROOT}/$1.$2" 2>/dev/null || true; }
lead_pid() { cat "${P}/.swarm/lead/pid" 2>/dev/null || true; }
# leads <pid> — <pid> is a live wait --lead, and the pid file names it.
leads() { [[ -n "$1" && "$(lead_pid)" == "$1" ]] && grep -q -- 'swarm.sh wait --lead' <<< "$(ps -p "$1" -o command= 2>/dev/null || true)"; }
# held_by_other <pid> — the pid file names a live wait --lead that is not <pid>.
held_by_other() { local p; p="$(lead_pid)"; [[ "${p}" != "$1" ]] && leads "${p}"; }
# end_run <job> — TERM the wait --lead the pid file names, and wait for <job>.
end_run() { local p; p="$(lead_pid)"; [[ -z "${p}" ]] || kill -TERM "${p}" 2>/dev/null || true; wait "$1" 2>/dev/null || true; }
dead_pid() { sh -c 'exit 0' & local d=$!; wait "${d}" || true; echo "${d}"; }
other() { if [[ "$1" == old ]]; then echo new; else echo old; fi; }

for h in old new; do
  t="$(other "${h}")"
  # (a) the holder sleeps between polls; the newer run's USR1 ends it with its replaced: line.
  fresh; rm -f "${ROOT}/stalled" "${ROOT}/release"
  swarm "${h}" holder wait --lead 900000 & hjob=$!
  check "(a) ${h} holds .swarm/lead/pid and reads the board" first_read ""
  hpid="$(lead_pid)"
  check "(a) the pid file names ${h}'s live run" leads "${hpid}"
  swarm "${t}" newer wait --lead 900000 & njob=$!
  check "(a) ${t}, newer, stops ${h}" within 300 ended holder
  check "(a) ${h} printed one replaced: line and exited 143" test "$(got holder out)|$(got holder rc)" == "replaced: a newer wait --lead watches now|143"
  check "(a) ${t} said it stopped ${h} on stderr" grep -qF "stopping the earlier run (pid ${hpid})" "${ROOT}/newer.err"
  check "(a) ${t} holds .swarm/lead/pid" within 100 held_by_other "${hpid}"
  end_run "${njob}"; wait "${hjob}" 2>/dev/null || true

  # (b) the holder is in a herdr read that outlasts lead_lock's 5 s: it gets a KILL, and prints nothing.
  fresh; rm -f "${ROOT}/stalled" "${ROOT}/release"
  SLOW=1 swarm "${h}" holder wait --lead 900000 & hjob=$!
  check "(b) ${h} takes .swarm/lead/pid and stalls in its herdr read" within 300 test -e "${ROOT}/stalled"
  hpid="$(lead_pid)"
  check "(b) the pid file names ${h}'s live run" leads "${hpid}"
  swarm "${t}" newer wait --lead 900000 & njob=$!
  check "(b) ${t}, newer, kills ${h}" within 300 ended holder
  check "(b) ${h} exited 137 with no line" test "$(got holder out)|$(got holder rc)" == "|137"
  check "(b) ${t} holds .swarm/lead/pid" within 100 held_by_other "${hpid}"
  touch "${ROOT}/release"; end_run "${njob}"; wait "${hjob}" 2>/dev/null || true
done

for t in old new; do
  # (c) a dead holder's pid file is taken over at once: the run reads and removes its own file at its end.
  fresh; mkdir -p "${P}/.swarm/lead"; dead_pid > "${P}/.swarm/lead/pid"
  swarm "${t}" c wait --lead 0
  check "(c) ${t} takes over a dead pid's file, stopping no one" test -z "$(grep -h 'stopping\|wait-failed' "${ROOT}/c.out" "${ROOT}/c.err" || true)"
  check "(c) and removes the file it took at its end" test ! -e "${P}/.swarm/lead/pid"

  # (d) the dead holder's file stays while its .reclaim is held: pid_lock dies.
  fresh; mkdir -p "${P}/.swarm/lead/pid.reclaim"; d="$(dead_pid)"; echo "${d}" > "${P}/.swarm/lead/pid"
  # Bounded: a pid_lock that returns where it should die leaves lead_lock trying for ever.
  swarm "${t}" d wait --lead 0 & lpid=$!
  if within 300 ended d; then wait "${lpid}" || true; lpid=""; else stop; fi
  check "(d) ${t} dies on the held .reclaim: one wait-failed: line, exit 1" test "$(got d out)|$(got d rc)" == "wait-failed: exit 1, exit: swarm.sh wait --lead|1"
  check "(d) saying the .reclaim stays" grep -qF "pid.reclaim stays; remove it if nothing holds ${P}/.swarm/lead/pid" "${ROOT}/d.err"
  check "(d) and leaves the dead holder's file" test "$(lead_pid)" == "${d}"

  # (e) wait_lead_lines_test.sh's restart scene: wl-rs's review agent ran nothing at try 1, so a restart is due.
  for lock in held free; do
    fresh; mkdir -p "${P}/.swarm/briefs"
    item wl-rs "kind: code" "status: ready" "touches: [wl-rs.sh]"
    printf 'Review %s, the PR of story wl-rs, at its head x, in this worktree.\n' "$(rurl wl-rs)" > "${P}/.swarm/briefs/review-wl-rs.md"
    printf '2026-10-29T00:00:00Z\tstory\twl-rs\t-\tok\n' >> "${P}/.swarm/events.tsv"
    printf '2026-10-29T00:01:00Z\t%s\twl-rs\t-\t%s\n' review-agent:try "$(began 1)" review-agent "$(ran wl-rs 1)" >> "${P}/.swarm/events.tsv"
    live wl-rs
    mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"
    [[ "${lock}" == free ]] || mkdir "${P}/.swarm/lead/review-wl-rs.restart.lock"
    swarm "${t}" e wait --lead 0
    if [[ "${lock}" == held ]]; then
      check "(e) ${t}: with wl-rs's restart lock held, the poll starts no review agent" \
        test "$(events | grep -c '^review-agent:restart ' || true)|$(test -e "${P}/.swarm/lead/review-wl-rs.restart.pid" && echo pid)" == "0|"
    else
      check "(e) ${t}: with the lock free, the same poll starts it" test "$(events | grep -c '^review-agent:restart wl-rs' || true)" == 1
    fi
    # Let a review agent the poll started end, so it cannot reach the next case's board.
    if grep -q '^review-agent:restart wl-rs' <<< "$(events)"; then restarted wl-rs > /dev/null || true; fi
  done

  # (f) upgrade --foreground cannot write its pid file into .swarm.
  fresh
  if [[ "$(id -u)" == 0 ]]; then
    echo "ok   (f) ${t}: skipped as root, which writes into a folder whatever its mode"
  else
    chmod a-w "${P}/.swarm"
    swarm "${t}" f upgrade --foreground
    chmod u+w "${P}/.swarm"
    check "(f) ${t}: upgrade --foreground with .swarm unwritable exits 1, saying it cannot write" \
      test "$(got f rc)|$(grep -c 'cannot write' "${ROOT}/f.err" || true)" == "1|1"
  fi

  # (g) a dead upgrade's pid file stays while its .reclaim is held.
  fresh; mkdir -p "${P}/.swarm/upgrade.pid.reclaim"; echo "$(dead_pid) - ${P}/.swarm/upgrade-x.log" > "${P}/.swarm/upgrade.pid"
  swarm "${t}" g upgrade --foreground
  check "(g) ${t}: upgrade --foreground on a held .reclaim exits 1, saying it stays" \
    test "$(got g rc)|$(grep -c 'upgrade.pid.reclaim stays; remove it if nothing holds' "${ROOT}/g.err" || true)" == "1|1"
  rm -rf "${P}/.swarm/upgrade.pid" "${P}/.swarm/upgrade.pid.reclaim"
done

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
