#!/usr/bin/env bash
# wait_lead_lines_test.sh — wait_lead_test.sh's cases on a merge, which the next poll reads at once, a line
# that says an agent is missing, read against herdr once more before it prints, the usage: line, the
# plan-stalled: line, the unpushed: line, and /swarm's wait arm.
# gh, herdr and ps are stubs on PATH (wait_lead_fixture.sh).
# shellcheck disable=SC2034,SC2153,SC2154 # wait_lead_fixture.sh runs SWARM, uses lpid and tpid, and sets fails and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
lpid=""; tpid=""
trap 'stop; fix_stop; [[ -z "${tpid}" ]] || kill "${tpid}" 2>/dev/null; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=wait_lead_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/wait_lead_fixture.sh"
# --- a merge reads at once (#755). A merge line new in events.tsv runs the heads pass on the next poll, however
# long until the next one is due, and a story whose every PR merged since its build last started names no line,
# whatever the line, while its file waits for reconcile. ev <command> <target> [outcome] appends an events.tsv
# line now; prs_calls counts the heads pass's reads of the open PRs; unseen <slug> is true when the queue the
# last poll saved names no line for <slug>.
ev() { printf '%s\t%s\t%s\t-\t%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1" "$2" "${3:-ok}" >> "${P}/.swarm/events.tsv"; }
prs_calls() { grep -c '^pr list ' "${ROOT}/gh.log" 2>/dev/null || true; }
unseen() { ! awk -v s="$1" '{ sub(/^[^:]*: /, ""); sub(/[, ].*/, "") } $0 == s { f = 1 } END { exit !f }' "${P}/.swarm/lead/seen"; }
fresh "merge = agent"
git -C "${P}" remote add origin https://github.com/o/r.git
item wlm-c "kind: code" "status: review" "prs: ${URL}"
CLINE="conflict: wlm-c ${URL}, exit: tell its builder to merge the base in"
printf '[{"url":"%s","headRefName":"story/wlm-c","headRefOid":"%s","mergeable":"CONFLICTING","createdAt":"2026-10-01T00:00:00Z","statusCheckRollup":[]}]\n' \
  "${URL}" "${H}" > "${FX}/prs.json"
# An earlier heads pass read the conflict half an hour ago, so this run's first pass prints its line.
mkdir -p "${P}/.swarm/lead"; t=$(( $(date +%s) - 1800 )); echo "wlm-c ${H} ${t} ${t}" > "${P}/.swarm/lead/pr-heads"
lead 0
check "a story PR that conflicts with its base prints its conflict: line" test "$(out)|$(rc)" == "${CLINE}|0"
again; start SWARM_LEAD_HEADS_EVERY=300 900000   # long: stop ends it, and a loaded runner polls slowly
n=$(prs_calls); g=$(grep -c '' "${ROOT}/gh.log")
s="$(seen_id)"; must "a poll ended" first_read "${s}"; s="$(seen_id)"; must "a poll ended" first_read "${s}"
check "with no merge event, the polls after the heads pass make no gh call" test "$(grep -c '' "${ROOT}/gh.log")" == "${g}"
# GitHub lists the PR no more: it merged.
echo '[]' > "${FX}/prs.json"; ev merge "${URL}"
s="$(seen_id)"; must "a poll ended" first_read "${s}"; s="$(seen_id)"; must "a poll ended" first_read "${s}"
check "a merge <PR URL> ok event runs one heads pass on the next poll, not 300 s later" test "$(prs_calls)" == "$((n + 1))"
check "and the queue drops the PR's conflict: line" unseen wlm-c
check "a line that goes wakes no one" test ! -e "${ROOT}/rc"
stop
git -C "${P}" remote remove origin; rm -f "${FX}/prs.json"

# The #755 case: a story in review under merge = agent, its review passed, its builder and review panes gone.
U2=https://github.com/wlm-owner/wlm-repo/pull/51; U3=https://github.com/wlm-owner/wlm-repo/pull/52
fresh "merge = agent"
item wlm-r "kind: code" "status: review" "prs: ${U2}"
mkdir -p "${ROOT}/proj-wt/wlm-r" "${P}/.swarm/reviews"
printf '2026-10-01\tcode\twlm-r\tclaude\tsonnet\thigh\ts-wlm-r\n' > "${P}/.swarm/agents.tsv"
printf 'head: %s\n\n## Findings\n\nNone.\n' "${H}" > "${P}/.swarm/reviews/wlm-r.md"
ev story wlm-r; ev review-agent wlm-r; ev close review-wlm-r
RLINE="no-agent: wlm-r, exit: swarm.sh merge --head ${H} ${U2}"
lead 0
check "with no merge event, a merged story's no-agent: line still prints" test "$(out)|$(rc)" == "${RLINE}|0"
# Exact slug match: a merge of another slug that starts or contains this one is not this story's.
ev merge wlm; ev merge wlm-r-2; rm -f "${P}/.swarm/lead/seen"; again; lead 0
check "a merge of a slug that only shares a prefix hides nothing" test "$(out)|$(rc)" == "${RLINE}|0"
ev merge wlm-r; rm -f "${P}/.swarm/lead/seen"; again; lead 0
check "with a merge <slug> ok event, it prints no no-agent: line" test "$(out)|$(rc)" == "|1"
check "and the queue it saves names no line for the story" unseen wlm-r
ev story wlm-r; ev close wlm-r; rm -f "${P}/.swarm/lead/seen"; again; lead 0
check "a build started after the merge brings the line back" test "$(out)|$(rc)" == "${RLINE}|0"
ev merge wlm-r "merged elsewhere"; rm -f "${P}/.swarm/lead/seen"; again; lead 0
check "a merge <slug> merged elsewhere event drops it as ok does" test "$(out)|$(rc)" == "|1"

# Two PRs: one merged, one still open. The open one keeps the story's line, until it merges too. swarm.sh merge
# logs a story PR's merge under the slug, which does not say which PR merged; a URL names the PR.
item wlm-p "kind: code" "status: review" "prs: [${U2},${U3}]"; rm -f "${B}/wlm-r.md"
mkdir -p "${ROOT}/proj-wt/wlm-p"; printf '2026-10-01\tcode\twlm-p\tclaude\tsonnet\thigh\ts-wlm-p\n' >> "${P}/.swarm/agents.tsv"
ev story wlm-p; ev review-agent wlm-p; ev close review-wlm-p; ev merge wlm-p
PLINE="no-agent: wlm-p, exit: swarm.sh review-agent wlm-p ${U2}, then swarm.sh review-agent wlm-p ${U3}"
rm -f "${P}/.swarm/lead/seen"; again; lead 0
check "one PR of two merged, logged under the slug: the story keeps its line for the open one" test "$(out)|$(rc)" == "${PLINE}|0"
ev merge "${U2}"; rm -f "${P}/.swarm/lead/seen"; again; lead 0
check "one PR of two merged, logged under its URL: the story keeps its line too" test "$(out)|$(rc)" == "${PLINE}|0"
ev merge "${U3}" "merged elsewhere"; rm -f "${P}/.swarm/lead/seen"; again; lead 0
check "the other merged elsewhere, under its URL: the story names no line" test "$(out)|$(rc)" == "|1"
rm -rf "${ROOT}/proj-wt" "${P}/.swarm/reviews" "${P}/.swarm/agents.tsv"

# A merge the user made on GitHub, with no event: the heads pass reads the PR as MERGED.
fresh "merge = human"; item wlm-h "kind: code" "status: review" "prs: ${URL}"
mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"
lead 0
check "a story in review with a green head prints its merge: line" test "$(out)|$(rc)" == "merge: wlm-h ${URL}|0"
echo "${H} MERGED" > "${FX}/head.7"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"; again; lead 0
check "a PR the heads pass reads as MERGED, with no merge event, drops it" test "$(out)|$(rc)" == "|1"
check "and the queue it saves names no line for the story" unseen wlm-h
rm -f "${FX}/head.7"


# --- a line that says an agent is missing is read against herdr once more before it prints (line_holds).
# Each producer reads the poll's first list, and the agent can start after it: a builder working while
# idle: said it had no build, a review agent reviewing while no-review: said it was gone. Each kind gets
# a second list that shows its agent, then a later poll whose two lists both lack it; then two lists that
# both lack it from the start; then a second read that fails. lists counts herdr's agent lists in the
# run's log.
lists() { grep -c '^agent list$' "${ROOT}/herdr.log" 2>/dev/null || true; }
# firstlist — herdr's list shows conduct-e alone, with no second list queued.
firstlist() { rm -f "${FX}/agents.then"; live; }
# relist <name>... — the poll's first list shows conduct-e alone, its second also each <name> (live).
relist() { live "$@"; mv "${FX}/agents" "${FX}/agents.then"; firstagents; }
# firstagents — herdr's next list shows conduct-e alone, leaving the panes .swarm/state records.
firstagents() { echo '{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}]}}' > "${FX}/agents"; }
# recheck_case <kind> — a fresh board whose poll makes one line of <kind> (RC_LINE), with a seen file that
# holds h, so the line prints whatever its kind: review (no-review: wl-granted), agent (no-agent:
# wl-quiet), idle (idle: wl-idle is ready with no build).
recheck_case() {
  case "$1" in
    review) fresh "merge = human"; granted "[merge]"
            RC_LINE="no-review: wl-granted ${GURL}, exit: swarm.sh review-agent wl-granted ${GURL}, or the fallback reviewer" ;;
    agent) fresh
           item wl-quiet "kind: code" "status: ready" "touches: [c.sh]"
           mkdir -p "${ROOT}/proj-wt/wl-quiet"; printf '2026-10-01\tcode\twl-quiet\tclaude\tsonnet\thigh\ts-wl-quiet\n' > "${P}/.swarm/agents.tsv"
           printf '%s\tstory\twl-quiet\t-\tok\n%s\tclose\twl-quiet\t-\tok\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >> "${P}/.swarm/events.tsv"
           RC_LINE="no-agent: wl-quiet, exit: swarm.sh restart wl-quiet, or swarm.sh hold wl-quiet <reason>" ;;
    idle) fresh
          item wl-idle "kind: code" "status: ready" "touches: [wl-idle.sh]"; touch -t 202001010000 "${B}/wl-idle.md"
          RC_LINE="idle: wl-idle is ready with no build, exit: swarm.sh story --strict wl-idle" ;;
  esac
  mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"
}
# recheck_end — remove what recheck_case made beyond fresh's board.
recheck_end() { rm -rf "${P}/docs/epics" "${P}/docs/hld" "${P}/.swarm/reviews" "${P}/.swarm/briefs" "${ROOT}/proj-wt" "${P}/.swarm/agents.tsv"; }
# saved — true when the seen file the poll wrote holds RC_LINE.
saved() { grep -qxF "${RC_LINE}" "${P}/.swarm/lead/seen"; }
# kind | the agent the second read lists | what that agent is to the line
for rc in "review review-wl-granted its-review-agent" "agent wl-quiet its-builder" "agent review-wl-quiet its-review-agent-alone" "idle wl-idle its-builder"; do
  read -r kind who what <<< "${rc}"
  recheck_case "${kind}"; relist "${who}"; lead 0
  check "${kind}: a second list that shows ${what} (${who}) prints no line" test "$(out)|$(rc)" == "|1"
  check "${kind}: and seen does not hold the line" test "$(saved && echo held || echo not)" == not
  check "${kind}: herdr's list is read twice on that poll" test "$(lists)" == 2
  firstagents; again; lead 0
  check "${kind}: a later poll whose two lists both lack ${who} prints the line then" test "$(out)|$(rc)" == "${RC_LINE}|0"
  recheck_end
done
for kind in review agent idle; do
  recheck_case "${kind}"; firstlist; lead 0
  check "${kind}: with both lists lacking the agent, the line prints as before" test "$(out)|$(rc)" == "${RC_LINE}|0"
  check "${kind}: and is saved as seen" saved
  recheck_case "${kind}"; firstagents; echo FAIL > "${FX}/agents.then"; lead 0
  check "${kind}: with a second read that fails, the line prints" test "$(out)|$(rc)" == "${RC_LINE}|0"
  check "${kind}: herdr's list was asked twice there" test "$(lists)" == 2
  recheck_end
done
# A no-review: line for a review agent this poll started again (no_agent_lines' restart) stays, though the
# second list shows the agent it started: wl-rs, ready, its builder listed, its review's try 1 ran nothing,
# its brief naming its PR. It has no **Done when**, so the review-agent the poll starts stops before any
# herdr call; restarted waits for that command to end.
fresh; mkdir -p "${P}/.swarm/briefs"
item wl-rs "kind: code" "status: ready" "touches: [wl-rs.sh]"
printf 'Review %s, the PR of story wl-rs, at its head x, in this worktree.\n' "$(rurl wl-rs)" > "${P}/.swarm/briefs/review-wl-rs.md"
printf '2026-10-29T00:00:00Z\tstory\twl-rs\t-\tok\n' >> "${P}/.swarm/events.tsv"
printf '2026-10-29T00:01:00Z\t%s\twl-rs\t-\t%s\n' review-agent:try "$(began 1)" review-agent "$(ran wl-rs 1)" >> "${P}/.swarm/events.tsv"
live wl-rs; cp "${FX}/agents" "${FX}/agents.first"; live wl-rs review-wl-rs; mv "${FX}/agents" "${FX}/agents.then"; mv "${FX}/agents.first" "${FX}/agents"
mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"
lead 0; restarted wl-rs > /dev/null || true
check "restart: a second list that shows the review agent the poll started keeps its (started 2 of 3) line" \
  test "$(out)|$(rc)" == "$(again_at wl-rs 2)|0"
recheck_end
firstlist

# --- usage_warn_percent: one usage: line the first time the usage estimate (usage_estimate_test.sh) reaches
# it in a usage week, from fixture session logs under a stand-in CLAUDE_PROJECTS_DIR. A reading taken a
# minute ago, with the reset three days off, puts the estimate at the reading: 30% of the week, 20% of Fable's.
UC="${ROOT}/usage-projects"
# uturn <seconds ago> <message id> <model> [monday] — a turn of 1M input tokens, that long ago; with monday, no
# earlier than this Monday 00:00 UTC, where an uncalibrated week starts, so a run just after it keeps the turn.
uturn() {
  python3 -c 'import datetime, sys; n = datetime.datetime.now(datetime.timezone.utc); t = n - datetime.timedelta(seconds=int(sys.argv[1]))
m = (n - datetime.timedelta(days=n.weekday())).replace(hour=0, minute=0, second=0, microsecond=0)
t = max(t, m) if sys.argv[4:] else t
print("{\"timestamp\":\"%s\",\"message\":{\"id\":\"%s\",\"model\":\"%s\",\"usage\":{\"input_tokens\":1000000}}}" % (t.strftime("%Y-%m-%dT%H:%M:%S.000Z"), sys.argv[2], sys.argv[3]))' "$@"
}
usage_fixture() {
  rm -rf "${UC}"; mkdir -p "${UC}/-proj"
  { uturn 120 o1 claude-opus-5-5; uturn 110 f1 claude-fable-5-2; } > "${UC}/-proj/s.jsonl"
  python3 -c 'import datetime; n = datetime.datetime.now(datetime.timezone.utc); f = "%Y-%m-%dT%H:%M:%SZ"
print((n - datetime.timedelta(seconds=60)).strftime(f), (n + datetime.timedelta(days=3)).strftime(f), 30, 20)' > "${P}/.swarm/usage-reading"
}
ulead() { lead CLAUDE_PROJECTS_DIR="${UC}" SWARM_USAGE_EVERY=0 0; }
fresh "usage_warn_percent = 25"; usage_fixture
mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"
ulead
at="$(python3 -c 'import sys; print(sys.argv[1][:16] + "+00:00")' "$(cut -d' ' -f1 "${P}/.swarm/usage-reading")")"
# The week's start, which the line names: the reset, less a week.
wk="$(python3 -c 'import datetime, sys; print((datetime.datetime.fromisoformat(sys.argv[1].replace("Z", "+00:00")) - datetime.timedelta(days=7)).date())' "$(cut -d' ' -f2 "${P}/.swarm/usage-reading")")"
check "usage: past usage_warn_percent, one usage: line prints" test "$(out)|$(rc)" == \
  "usage: estimate 30% of the week from ${wk} and 20% of Fable's own limit, at or past usage_warn_percent 25 (calibrated ${at}; /usage is the truth), exit: check /usage, as nothing stops on this|0"
# More usage since: a line that is new to the queue, which a run without the week's record would print.
uturn 30 o2 claude-opus-5-5 >> "${UC}/-proj/s.jsonl"
again; ulead
check "usage: a second poll in the same week prints none, though the estimate grew" test "$(out)|$(rc)" == "|1"
fresh; usage_fixture
mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"
ulead
check "usage: with usage_warn_percent unset, no line prints" test "$(out)|$(rc)" == "|1"
check "usage: and the session logs are never read" test ! -e "${P}/.swarm/lead/usage-at"
# A line printed uncalibrated holds for the week once a reading is added, though the reading moves the week's
# start from Monday 00:00 UTC to its reset less a week: 1M tokens on Opus and on Fable are 0.7% of the guessed
# week and 1.25% of Fable's guessed limit, past 1; with the reading they are 30% and 20%.
fresh "usage_warn_percent = 1"; rm -rf "${UC}" "${P}/.swarm/usage-reading"; mkdir -p "${UC}/-proj"
{ uturn 120 o1 claude-opus-5-5 monday; uturn 110 f1 claude-fable-5-2 monday; } > "${UC}/-proj/s.jsonl"
mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"
ulead
mon="$(python3 -c 'import datetime; n = datetime.datetime.now(datetime.timezone.utc); print((n - datetime.timedelta(days=n.weekday())).date())')"
check "usage: uncalibrated, one usage: line prints" test "$(out)|$(rc)" == \
  "usage: estimate 1% of the week from ${mon} and 1% of Fable's own limit, at or past usage_warn_percent 1 (uncalibrated, so it counts Fable low; /usage is the truth), exit: check /usage, as nothing stops on this|0"
python3 -c 'import datetime; n = datetime.datetime.now(datetime.timezone.utc); f = "%Y-%m-%dT%H:%M:%SZ"
print((n - datetime.timedelta(seconds=60)).strftime(f), (n + datetime.timedelta(days=3)).strftime(f), 30, 20)' > "${P}/.swarm/usage-reading"
again; ulead
check "usage: a reading added later that week, moving its start, prints no second line" test "$(out)|$(rc)" == "|1"
# Once the week has turned (the line printed eight days ago), the next line prints.
fresh "usage_warn_percent = 25"; usage_fixture
mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"
echo $(( $(date +%s) - 8 * 86400 )) > "${P}/.swarm/lead/usage-warned"
ulead
check "usage: a line printed in an earlier week does not hold this week's" test "$(rc)|$(head -c 25 "${ROOT}/out")" == "0|usage: estimate 30% of th"
# usage-warned holds the estimate's time unrounded (a float), so the check is python's.
check "usage: and the week's print is recorded as now" test "$(python3 -c 'import sys, time; print(int(0 <= time.time() - float(sys.argv[1]) < 120))' "$(cat "${P}/.swarm/lead/usage-warned")")" == 1
rm -rf "${UC}" "${P}/.swarm/usage-reading"

# --- plan-stalled: a plan agent herdr shows working whose start mark, output and .partial have not changed for
# PLAN_STALL_MINUTES (60) gets one line, naming its epic, its name and its pane. Epic pl's plan has one agent,
# survey-pl in pane w:p1, working; its epic file is 3 hours old and its start mark 2 hours old.
# ago <minutes> <file>... — set each file's mtime <minutes> back.
ago() { perl -e 'my $t = time - 60 * shift; utime $t, $t, @ARGV' "$@"; }
# stall [partial age in minutes] — that plan, with survey's .partial that old, or no .partial at all.
stall() {
  fresh; rm -rf "${P}/.swarm/pl" "${P}/docs/epics"; mkdir -p "${P}/docs/epics" "${P}/.swarm/pl/started" "${P}/.swarm/lead"
  printf -- '---\nstatus: active\n---\n\n# pl\n' > "${P}/docs/epics/pl.md"; ago 180 "${P}/docs/epics/pl.md"
  echo 'w:p1 survey-pl' > "${P}/.swarm/state/scope-pl"
  touch "${P}/.swarm/pl/started/survey-pl"; ago 120 "${P}/.swarm/pl/started/survey-pl"
  if [[ -n "${1:-}" ]]; then echo '{"summary":"s"}' > "${P}/.swarm/pl/survey.json.partial"; ago "$1" "${P}/.swarm/pl/survey.json.partial"; fi
  echo '{"result":{"agents":[{"name":"survey-pl","agent_status":"working","pane_id":"w:p1"}]}}' > "${FX}/agents"
  echo "held: h (paused)" > "${P}/.swarm/lead/seen"
}
STALLED='plan-stalled: pl survey (output unchanged 60 min, working), exit: herdr pane close w:p1, then /swarm-dev:plan-epic pl (it starts that agent again from its .partial)'
stall 61; lead 0
check "plan-stalled: a working plan agent whose .partial is 61 minutes old gets one plan-stalled: line" test "$(out)|$(rc)" == "${STALLED}|0"
# Time passes with nothing written: every file a few minutes older. The line reads the same, so it is not new.
ago 125 "${P}/.swarm/pl/started/survey-pl"; ago 66 "${P}/.swarm/pl/survey.json.partial"
again; lead 0
check "plan-stalled: the next poll, with nothing written since, prints no second line" test "$(out)|$(rc)" == "|1"
stall 30; lead 0
check "plan-stalled: a working plan agent whose .partial is 30 minutes old gets no line" test "$(out)|$(rc)" == "|1"
stall; lead 0
check "plan-stalled: a working plan agent with no output and no .partial, marked 2 hours ago, gets the line" test "$(out)|$(rc)" == "${STALLED}|0"
rm -rf "${P}/.swarm/pl" "${P}/docs/epics" "${P}/.swarm/state/scope-pl" "${FX}/agents"

# --- unpushed: a live builder whose last codex round was clean (findings=0) queue_minutes (30) or more ago, and
# whose worktree holds work origin lacks, with origin/story/<slug> not moved since that round. Story wlu is
# ready, its builder listed, its worktree on story/wlu one commit past main, and origin a bare repo beside the
# project that has main alone. ucodex <when> <findings> logs one codex-review line for wlu.
UG=(git -c user.name=t -c user.email=t@t -c commit.gpgsign=false)
UWT="${ROOT}/proj-wt/wlu"
ULINE="unpushed: wlu (codex clean 30 min ago, nothing pushed), exit: swarm.sh wait --idle wlu && swarm.sh tell wlu nudge <file>, in the background"
ucodex() { printf '%s\tcodex-review\tmain\tw:1\tok ~~ slug=wlu role=code codex=reviewed findings=%s\n' "$1" "$2" >> "${P}/.swarm/events.tsv"; }
# ucase <when> <findings> — a fresh board with that one codex line, and a seen file that holds h, so the poll prints.
ucase() {
  fresh; item wlu "kind: code" "status: ready" "touches: [u.sh]"; live wlu; ucodex "$1" "$2"
  mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"
}
"${UG[@]}" init -q --bare "${ROOT}/uorigin.git"
"${UG[@]}" -C "${P}" commit -q --allow-empty -m base
git -C "${P}" remote add origin "${ROOT}/uorigin.git"; "${UG[@]}" -C "${P}" push -q origin HEAD:main
"${UG[@]}" -C "${P}" worktree add -q -b story/wlu "${UWT}"; "${UG[@]}" -C "${UWT}" commit -q --allow-empty -m work
ucase 2026-10-01T00:00:00Z 0; lead 0
check "unpushed: a clean codex round 30+ min ago with a commit nothing pushed gets the line" test "$(out)|$(rc)" == "${ULINE}|0"
again; lead 0
check "unpushed: the next poll, with nothing changed, prints no second line" test "$(out)|$(rc)" == "|1"
ucase 2026-10-01T00:00:00Z 2; lead 0
check "unpushed: a last codex round with findings gets no line" test "$(out)|$(rc)" == "|1"
ucase "$(date -u +%Y-%m-%dT%H:%M:%SZ)" 0; lead 0
check "unpushed: a clean round less than queue_minutes ago gets no line" test "$(out)|$(rc)" == "|1"
ucase 2026-10-01T00:00:00Z 0; live; lead 0
check "unpushed: a builder herdr does not list gets no line" test "$(out)|$(rc)" == "|1"
# Pushed: nothing left that origin lacks.
"${UG[@]}" -C "${UWT}" push -q origin story/wlu
ucase 2026-10-01T00:00:00Z 0; lead 0
check "unpushed: a builder that pushed its work gets no line" test "$(out)|$(rc)" == "|1"
# A change since that push, the push newer than the clean round: work the round did not see, so not this line's.
echo x > "${UWT}/u.sh"
ucase 2026-10-01T00:00:00Z 0; lead 0
check "unpushed: a change after a push made since the clean round gets no line" test "$(out)|$(rc)" == "|1"
# The push older than the clean round (a round after review fixes), the change still uncommitted: the line.
rm -f "${UWT}/u.sh"; "${UG[@]}" -C "${UWT}" commit -q --allow-empty -m fix
GIT_COMMITTER_DATE="2026-09-01T00:00:00Z" "${UG[@]}" -C "${UWT}" push -q origin story/wlu
"${UG[@]}" -C "${UWT}" commit -q --allow-empty -m fix2
ucase 2026-10-01T00:00:00Z 0; lead 0
check "unpushed: a commit after a push older than the clean round gets the line" test "$(out)|$(rc)" == "${ULINE}|0"
# That commit pushed too, the push still dated before the round: nothing is left that origin lacks.
GIT_COMMITTER_DATE="2026-09-02T00:00:00Z" "${UG[@]}" -C "${UWT}" push -q origin story/wlu
ucase 2026-10-01T00:00:00Z 0; lead 0
check "unpushed: with every commit pushed and no change, a push older than the round gives no line" test "$(out)|$(rc)" == "|1"
# A new file alone, in a repo set to hide untracked files from git status: still work origin lacks.
git -C "${P}" config status.showUntrackedFiles no; echo x > "${UWT}/new.sh"
ucase 2026-10-01T00:00:00Z 0; lead 0
check "unpushed: a new file alone, with status.showUntrackedFiles = no, gets the line" test "$(out)|$(rc)" == "${ULINE}|0"
git -C "${P}" config --unset status.showUntrackedFiles; rm -f "${UWT}/new.sh"
# A fetch refspec that maps main alone, as a single-branch clone's: a push moves no origin/story/wlu, so
# nothing says whether the commit below was pushed, and no line prints.
"${UG[@]}" -C "${UWT}" commit -q --allow-empty -m fix3
git -C "${P}" config remote.origin.fetch '+refs/heads/main:refs/remotes/origin/main'
ucase 2026-10-01T00:00:00Z 0; lead 0
check "unpushed: an origin whose fetch refspec does not map story/wlu gives no line" test "$(out)|$(rc)" == "|1"
# A story-scoped wildcard beside main's own mapping does map it, and the commit gets the line.
git -C "${P}" config --add remote.origin.fetch '+refs/heads/story/*:refs/remotes/origin/story/*'
ucase 2026-10-01T00:00:00Z 0; lead 0
check "unpushed: a refspec story/* beside main's maps story/wlu, so that commit gets the line" test "$(out)|$(rc)" == "${ULINE}|0"
# An exclusion of story/wlu leaves no mapping, whatever maps it.
git -C "${P}" config --add remote.origin.fetch '^refs/heads/story/wlu'
ucase 2026-10-01T00:00:00Z 0; lead 0
check "unpushed: a ^refs/heads/story/wlu refspec gives no line" test "$(out)|$(rc)" == "|1"
git -C "${P}" config --unset-all remote.origin.fetch; git -C "${P}" config remote.origin.fetch '+refs/heads/*:refs/remotes/origin/*'
# A slug that starts with a digit: its builder runs as agent_name's s0wlu, and the line still names the slug.
"${UG[@]}" -C "${P}" worktree add -q -b story/0wlu "${ROOT}/proj-wt/0wlu" origin/main; "${UG[@]}" -C "${ROOT}/proj-wt/0wlu" commit -q --allow-empty -m work
fresh; item 0wlu "kind: code" "status: ready" "touches: [u.sh]"; live s0wlu
printf '2026-10-01T00:00:00Z\tcodex-review\tmain\tw:1\tok ~~ slug=0wlu role=code codex=reviewed findings=0\n' >> "${P}/.swarm/events.tsv"
mkdir -p "${P}/.swarm/lead"; echo "held: h (paused)" > "${P}/.swarm/lead/seen"; lead 0
check "unpushed: a builder listed under agent_name's form of its slug gets the line" test "$(out)|$(rc)" == \
  "unpushed: 0wlu (codex clean 30 min ago, nothing pushed), exit: swarm.sh wait --idle 0wlu && swarm.sh tell 0wlu nudge <file>, in the background|0"
"${UG[@]}" -C "${P}" worktree remove --force "${ROOT}/proj-wt/0wlu"
"${UG[@]}" -C "${P}" worktree remove --force "${UWT}"; git -C "${P}" remote remove origin; rm -rf "${ROOT}/uorigin.git"

# --- /swarm's wait arm starts wait --lead and handles a held: or escalated: line at once.
arm="$(awk '/^   - `wait <agent>`/ { s = 1; print; next } s && /^   - `/ { exit } s' "$(dirname "${SWARM}")/../commands/swarm.md")"
check "the wait arm names wait --lead" grep -q 'swarm.sh wait --lead' <<< "${arm}"
# shellcheck disable=SC2016 # the backticks are the Markdown's own
check "the wait arm does the escalated <slug> step for held: or escalated: without waiting for next" \
  grep -q 'do the `escalated <slug>` step for that slug at once, without waiting for `next`' <<< "${arm}"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
