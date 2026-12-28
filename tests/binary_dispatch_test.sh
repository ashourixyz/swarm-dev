#!/usr/bin/env bash
# binary_dispatch_test.sh — bin/swarm.sh finds the binary and execs it, once, for every command. It runs
# swarm.sh from a copy of the plugin with no .git and no go.mod, with SWARMDEV_BIN naming a wrapper that
# logs each start and then runs make test's binary, and gh and go stubs first on PATH that log any call and
# exit 1.
# From a project whose config sets board_dir and two other keys, wrapper-fixture prints the project, the
# board, the plugin root, its arguments, stdin, and each key's value and source as `swarm.sh config` gives
# them, from one start of the binary. SWARM_FORBID_PROJECT naming the project refuses it. A name with no
# entry prints the usage (cmd/swarm/usage.txt) and exits 2.
# What the binary is handed: a stand-in prints every SWARMDEV_ name it got. A caller's never reach it, but
# SWARMDEV_BIN and SWARMDEV_REPORT_BUDGET; swarm.sh sets SWARMDEV_HOME and SWARMDEV_DISPATCHED, and for
# merge the plugin's three names and the two terminal flags, 1 on a terminal and empty off one.
# SWARMDEV_BIN a bare name runs the file of that name in the cwd, as binary_find checked it, not one found
# on PATH. With no binary to run, a command stops with binary_find's line and exits 1, and wait-pr and
# dropped-lines exit 2. In an installed copy, with SWARMDEV_BIN unset, <copy>/swarm runs.
# The exec in place: a stand-in runs in swarm.sh's own process, so a TERM to swarm.sh's pid leaves no
# process of the run alive, and INT, TERM and HUP to the pid or to its group give the stand-in's own exit
# codes. Its name: a Go stand-in's ps line reads `swarm.sh <command> <arg>`, and _resend-busy over that ps
# list finds the swarm.sh wait naming its agent and none for another. A binary run as swarm.sh, with no
# swarm.sh on PATH, still starts _report-read's detached copy of itself (bridgeDetached) and prints its read.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [[ -z "${SWARMDEV_BIN:-}" || ! -x "${SWARMDEV_BIN}" ]]; then
  echo "FAIL SWARMDEV_BIN names no executable binary ('${SWARMDEV_BIN:-}'): run this test through make test, which builds it"
  exit 1
fi
REAL_BIN="${SWARMDEV_BIN}"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[[ -d "${tmp}" ]] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_groups "${ROOT}/groups"; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, as every test file

fails=0
check() { # <name> <want> <got>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

STUBS="${ROOT}/stubs"; LOGS="${ROOT}/logs"; mkdir -p "${STUBS}" "${LOGS}"
for s in gh go; do
  printf '#!/bin/sh\necho "$*" >> "%s/%s"\nexit 1\n' "${LOGS}" "${s}" > "${STUBS}/${s}"
  chmod +x "${STUBS}/${s}"
done
# The binary every run is handed: a wrapper that logs a start and its entry, then runs make test's binary.
WRAP="${ROOT}/wrap/swarm"; mkdir -p "${ROOT}/wrap"
# shellcheck disable=SC2016 # the $1 is the wrapper script's own
printf '#!/bin/sh\necho "start $1" >> "%s/wrap"\nexec "%s" "$@"\n' "${LOGS}" "${REAL_BIN}" > "${WRAP}"; chmod +x "${WRAP}"

# The plugin copy, with no .git.
T="${ROOT}/tree"; mkdir -p "${T}"
cp -R "${REPO}/bin" "${REPO}/.claude-plugin" "${T}/"
check "the copy has no .git and no source" no "$([[ -e "${T}/.git" || -e "${T}/go.mod" ]] && echo yes || echo no)"

# The project: not a git repo, with board_dir and two other keys set.
P="${ROOT}/proj"; mkdir -p "${P}/.claude/swarm" "${P}/board"
printf 'board_dir = board\nmerge = agent\nstall_minutes = 45\n' > "${P}/.claude/swarm/config"

# sw [NAME=value...] -- <swarm args...> — run the copy's swarm.sh from the project, stdin from
# ${ROOT}/stdin, with the stubs first on PATH and SWARMDEV_BIN the wrapper. Sets out, err and rc.
sw() {
  local envs=()
  while [[ "$1" != -- ]]; do envs+=("$1"); shift; done; shift
  rc=0
  (cd "${P}" || exit 1
   env -u HERDR_ENV -u SWARM_PROJECT PATH="${STUBS}:${PATH}" SWARMDEV_BIN="${WRAP}" ${envs[@]+"${envs[@]}"} \
     "${BASH}" "${T}/bin/swarm.sh" "$@") < "${ROOT}/stdin" > "${ROOT}/out" 2> "${ROOT}/err" || rc=$?
  out="$(cat "${ROOT}/out")"; err="$(cat "${ROOT}/err")"
}
# starts — the entries the wrapper logged a start for since the last call, joined by |.
starts() { paste -sd '|' - < "${LOGS}/wrap" 2>/dev/null || true; rm -f "${LOGS}/wrap"; }
: > "${ROOT}/stdin"

# The frame the binary builds, as swarm.sh config gives it.
sw -- config; config="${out}"
printf 'one\ntwo words\n' > "${ROOT}/stdin"
starts > /dev/null
sw -- wrapper-fixture a 'b c' ''
: > "${ROOT}/stdin"
check "wrapper-fixture: exits 0, and says nothing on stderr" "0|" "${rc}|${err}"
check "wrapper-fixture: one start of the binary" "start wrapper-fixture" "$(starts)"
check "wrapper-fixture: the project, as config gives it" "project = ${P}|$(grep '^project = ' <<< "${config}")" \
  "$(grep '^project = ' <<< "${out}")|$(grep '^project = ' <<< "${out}")"
check "wrapper-fixture: the board" "board = ${P}/board" "$(grep '^board = ' <<< "${out}")"
check "wrapper-fixture: the plugin root it runs from" "home = ${T}" "$(grep '^home = ' <<< "${out}")"
check "wrapper-fixture: exactly its arguments, in order, an empty last one too" "arg = a|arg = b c|arg = " \
  "$(grep '^arg = ' <<< "${out}" | paste -sd '|' -)"
check "wrapper-fixture: stdin, line by line" "stdin = one|stdin = two words" "$(grep '^stdin = ' <<< "${out}" | paste -sd '|' -)"
settings="$(grep -E '^[a-z_]+ = .*    \(.*\)$' <<< "${out}" || true)"
check "wrapper-fixture: each key's value and source, as config gives them" \
  "$(grep -v '^project = ' <<< "${config}" | LC_ALL=C sort)" "$(LC_ALL=C sort <<< "${settings}")"
check "wrapper-fixture: the config's own lines are among them" 3 "$(grep -c "(${P}/.claude/swarm/config:[123])\$" <<< "${settings}" || true)"
sw -- wrapper-fixture --fail 3 --line "it broke here"
check "a failure: its line and its exit code" "3|swarm: it broke here" "${rc}|${err}"
sw "SWARM_FORBID_PROJECT=${P}" -- wrapper-fixture
check "forbidden project: refused, exit 1, and prints nothing" "1||yes" \
  "${rc}|${out}|$([[ "${err}" == "swarm: SWARM_FORBID_PROJECT: ${P} is the checkout the tests run from"* ]] && echo yes || echo "no: ${err}")"
sw -- no-such-command
check "a name with no entry: prints the usage and exits 2" "2|yes|" \
  "${rc}|$([[ "${out}" == "$(cat "${REPO}/cmd/swarm/usage.txt")" ]] && echo yes)|${err}"

# What the binary is handed. The stand-in prints each SWARMDEV_ name it got, sorted.
ENV_BIN="${ROOT}/wrap/env"; printf '#!/bin/sh\nenv | grep "^SWARMDEV_" | LC_ALL=C sort\n' > "${ENV_BIN}"; chmod +x "${ENV_BIN}"
stale=(SWARMDEV_HOME=/stale SWARMDEV_PROJECT=/stale SWARMDEV_BOARD=/stale SWARMDEV_CFG_merge=stale SWARMDEV_SRC_stray=stale
  SWARMDEV_DIE_FILE=/stale SWARMDEV_STATE_DIR=/stale SWARMDEV_BACKLOG_CONDUCTOR=stale SWARMDEV_STDIN_TTY=stale
  SWARMDEV_PLUGIN=stale SWARMDEV_DISPATCHED=stale SWARMDEV_REPORT_BUDGET=off)
handed="SWARMDEV_BIN=${ENV_BIN}|SWARMDEV_DISPATCHED=1|SWARMDEV_HOME=${T}"
sw "${stale[@]}" "SWARMDEV_BIN=${ENV_BIN}" -- config
check "a command is handed swarm.sh's own two names, and of a caller's only the binary and the report budget" \
  "${handed}|SWARMDEV_REPORT_BUDGET=off" "$(paste -sd '|' - <<< "${out}")"
sw "${stale[@]}" "SWARMDEV_BIN=${ENV_BIN}" -- merge https://github.com/o/r/pull/1
check "merge is handed the plugin's install and the two terminal flags too, empty off a terminal" \
  "SWARMDEV_BIN=${ENV_BIN}|SWARMDEV_DISPATCHED=1|SWARMDEV_HOME=${T}|SWARMDEV_MARKETPLACE=swarm-dev|SWARMDEV_PLUGIN=swarm-dev@swarm-dev|SWARMDEV_PLUGIN_CACHED=|SWARMDEV_REPORT_BUDGET=off|SWARMDEV_STDERR_TTY=|SWARMDEV_STDIN_TTY=" \
  "$(paste -sd '|' - <<< "${out}")"
# The same copy where Claude Code installs a plugin: its path names the plugin and its marketplace.
CACHED="${ROOT}/plugins/cache/swarm-dev-pre/swarm-dev/1.0.0"; mkdir -p "${CACHED%/*}"; cp -R "${T}" "${CACHED}"
# On a terminal: python's pty is the run's stdin and stderr.
tty_out="$(cd "${P}" || exit 1; env -u SWARM_PROJECT SWARMDEV_BIN="${ENV_BIN}" \
  python3 -c 'import os, subprocess, sys; _, tty = os.openpty(); sys.exit(subprocess.call(sys.argv[1:], stdin=tty, stderr=tty))' \
  "${BASH}" "${CACHED}/bin/swarm.sh" merge https://github.com/o/r/pull/1)" || tty_out="failed: ${tty_out}"
check "merge on a terminal, from the plugin cache: both flags are 1, and the names are the install's" \
  "SWARMDEV_MARKETPLACE=swarm-dev-pre|SWARMDEV_PLUGIN=swarm-dev@swarm-dev-pre|SWARMDEV_PLUGIN_CACHED=1|SWARMDEV_STDERR_TTY=1|SWARMDEV_STDIN_TTY=1" \
  "$(grep -E '^SWARMDEV_(PLUGIN|MARKETPLACE|PLUGIN_CACHED|STDIN_TTY|STDERR_TTY)=' <<< "${tty_out}" | paste -sd '|' -)"

# SWARMDEV_BIN a bare name: the file binary_find checked in the cwd runs, not a namesake on PATH.
# shellcheck disable=SC2016 # the $1 is the wrapper script's own
printf '#!/bin/sh\necho "start $1" >> "%s/local"\nexec "%s" "$@"\n' "${LOGS}" "${REAL_BIN}" > "${P}/swarm"; chmod +x "${P}/swarm"
printf '#!/bin/sh\necho start >> "%s/decoy"\nexit 1\n' "${LOGS}" > "${STUBS}/swarm"; chmod +x "${STUBS}/swarm"
sw SWARMDEV_BIN=swarm -- wrapper-fixture t7
check "SWARMDEV_BIN a bare name: exits 0" 0 "${rc}"
check "SWARMDEV_BIN a bare name: the cwd's file ran once, and the PATH one did not" \
  "start wrapper-fixture|" \
  "$(paste -sd ' ' - < "${LOGS}/local" 2>/dev/null || true)|$(cat "${LOGS}/decoy" 2>/dev/null || true)"
rm -f "${P}/swarm" "${STUBS}/swarm"

# No binary to run: binary_find's line on stderr, and exit 1, or 2 for the two whose exit 1 is an answer.
for c in config:1 wait-pr:2 dropped-lines:2; do
  sw "SWARMDEV_BIN=${ROOT}/none" -- "${c%:*}"
  check "no binary: ${c%:*} says binary_find's line and exits ${c#*:}" \
    "${c#*:}|swarm: binary: SWARMDEV_BIN names '${ROOT}/none', which is not a file|" "${rc}|${err}|${out}"
done

# The installed copy: SWARMDEV_BIN unset, so binary_ensure finds the copy's own binary at <copy>/swarm,
# here a wrapper that logs its arguments, one start a line, then runs make test's binary.
# shellcheck disable=SC2016 # the $ names are the wrapper script's own
printf '#!/bin/sh\nfor a in "$@"; do printf "[%%s]" "$a"; done >> "%s/installed"\necho >> "%s/installed"\nexec "%s" "$@"\n' \
  "${LOGS}" "${LOGS}" "${REAL_BIN}" > "${T}/swarm"; chmod +x "${T}/swarm"
rc=0
out="$(cd "${P}" || exit 1; env -u HERDR_ENV -u SWARM_PROJECT -u SWARMDEV_BIN PATH="${STUBS}:${PATH}" "${BASH}" "${T}/bin/swarm.sh" _name 'Some Slug!' 2>&1)" || rc=$?
check "the installed copy: its own binary runs, once" "0|some-slug-|[_name][Some Slug!]" \
  "${rc}|${out}|$(paste -sd '|' - < "${LOGS}/installed" 2>/dev/null || true)"
rm -f "${T}/swarm"

# The exec in place: a stand-in binary writes its pid, then waits until INT, TERM or HUP ends it with 71,
# 72 or 73. swarm.sh runs as the leader of a group of its own (in_new_group), so its pid is the group's id.
EXEC_BIN="${ROOT}/wrap/exec"; EXEC_PID="${ROOT}/exec.pid"
# shellcheck disable=SC2016 # the $ names are the stand-in script's own
printf '#!/bin/sh\nexec perl -e '"'"'$SIG{INT} = sub { exit 71 }; $SIG{TERM} = sub { exit 72 }; $SIG{HUP} = sub { exit 73 }; open(my $h, ">", "$ARGV[0].tmp") or exit 9; print $h "$$\\n"; close $h; rename "$ARGV[0].tmp", $ARGV[0]; select(undef, undef, undef, 0.1) for 1 .. 600; exit 9'"'"' "%s"\n' \
  "${EXEC_PID}" > "${EXEC_BIN}"; chmod +x "${EXEC_BIN}"
# exec_start <command> — start swarm.sh <command> in the background as a group leader, and wait until the
# stand-in has written its pid. Sets epid (swarm.sh's pid and group) and spid (the stand-in's).
exec_start() {
  rm -f "${EXEC_PID}"
  (cd "${P}" || exit 1
   in_new_group env -u HERDR_ENV -u SWARM_PROJECT PATH="${STUBS}:${PATH}" SWARMDEV_BIN="${EXEC_BIN}" \
     "${BASH}" "${T}/bin/swarm.sh" "$1" > "${ROOT}/out" 2> "${ROOT}/err") < /dev/null &
  epid=$!
  group_record "${epid}" "${ROOT}/groups"
  for _ in $(seq 1 100); do [[ ! -s "${EXEC_PID}" ]] || break; sleep 0.1; done
  spid="$(cat "${EXEC_PID}" 2>/dev/null || echo none)"
}
# exec_end — wait for swarm.sh and set rc; stop its group, whatever is left in it.
exec_end() {
  rc=0; wait "${epid}" || rc=$?
  stop_group "${epid}" "${ROOT}/groups" || true
}
for c in wait-pr status; do
  exec_start "${c}"
  check "exec in place: ${c}'s stand-in runs in swarm.sh's own process" "${epid}" "${spid}"
  kill -TERM "${epid}" 2>/dev/null || true
  rc=0; wait "${epid}" || rc=$?
  left="$(pgrep -g "${epid}" | paste -sd ' ' - || true)"
  [[ "${spid}" == none ]] || ! kill -0 "${spid}" 2>/dev/null || left="${left} ${spid}"
  check "exec in place: a TERM to ${c}'s swarm.sh pid leaves no process of the run alive, and exits with the stand-in's 72" "72|" "${rc}|${left}"
  stop_group "${epid}" "${ROOT}/groups" || true
done
for target in pid group; do
  for sc in INT:71 TERM:72 HUP:73; do
    exec_start wait-pr
    if [[ "${target}" == pid ]]; then kill "-${sc%%:*}" "${epid}" 2>/dev/null || true
    else kill "-${sc%%:*}" -- "-${epid}" 2>/dev/null || true; fi
    exec_end
    check "exec in place: ${sc%%:*} to wait-pr's swarm.sh ${target} gives the stand-in's own exit code" "${sc#*:}" "${rc}"
  done
done
# The exec'd run's name in ps: swarm.sh gives the binary argv[0] swarm.sh, so ps reads
# `swarm.sh <command> [args]` as the readers that find a running swarm.sh command expect. A script
# stand-in loses argv[0] to the kernel's #! handling, so this one is a Go program: it writes its pid and
# waits for a TERM (exit 72).
NAME_SRC="${ROOT}/standin/main.go"; NAME_BIN="${ROOT}/wrap/standin"; mkdir -p "${ROOT}/standin"
cat > "${NAME_SRC}" <<'EOF'
package main

import (
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

var pidFile string

func main() {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM)
	if os.WriteFile(pidFile+".tmp", []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600) != nil || os.Rename(pidFile+".tmp", pidFile) != nil {
		os.Exit(9)
	}
	select {
	case <-sig:
		os.Exit(72)
	case <-time.After(60 * time.Second):
		os.Exit(9)
	}
}
EOF
# A stand-in that does not build turns the cases below red.
(cd "${ROOT}/standin" || exit 1 && go build -ldflags "-X main.pidFile=${EXEC_PID}" -o "${NAME_BIN}" main.go) \
  || echo "exec name: the Go stand-in did not build"
# name_start <command> <arg> — exec_start's form for the Go stand-in. Sets epid and spid.
name_start() {
  rm -f "${EXEC_PID}"
  (cd "${P}" || exit 1
   in_new_group env -u HERDR_ENV -u SWARM_PROJECT PATH="${STUBS}:${PATH}" SWARMDEV_BIN="${NAME_BIN}" \
     "${BASH}" "${T}/bin/swarm.sh" "$1" "$2" > "${ROOT}/out" 2> "${ROOT}/err") < /dev/null &
  epid=$!
  group_record "${epid}" "${ROOT}/groups"
  for _ in $(seq 1 100); do [[ ! -s "${EXEC_PID}" ]] || break; sleep 0.1; done
  spid="$(cat "${EXEC_PID}" 2>/dev/null || echo none)"
}
for c in wait wait-pr watch; do
  name_start "${c}" exec-agent
  check "exec name: ${c}'s Go stand-in runs in swarm.sh's own process" "${epid}" "${spid}"
  check "exec name: ps shows the exec'd ${c} as swarm.sh ${c} and its argument" "swarm.sh ${c} exec-agent" \
    "$(ps -p "${epid}" -ww -o command= 2>/dev/null | sed 's/ *$//' || true)"
  if [[ "${c}" == wait ]]; then
    # resend_busy's entry, over the poll's ps list (poll_ps' columns), with wait among its asks: the exec'd
    # swarm.sh wait names exec-agent, and no other agent.
    ps -A -ww -o command= > "${ROOT}/stdin" 2>/dev/null || true
    sw -- _resend-busy wait exec-agent
    check "exec name: _resend-busy finds the exec'd swarm.sh wait exec-agent" "0|" "${rc}|${err}"
    sw -- _resend-busy wait other-agent
    check "exec name: _resend-busy finds no swarm.sh wait for other-agent" "1|" "${rc}|${err}"
    : > "${ROOT}/stdin"
  fi
  kill -TERM "${epid}" 2>/dev/null || true
  exec_end
  check "exec name: a TERM to ${c}'s swarm.sh gives the Go stand-in's 72" 72 "${rc}"
done
# The binary started as swarm.sh still finds itself for its detached form: _report-read runs its reads in
# a copy of the binary (bridge.go's bridgeDetached), which must start from the binary's own file, not
# argv[0], as no swarm.sh is on this PATH. The read's gh is a stub that prints a repo.
GH2="${ROOT}/gh2"; mkdir -p "${GH2}" "${ROOT}/rr"
printf '#!/bin/sh\necho o/r1\n' > "${GH2}/gh"; chmod +x "${GH2}/gh"
rc=0
# shellcheck disable=SC2016 # the $0 and $@ are bash -c's own
out="$(cd "${ROOT}" || exit 1 && PATH="${GH2}:/usr/bin:/bin" "${BASH}" -c 'exec -a swarm.sh "$0" "$@"' \
  "${REAL_BIN}" _report-read "${ROOT}/rr" 20 -- gh repo view https://github.com/o/r1 2> "${ROOT}/err")" || rc=$?
check "exec name: a binary run as swarm.sh starts its detached _report-read copy and prints its read" \
  "0|o/r1|" "${rc}|${out}|$(cat "${ROOT}/err")"

# Every run above had only the stubs for gh and go.
for s in gh go; do
  check "no run called ${s}" "" "$(cat "${LOGS}/${s}" 2>/dev/null || true)"
done
# A positive control: the stubs log a call made through the PATH the runs had.
for s in gh go; do
  PATH="${STUBS}:${PATH}" "${s}" control >/dev/null 2>&1 || true
  check "the ${s} stub logs a call" control "$(cat "${LOGS}/${s}" 2>/dev/null || true)"
done

if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
