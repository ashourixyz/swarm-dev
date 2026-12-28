#!/usr/bin/env bash
# wait_pr_deadline_test.sh — wait_pr_test.sh's other cases: the head read's retries, exit 2 at once on a
# PR that conflicts with its base, a head whose checks never appear within the grace, a check still
# pending at the deadline, the deadline on every retry and pause, which errors are transient, a read
# that hangs, and first-green. gh and sleep are stubs on PATH (wait_pr_fixture.sh).
# shellcheck disable=SC2153,SC2154 # wait_pr_fixture.sh sets rc, took and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
# shellcheck source=tests/stall_age_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/stall_age_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=wait_pr_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/wait_pr_fixture.sh"
# --- The head read is retried the same way: a rate limit twice then a head goes on; any other error ends it.
fresh; echo "${RATE}" > "${FX}/head.1.err"; cp "${FX}/head.1.err" "${FX}/head.2.err"; wait_pr
is "head read rate-limited twice: exits 0" 0 "${rc}"
check "head read rate-limited twice: prints the head SHA" said "head ${H}"
fresh; echo "GraphQL: Could not resolve to a PullRequest with the number of 7." > "${FX}/head.1.err"; wait_pr
is "head read fails: exits 2" 2 "${rc}"
check "head read fails: says why" said "Could not resolve"
is "head read fails: no check read" 0 "$(reads)"

# --- A PR that conflicts with its base runs no checks: exit 2 on the first read, naming the base.
# UNKNOWN (GitHub still computing) is read again each poll, the checks beside it, until MERGEABLE.
fresh; echo CONFLICTING > "${FX}/mergeable.1"; wait_pr SWARM_WAIT_PR_GRACE=300
is "conflicting: exits 2" 2 "${rc}"
is "conflicting: one head read" 1 "$(grep -c "^pr view" "${ROOT}/gh.log")"
is "conflicting: no check read" 0 "$(reads)"
check "conflicting: prints the conflict line" said "conflicts with main: merge origin/main in, then push"
# The checks are read beside each UNKNOWN read, so a red one ends the wait at once.
fresh; echo UNKNOWN > "${FX}/mergeable.1"; checks "${FX}/checks.1" "$(run test queued)"; wait_pr
is "unknown then mergeable: exits 0" 0 "${rc}"
is "unknown then mergeable: two head reads" 2 "$(grep -c "^pr view" "${ROOT}/gh.log")"
is "unknown then mergeable: two check reads" 2 "$(reads)"
check "unknown then mergeable: prints the head SHA" said "head ${H}"
check "unknown then mergeable: says it waits on the mergeable state" said "pending: test (queued); mergeable state UNKNOWN"
fresh; for n in 1 2 3; do echo UNKNOWN > "${FX}/mergeable.${n}"; done; checks "${FX}/checks" "$(run test completed failure)"; wait_pr
is "unknown with a red check: exits 1" 1 "${rc}"
is "unknown with a red check: one head read" 1 "$(grep -c "^pr view" "${ROOT}/gh.log")"
check "unknown with a red check: names it" said "red: test (failure)"
# A merged or closed PR stays UNKNOWN: its checks are read at once, not polled to the deadline.
fresh; echo UNKNOWN > "${FX}/mergeable.1"; echo UNKNOWN > "${FX}/mergeable.2"; echo MERGED > "${FX}/state"; wait_pr --timeout "${ROOM}"
is "unknown on a merged PR: exits 0" 0 "${rc}"
is "unknown on a merged PR: one head read" 1 "$(grep -c "^pr view" "${ROOT}/gh.log")"

# --- No checks yet: past the grace exits 2; filled in within it, it goes on waiting.
# Red from the 6th read, so a grace that never ends shows as exit 1, not a hang.
fresh; checks "${FX}/checks"; checks "${FX}/checks.6" "$(run test completed failure)"; wait_pr SWARM_WAIT_PR_GRACE=0
is "no checks past the grace: exits 2" 2 "${rc}"
is "no checks past the grace: one read" 1 "$(reads)"
check "no checks past the grace: says so" said "no check runs on ${H:0:7}"
fresh; checks "${FX}/checks.1"; checks "${FX}/checks.2" "$(run test queued)"; wait_pr SWARM_WAIT_PR_GRACE=60
is "checks that appear within the grace: exits 0" 0 "${rc}"
is "checks that appear within the grace: three reads" 3 "$(reads)"

# --- No check runs beside a pending commit status is still no checks: the grace applies.
fresh; checks "${FX}/checks"; checks "${FX}/checks.6" "$(run test completed failure)"
echo '{"total_count":1,"statuses":[{"context":"external-ci","state":"pending"}]}' > "${FX}/status"
wait_pr SWARM_WAIT_PR_GRACE=0
is "no check runs beside a pending status past the grace: exits 2" 2 "${rc}"
check "no check runs beside a pending status past the grace: says so" said "no check runs on ${H:0:7}"

# --- The grace starts at the first read that finds no check runs: a head read retried for PAST
# seconds first leaves a ROOM grace whole.
fresh; echo "${RATE}" > "${FX}/head.1.err"; checks "${FX}/checks.1"; wait_pr SWARM_WAIT_PR_RETRY="${PAST}" SWARM_WAIT_PR_GRACE="${ROOM}"
is "grace after a retried head read: exits 0" 0 "${rc}"
is "grace after a retried head read: two check reads" 2 "$(reads)"

# --- A check that stays pending ends at the deadline, naming it (red from the 6th read, so no
# deadline shows as exit 1, not a hang); --timeout sets it, else SWARM_MERGE_CI_SECONDS.
fresh; checks "${FX}/checks" "$(run test queued)"; checks "${FX}/checks.6" "$(run test completed failure)"; wait_pr SWARM_MERGE_POLL="${PAUSE}" --timeout "${ROOM}"
is "stays pending past --timeout: exits 2" 2 "${rc}"
check "stays pending past --timeout: names what is pending" said "still pending: test (queued)"
is "stays pending past --timeout: one read" 1 "$(reads)"
at_deadline "stays pending past --timeout"
fresh; checks "${FX}/checks" "$(run test queued)"; checks "${FX}/checks.6" "$(run test completed failure)"
wait_pr SWARM_MERGE_POLL="${PAUSE}" SWARM_MERGE_CI_SECONDS="${ROOM}"
is "stays pending past the default deadline: exits 2" 2 "${rc}"
check "stays pending past the default deadline: names what is pending" said "still pending: test (queued)"
is "stays pending past the default deadline: one read" 1 "$(reads)"
at_deadline "stays pending past the default deadline"
# A zero deadline ends it at once, timed out, with no read: no read starts at the deadline, so a
# check that would be green or red (a fast gh) cannot end it 0 or 1.
for v in --timeout SWARM_MERGE_CI_SECONDS; do
  for c in "pending:$(run test queued)" "green:$(run test completed success)" "red:$(run test completed failure)"; do
    fresh; checks "${FX}/checks" "${c#*:}"
    if [[ "${v}" == --timeout ]]; then wait_pr --timeout 0; else wait_pr SWARM_MERGE_CI_SECONDS=0; fi
    is "${c%%:*} at a zero ${v}: exits 2" 2 "${rc}"
    check "${c%%:*} at a zero ${v}: says timed out" said "swarm: wait-pr: timed out after "
    is "${c%%:*} at a zero ${v}: no read" 0 "$(grep -c . "${ROOT}/gh.log" || true)"
  done
done
# A read with no time left still gets within's 1 s floor. _lead-reads claude-agents hands within its
# seconds, whole ones, so 0 is the least it takes; a time left below 0 is wait-pr's own, held by
# cmd/swarm's TestBridgeForGivesASecondAtLeast.
# lead_claude <script> — swarm.sh _lead-reads claude-agents 0, claude being a stub that runs <script>.
lead_claude() {
  printf '#!/bin/sh\n%s\n' "$1" > "${ROOT}/bin/claude"; chmod +x "${ROOT}/bin/claude"
  rc=0; (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" _lead-reads claude-agents 0) > "${ROOT}/lead.out" 2>&1 || rc=$?
  rm -f "${ROOT}/bin/claude"
}
lead_claude 'echo "[]"'
is "a read given 0 s runs: exits 0 with its output" $'0|claude-agents\t[]' "${rc}|$(cat "${ROOT}/lead.out")"
lead_claude "exec /bin/sleep ${HANG}"
is "a read given 0 s that hangs: the 1s floor kills it" \
  "1|swarm: _lead-reads claude-agents: claude agents --json gave no answer within 0 s" "${rc}|$(cat "${ROOT}/lead.out")"
fresh; wait_pr --timeout soon
is "a --timeout that is not seconds: exits 2" 2 "${rc}"
check "a --timeout that is not seconds: prints usage" said "usage: swarm.sh wait-pr"

# --- Seconds are base 10: a leading 0 is not octal (09 would fail in (( )), 010 would be 8).
fresh; checks "${FX}/checks.1" "$(run test queued)"; wait_pr --timeout 09
is "--timeout 09 with a pending read: exits 0" 0 "${rc}"
fresh; checks "${FX}/checks.1"; wait_pr SWARM_WAIT_PR_GRACE=09
is "SWARM_WAIT_PR_GRACE=09: exits 0" 0 "${rc}"
fresh; wait_pr SWARM_WAIT_PR_GRACE=soon
is "SWARM_WAIT_PR_GRACE that is not seconds: exits 2" 2 "${rc}"
check "SWARM_WAIT_PR_GRACE that is not seconds: says so" said "SWARM_WAIT_PR_GRACE is 'soon'"

# --- The deadline holds on the retry paths too: a retry pause past it ends the wait, with no read
# after it. Three rate limits, then green: with no deadline there, the retries would reach green.
fresh; for n in 1 2 3; do echo "${RATE}" > "${FX}/checks.${n}.err"; done; wait_pr SWARM_WAIT_PR_RETRY="${PAUSE}" --timeout "${ROOM}"
is "check reads retried past --timeout: exits 2" 2 "${rc}"
at_deadline "check reads retried past --timeout"
is "check reads retried past --timeout: one read" 1 "$(reads)"
check "check reads retried past --timeout: says so" grep -qE "timed out after [0-9]+s, last error: .*rate limit" "${ROOT}/out"
fresh; for n in 1 2 3; do echo "${RATE}" > "${FX}/head.${n}.err"; done; wait_pr SWARM_WAIT_PR_RETRY="${PAUSE}" --timeout "${ROOM}"
is "head reads retried past --timeout: exits 2" 2 "${rc}"
at_deadline "head reads retried past --timeout"
is "head reads retried past --timeout: one head read" 1 "$(grep -c "^pr view" "${ROOT}/gh.log")"

# --- A pause is cut at the deadline, and the wait ends there: no read after it, even one that would
# be green.
fresh; checks "${FX}/checks.1" "$(run test queued)"; wait_pr SWARM_MERGE_POLL="${PAUSE}" --timeout "${ROOM}"
is "a poll past a small --timeout, then green: exits 2" 2 "${rc}"
is "a poll past a small --timeout, then green: one read" 1 "$(reads)"
at_deadline "a poll past a small --timeout, then green"
n="$(sed -nE 's/.*timed out after ([0-9]+)s, still pending: test \(queued\)$/\1/p' "${ROOT}/out")"
check "a poll past a small --timeout, then green: says timed out at the deadline" test "${n:-0}" -ge $((ROOM - 1)) -a "${n:-0}" -lt "${LATE}"
fresh; echo "${RATE}" > "${FX}/checks.1.err"; wait_pr SWARM_WAIT_PR_RETRY="${PAUSE}" --timeout "${ROOM}"
is "a retry past a small --timeout, then green: exits 2" 2 "${rc}"
at_deadline "a retry past a small --timeout, then green"
is "a retry past a small --timeout, then green: one read" 1 "$(reads)"

# --- Pauses and the deadline must be whole seconds, refused up front (exit 2): sleep failing on 20s
# would exit 1, which reads as red. A bad SWARM_MERGE_CI_SECONDS exited 2 as a usage error before,
# so only its message is new.
for v in SWARM_MERGE_POLL=20s SWARM_WAIT_PR_RETRY=1m SWARM_MERGE_CI_SECONDS=soon; do
  fresh; checks "${FX}/checks.1" "$(run test queued)"; echo "${RATE}" > "${FX}/head.1.err"; wait_pr "${v}"
  [[ "${v}" == SWARM_MERGE_CI_SECONDS=* ]] || is "${v}: exits 2" 2 "${rc}"
  check "${v}: names the variable" said "${v%%=*} is '${v#*=}', not whole seconds"
done

# --- Other network blips are transient too.
for e in "dial tcp: lookup api.github.com: no such host" "dial tcp 1.2.3.4:443: connect: network is unreachable" \
         "stream error: stream ID 3; INTERNAL_ERROR" "gh: HTTP 408"; do
  fresh; echo "${e}" > "${FX}/checks.1.err"; wait_pr
  is "${e##*: } then green: exits 0" 0 "${rc}"
done

# --- Only gh's own words count as transient, not a repo path or URL in the error.
fresh; echo "gh: Bad credentials (HTTP 401)" > "${FX}/checks.1.err"
URL=https://github.com/o/geofabrik/pull/7 wait_pr SWARM_WAIT_PR_RETRY=30
is "Bad credentials on repo geofabrik: exits 2" 2 "${rc}"
is "Bad credentials on repo geofabrik: one read" 1 "$(reads)"
fresh; printf 'Get "https://api.github.com/repos/o/r/commits/%s/check-runs": read tcp 10.0.0.1:1->10.0.0.2:443: read: connection reset by peer\n' "${H}" > "${FX}/checks.1.err"
wait_pr
is "connection reset beside a URL: exits 0" 0 "${rc}"
is "connection reset beside a URL: two reads" 2 "$(reads)"

# --- A notice on stderr beside a good head read is not an error.
fresh; echo "A new release of gh is available: 2.80.0 → 2.81.0" > "${FX}/notice"; wait_pr
is "a gh notice beside the head: exits 0" 0 "${rc}"
check "a gh notice beside the head: prints the head SHA" said "head ${H}"

# --- A read that hangs ends at the deadline (the stub answers green HANG seconds on, too late).
for k in checks head; do
  fresh; : > "${FX}/${k}.hang"; wait_pr --timeout "${ROOM}"
  is "a ${k} read hanging past --timeout: exits 2" 2 "${rc}"
  at_deadline "a ${k} read hanging past --timeout"
  check "a ${k} read hanging past --timeout: says so" said "did not return"
done

fresh; : > "${FX}/head.hang"; : > "${FX}/ignore-alrm"; wait_pr --timeout "${ROOM}"
is "a head read ignoring SIGALRM, as gh does: exits 2" 2 "${rc}"
at_deadline "a head read ignoring SIGALRM, as gh does"

# --- Exit 1 is only red: a die inside wait-pr (here a bad config line) exits 2.
fresh; echo "bogus = 1" > "${P}/.claude/swarm/config"; wait_pr
is "a die inside wait-pr: exits 2" 2 "${rc}"
: > "${P}/.claude/swarm/config"

# --- Read-only: no events.tsv line, though many waits above were green, all on a PR on no story branch.
check "wait-pr logs nothing" test ! -s "${P}/.swarm/events.tsv"

# --- first-green: the first green wait on a story PR logs `first-green <slug>` with the head SHA, once per PR.
EV="${P}/.swarm/events.tsv"
# greens — each first-green line in events.tsv as "target|outcome|sha": column 5 up to its first " ~~ ",
# then the sha= field after it. Nothing when events.tsv cannot be read.
greens() {
  awk -F'\t' 'NF == 5 && $2 == "first-green" {
    i = index($5, " ~~ "); tail = i ? " " substr($5, i + 4) : ""
    sub(/ ~~ .*/, "", $5)
    print $3 "|" $5 "|" (match(tail, / sha=[^ ]*/) ? substr(tail, RSTART + 5, RLENGTH - 5) : "")
  }' "${EV}" 2>/dev/null || true
}
fresh; echo story/s1 > "${FX}/ref"; checks "${FX}/checks" "$(run test completed failure)"; wait_pr
is "a red wait on a story PR: exits 1" 1 "${rc}"
is "a red wait on a story PR: logs no first-green" "" "$(greens)"
fresh; echo story/s1 > "${FX}/ref"; wait_pr
is "a green wait on a story PR: exits 0" 0 "${rc}"
is "a green wait on a story PR: logs first-green: the slug, outcome ok, the head SHA in sha=" "s1|ok|${H}" "$(greens)"
cp "${ROOT}/out" "${ROOT}/green.out"
# Each line, logged 40 minutes ago in a project of its own, leaves wait --stall's age at the wait's start.
check "the stall rule skips the first-green line: wait --stall's age is the wait's, not the line's" \
  test "$(stall_age_after "${ROOT}/stall-green" "$(tail -1 "${EV}")")" == "${STALL_WAIT_AGO}"
check "the stall rule skips a pane-closed line (close_pane's, tidy's): wait --stall's age is the wait's" \
  test "$(stall_age_after "${ROOT}/stall-closed" $'2026-10-22T10:05:00Z\tpane-closed\ts1\tw:1\tok ~~ pane=w:9 slug=s1')" == "${STALL_WAIT_AGO}"
fresh; echo story/s1 > "${FX}/ref"; wait_pr
is "a second green wait on that PR: exits 0" 0 "${rc}"
is "a second green wait on that PR: logs no second first-green" "s1|ok|${H}" "$(greens)"
# An events.tsv it cannot write (a directory in its place): another story PR's green wait prints and
# exits as the first did.
mv "${EV}" "${ROOT}/events.keep"; mkdir "${EV}"
fresh; echo story/s1 > "${FX}/ref"; URL=https://github.com/o/r/pull/8 wait_pr
is "a green wait with events.tsv unwritable: exits 0" 0 "${rc}"
is "a green wait with events.tsv unwritable: prints as before" "$(cat "${ROOT}/green.out")" "$(cat "${ROOT}/out")"
rmdir "${EV}"; mv "${ROOT}/events.keep" "${EV}"
fresh; echo story/s1 > "${FX}/ref"; URL=https://github.com/o/r/pull/8 wait_pr
is "the next green wait, events.tsv writable again, logs that PR's first-green" "s1|ok|${H}
s1|ok|${H}" "$(greens)"

if [[ ${fails} -eq 0 ]]; then echo "all wait-pr tests passed"; else echo "${fails} wait-pr test(s) failed"; exit 1; fi
