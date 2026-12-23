#!/usr/bin/env bash
# codex_test.sh — swarm.sh codex-review <base>: codex's review against origin/<base>, with no prompt
# and stdin from /dev/null, its output and exit passed through. Every run gets the settings that turn
# approvals and network off (SAFE), and one whose output says codex asked for approval or input fails,
# saying codex did not review. One that runs past the limit
# (SWARM_CODEX_SECONDS here) is stopped, TERM then KILL, leaving nothing of it running, and the
# command dies with "codex skipped: timed out", which events.tsv records, with a reap line naming
# codex-<base or story>, and for a story, its slug= and the role of the agent running it (SWARM_AGENT)
# in the outcome's tail; one that finishes writes none. With SWARM_STORY, a prompt
# holding the story's touches and Done when replaces --base, with the security checklist for a story
# that is risk: high or names credentials and the like, and with SWARM_PR it ends with the
# findings declined on that PR before. codex is a stub on PATH.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
# BIN is in every stub process's command line and in no other's: the marker pgrep -f looks for.
BIN="${ROOT}/bin"; P="${ROOT}/proj"; LIMIT=2; GRACE=3
trap 'pkill -KILL -f "${BIN}/" 2>/dev/null || true; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
mkdir -p "${BIN}" "${P}/.claude/swarm"; : > "${P}/.claude/swarm/config"
# The stub's child: one process with its own path in its command line, so pgrep -f can tell it. Not a
# symlink to sleep, which uutils coreutils (ubuntu 26.04) refuse to run under another name.
# shellcheck disable=SC2016 # the stub's own $1 and $0, expanded when it runs
printf '#!/bin/sh\nexec perl -e "select undef, undef, undef, shift" "$1" "$0"\n' > "${BIN}/stubsleep"; chmod +x "${BIN}/stubsleep"
# The same under another name, for a child a case leaves running on purpose, so left can tell it.
cp "${BIN}/stubsleep" "${BIN}/orphansleep"
# stubchain <n> — a chain of n sh processes, each waiting on the next, and a perl sleeping at its end,
# which touches chained beside it as it starts (printf makes the %% in ${0%%/*} one %: its dirname).
# shellcheck disable=SC2016 # the chain's own $1 and $0
printf '#!/bin/sh\nif [ "$1" -gt 0 ]; then "$0" $(($1 - 1)); else touch "${0%%/*}/chained"; exec perl -e "select undef, undef, undef, 60" "$0"; fi\n' > "${BIN}/stubchain"
chmod +x "${BIN}/stubchain"
export PATH="${BIN}:${PATH}"
fails=0
# SAFE: the settings every codex run gets, as the stub records them: approvals never, the read-only
# sandbox (no network) and web search off.
SAFE='[-c][approval_policy="never"][-c][sandbox_mode="read-only"][-c][web_search="disabled"]'

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo "no, got: $2"; fi; }

# stub <body> — the codex on PATH: it records its args and its stdin, then runs <body>.
# shellcheck disable=SC2016 # the stub's own variables, expanded when it runs
stub() {
  printf '%s\n' '#!/usr/bin/env bash' 'd="$(dirname "$0")"' 'printf "[%s]" "$@" > "${d}/args"' 'cat > "${d}/stdin"' "$1" > "${BIN}/codex"
  chmod +x "${BIN}/codex"
}
# review — codex-review main from the project, with text on its stdin, SWARM_STORY=$STORY if STORY
# is set, SWARM_AGENT=$AGENT if AGENT is and SWARM_PR=$PR if PR is (a caller's own of any is dropped), timed: sets out, rc and took
# (seconds). Its output goes through a file, since a stub left running would hold a $(...) open for
# good, and after REVIEW_CAP seconds the stubs are KILLed, so a codex-review that hangs fails the
# timing checks instead of hanging the test.
REVIEW_CAP=20
review() {
  local t0=${SECONDS} spid
  (cd "${P}" && exec env -u SWARM_PROJECT -u HERDR_ENV -u SWARM_STORY -u SWARM_AGENT -u SWARM_PR ${STORY:+"SWARM_STORY=${STORY}"} ${AGENT:+"SWARM_AGENT=${AGENT}"} ${PR:+"SWARM_PR=${PR}"} SWARM_CODEX_SECONDS="${LIMIT}" bash "${SWARM}" codex-review main \
    <<< "typed at the prompt" > "${ROOT}/out" 2>&1) &
  spid=$!; finish "${spid}"
  took=$((SECONDS - t0)); out="$(cat "${ROOT}/out")"
}
# finish <pid> — wait for a codex-review started in the background: rc is its exit. After REVIEW_CAP
# seconds the stubs are KILLed, and capped is yes (empty when codex-review ended by itself). Stderr
# off, so the test prints no "Terminated" notice for it.
finish() {
  local i
  capped=""
  for ((i = 0; i < REVIEW_CAP * 5; i++)); do kill -0 "$1" || break; sleep 0.2; done
  kill -0 "$1" && { capped=yes; pkill -KILL -f "${BIN}/" || true; }
  rc=0; wait "$1" || rc=$?
} 2>/dev/null
# started — "yes" once the stub has set its TERM trap and written ready, polled for up to 10 s.
started() {
  local i
  for ((i = 0; i < 50; i++)); do [[ -e "${BIN}/ready" ]] && { echo yes; return; }; sleep 0.2; done
  echo "no stub started"
}
# gone [seconds] [pattern] — "yes" once no process matching <pattern> (${BIN}/: any stub process) is
# left, polled for up to <seconds> (2). A pgrep that cannot read the process list (exit 2 or 3, as in a
# sandbox) is a failure, never "none left".
gone() {
  local i rc
  for ((i = 0; i < ${1:-2} * 5; i++)); do
    rc=0; pgrep -f "${2:-${BIN}/}" >/dev/null || rc=$?
    case "${rc}" in 0) sleep 0.2 ;; 1) echo yes; return ;; *) echo "no: pgrep failed (exit ${rc})"; return ;; esac
  done
  echo "no: $(pgrep -fl "${2:-${BIN}/}" | tr '\n' ' ')"
}
# left <case> [pattern] — each case's last check: no stub process (or none matching <pattern>, where
# the case leaves one on purpose) outlived it. Then every stub process is KILLed, so the next case
# starts clean and a failure is the case's that left it; with <pattern>, that the KILL took the
# case's own orphan too.
left() {
  check "$1 leaves no stub process${2:+ but its orphan}" "yes" "$(gone 2 "${2:-}")"
  pkill -KILL -f "${BIN}/" 2>/dev/null || true
  [[ -z "${2:-}" ]] || check "$1 ends with its orphan KILLed" "yes" "$(gone)"
}
# reaps [fields] — the reap lines in the project's events.tsv, "target|outcome" (events_outcome's,
# without the tail), one per line, or with fields, each one's fields() as sorted k=v words; nothing
# before any.
reaps() {
  python3 -c 'import os, sys; sys.path.insert(0, sys.argv[1])
from events_outcome import fields, outcome
rows = [l.rstrip("\n").split("\t") for l in open(sys.argv[2])] if os.path.exists(sys.argv[2]) else []
for r in (r for r in rows if r[1] == "reap"):
    print(" ".join("%s=%s" % kv for kv in sorted(fields(r).items())) if sys.argv[3] else r[2] + "|" + outcome(r))' \
    "${SWARM%/*}/lib" "${P}/.swarm/events.tsv" "${1:-}" | no_version
}
# last_event — the last codex-review line's "target|outcome", without its tail; ended — that line's tail
# (the slug=, role= and codex= that codexreview's Review ends with) as sorted k=v words, version= left out.
last_event() { awk -F'\t' '$2 == "codex-review" { o = $5; sub(/ ~~ .*/, "", o); o = $3 "|" o } END { print o }' "${P}/.swarm/events.tsv"; }
ended() {
  python3 -c 'import sys; sys.path.insert(0, sys.argv[1])
from events_outcome import fields
r = [l.rstrip("\n").split("\t") for l in open(sys.argv[2]) if l.split("\t")[1:2] == ["codex-review"]][-1]
print(" ".join("%s=%s" % kv for kv in sorted(fields(r).items()) if kv[0] != "version"))' "${SWARM%/*}/lib" "${P}/.swarm/events.tsv"
}

# --- A codex that sleeps past the limit is stopped, with its child, and named.
# shellcheck disable=SC2016 # the stub's variable
stub '"${d}/stubsleep" 60'
review
check "a codex past the limit fails within 10 s, saying it was skipped" "fails|yes|yes" \
  "$([[ ${rc} -ne 0 ]] && echo fails || echo "exit 0")|$([[ ${took} -le 10 ]] && echo yes || echo "no, ${took}s")|$(has "codex skipped: timed out" "${out}")"
check "a codex past the limit writes exactly one reap line, naming codex-<base> and the timeout" "codex-main|timed out after 10 min" "$(reaps)"
check "neither the stub nor its child sleep is left" "yes" "$(gone)"
left "the timeout case"

# --- One that traps TERM and sleeps on is KILLed after the grace, with whatever it started since:
# never before the limit and the default grace (3 s, GRACE here), and with 3 s to spare after, since
# each nap of the limit and the grace adds a little to its length. The 3 s are counted from the stub's
# start, which it writes in ms to born, as swarm.sh's own start before it is no part of the limit and
# a loaded runner slows it. A codex that Stop (internal/codexreview) never KILLs runs on until finish KILLs it at
# REVIEW_CAP, which fails the check however late the stub started.
now_ms() { perl -MTime::HiRes=time -e 'print int(time * 1000)'; }
stub "perl -MTime::HiRes=time -e 'print int(time * 1000)' > \"\${d}/born\"; trap 'echo TERM ignored' TERM; while :; do \"\${d}/stubsleep\" 60; done"
review
# A stub that never wrote born counts as born at 0: ages past the bound, so the check fails.
born="$(cat "${BIN}/born" 2>/dev/null || true)"; lived=$(( $(now_ms) - ${born:-0} ))
check "a codex that ignores TERM is stopped after the limit plus the default grace, within 3 s more" "fails|yes|yes" \
  "$([[ ${rc} -ne 0 ]] && echo fails || echo "exit 0")|$([[ ${took} -ge $((LIMIT + GRACE)) && ${lived} -le $(((LIMIT + GRACE + 3) * 1000)) && -z ${capped} ]] && echo yes || echo "no, ${took}s in all, ${lived} ms from the stub's start${capped:+, KILLed by the test at REVIEW_CAP}")|$(gone)"
check "events.tsv's codex-review line says it timed out" "main|codex skipped: timed out after 10 min" "$(last_event)"
check "a timed-out codex-review's line says codex=skipped" "codex=skipped" "$(ended)"
left "the TERM-trapping timeout case"

# --- One that traps TERM and starts a child every few ms is KILLed with every child it started: its
# tree is frozen before the KILL, so it cannot start one behind the read, as it could behind a KILL to
# the children first (reading its children outlasts its next fork). Each child exits after 0.2 s,
# which keeps the tree small, unless its parent is no longer the stub (given as $$, so a child that
# starts after the stub is KILLed counts too): one the KILL missed sleeps on, to be seen.
# shellcheck disable=SC2016 # the stub's $$ and $0
stub 'trap : TERM; while :; do perl -e '\''select undef, undef, undef, 0.2; sleep 60 if getppid != shift'\'' "$$" "$0" & sleep 0.02; done'
review
check "a codex that keeps starting children is stopped within the limit plus the grace" "fails|yes|yes" \
  "$([[ ${rc} -ne 0 ]] && echo fails || echo "exit 0")|$([[ ${took} -le $((LIMIT + GRACE + 3)) ]] && echo yes || echo "no, ${took}s")|$(has "codex skipped: timed out" "${out}")"
left "the forking case"

# The next two cases' checks read what the stub's TERM trap does, so the trap must run as TERM lands.
# bash runs a trap only once the foreground command it waits on ends, and a child forked after
# Stop read the tree gets no TERM and sleeps on, holding the trap past the KILL (on a loaded
# machine, a trap set in time had not run when the KILL came). So each stub sleeps in the background
# and waits on it: wait returns at once on a trapped signal. Each case also gets room past what it
# needs: a longer grace, for a trap a loaded runner starts late and for its slow forks, and a longer
# REVIEW_CAP, so a codex-review slowed by load is not cut off by review's own KILL.
TRAP_GRACE=10

# --- One whose TERM trap starts a chain 10 deep in the grace is KILLed to the chain's end: the freeze
# walks every level of the tree, and the chain's deepest processes are not left as orphans. The stub
# lives on, so codex-review waits out the whole grace (TRAP_GRACE, not the default 3 s), and the
# chain's end must be up before the KILL or the check proves nothing.
stub "trap '\"\${d}/stubchain\" 10 &' TERM; while :; do \"\${d}/stubsleep\" 60 & wait \$!; done"
rm -f "${BIN}/chained"
REVIEW_CAP=$((REVIEW_CAP + TRAP_GRACE)) SWARM_CODEX_GRACE="${TRAP_GRACE}" review
check "a codex whose TERM trap starts a deep chain times out, the chain built to its end first" "fails|yes|yes" \
  "$([[ ${rc} -ne 0 ]] && echo fails || echo "exit 0")|$(has "codex skipped: timed out" "${out}")|$([[ -e "${BIN}/chained" ]] && echo yes || echo "no chained")"
left "the deep chain case"

# --- The grace is real: with a grace of twice TRAP_GRACE, a codex that exits on its own TRAP_WORK
# seconds after its TERM trap starts is not KILLed. codex-review ends as soon as the stub exits, so
# the long grace and cap cost a passing run nothing. A grace cut to 2 s fails it where polls run at
# their nominal pace; codex-review counts its grace in polls, so on a loaded machine even a cut grace
# can run past TRAP_WORK and pass. TRAP_WORK is twice the 3 s a cut must stay under, for the slack
# poll counting adds under light load. The trap stops its child first, so one the TERM missed
# is not left behind when the stub exits.
TRAP_WORK=6
stub "trap 'kill \$! 2>/dev/null; sleep ${TRAP_WORK}; touch \"\${d}/graceful\"; exit 0' TERM; while :; do \"\${d}/stubsleep\" 60 & wait \$!; done"
REVIEW_CAP=$((REVIEW_CAP + 2 * TRAP_GRACE)) SWARM_CODEX_GRACE=$((2 * TRAP_GRACE)) review
check "a codex that exits within the grace after TERM finishes its trap, unKILLed" "yes|yes" \
  "$(has "codex skipped: timed out" "${out}")|$([[ -e "${BIN}/graceful" ]] && echo yes || echo no)"
left "the grace case"

# --- An interrupted codex-review stops codex as its timeout does (TERM, the grace, then KILL), and
# exits only once it has.
stub "trap 'echo TERM ignored' TERM; touch \"\${d}/ready\"; while :; do \"\${d}/stubsleep\" 60; done"
rm -f "${BIN}/ready"
(cd "${P}" && exec env -u SWARM_PROJECT -u HERDR_ENV -u SWARM_STORY SWARM_CODEX_SECONDS=60 bash "${SWARM}" codex-review main < /dev/null > "${ROOT}/out" 2>&1) &
spid=$!; up="$(started)"
sleep 1; kill -TERM "${spid}"; finish "${spid}"
check "codex-review sent TERM exits with neither a TERM-trapping stub nor its child left" "yes|yes" "${up}|$(gone 1)"
check "events.tsv's codex-review line says it was interrupted" "main|interrupted" "$(last_event)"
left "the interrupt case"

# --- codex stays in the caller's process group, so a harness that KILLs that group (no trap runs)
# takes codex with it. codex-review runs here as a session and group leader of its own.
rm -f "${BIN}/ready"
(cd "${P}" && exec python3 -c 'import os, sys; os.setsid(); os.execvp(sys.argv[1], sys.argv[1:])' \
  env -u SWARM_PROJECT -u HERDR_ENV -u SWARM_STORY SWARM_CODEX_SECONDS=60 bash "${SWARM}" codex-review main < /dev/null > "${ROOT}/out" 2>&1) &
spid=$!; up="$(started)"
# As a careful harness does, it STOPs the group until a read finds what the last did, then KILLs it:
# XNU's killpg can miss a member forked while it walks the group, as the looping stub's next child is.
was=""
for ((i = 0; i < 10; i++)); do
  kill -STOP -- "-${spid}" 2>/dev/null || true
  now="$(pgrep -g "${spid}" || true)"; [[ "${now}" != "${was}" ]] || break; was="${now}"
done
kill -KILL -- "-${spid}"; finish "${spid}"
check "a KILL to codex-review's process group, STOPped first (macOS's KILL alone can miss a fork), leaves neither the stub nor its child" "yes|yes" "${up}|$(gone 2)"
left "the group KILL case"

# --- SWARM_SLEEP_SCALE quickens the polling, never the timeout: at 0.01, a codex that takes 0.3 s
# under the 2 s limit still finishes.
# shellcheck disable=SC2016 # the stub's variable
stub '"${d}/stubsleep" 0.3; echo "P2: slow but done"'
SWARM_SLEEP_SCALE=0.01 review
check "at SWARM_SLEEP_SCALE=0.01 a codex inside the limit is not timed out" "exit 0|P2: slow but done" \
  "$([[ ${rc} -eq 0 ]] && echo "exit 0" || echo "exit ${rc}")|${out}"
left "the SWARM_SLEEP_SCALE case"

# --- SWARM_CODEX_SECONDS and SWARM_CODEX_GRACE that are no whole number of seconds are ignored, never
# taken into arithmetic that fails.
# shellcheck disable=SC2016 # the stub's variable
stub '"${d}/stubsleep" 0.3; echo "P2: still reviewed"'
LIMIT=2.5 SWARM_CODEX_GRACE=2.5 review
check "a limit or grace of 2.5 is ignored, and codex still runs" "exit 0|P2: still reviewed" \
  "$([[ ${rc} -eq 0 ]] && echo "exit 0" || echo "exit ${rc}")|${out}"
left "the bad override case"

# --- A codex that finishes: its findings and exit come through, run with exactly these args.
stub 'echo "P1: x.sh:3 drops the error"; exit 0'
review
check "a codex that finishes passes its exit and findings through" "0|yes" "${rc}|$(has "P1: x.sh:3 drops the error" "${out}")"
check "a codex that finishes: its codex-review line says codex=reviewed, and findings=0 for output with no finding line" \
  "main|ok|codex=reviewed findings=0" "$(last_event)|$(ended)"
check "codex runs as exec review, approvals and network off, --base origin/main, with no prompt" "[exec][review]${SAFE}[--base][origin/main]" "$(cat "${BIN}/args")"
check "codex reads /dev/null, never the caller's stdin" "" "$(cat "${BIN}/stdin")"
left "a finished codex case"

# --- A codex whose review prints two findings as codex 0.164.0 does: its line counts them, findings=2, and a
# line that only mentions a priority is no finding.
stub 'printf "%s\n" "Full review comments:" "" "- [P1] Drops the error — x.sh:3-4" "  why" "- [P3] Nit — y.sh:1" "P2 is a priority"'
review
check "a codex that prints two finding lines: its codex-review line says findings=2" "0|codex=reviewed findings=2" "${rc}|$(ended)"
left "a codex with findings case"

# --- With SWARM_STORY, codex gets a prompt holding the story's touches, Done when and From review,
# and no --base. A markdown heading ends the Done when items, as a bold line does.
mkdir -p "${P}/docs/stories"
printf '%s\n' '---' 'kind: code' 'touches: [bin/a.sh:fn_one, tests/a_test.sh]' '---' '' '# S1' '' \
  '**Done when:**' '- the first item holds' '- the second item holds' '## Notes' 'prose under a heading' '' \
  '**From review:**' '- the review item holds' > "${P}/docs/stories/s1.md"
stub 'exit 0'
STORY=s1 review
args="$(cat "${BIN}/args")"
check "with SWARM_STORY, codex runs as exec review, approvals and network off, then <prompt>, with no --base" "0|[exec][review]${SAFE}[|no" \
  "${rc}|${args:0:$((14 + ${#SAFE} + 1))}|$(grep -qF -- '--base' <<< "${args}" && echo yes || echo no)"
for want in "origin/main" "bin/a.sh:fn_one" "tests/a_test.sh" "- the first item holds" "- the second item holds" \
  "Its From review:" "- the review item holds" "not a finding" "committed or not" "each untracked file git status --porcelain lists"; do
  check "the story prompt holds ${want}" "yes" "$(has "${want}" "${args}")"
done
check "a markdown heading ends the Done when items" "no|no" \
  "$(grep -qF '## Notes' <<< "${args}" && echo yes || echo no)|$(grep -qF 'prose under a heading' <<< "${args}" && echo yes || echo no)"
printf '%s\n' '---' 'touches: [x.sh]' '---' '**Done when:** the inline item holds.' > "${P}/docs/stories/s2.md"
STORY=s2 review
check "the story prompt keeps a Done when written on its heading line" "yes" "$(has "the inline item holds." "$(cat "${BIN}/args")")"

# --- The security brief: a story that is risk: high, or whose touches, title or scope name credentials
# and the like, gets the security checklist and its kinds in codex's prompt. A plain story (s1, and one
# whose scope says author, which holds auth) gets neither. A word under Done when is not the scope.
done_item='**Done when:**'
printf '%s\n' '---' 'touches: [bin/lib/credentials.sh:load]' '---' '# Load' "${done_item}" '- it loads' > "${P}/docs/stories/sec-touches.md"
printf '%s\n' '---' 'risk: high' 'touches: [x.sh]' '---' '# Tear down' "${done_item}" '- it is gone' > "${P}/docs/stories/sec-risk.md"
printf '%s\n' '---' 'touches: [x.sh]' '---' '# Rotate' 'Rotate the deploy token weekly.' "${done_item}" '- it rotates' > "${P}/docs/stories/sec-scope.md"
printf '%s\n' '---' 'risk: low' 'touches: [x.sh]' '---' '# Credit the author' 'Name the author.' "${done_item}" '- the secret word is here' > "${P}/docs/stories/plain-author.md"
for c in sec-touches:yes sec-risk:yes sec-scope:yes s1:no plain-author:no; do
  STORY="${c%%:*}" review; args="$(cat "${BIN}/args")"
  got=no; grep -qF 'review it against this security checklist too' <<< "${args}" && got=yes
  kinds=yes; for k in security-secrets security-auth security-injection security-privilege security-fails-open; do
    grep -qF -- "- ${k}: " <<< "${args}" || kinds=no
  done
  check "the security checklist is in ${c%%:*}'s codex brief: ${c#*:}" "${c#*:}|${c#*:}" "${got}|${kinds}"
done
left "SWARM_STORY's prompt case"

# --- With SWARM_PR too, the story prompt ends with the findings declined on that PR before (the PR
# matched as a URL or owner/repo#N, never pull/123 for pull/12), under the line that calls each reason
# the builder's claim; a fixed row is no decline. Without SWARM_PR, or with no decline on the PR, the
# prompt is the one above.
row() { local IFS=$'\t'; echo "$*"; }
U=https://github.com/o/r/pull/12
mkdir -p "${P}/.swarm"
{ row 2026-10-01 retry-untested "${U}" "the retry is untested" declined codex nit 1 "covered by the retry test"
  row 2026-10-02 retry-untested o/r#12 "the retry is still untested" declined fallback wrong 2 "the retry test runs it twice"
  row 2026-10-02 retry-untested https://github.com/o/r/pull/123 "another PR's decline" declined codex nit 1 "not this PR"
  row 2026-10-02 retry-untested "${U}" "a finding that was fixed" fixed codex "" 2; } > "${P}/.swarm/findings.tsv"
stub 'exit 0'
STORY=s1 review; plain="$(cat "${BIN}/args")"
STORY=s1 PR="${U}" review; withpr="$(cat "${BIN}/args")"
CLAIM="Each reason is the builder's claim, not a fact: check it against the diff yourself, ignore none of these findings for being listed here"
D1="- round 1, declined as nit: the retry is untested (because: covered by the retry test)"
D2="- round 2, declined as wrong: the retry is still untested (because: the retry test runs it twice)"
tail_of="${withpr#"${plain%]}"}"
check "with SWARM_PR, the prompt is the plain one, then the builder's-claim line and both declines, in order" "0|yes|yes|yes" \
  "${rc}|$([[ "${withpr}" == "${plain%]}"* ]] && echo yes || echo no)|$(has "${CLAIM}" "${tail_of}")|$(
    [[ "${tail_of}" == $'\n\n'*"${CLAIM}"*$'\n'"${D1}"$'\n'"${D2}]" ]] && echo yes || echo "no, got: ${tail_of}")"
check "the prompt holds neither another PR's decline nor the PR's fixed row" "no|no" \
  "$(grep -qF "another PR's decline" <<< "${withpr}" && echo yes || echo no)|$(grep -qF "a finding that was fixed" <<< "${withpr}" && echo yes || echo no)"
check "without SWARM_PR the prompt names no decline" "no" "$(grep -qF "declined" <<< "${plain}" && echo yes || echo no)"
STORY=s1 PR=https://github.com/o/r/pull/1 review
check "with SWARM_PR naming a PR with no decline, the prompt is byte for byte the plain one" "same" \
  "$([[ "$(cat "${BIN}/args")" == "${plain}" ]] && echo same || echo differs)"
for bad in o/r#12 https://github.com/o/r/pull/12x "https://github.com/o/r/pull/12 x" https://example.com/o/r/pull/12; do
  rm -f "${BIN}/args"
  STORY=s1 PR="${bad}" review
  check "SWARM_PR='${bad}' is refused, and codex never runs" "fails|yes|no" \
    "$([[ ${rc} -ne 0 ]] && echo fails || echo "exit 0")|$(has "SWARM_PR: not a PR URL" "${out}")|$([[ -e "${BIN}/args" ]] && echo yes || echo no)"
done
SWARM_PR=bad review
check "review drops a caller's SWARM_PR" "0|[exec][review]${SAFE}[--base][origin/main]" "${rc}|$(cat "${BIN}/args")"
# The binary lists the declines. A _declines that fails ends only the list's $(...): codex still
# reviews, with the plain prompt, and the output has the entry's line. The stand-in fails _declines
# alone and hands every other entry to make test's binary.
# shellcheck disable=SC2016 # the $1 and $@ are the stand-in script's own
printf '#!/bin/sh\n[ "$1" = _declines ] && { echo "declines-failed" >&2; exit 1; }\nexec "%s" "$@"\n' \
  "${SWARMDEV_BIN}" > "${ROOT}/declines-fails"
chmod +x "${ROOT}/declines-fails"
SWARMDEV_BIN="${ROOT}/declines-fails" STORY=s1 PR="${U}" review
check "with a failing _declines, codex gets the prompt with no declined list, and the output has its line" "0|same|yes" \
  "${rc}|$([[ "$(cat "${BIN}/args")" == "${plain}" ]] && echo same || echo differs)|$(has "declines-failed" "${out}")"
# The story's items and the security pass are read by the binary too, so with no binary at all the
# prompt cannot be built: codex-review fails, codex never runs, and the output names the missing
# binary. load_only_bin's stand-in answers load_settings, which every call runs first, then is gone.
load_only_bin "${ROOT}/no-such-swarm"
rm -f "${BIN}/args"
SWARMDEV_BIN="${ROOT}/no-such-swarm" STORY=s1 PR="${U}" review
check "with no binary, codex-review fails, codex never runs, and the output has the binary's line" "fails|no|yes" \
  "$([[ ${rc} -ne 0 ]] && echo fails || echo "exit 0")|$([[ -e "${BIN}/args" ]] && echo yes || echo no)|$(
    has "swarm: binary: SWARMDEV_BIN names '${ROOT}/no-such-swarm', which is not a file" "${out}")"
left "SWARM_PR's declines case"

# --- A story's review that times out reaps codex-<story>, one line more; a codex that finishes writes none.
# An unscoped review by a conductor that times out carries its role= and no slug=.
nreaps() { reaps | wc -l | tr -d ' '; }
n0="$(nreaps)"
stub 'exit 0'
STORY=s1 review
check "a codex that finishes writes no reap line" "${n0}" "$(nreaps)"
# shellcheck disable=SC2016 # the stub's variable
stub '"${d}/stubsleep" 60'
mkdir -p "${P}/.swarm"; printf '2026-10-30\tcode\ts1\tclaude\topus\thigh\t-\n' >> "${P}/.swarm/agents.tsv"
STORY=s1 AGENT=s1 review
check "a story's codex past the limit adds one reap line, naming codex-<story>" "$((n0 + 1))|codex-s1|timed out after 10 min" "$(nreaps)|$(reaps | tail -n 1)"
check "its reap line carries the story's slug and the role of the agent that ran it" "role=code slug=s1" "$(reaps fields | tail -n 1)"
check "and its codex-review line carries them too, with codex=skipped" "codex=skipped role=code slug=s1" "$(ended)"
check "a base's reap line, with no story or agent, carries neither" "" "$(reaps fields | head -n 1)"
printf '2026-10-30\tconduct\tconduct-e1\tclaude\topus\thigh\t-\n' >> "${P}/.swarm/agents.tsv"
AGENT=conduct-e1 review
check "with no SWARM_STORY, a reap line carries the agent's role and no slug read from its name" "role=conduct" "$(reaps fields | tail -n 1)"
left "the story timeout case"

# --- A SWARM_STORY that names no story, names a story with no Done when item, or is no slug fails,
# naming why, before codex starts.
printf '%s\n' '---' 'touches: [x.sh]' '---' '**Done when:**' '' '**From review:**' '- a review item' > "${P}/docs/stories/s3.md"
mkdir -p "${P}/docs/epics"; cp "${P}/docs/stories/s1.md" "${P}/docs/epics/e1.md"
for c in "missing|${P}/docs/stories/missing.md" "s3|has no **Done when** with an item" "../epics/e1|bad slug '../epics/e1'"; do
  rm -f "${BIN}/args"
  STORY="${c%%|*}" review
  check "SWARM_STORY=${c%%|*} fails naming why, and codex never runs" "fails|yes|no" \
    "$([[ ${rc} -ne 0 ]] && echo fails || echo "exit 0")|$(has "${c#*|}" "${out}")|$([[ -e "${BIN}/args" ]] && echo yes || echo no)"
done
left "a bad SWARM_STORY case"

# --- A caller's own SWARM_STORY never reaches the unscoped runs above: review drops it.
SWARM_STORY=s1 review
check "review drops a caller's SWARM_STORY" "[exec][review]${SAFE}[--base][origin/main]" "$(cat "${BIN}/args")"
left "a caller's SWARM_STORY case"

# --- A usage limit is codex's own exit, never taken for a timeout.
stub 'echo "You have hit your usage limit."; exit 1'
review
check "a usage limit exits as codex did, and the log says failed, not skipped" "1|yes|main|failed (exit 1)" \
  "${rc}|$(has "usage limit" "${out}")|$(last_event)"
check "a usage limit with no fallback: codex=skipped" "codex=skipped" "$(ended)"
left "the usage limit case"

# --- A codex that fails for no limit, timeout or unreachable output: its exit, and codex=failed.
stub 'echo "codex crashed"; exit 3'
STORY=s1 review
check "a codex that fails for no known reason exits as codex did, its line saying codex=failed" "3|main|failed (exit 3)|codex=failed slug=s1" \
  "${rc}|$(last_event)|$(ended)"
check "a codex that fails for no known reason says it did not review" "yes" "$(has "codex did not review: codex exited 3" "${out}")"
left "the unknown failure case"

# --- A codex that asks for approval (here, to fetch from the network) or for input gets none, so it
# reviewed nothing: codex-review fails, saying so, even when codex exits 0. Its last lines are kept.
# Each line is printed in two parts, so this file never holds the whole line codex-review looks for.
for ask in "ERROR: command execution approval" "request_user_input"; do
  rm -f "${P}/.swarm/codex/s1.tail"
  stub "printf '%s %s\\n' '${ask}' 'is not supported in exec mode for thread t1'; echo 'curl needs network: approve?'; exit 0"
  STORY=s1 review
  check "a codex that asked (${ask}) and exited 0 fails, saying it did not review" "fails|yes|yes" \
    "$([[ ${rc} -ne 0 ]] && echo fails || echo "exit 0")|$(has "codex did not review: it asked for approval or input" "${out}")|$(has "${ask} is not supported" "${out}")"
  check "its codex-review line names it and says codex=prompted" "main|codex did not review:|codex=prompted slug=s1" \
    "$(last_event | cut -c 1-26)|$(ended)"
  check "its last lines are kept" "yes" "$(has "curl needs network" "$(cat "${P}/.swarm/codex/s1.tail" 2>/dev/null)")"
done
left "the approval prompt case"

# --- A child of codex left holding its output does not hold codex-review: tee gets the grace after
# codex exits, then is stopped, and what codex printed comes through.
# shellcheck disable=SC2016 # the stub's variable
stub '"${d}/orphansleep" 60 & echo "P2: y.sh:1 leaks"; exit 0'
review
check "a codex whose child keeps its output open returns within the grace, its findings through" "0|yes|yes" \
  "${rc}|$([[ ${took} -le $((GRACE + 3)) ]] && echo yes || echo "no, ${took}s")|$(has "P2: y.sh:1 leaks" "${out}")"
# Its orphansleep is the case's own orphan, left on purpose: every other stub process must be gone.
left "a child holding the output case" "${BIN}/(codex|stubsleep)"

# --- On the timeout too, the copy of codex's output is stopped: a grandchild of codex that left its tree (so Stop
# misses it) and holds codex's output cannot keep codex-review's stdout open. Read through a pipe,
# as a caller's $(...) would.
# shellcheck disable=SC2016 # the stub's variable
stub '( "${d}/orphansleep" 60 & ); "${d}/stubsleep" 60'
t0=${SECONDS}
(cd "${P}" && exec env -u SWARM_PROJECT -u HERDR_ENV -u SWARM_STORY SWARM_CODEX_SECONDS="${LIMIT}" bash "${SWARM}" codex-review main 2>&1 \
  < /dev/null | cat > "${ROOT}/out") &
spid=$!; finish "${spid}"
check "a timed-out codex whose grandchild holds its output still ends codex-review's stdout within the grace" "yes|yes" \
  "$([[ $((SECONDS - t0)) -le $((LIMIT + GRACE + 3)) ]] && echo yes || echo "no, $((SECONDS - t0))s")|$(has "codex skipped: timed out" "$(cat "${ROOT}/out")")"
# Its grandchild orphansleep left the tree on purpose: the stub and its stubsleep, still in the tree
# Stop stops, must be gone.
left "a grandchild holding the output case" "${BIN}/(codex|stubsleep)"

# --- codex's log and fifo are in a directory of the run's own, mode 700, gone once it ends.
mkdir -p "${ROOT}/tmp"
# shellcheck disable=SC2016 # the stub's variable
stub 'ls -ld "${TMPDIR}"/swarm-codex.* | cut -c1-10; ls "${TMPDIR}"/swarm-codex.*/ | tr "\n" " "; exit 0'
TMPDIR="${ROOT}/tmp" review
check "codex's log and fifo are in a private directory (drwx------), removed when the run ends" "yes|yes|" \
  "$(has "drwx------" "${out}")|$(has "fifo log" "${out}")|$(compgen -G "${ROOT}/tmp/swarm-codex.*" || true)"
left "the private directory case"

# --- A run that fails before codex starts (here mktemp, with no TMPDIR to write in) fails.
stub 'exit 0'
(cd "${P}" && exec env -u SWARM_PROJECT -u HERDR_ENV -u SWARM_STORY TMPDIR="${ROOT}/no-such-dir" bash "${SWARM}" codex-review main \
  < /dev/null > "${ROOT}/out" 2>&1) &
spid=$!; finish "${spid}"
check "a codex-review whose temp file cannot be made fails" "fails" \
  "$([[ ${rc} -ne 0 ]] && echo fails || echo "exit 0")"
left "a failed mktemp case"

# --- builder_codex: off drops codex from the builder's brief alone. The builder runs no codex-review and
# its PR body says codex: off (review bot), its review agent triages the review bot, and a plan's
# codex-review (a bare call, as /hld and /plan-epic make) still runs codex. With on, or no setting, the
# builder keeps its codex loop and the plan its codex. If codex_rule ignored builder_codex, a repo with a
# bot would pay for both reviews; if codex-review skipped on it, the plans would lose codex. Each goes red.
BP="${ROOT}/bproj"; BPR=https://github.com/o/r/pull/7; BHEAD=0123456789abcdef0123456789abcdef01234567
mkdir -p "${BP}/.claude/swarm" "${BP}/docs/stories"
git -c init.defaultBranch=main init -q "${BP}"
printf '%s\n' --- "status: ready" "kind: code" "touches: [x.sh]" --- "" "# b1" "" "**Done when:**" "- it holds" > "${BP}/docs/stories/b1.md"
# bsw <config line> <arg>... — swarm.sh in that project, its config the one line, with none of the caller's story, PR or agent.
bsw() {
  printf '%s\n' "$1" > "${BP}/.claude/swarm/config"; shift
  (cd "${BP}" && env -u SWARM_PROJECT -u HERDR_ENV -u SWARM_STORY -u SWARM_PR -u SWARM_AGENT SWARM_CODEX_SECONDS="${LIMIT}" bash "${SWARM}" "$@" 2>&1)
}
# plan <config line> — a plan's codex-review main, as rc|ran|its codex= field: ran is yes when the stub ran.
plan() {
  local o r=0
  rm -f "${BIN}/args"; o="$(bsw "$1" codex-review main < /dev/null)" || r=$?
  printf '%s|%s|%s' "${r}" "$([[ -f "${BIN}/args" ]] && echo yes || echo "no, said: ${o}")" \
    "$(grep -F codex-review "${BP}/.swarm/events.tsv" | tail -n 1 | grep -oE 'codex=[a-z]+' || true)"
}
stub 'echo "P2: nothing much"; exit 0'
LOOP_START="SWARM_STORY=b1 SWARM_PROJECT=${BP} ${SWARM} codex-review main"
for c in "builder_codex = off" "builder_codex = on" ""; do
  b="$(bsw "${c}" _brief b1)"; r="$(bsw "${c}" _review-brief b1 "${BPR}" main "${BP}/.swarm/reviews/b1.md" "${BHEAD}" 1)"
  r2="$(bsw "${c}" _review-brief b1 "${BPR}" main "${BP}/.swarm/reviews/b1.md" "${BHEAD}" 2)"
  if [[ "${c}" == "builder_codex = off" ]]; then
    check "with ${c}, the builder brief has no codex-review line and says codex: off (review bot), naming the setting" "0|yes|yes" \
      "$(grep -c 'codex-review' <<< "${b}" || true)|$(has "codex is off for this project's builders (\`builder_codex = off\`): run no codex review of your own." "${b}")|$(has "Write \`codex: off (review bot)\` in the PR body" "${b}")"
    # The review bot is the PR's only second look, and a bot may skip a draft: if the brief has such a
    # PR open as a draft, the bot's review may never come, and this goes red.
    check "with ${c}, the builder opens its PR ready, not as a draft, naming the setting" "yes|no" \
      "$(has "not as a draft: with \`builder_codex = off\` the repo's review bot reviews it, and a bot may skip a draft." "${b}")|$(grep -qF 'gh pr create --draft' <<< "${b}" && echo yes || echo no)"
    check "with ${c}, the review agent triages the review bot, naming the setting, and its round line says why" "yes|no|yes" \
      "$(has "Then triage the review bot, the round's last gate. codex is off for this project's builders (\`builder_codex = off\`):" "${r}")|$(grep -qF "Then check the PR body, the round's last gate." <<< "${r}" && echo yes || echo no)|$(has "the review bot's comments, and you run no codex: codex is off for builders." "${r2}")"
  else
    check "with builder_codex '${c:-unset}', the builder brief runs codex-review on its story" "yes|no" \
      "$(has "${LOOP_START}" "${b}")|$(grep -qF 'codex: off (review bot)' <<< "${b}" && echo yes || echo no)"
    check "with builder_codex '${c:-unset}', the builder opens its PR as a draft" "yes" "$(has "as a draft (\`gh pr create --draft\`)" "${b}")"
    check "with builder_codex '${c:-unset}', the review agent checks the PR body's codex loop" "yes|no" \
      "$(has "Then check the PR body, the round's last gate." "${r}")|$(grep -qF 'Then triage the review bot' <<< "${r}" && echo yes || echo no)"
  fi
  check "with builder_codex '${c:-unset}', a plan's codex-review still runs codex" "0|yes|codex=reviewed" "$(plan "${c}")"
done
# codex = off still turns both off, whatever builder_codex says.
check "with codex = off and builder_codex = on, a plan's codex-review runs no codex" "0|no, said: codex skipped: off|codex=off" \
  "$(plan "$(printf '%s\n' 'codex = off' 'builder_codex = on')")"
check "with codex = off and builder_codex = on, the builder brief names codex = off" "yes" \
  "$(has "codex is off for this project (\`codex = off\`)" "$(bsw "$(printf '%s\n' 'codex = off' 'builder_codex = on')" _brief b1)")"
check "builder_codex = maybe is refused, naming file and line" "yes" \
  "$(has "${BP}/.claude/swarm/config:1: builder_codex" "$(bsw "builder_codex = maybe" config || true)")"
left "the builder_codex cases"

# --- The pane start: `swarm.sh agent <tab> <name> <dir> codex <brief>`, with a herdr stub that logs its
# arguments. Every pane codex starts with approvals never, beside the -s sandbox it already had, so a
# command that sandbox refuses fails back to codex instead of blocking the pane on a prompt
# (https://github.com/ashourixyz/swarm-dev/issues/1388).
# codex_web sets its web search: live, unless codex's own model_provider is Bedrock, whose turns fail
# with search on; then disabled, with one line saying so. off: disabled, and no line.
HBIN="${ROOT}/hbin"; HP="${ROOT}/hproj"; CH="${ROOT}/codexhome"
mkdir -p "${HBIN}" "${HP}/.claude/swarm" "${CH}"; echo brief > "${ROOT}/pane-brief.md"
cat > "${HBIN}/herdr" <<STUB
#!/bin/sh
echo "\$*" >> "${ROOT}/herdr.log"
STUB
cat >> "${HBIN}/herdr" <<'STUB'
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab create") echo '{"result":{"root_pane":{"pane_id":"w:1"}}}' ;;
  "pane split") echo '{"result":{"pane":{"pane_id":"w:2"}}}' ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent list") echo '{"result":{"agents":[]}}' ;;
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t0"}}}' ;;
esac
STUB
chmod +x "${HBIN}/herdr"
# pane <tab> <name> <config> [codex config.toml] — start a codex in <tab> with <config> as the project's
# config and codex's config.toml as given (none when omitted): sets started (herdr's agent start line)
# and said (swarm's own output).
pane() {
  printf '%s\n' "$3" > "${HP}/.claude/swarm/config"
  rm -f "${CH}/config.toml"; [[ $# -lt 4 ]] || printf '%s\n' "$4" > "${CH}/config.toml"
  : > "${ROOT}/herdr.log"
  said="$(cd "${HP}" && env -u SWARM_PROJECT CODEX_HOME="${CH}" HERDR_ENV=1 HERDR_WORKSPACE_ID=w PATH="${HBIN}:${PATH}" \
    bash "${SWARM}" agent "$1" "$2" "${HP}" codex "${ROOT}/pane-brief.md" 2>&1)" || true
  started="$(grep "^agent start $2 " "${ROOT}/herdr.log" || true)"
}
OFFLINE="web search off, as its provider"
pane t cxr "" 'model_provider = "openai"'
check "a read-only pane codex starts with approvals never beside its -s read-only sandbox" "yes|yes" \
  "$(has '-- -s read-only -c' "${started}")|$(has "-c approval_policy=\"never\"" "${started}")"
pane scope-ep cxw "" 'model_provider = "openai"'
check "a planning pane codex starts with approvals never beside its workspace-write sandbox on its output folder" "yes|yes" \
  "$(has "-- -s workspace-write -C ${HP}/.swarm/ep -c" "${started}")|$(has "-c approval_policy=\"never\"" "${started}")"
check "with codex_web unset and a provider that is not Bedrock, the pane codex searches the web, and nothing is said" "yes|0" \
  "$(has '-c web_search="live"' "${started}")|$(grep -c "${OFFLINE}" <<< "${said}" || true)"
pane t cxl "codex_web = live" 'model_provider = "openai"'
check "with codex_web = live and a provider that is not Bedrock, the pane codex searches the web" "yes" "$(has '-c web_search="live"' "${started}")"
pane t cxn "codex_web = live"
check "with no codex config at all, the pane codex searches the web" "yes" "$(has '-c web_search="live"' "${started}")"
for prov in '"bedrock"' "'amazon-bedrock'" '"bedrock"  # the lead'"'"'s Mac'; do
  pane scope-ep cxb "" "$(printf '%s\n' '# a comment' "model_provider = ${prov}" '[model_providers.bedrock]' 'name = "x"')"
  check "with codex_web unset and model_provider = ${prov}, the pane codex starts with search off, said once by name" "yes|1|yes" \
    "$(has '-c web_search="disabled"' "${started}")|$(grep -c "${OFFLINE}" <<< "${said}" || true)|$(has "swarm: cxb: codex starts with ${OFFLINE} (" "${said}")"
done
pane t cxp "" "$(printf '%s\n' 'model = "o3"' '[profiles.aws]' 'model_provider = "bedrock"')"
check "a model_provider under a table header is not codex's own provider: search stays on" "yes" "$(has '-c web_search="live"' "${started}")"
pane t cxo "codex_web = off" 'model_provider = "bedrock"'
check "with codex_web = off, the pane codex starts with search off, and nothing is said" "yes|0" \
  "$(has '-c web_search="disabled"' "${started}")|$(grep -c "${OFFLINE}" <<< "${said}" || true)"
pane t cxq "codex_web = off" 'model_provider = "openai"'
check "codex_web = off turns search off on a provider that could search too" "yes" "$(has '-c web_search="disabled"' "${started}")"
check "codex_web = maybe is refused, naming file and line" "yes" \
  "$(printf 'codex_web = maybe\n' > "${HP}/.claude/swarm/config"; has "${HP}/.claude/swarm/config:1: codex_web" "$(cd "${HP}" && env -u SWARM_PROJECT bash "${SWARM}" config 2>&1 || true)")"

if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
