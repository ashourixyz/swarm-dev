#!/usr/bin/env bash
# status_time_limit_test.sh — `swarm.sh status` keeps to the report deadline: its herdr and gh reads,
# its own and those of the functions it calls (pane_check's herdr agent read, stacked_lines' gh pr
# list, next's herdr agent list), share one deadline, and the herdr agent read per agent behind the
# Agents rows keeps to the same deadline. With herdr and gh stubs that sleep far past it, status exits
# within the deadline of the time it takes with fast stubs (and some slack), and its last line names the
# reads it skipped. With fast stubs its output is what it was. The stubs: herdr lists one agent, child,
# in this project's pane w:1 and reads its pane; gh answers pr list with an open PR, so child, stacked on
# p, shows a Stacked line. herdr sleeps $HERDR_SLEEP seconds first, gh $GH_SLEEP, and herdr's agent read
# alone $HERDR_READ_SLEEP; each is slowed in a run of its own. gh writes when it was first called; herdr
# logs each agent read to $ROOT/reads, so a run can count them: with fast stubs two, pane_check's and the
# Agents rows'. With the read alone slow, pane_check's read is cut at the deadline and the Agents rows'
# read, due past it by then, never starts: one read, and the Agents line is as with fast stubs. An Agents
# rows' read that ignored the deadline would run a second read of its own, outside the skipped line.
# Nothing here hangs on host speed, as on a loaded machine status's own work, not its reads, can take
# longer than REPORT_SECONDS: the fast run has a deadline of an hour (SWARM_REPORT_SECONDS), so it skips
# nothing; the bound is relative to the fast run's time; and the gh run's deadline is REPORT_SECONDS
# after the time gh was first called in the fast run, so the reads before it are not skipped. herdr
# agent list is status's first read, so the herdr run keeps REPORT_SECONDS itself.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
P="${ROOT}/proj"; WT="${ROOT}/proj-wt/child"; UP="${ROOT}/upstream"
GIT=(git -c user.name=t -c user.email=t@t)
SLACK=15   # seconds a slow run may take past the fast run plus the deadline, plus half the fast run's
           # time: run-to-run noise grows with how slow the host is
STUB_SLEEP=600   # far past any bound: a status that waits out a read fails the time check

# The report deadline status keeps when SWARM_REPORT_SECONDS is unset or not a whole number above 0:
# swarm.sh's default. A status that kept a longer one fails the slow runs' time check.
REPORT_SECONDS=30
# cap <seconds> <command>... — the command in a process group of its own, the group KILLed after <seconds>
# with exit 142 (perl's alarm), else the command's own status: a status that ignores the deadline fails
# the check rather than the file's time limit. The KILL names the group, so the stubs' sleeps go with it.
# A HUP, INT or TERM to cap (make test stopping the file) KILLs the group too, exiting 128+N: in a group
# of its own, status would run on after the test's temp root is gone.
cap() {
  perl -e 'my $t = shift;
    defined(my $p = fork) or exit 127;
    if (!$p) { setpgrp; exec @ARGV or exit 127 }
    setpgrp $p, $p;
    my %n = (HUP => 1, INT => 2, TERM => 15);
    for my $s (keys %n) { $SIG{$s} = sub { kill "KILL", -$p, $p; exit 128 + $n{$s} } }
    $SIG{ALRM} = sub { kill "KILL", -$p, $p; exit 142 };
    alarm $t; waitpid $p, 0;
    exit($? & 127 ? 128 + ($? & 127) : $? >> 8)' -- "$@"
}

mkdir -p "${P}/.swarm/state" "${P}/docs/stories" "${ROOT}/bin"
cp "${REPO}/tests/claude_stub.sh" "${ROOT}/bin/claude"
# shellcheck disable=SC2016 # the stubs' lines are literal: each reads its sleep when it runs
for t in herdr gh; do printf '#!/bin/sh\nsleep "${%s_SLEEP:-0}"\n' "$(tr '[:lower:]' '[:upper:]' <<< "${t}")" > "${ROOT}/bin/${t}"; done
printf '[ -e "%s" ] || date +%%s > "%s"\n' "${ROOT}/gh-at" "${ROOT}/gh-at" >> "${ROOT}/bin/gh"
printf 'READS=%s\n' "${ROOT}/reads" >> "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'STUB'
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"child","agent_status":"idle","pane_id":"w:1"}]}}' ;;
  "pane list") echo '{"result":{"panes":[{"pane_id":"w:1"}]}}' ;;
  "agent read") echo read >> "$READS"
                # exec: the sleep is the read itself, so whoever cuts the read ends it, group or pid.
                [ -z "${HERDR_READ_SLEEP:-}" ] || exec sleep "${HERDR_READ_SLEEP}"
                echo 'child is working' ;;
esac
STUB
cat >> "${ROOT}/bin/gh" <<'STUB'
case "$1 $2" in "pr list") echo '[{"state":"OPEN"}]' ;; esac
exit 0
STUB
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/gh" "${ROOT}/bin/claude"
echo "w:1 child" > "${P}/.swarm/state/child"

item() { { echo ---; printf '%s\n' "${@:2}"; echo ---; echo; echo "# $1"; } > "${P}/docs/stories/$1.md"; }
git init -q --bare "${ROOT}/origin.git" && git -C "${ROOT}/origin.git" symbolic-ref HEAD refs/heads/main
git -C "${P}" init -q && git -C "${P}" remote add origin "${ROOT}/origin.git"
"${GIT[@]}" -C "${P}" commit -q --allow-empty -m init && git -C "${P}" push -q origin HEAD:refs/heads/main
git clone -q "${ROOT}/origin.git" "${UP}"
"${GIT[@]}" -C "${UP}" checkout -q -b story/p && "${GIT[@]}" -C "${UP}" commit -q --allow-empty -m p1
git -C "${UP}" push -q origin story/p
git -C "${P}" fetch -q origin
git -C "${P}" worktree add -q -b story/child "${WT}" origin/story/p
"${GIT[@]}" -C "${UP}" commit -q --allow-empty -m p2 && git -C "${UP}" push -q origin story/p   # p moved
item p 'status: review' 'kind: code' 'prs: https://github.com/o/r/pull/1'
item child 'status: blocked' 'kind: code' 'depends_on: [p]'
printf '2026-10-01T00:00:00Z\tstacked\tchild\tw:9\tok (on p)\n' > "${P}/.swarm/events.tsv"

fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }
holds() {
  if awk -v a="$3" -v b="$4" "BEGIN { exit !($2) }"; then echo "ok   $1"
  else echo "FAIL $1: $2 with a=$3, b=$4"; fails=$((fails + 1)); fi
}
now() { perl -MTime::HiRes=time -e 'printf "%.3f\n", time'; }
# status <cap> [deadline] — status's output, cut after <cap> seconds (cap); [deadline] is SWARM_REPORT_SECONDS.
status() {
  : > "${ROOT}/reads"
  (cd "${P}" && HERDR_ENV=1 HERDR_PANE_ID=w:me PATH="${ROOT}/bin:${PATH}" SWARM_REPORT_SECONDS="${2:-}" \
    cap "$1" bash "${SWARM}" status 2>&1) || true
}

want="Agents: 0 need a look or are working, 1 idle or done
  (swarm.sh status --all lists them all)

Stacked
  child: merge origin/story/p

Waiting on you
  awaiting your merge: p https://github.com/o/r/pull/1
  1 blocked stories wait on others (swarm.sh status --all lists them)

Next
  gate
  only you can move the board now:
    blocked: child (by p)
    awaiting your merge: p https://github.com/o/r/pull/1"

t0="$(now)"; fast="$(status 3700 3600)"; t1="$(now)"
is "with fast stubs status's output is as before the deadline, with no skipped line" "${want}" "${fast}"
reads() { wc -l < "${ROOT}/reads" | tr -d ' '; }
is "with fast stubs herdr agent read runs twice: pane_check's and the Agents rows'" 2 "$(reads)"
spent="$(awk -v a="${t0}" -v b="${t1}" 'BEGIN { print b - a }')"
bound="$(awk -v s="${spent}" -v r="${REPORT_SECONDS}" -v k="${SLACK}" 'BEGIN { printf "%d\n", s + r + k + s / 2 + 1 }')"
# The gh run's deadline: REPORT_SECONDS past the second gh was first called in, counted from the start.
gh_at=$(( $(cat "${ROOT}/gh-at") - ${t0%.*} + 1 + REPORT_SECONDS ))

# slow <var> <what> <read> [deadline] — with the stub <var> slows sleeping STUB_SLEEP, status ends
# within REPORT_SECONDS of the fast run's time, names <read>, the one cut at the deadline, first on its
# last line (every read after it is skipped at once and named after it), and still prints its section
# headings, Waiting on you's as skipped: the cut comes before it, so it is due past the deadline.
# Its output is left in SLOW_OUT for a check of its own.
slow() {
  local t0 t1 last
  t0="$(now)"; SLOW_OUT="$(export "$1=${STUB_SLEEP}"; status "$((bound + 5))" "${4:-}")"; t1="$(now)"
  holds "$2 sleeping past the deadline: status ends within it of a fast run's time" "b - a <= ${bound}" "${t0}" "${t1}"
  last="$(tail -n 1 <<< "${SLOW_OUT}")"
  is "$2 sleeping past the deadline: the last line names the read cut first" \
    "skipped (over ${4:-${REPORT_SECONDS}} s): $3" "${last%%,*}"
  is "$2 sleeping past the deadline: status prints Waiting on you's heading, skipped" 1 \
    "$(grep -cx "Waiting on you: skipped (over ${4:-${REPORT_SECONDS}} s)" <<< "${SLOW_OUT}" || true)"
}
slow HERDR_SLEEP herdr "herdr agent list"
slow GH_SLEEP gh "gh pr list" "${gh_at}"
# The read alone: agent list, pane list and claude are fast, so the Agents rows are drawn, after the
# deadline pane_check's read used up.
slow HERDR_READ_SLEEP "herdr agent read alone" "herdr agent read"
is "herdr agent read alone sleeping past the deadline: the Agents rows' read never starts past it, so one ran, pane_check's" 1 "$(reads)"
is "herdr agent read alone sleeping past the deadline: the Agents line is as with fast stubs" "$(head -n 1 <<< "${fast}")" "$(head -n 1 <<< "${SLOW_OUT}")"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
