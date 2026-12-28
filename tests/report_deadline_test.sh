#!/usr/bin/env bash
# report_deadline_test.sh — a report's deadline, read from outside: swarm.sh status, run with
# SWARM_REPORT_SECONDS set and herdr, gh and claude stubs that answer at once or sleep, gives its reads
# that many seconds from the report's start. A read that finishes in time keeps its output and its own
# status; one that sleeps past the time left is cut at the report's deadline, not REPORT_SECONDS from
# its own start (a pane read's part is then no read of it); a read or section due after the deadline is skipped at once,
# never run, its heading saying so. The last line names each cut or skipped read once, in order, as
# the binary names it, and status leaves no skip file in TMPDIR, even when a TERM ends it.
# Each stub that sleeps notes "<pid> <start time>" first, so the test sees when the cut ended it.
# Inside, from bin/lib/merge.sh, as no command shows them: report_read keeping what a cut read printed,
# and with no deadline; and within, the bound on its reads: a HUP, INT or TERM to it ends the read under it
# too, and a read with no time left still gets a second. Its callers are the _next-reads arm's (report_wrappers' gh and cached_read).
# swarm.sh next, run from outside with slow gh and claude stubs, names its cut reads as status does,
# and never a read that finished in time.
# The timing checks hold on a loaded machine: a cut is never early (an alarm cannot fire before its
# time), and the first read takes 10 of the report's 24 s. A cut read's stub notes its start a moment
# after within starts its clock, so the check wants the cut CUT_MARGIN s before a per-read limit would
# make it: a read cut at the deadline can still be up to 6 s late.
# shellcheck disable=SC2016 # the perl -e scripts are literal
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${ROOT}" ] || { echo "mktemp -d failed" >&2; exit 1; }
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export HOME="${ROOT}/home" TMPDIR="${ROOT}/tmp"   # under its own root, so parallel runs share no ~
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"  # so status reads no real Claude Code sessions
unset CLAUDE_PROJECTS_DIR
mkdir -p "${HOME}" "${TMPDIR}"

fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }
# holds <name> <awk condition on a, b> <a> <b> — the condition holds for those two numbers.
holds() {
  if awk -v a="$3" -v b="$4" "BEGIN { exit !($2) }"; then echo "ok   $1"
  else echo "FAIL $1: $2 with a=$3, b=$4"; fails=$((fails + 1)); fi
}
now() { perl -MTime::HiRes=time -e 'printf "%.3f\n", time'; }
# files — the skip files left in TMPDIR, or nothing.
files() { find "${TMPDIR}" -name 'swarm-report.*' | sort | paste -sd' ' -; }

# merge_lib <function> <arg>... — a merge.sh function, in a shell of its own that sources it. A merge.sh
# that does not load ends the test here, as a check that wants a failed exit could pass without it.
# shellcheck source=/dev/null disable=SC2034 # merge.sh reads PROJECT_DIR as it loads
merge_lib() ( PROJECT_DIR="${ROOT}"; . "${REPO}/bin/lib/merge.sh" || exit 1; "$@" )
merge_lib declare -F report_read > /dev/null || { echo "FAIL bin/lib/merge.sh loads and has report_read"; exit 1; }

# --- status's project and stubs. Inside herdr, one agent a1 in this project's pane w:1, an empty board.
# Each stub logs its call to scalls.log. herdr answers each list at once: its agent list after
# LIST_SLEEP s, or with LIST_SLOW set it notes itself (list) and sleeps 37 s; its pane list exits
# PANE_LIST_EXIT; its workspace and tab lists sleep AFTER_SLEEP s first. Its agent read, with READ_SLOW
# set, notes itself (read), prints "partial" and sleeps 60 s. claude lists no session, or with
# CLAUDE_SLOW set notes itself (claude) and sleeps 60 s. gh answers nothing. A note is
# "<pid> <start time>" in NOTES/<what>.
SP="${ROOT}/sproj" SB="${ROOT}/sbin" NOTES="${ROOT}/notes"
mkdir -p "${SP}/.claude/swarm" "${SP}/docs/epics" "${SP}/docs/stories" "${SP}/.swarm/state" "${SB}" "${NOTES}"
: > "${SP}/.claude/swarm/config"
git -C "${SP}" init -q && git -C "${SP}" remote add origin https://github.com/o/svc
echo "w:1 a1" > "${SP}/.swarm/state/a1"
printf '#!/bin/sh\necho "herdr $1 $2" >> "%s/scalls.log"\n' "${ROOT}" > "${SB}/herdr"
cat >> "${SB}/herdr" <<'STUB'
note() { t="$(perl -MTime::HiRes=time -e 'printf "%.3f", time')"; echo "$$ ${t}" > "$1.tmp" && mv "$1.tmp" "$1"; }
case "$1 $2" in
  "agent list")
    [ -z "${LIST_SLOW:-}" ] || { note "${STUB_NOTES}/list"; exec sleep 37; }
    sleep "${LIST_SLEEP:-0}"
    echo '{"result":{"agents":[{"name":"a1","agent_status":"idle","pane_id":"w:1"}]}}' ;;
  "pane list") echo '{"result":{"panes":[{"pane_id":"w:1"}]}}'; exit "${PANE_LIST_EXIT:-0}" ;;
  "agent read")
    [ -z "${READ_SLOW:-}" ] || { note "${STUB_NOTES}/read"; exec perl -e '$| = 1; print "partial\n"; sleep 60'; }
    echo 'a1 is idle' ;;
  "workspace list") sleep "${AFTER_SLEEP:-0}"; echo '{"result":{"workspaces":[]}}' ;;
  "tab list") sleep "${AFTER_SLEEP:-0}"; echo '{"result":{"tabs":[]}}' ;;
esac
STUB
printf '#!/bin/sh\necho "claude $*" >> "%s/scalls.log"\n' "${ROOT}" > "${SB}/claude"
cat >> "${SB}/claude" <<'STUB'
note() { t="$(perl -MTime::HiRes=time -e 'printf "%.3f", time')"; echo "$$ ${t}" > "$1.tmp" && mv "$1.tmp" "$1"; }
case "$1" in
  agents) [ -z "${CLAUDE_SLOW:-}" ] || { note "${STUB_NOTES}/claude"; exec sleep 60; }; echo '[]' ;;
  *) exit 1 ;;
esac
STUB
printf '#!/bin/sh\necho "gh $*" >> "%s/scalls.log"\nexit 0\n' "${ROOT}" > "${SB}/gh"
# ps runs the real ps, except that with PS_SLOW set, a read of the process list with pids (the upgrade
# holder's, internal/pidlock's UpgradeHolder) made once a skip file is in TMPDIR, so after a read was
# cut, notes itself (ps) and sleeps PS_SLOW s.
printf '#!/bin/sh\nREAL_PS="%s"\n' "$(command -v ps)" > "${SB}/ps"
cat >> "${SB}/ps" <<'STUB'
cut=""
for f in "${TMPDIR}"/swarm-report.*; do [ -e "${f}" ] && cut=1; done
if [ -n "${PS_SLOW:-}" ] && [ -n "${cut}" ] && [ "$*" = "-A -ww -o pid=,command=" ]; then
  t="$(perl -MTime::HiRes=time -e 'printf "%.3f", time')"; echo "$$ ${t}" > "${STUB_NOTES}/ps.tmp" && mv "${STUB_NOTES}/ps.tmp" "${STUB_NOTES}/ps"
  exec sleep "${PS_SLOW}"
fi
exec "${REAL_PS}" "$@"
STUB
chmod +x "${SB}/herdr" "${SB}/claude" "${SB}/gh" "${SB}/ps"

# status_bg <name> <deadline> [VAR=value...] — start swarm.sh status in the background from the
# project, the stubs first on PATH, with SWARM_REPORT_SECONDS=<deadline> and each VAR=value; its stdout
# in ROOT/<name>.out. STATUS_PID is its pid (the subshell execs env, which execs bash), and STATUS_T0 the
# time just before it started: the report starts later, so its deadline is after
# STATUS_T0 + <deadline>.
status_bg() {
  local name="$1" deadline="$2"; shift 2
  : > "${ROOT}/scalls.log"; rm -f "${NOTES}"/*
  STATUS_T0="$(now)"
  ( cd "${SP}" || exit 1 && exec env -u SWARM_PROJECT HERDR_ENV=1 HERDR_PANE_ID=w:me PATH="${SB}:${PATH}" \
      STUB_NOTES="${NOTES}" SWARM_REPORT_SECONDS="${deadline}" "$@" bash "${REPO}/bin/swarm.sh" status \
      > "${ROOT}/${name}.out" 2> "${ROOT}/${name}.err" ) &
  STATUS_PID=$!
}
# status_end — wait for that status: STATUS_RC is its exit status, and STATUS_T9 the time it was seen
# to end. Every stub's sleep ends on its own, so the wait does too.
status_end() { STATUS_RC=0; wait "${STATUS_PID}" || STATUS_RC=$?; STATUS_T9="$(now)"; }
# noted <file> — wait up to NOTE_WAIT s for a stub's note in <file>, and print it; `0 0` if none came.
# swarm.sh's start before the report can take seconds on a loaded machine.
NOTE_WAIT=120
noted() {
  perl -MTime::HiRes=time,sleep -e 'my ($f, $w) = @ARGV; my $end = time + $w;
    while (time < $end) { if (open(my $h, "<", $f)) { my $l = <$h>; if (defined $l) { print $l; exit } } sleep 0.02 }
    print "0 0\n"' -- "$1" "${NOTE_WAIT}"
}
# gone <pid> — wait up to GONE_WAIT s for <pid> to end, polling every 20 ms, and print when it was seen
# gone; 9999999999 when it outlives that, or no pid was noted. within reaps the read it KILLs at once.
GONE_WAIT=90
gone() {
  perl -MTime::HiRes=time,sleep -e 'my ($p, $w) = @ARGV; my $end = time + $w;
    if ($p > 0) { while (kill(0, $p) && time < $end) { sleep 0.02 } }
    if ($p > 0 && !kill(0, $p)) { printf "%.3f\n", time } else { print "9999999999\n" }' -- "$1" "${GONE_WAIT}"
}

# --- A read that finishes in time: its output and its own status, nothing named, and no file made.
# Every stub answers at once: a1, from herdr's agent list, is counted.
status_bg quick 30; status_end
is "a read in time: its output" "Agents: 0 need a look or are working, 1 idle or done" "$(head -n 1 "${ROOT}/quick.out")"
is "the report's start and a read in time make no skip file" "" "$(files)"
is "a read in time: the skipped line names nothing" "" "$(grep '^skipped ' "${ROOT}/quick.out" || true)"
# herdr's pane list prints its list and exits 3 at once: status takes it as a failed read, not a cut one,
# so the last line names nothing.
status_bg own 30 PANE_LIST_EXIT=3; status_end
is "a read in time: its own status" "Agents: herdr gave no pane list, so their states are not available|" \
  "$(head -n 1 "${ROOT}/own.out")|$(grep '^skipped ' "${ROOT}/own.out" || true)"

# --- A read past the time left is cut at the report's deadline, not REPORT_SECONDS from its own start.
# herdr's agent list takes 10 of the report's 24 s; a1's pane read (pane_check's) then prints "partial"
# and sleeps past the deadline. A cut pane read reads as none, so status keeps no record of the part it
# printed in .swarm/panes/a1. A per-read limit would cut it REPORT_SECONDS from its start, less the
# moment its stub takes to note itself: CUT_MARGIN s covers that moment.
REPORT_SECONDS=24 CUT_MARGIN=4
rm -f "${SP}/.swarm/panes/a1"   # the runs before this one read a1's pane in full
status_bg cut "${REPORT_SECONDS}" LIST_SLEEP=10 READ_SLOW=1 AFTER_SLEEP=20
read -r rpid t1 <<< "$(noted "${NOTES}/read")"
t2="$(gone "${rpid}")"
status_end
is "a read that uses part of the time: its output" "Agents: 0 need a look or are working, 1 idle or done" \
  "$(head -n 1 "${ROOT}/cut.out")"
cut_last="$(tail -n 1 "${ROOT}/cut.out")"
is "a cut pane read: no record of the part it printed, and named" "no record|named" \
  "$([[ -e "${SP}/.swarm/panes/a1" ]] && echo "a record" || echo "no record")|$([[ "${cut_last}" == "skipped (over ${REPORT_SECONDS} s): herdr agent read"* ]] && echo named || echo "not named")"
holds "a cut read is never cut before the deadline" "a >= b - 0.05" "${t2}" "$(awk -v t="${STATUS_T0}" -v s="${REPORT_SECONDS}" 'BEGIN { printf "%.3f", t + s }')"
holds "a cut read ends before REPORT_SECONDS from its own start: the deadline is the report's" \
  "a < b + ${REPORT_SECONDS} - ${CUT_MARGIN}" "${t2}" "${t1}"

# --- A read after the deadline is skipped at once, and never runs: herdr's workspace and tab lists,
# which would sleep 20 s each, and the binary's own pane read of a1. So is a section due after it, its
# heading saying so.
holds "a read after the deadline returns at once" "a - b < 10" "${STATUS_T9}" "${t2}"
is "a read after the deadline: 142, never run" "named|0" \
  "$([[ "${cut_last}" == *", herdr workspace list, herdr tab list,"* ]] && echo named || echo "not named")|$(grep -c -E 'workspace list|tab list' "${ROOT}/scalls.log" || true)"
is "a section due after the deadline is skipped at once, its heading saying so" \
"Stacked: skipped (over ${REPORT_SECONDS} s)
Waiting on you: skipped (over ${REPORT_SECONDS} s)
Next: skipped (over ${REPORT_SECONDS} s)" "$(grep -E '^(Stacked|Waiting on you|Next)' "${ROOT}/cut.out" || true)"
# a1's pane is read twice past the deadline's start (pane_check's read, cut, then the binary's, skipped):
# it is named once, where it was first cut.
is "the skipped line names each skipped read once, in order" \
  "skipped (over ${REPORT_SECONDS} s): herdr agent read, herdr workspace list, herdr tab list, Stacked, Waiting on you, Next" "${cut_last}"
is "the skipped line leaves no file behind" "" "$(files)"

# --- report_read itself: a cut read ends 142 and keeps what it printed.
rc=0; REPORT_END="$(perl -MTime::HiRes=time -e 'printf "%.3f", time + 2')" merge_lib report_read partial perl -e '$| = 1; print "partial\n"; sleep 30' > "${ROOT}/partial" || rc=$?
is "a cut read: 142, keeping what it printed" "142|partial" "${rc}|$(cat "${ROOT}/partial")"

# --- A read with no report deadline ends the shell it runs in rather than run unbounded.
no_deadline() { unset REPORT_END; report_read orphan true; echo "not reached"; }
rc=0; merge_lib no_deadline > "${ROOT}/orphan" 2>/dev/null || rc=$?
is "report_read with no deadline ends its shell" "1|" "${rc}|$(cat "${ROOT}/orphan")"

# --- A read with no time left still gets within's 1 s floor: perl would take -1 for a switch.
rc=0; merge_lib within -1 echo ran > "${ROOT}/floor" 2>&1 || rc=$?
is "within -1 runs the command: exits 0 with its output" "0|ran" "${rc}|$(cat "${ROOT}/floor")"
rc=0; merge_lib within -1 sleep 30 || rc=$?
is "within -1 a command that hangs: the 1 s floor kills it" 142 "${rc}"

# --- A HUP, INT or TERM to within's perl KILLs the read under it, and within exits 128+N. The read
# notes its pid, and within's perl is its parent.
# signalled <signal> <exit> — a within read of 30 s, its perl sent <signal> once the read runs.
signalled() {
  local bg child="" parent rc=0 alive _
  rm -f "${NOTES:?}"/*
  # shellcheck disable=SC2016 # the read's own $$ and $1
  merge_lib within 30 sh -c 'echo "$$ 0" > "$1"; exec sleep 30' sh "${NOTES}/read" &
  bg=$!
  read -r child _ <<< "$(noted "${NOTES}/read")"
  parent="$(ps -o ppid= -p "${child}" 2>/dev/null | tr -d ' ')" || parent=""
  [[ -z "${parent}" ]] || kill "-$1" "${parent}" 2>/dev/null || true
  wait "${bg}" || rc=$?
  # A KILLed read whose parent is gone is a zombie until it is reaped: give that a moment.
  for _ in $(seq 1 50); do kill -0 "${child}" 2>/dev/null || break; sleep 0.1; done
  alive="$(kill -0 "${child}" 2>/dev/null && echo yes || echo no)"
  [[ "${child}" == 0 ]] || kill -KILL "${child}" 2>/dev/null || true
  is "SIG$1 to within ends the read under it, exiting $2" "$2|no" "${rc}|${alive}"
}
signalled INT 130
signalled TERM 143
signalled HUP 129

# --- status names a cut read for its program: herdr's for the program and its first two
# words, claude's for one. claude's session list sleeps past the deadline and is cut, and the reads
# after it are skipped. The deadline is WRAP_SECONDS, not 1 s: herdr's agent and pane lists, read
# before claude, must end before it on a loaded machine, or they are named too.
WRAP_SECONDS=10
status_bg wrap "${WRAP_SECONDS}" CLAUDE_SLOW=1; status_end
is "status: a slow claude read and the reads after it are named" \
  "skipped (over ${WRAP_SECONDS} s): claude agents, herdr agent read, herdr workspace list, herdr tab list, Stacked, Waiting on you, Next" \
  "$(tail -n 1 "${ROOT}/wrap.out")"

# --- A TERM to status during the herdr agent list it makes itself ends it with 143, leaving no skip
# file. The TERM reaches swarm.sh alone, not the stub: swarm.sh sends it on to the binary
# (bin/lib/binary.sh's binary_relay), whose catch (cmd/swarm/signals.go) cancels the read, killing the
# stub's process group at once, removes the report's files and exits 143. So the stub is gone by the
# deadline, and status ends within 2 s of it. The stub's note is after the report's start, so the
# deadline is at or before its start time + TERM_SECONDS.
# The skip files are read once the stub is gone, past the deadline: a read the TERM left running would
# be cut there and named in a skip file with nothing left to remove it.
TERM_SECONDS=6
status_bg term "${TERM_SECONDS}" LIST_SLOW=1
read -r lpid ts <<< "$(noted "${NOTES}/list")"
kill -TERM "${STATUS_PID}" 2>/dev/null || true
status_end
tg="$(gone "${lpid}")"
term_by="$(awk -v t="${ts}" -v s="${TERM_SECONDS}" 'BEGIN { printf "%.3f", t + s }')"
is "status: a TERM during herdr's agent list exits 143" 143 "${STATUS_RC}"
holds "status: a TERM during herdr's agent list ends it within 2 s of the report's deadline" "a < b + 2" "${STATUS_T9}" "${term_by}"
is "status: a TERM during herdr's agent list leaves no skip file" "" "$(files)"
holds "status: the agent list's stub is gone by the report's deadline" "a < b + 1" "${tg}" "${term_by}"

# --- A TERM after a read was cut: its name is in the skip file, and only status's catch removes it.
# claude's session list is cut at a 3 s deadline (on a slow machine an earlier read may be cut too),
# then status's upgrade line, past the deadline, reads ps for the upgrade pid file's pid 1, and the
# ps stub sleeps PS_SLOW s. (The no-agent check reads that list too, before any cut: that call runs.)
# The TERM lands there: the catch kills that bash read and the ps under it, removes the skip file and
# exits 143.
printf '1 - %s\n' "${ROOT}/upgrade.log" > "${SP}/.swarm/upgrade.pid"
status_bg term-cut 3 CLAUDE_SLOW=1 PS_SLOW=5
read -r ppid _ <<< "$(noted "${NOTES}/ps")"
kill -TERM "${STATUS_PID}" 2>/dev/null || true
status_end
rm -f "${SP}/.swarm/upgrade.pid"
is "status: a TERM after a read was cut exits 143 and leaves no skip file" "143|yes|" \
  "${STATUS_RC}|$([[ "${ppid}" != 0 ]] && echo yes || echo no)|$(files)"

# --- A TERM while claude's session list runs, which status reads in process under the report's deadline:
# it sleeps 60 s, well inside a 30 s deadline's own cut of it. The catch cancels the read, which kills
# claude's process group, and status exits 143, leaving no skip file and no claude running.
status_bg term-bridged 30 CLAUDE_SLOW=1
read -r cpid _ <<< "$(noted "${NOTES}/claude")"
kill -TERM "${STATUS_PID}" 2>/dev/null || true
status_end
tc="$(gone "${cpid}")"
is "status: a TERM during claude's read exits 143 and leaves no skip file" "143|yes|" \
  "${STATUS_RC}|$([[ "${cpid}" != 0 ]] && echo yes || echo no)|$(files)"
holds "status: claude is gone within 5 s of status's end" "a < b + 5" "${tc}" "${STATUS_T9}"

# --- status piped to a reader that has gone: its writes fail, and it runs on to its end and removes its
# files. claude's session list is cut at a 3 s deadline, which makes the skip file, before status prints
# its Agents rows. A status that died of the SIGPIPE there would leave that file behind; its exit is
# not what this checks, so a pipeline that fails does not end the file here.
( cd "${SP}" || exit 1 && exec env -u SWARM_PROJECT HERDR_ENV=1 HERDR_PANE_ID=w:me PATH="${SB}:${PATH}" STUB_NOTES="${NOTES}" \
    SWARM_REPORT_SECONDS=3 CLAUDE_SLOW=1 bash "${REPO}/bin/swarm.sh" status 2>/dev/null ) | true || true
is "status piped to a reader that has gone leaves no skip file" "" "$(files)"

# --- swarm.sh next, from outside, names a cut read the same way, and never one that finished in time.
# Inside herdr, with a working conductor (conduct-e1) and its story s1 in review: next reads herdr's
# agent list, then the conductor's pane (herdr agent read), then claude agents --json, then gh's repo
# view. herdr answers at once; claude and gh sleep past the deadline. So claude's read is cut at the
# deadline and gh's skipped, each named for its first words, and neither herdr read is named. The
# deadline is NEXT_SECONDS, not 1 s: herdr's two reads must end before it on a loaded machine, or they
# are named too.
NEXT_SECONDS=20
NP="${ROOT}/nproj" NB="${ROOT}/nbin"
mkdir -p "${NP}/.claude/swarm" "${NP}/docs/epics" "${NP}/docs/stories" "${NP}/.swarm/briefs" "${NP}/.swarm/state" "${NB}"
: > "${NP}/.claude/swarm/config"
git -C "${NP}" init -q && git -C "${NP}" remote add origin https://github.com/o/svc
printf -- '---\nstatus: active\n---\n' > "${NP}/docs/epics/e1.md"
printf -- '---\nstatus: review\nkind: code\nepic: e1\nprs: https://github.com/o/svc/pull/3\n---\n' > "${NP}/docs/stories/s1.md"
touch "${NP}/.swarm/briefs/conduct-e1.md"; echo "w:7 conduct-e1" > "${NP}/.swarm/state/tab"
# Each stub logs its call to calls.log; gh and claude then sleep, herdr answers with conduct-e1 working.
printf '#!/bin/sh\necho "gh $*" >> "%s/calls.log"\nexec sleep 60\n' "${ROOT}" > "${NB}/gh"
printf '#!/bin/sh\necho "claude $*" >> "%s/calls.log"\nexec sleep 60\n' "${ROOT}" > "${NB}/claude"
printf '#!/bin/sh\necho "herdr $*" >> "%s/calls.log"\n' "${ROOT}" > "${NB}/herdr"
cat >> "${NB}/herdr" <<'STUB'
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"conduct-e1","agent_status":"working","pane_id":"w:7"}]}}' ;;
esac
STUB
chmod +x "${NB}/gh" "${NB}/claude" "${NB}/herdr"
nout="$(cd "${NP}" && env -u SWARM_PROJECT HERDR_ENV=1 SWARM_REPORT_SECONDS="${NEXT_SECONDS}" PATH="${NB}:${PATH}" \
  bash "${REPO}/bin/swarm.sh" next 2>/dev/null)" || nout="${nout}"$'\n'"exit $?"
is "next: a cut claude read and the skipped gh read after it are named by their first words, the herdr reads that ended in time not" \
  "skipped (over ${NEXT_SECONDS} s): claude agents, gh repo view" "$(grep '^skipped ' <<< "${nout}" || echo "(no skipped line)")"
# The stubs ran as described: herdr's two reads ended in time, and claude's started, so the line names
# what next cut, not what it never asked for.
is "next: asked herdr for its agent list and conduct-e1's pane, then claude" "herdr agent list|herdr agent read|claude agents --json" \
  "$(sed -n 1,3p "${ROOT}/calls.log" 2>/dev/null | cut -d' ' -f1-3 | paste -sd'|' -)"

if (( fails )); then echo "${fails} failed"; exit 1; fi
echo "all passed"
