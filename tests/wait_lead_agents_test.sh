#!/usr/bin/env bash
# wait_lead_agents_test.sh — wait_lead_test.sh's cases on the agents and reads a poll checks. A live
# builder whose newest signer incident is sign-blocked and whose worktree is dirty gets a sign-blocked:
# line, with the signers stubbed to show the poll calls none. A conductor that reported with agent work
# left gets a reported: line. A review agent whose start was cut short is started again by the poll
# alone, within its three tries, through a real swarm.sh review-agent. A failed queue read, INT or HUP
# from outside, and a running conductor beside a new held story each get their line, and close still
# finds a pane the poll saw.
# gh, herdr, ln and ps are stubs on PATH (wait_lead_fixture.sh).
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
# --- sign-blocked: one line for the live builders whose newest sign-blocked or sign-clear incident is a
# sign-blocked one, whose worktree holds uncommitted work and whose last commit is the one the incident
# names. The signers are stubs on the runs' PATH that log any call to ${ROOT}/log (signer_stubs): the poll
# reads only events.tsv, herdr's list and git. git is a wrapper on the runs' PATH that logs each status
# call with its GIT_OPTIONAL_LOCKS to ${ROOT}/git-status.log, then runs the real git.
signer_stubs "${ROOT}"
# shellcheck disable=SC2016 # the stub's own $* and ${GIT_OPTIONAL_LOCKS}, expanded when it runs
printf '#!/bin/sh\ncase " $* " in *" status "*) echo "${GIT_OPTIONAL_LOCKS:-unset} $*" >> "%s" ;; esac\nexec %s "$@"\n' \
  "${ROOT}/git-status.log" "$(command -v git)" > "${ROOT}/bin/git"
chmod +x "${ROOT}/bin/git"
SB_AT=2026-10-29T10:00:00Z
SB_EXIT="(their signing key is locked; unsigned work in their worktrees), exit: unlock your signing key in your shell (gpg-agent or ssh-agent), then swarm.sh tell <slug> resume <file> for each"
# sbwt <slug> [dirty] — <slug>'s worktree with one commit at SB_AT, and with dirty an uncommitted edit on it.
sbwt() {
  local w="${ROOT}/proj-wt/$1"
  rm -rf "${w}"; mkdir -p "${w}"; git -C "${w}" init -q
  sbcommit "$1" "${SB_AT}"
  [[ -z "${2:-}" ]] || echo b >> "${w}/f"
}
# sbcommit <slug> <time> — a commit in <slug>'s worktree, committed at <time>.
sbcommit() {
  local w="${ROOT}/proj-wt/$1"
  echo "$2" > "${w}/f"; git -C "${w}" add f
  (isolate_signer "${ROOT}/sbsign" && GIT_COMMITTER_DATE="$2" git -C "${w}" -c user.name=t -c user.email=t@t commit -qm "$2")
}
# sign <slug> blocked|clear — the incident sign_held logs for <slug>'s builder, naming the commit at SB_AT.
sign() {
  local t="sign-clear: $1"; [[ "$2" == clear ]] || t="sign-blocked: $1 (unsigned work since ${SB_AT})"
  printf '%s\tincident\t%s\t-\t%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1" "${t}" >> "${P}/.swarm/events.tsv"
}
fresh; rm -f "${ROOT}"/log/*; live sb-b sb-a; sbwt sb-a dirty; sbwt sb-b dirty
sign sb-b blocked; sign sb-a clear; sign sb-a blocked
lead 0
check "two live blocked builders with uncommitted edits print one line naming both, slugs sorted" \
  test "$(out)|$(rc)" == "sign-blocked: sb-a, sb-b ${SB_EXIT}|0"
again; sign sb-a clear; lead 0
check "a sign-clear after it drops that builder: the line names the other alone" test "$(out)|$(rc)" == "sign-blocked: sb-b ${SB_EXIT}|0"
fresh; live sb-a; sbwt sb-a dirty; sign sb-a blocked; sign sb-a clear; lead 0
check "a builder whose newest event is sign-clear prints nothing" test "$(out)|$(rc)" == "|1"
fresh; live sb-a; sbwt sb-a; sign sb-a blocked; lead 0
check "a builder whose worktree is clean prints nothing" test "$(out)|$(rc)" == "|1"
fresh; live sb-b; sbwt sb-a dirty; sign sb-a blocked; lead 0
check "a builder not in herdr's list prints nothing" test "$(out)|$(rc)" == "|1"
fresh; live sb-a; sbwt sb-a dirty
printf '%s\tincident\tsb-a\t-\tstalled: working 40 min\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >> "${P}/.swarm/events.tsv"
lead 0
check "a builder with no sign-blocked event prints nothing" test "$(out)|$(rc)" == "|1"
fresh; live sb-a; sbwt sb-a dirty; sign sb-a blocked; lead 0; first="$(out)|$(rc)"
again; sign sb-a clear; lead 0; second="$(out)|$(rc)"
again; sign sb-a blocked; lead 0
check "blocked, clear, blocked prints the line, then nothing, then the line again" \
  test "${first}/${second}/$(out)|$(rc)" == "sign-blocked: sb-a ${SB_EXIT}|0/|1/sign-blocked: sb-a ${SB_EXIT}|0"
# A read that fails (the worktree's .git moved aside) keeps the builder the last poll's line named, and
# leaves off one it did not; a worktree that is gone drops it.
SB_LINE="sign-blocked: sb-a ${SB_EXIT}"
mv "${ROOT}/proj-wt/sb-a/.git" "${ROOT}/proj-wt/sb-a/.git.off"
again; lead 0
check "a git read that fails keeps a builder the seen line names: nothing new, and the line stays" \
  test "$(out)|$(rc)|$(grep -cxF "${SB_LINE}" "${P}/.swarm/lead/seen")" == "|1|1"
rm -rf "${ROOT}/proj-wt/sb-a"; again; lead 0
check "a worktree that is gone drops it" test "$(out)|$(rc)|$(grep -c '^sign-blocked: ' "${P}/.swarm/lead/seen")" == "|1|0"
fresh; live sb-a; sbwt sb-a dirty; sign sb-a blocked; mv "${ROOT}/proj-wt/sb-a/.git" "${ROOT}/proj-wt/sb-a/.git.off"; lead 0
check "a git read that fails leaves off a builder the seen line does not name" test "$(out)|$(rc)" == "|1"
fresh; live sb-a; sbwt sb-a; sign sb-a blocked; sbcommit sb-a 2026-10-29T10:05:00Z; echo c >> "${ROOT}/proj-wt/sb-a/f"; lead 0
check "a builder that committed since its sign-blocked incident, with a new edit and no sign-clear, prints nothing" \
  test "$(out)|$(rc)" == "|1"
check "no poll called gpg, gpg-connect-agent, ssh-add or ssh-keygen" test -d "${ROOT}/log" -a -z "$(ls -A "${ROOT}/log")"
check "every git status in a worktree ran with GIT_OPTIONAL_LOCKS=0" \
  test "$(awk '/proj-wt\/sb-a status --porcelain/ { print $1 }' "${ROOT}/git-status.log" | sort -u)" == 0
rm -f "${FX}/agents" "${ROOT}"/bin/gpg "${ROOT}"/bin/gpg-connect-agent "${ROOT}"/bin/ssh-add "${ROOT}"/bin/ssh-keygen "${ROOT}/bin/git"
rm -rf "${ROOT}/proj-wt" "${ROOT}/log" "${ROOT}/stub" "${ROOT}/sbsign" "${ROOT}/git-status.log"; printf 'w:c conduct-e\n' > "${P}/.swarm/state/e"

# --- a conductor that reported with agent work left: reported:, with conduct's exit (_reported-lines).
# report <group> — a conductor report for <group> (an epic, or backlog), as a conductor leaves it last.
report() { echo "# conduct-$1 report" > "${P}/.swarm/conduct-$1.report.md"; }
# Each case is its own fresh board, whose held h is quiet on a run's first read, so the run prints only alerts.
RE="reported: e (1 stories still an agent's), exit: swarm.sh conduct e|0"
fresh "merge = human"; report e; item wl-r "kind: code" "status: ready" "epic: e"; lead 0
check "a report with a ready story of its epic prints reported:" test "$(out)|$(rc)" == "${RE}"
fresh "merge = human"; report e; item wl-b "kind: code" "status: blocked" "epic: e" "depends_on: [wl-d]"
item wl-d "kind: code" "status: ready" "epic: other"; lead 0
check "a report with a blocked story of its epic, not lead-held, prints reported:" test "$(out)|$(rc)" == "${RE}"
fresh "merge = agent"; report e; item wl-v "kind: code" "status: review" "epic: e"; lead 0
check "a report with a review story of its epic its review agent owns prints reported:" test "$(out)|$(rc)" == "${RE}"
fresh "merge = human"; report e; item wl-b "kind: code" "status: blocked" "epic: e" "depends_on: [wl-l]"
item wl-l "kind: lead" "status: ready" "epic: e"; lead 0
check "a report whose only story left is lead-held prints nothing" test "$(out)|$(rc)" == "|1"
fresh "merge = human"; report e; item wl-l "kind: lead" "status: ready" "epic: e"; lead 0
check "a report whose only story left is a lead story prints nothing" test "$(out)|$(rc)" == "|1"
fresh "merge = human"; report e; item wl-x "kind: code" "status: done" "epic: e"; lead 0
check "a report with no story left prints nothing" test "$(out)|$(rc)" == "|1"
fresh "merge = human"; rm -f "${P}/.swarm/conduct-e.report.md"; item wl-r "kind: code" "status: ready" "epic: e"; lead 0
check "a ready story with no report prints nothing" test "$(out)|$(rc)" == "|1"
fresh "merge = human"; report backlog; item wl-r "kind: code" "status: ready"; lead 0
check "a backlog report with a ready story of no epic prints conduct --backlog's exit" test "$(out)|$(rc)" == \
  "reported: backlog (1 stories still an agent's), exit: swarm.sh conduct --backlog|0"
rm -f "${P}/.swarm/conduct-backlog.report.md"
fresh "merge = agent"; report e; item wl-r "kind: code" "status: ready" "epic: e"
item wl-b "kind: code" "status: blocked" "epic: e" "depends_on: [wl-r]"; item wl-v "kind: code" "status: review" "epic: e"
lead 0
check "a report with three stories still an agent's counts all three" test "$(out)|$(rc)" == \
  "reported: e (3 stories still an agent's), exit: swarm.sh conduct e|0"
rm -f "${P}/.swarm/conduct-e.report.md"

# --- a conductor's note to the lead: note:, once while it stands, again when its first line changes.
# If wait --lead reads no .swarm/inbox/to-lead-*.md, or prints a standing note on every poll, this goes red.
TL="${P}/.swarm/inbox/to-lead-e-refused.md"
tl_line() { echo "note: ${TL}: $1, exit: read it, then delete it|0"; }
fresh "merge = human"; mkdir -p "${P}/.swarm/inbox"; printf '\n# story x was refused\nwhy\n' > "${TL}"; lead 0; first="$(out)|$(rc)"
again; lead 0; second="$(out)|$(rc)"
again; printf '# story x was refused again\n' > "${TL}"; lead 0; third="$(out)|$(rc)"
again; rm -f "${TL}"; lead 0
check "a to-lead note prints note: once, nothing while it stands, again once its first line changes, and nothing once deleted" \
  test "${first}/${second}/${third}/$(out)|$(rc)" == "$(tl_line "# story x was refused")/|1/$(tl_line "# story x was refused again")/|1"

# --- a review agent whose start was cut short: the poll starts its next try, within 3 tries in all.
# One board, a story per case, each ready with no prs: under epic e, whose conductor runs (so next only
# waits on it), built (its story start), its builder listed in a pane of its own, and its review starts
# on record as the case writes them. Their repo svc, beside the
# project, has a worktree for each at the PR's head, so a swarm.sh review-agent the poll runs reaches
# herdr's agent start. One poll reads every case, and a second checks that nothing more starts. Slugs
# and URLs no other test's processes name: the binary's _no-agent-lines reads the real ps.
RBIN="${ROOT}/rbin"; GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main)
mkdir -p "${RBIN}"; cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${RBIN}/claude"   # review-agent reads its version
"${GIT[@]}" init -q --bare "${ROOT}/svc.git"
"${GIT[@]}" clone -q "${ROOT}/svc.git" "${ROOT}/svc" 2>/dev/null
"${GIT[@]}" -C "${ROOT}/svc" commit -q --allow-empty -m init && "${GIT[@]}" -C "${ROOT}/svc" push -q origin main
# cutshort <slug> [nobrief] [prs=<url>] <command> <outcome>... — story <slug> as above (with prs: <url>),
# then these review-agent events, a pair of words each; its review brief names its PR (rurl) unless nobrief.
# An initialised board (init's README marker).
fresh; mkdir -p "${P}/.swarm/briefs" "${P}/docs/epics"; git -C "${ROOT}/svc" rev-parse HEAD > "${FX}/head"; : > "${B}/README.md"
printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/e.md"
agents='{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}'; n=0
cutshort() {
  local slug="$1" brief=yes prs=(); shift
  [[ "$1" != nobrief ]] || { brief=""; shift; }
  [[ "$1" != prs=* ]] || { prs=("prs: ${1#prs=}"); shift; }
  n=$((n + 1))
  item "${slug}" "kind: code" "status: ready" "epic: e" "repo: svc" "touches: [x.sh]" ${prs[@]+"${prs[@]}"}
  printf '\n**Done when:**\n- it holds\n' >> "${B}/${slug}.md"
  "${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b "story/${slug}" "${ROOT}/svc-wt/${slug}"
  agents+=",{\"name\":\"${slug}\",\"agent_status\":\"working\",\"pane_id\":\"w:b${n}\"}"
  printf 'w:b%s %s\n' "${n}" "${slug}" > "${P}/.swarm/state/${slug}"
  [[ -z "${brief}" ]] || printf 'Review %s, the PR of story %s, at its head x, in this worktree.\n' "$(rurl "${slug}")" "${slug}" > "${P}/.swarm/briefs/review-${slug}.md"
  printf '2026-10-29T00:00:00Z\tstory\t%s\t-\tok\n' "${slug}" >> "${P}/.swarm/events.tsv"
  while [[ $# -gt 1 ]]; do printf '2026-10-29T00:01:00Z\t%s\t%s\t-\t%s\n' "$1" "${slug}" "$2" >> "${P}/.swarm/events.tsv"; shift 2; done
}
# Started again: a start that ran nothing on try 1; a command cut off in its nap after that try
# (main_signal's interrupted line), whose PR comes from the brief though prs: still names an older one;
# a restart killed before its command logged a line, which still spends try 2.
cutshort wlr-one review-agent:try "$(began 1)" review-agent "$(ran wlr-one 1)"
cutshort wlr-cut prs=https://github.com/wl-owner/wlr-cut/pull/6 review-agent:try "$(began 1)" review-agent "$(ran wlr-cut 1)" review-agent interrupted
cutshort wlr-killed review-agent:try "$(began 1)" review-agent "$(ran wlr-killed 1)" review-agent:restart "started (try 2 of 3)"
# Never started again: three tries spent; a failure outside the retry class (no (try suffix); no PR
# known (no prs:, no brief); two restarts killed so; and try 2 begun (its brief may have gone), then
# its command interrupted.
cutshort wlr-spent review-agent:try "$(began 1)" review-agent "$(ran wlr-spent 1)" review-agent:try "$(began 2)" \
  review-agent "$(ran wlr-spent 2)" review-agent:try "$(began 3)" review-agent "$(ran wlr-spent 3)"
cutshort wlr-out review-agent:try "$(began 1)" review-agent "review-agent: review-wlr-out did not start; herdr could not start the agent: agent_name_taken"
cutshort wlr-nourl nobrief review-agent:try "$(began 1)" review-agent "$(ran wlr-nourl 1)"
cutshort wlr-twice review-agent:try "$(began 1)" review-agent "$(ran wlr-twice 1)" review-agent:restart "started (try 2 of 3)" \
  review-agent:restart "started (try 3 of 3)"
cutshort wlr-mid review-agent:try "$(began 1)" review-agent "$(ran wlr-mid 1)" review-agent:try "$(began 2)" review-agent interrupted
# Nor while another poll holds the story's restart lock (polls overlap while a new wait --lead takes
# over), or the last restart's command still runs (its pid file names a live process: this test's own).
cutshort wlr-locked review-agent:try "$(began 1)" review-agent "$(ran wlr-locked 1)"
mkdir -p "${P}/.swarm/lead/review-wlr-locked.restart.lock"
cutshort wlr-running review-agent:try "$(began 1)" review-agent "$(ran wlr-running 1)" review-agent:restart "started (try 2 of 3)"
echo "$$" > "${P}/.swarm/lead/review-wlr-running.restart.pid"
printf '{"result":{"agents":[%s]}}\n' "${agents}" > "${FX}/agents"

# poll — one wait --lead read; a review agent it starts inherits its PATH, with the claude stub first.
poll() { again; lead PATH="${RBIN}:${ROOT}/bin:${PATH}" 0; }
# run <command>... — swarm.sh in the project, as the lead runs it, with the same stubs. A report deadline
# of 10 minutes: at 30 s, a loaded machine cuts status's herdr read, and status then shows no case at all.
run() { (cd "${P}" && env -u SWARM_PROJECT PATH="${RBIN}:${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me COLUMNS=400 SWARM_REPORT_SECONDS=600 bash "${SWARM}" "$@" 2>&1); }
# starts [slug] — herdr's agent starts, of review-<slug> or of any agent.
starts() { grep -c "^agent start ${1:+review-$1 }" "${ROOT}/herdr.log" 2>/dev/null || true; }
restarts() { awk -F'\t' '$2 == "review-agent:restart"' "${P}/.swarm/events.tsv" | wc -l | tr -d ' '; }
said() { grep "^no-review: $1[ ,]" "${ROOT}/out" || true; }
today() { echo "no-review: $1 $(rurl "$1"), exit: swarm.sh review-agent $1 $(rurl "$1"), or the fallback reviewer"; }
# revents <slug> — its review-agent lines' commands and outcomes, without the round= tail
revents() { awk -F'\t' -v s="$1" '$3 == s && $2 ~ /^review-agent/ { o = $5; sub(/ ~~ .*/, "", o); print $2 " " o }' "${P}/.swarm/events.tsv"; }

for c in next status; do run "${c}" > "${ROOT}/${c}.out" || true; done
check "next and status read every case and start no agent, logging no restart" test "$(starts)|$(restarts)" == "0|4"
check "status prints a start cut short as today" grep -qxF "  $(today wlr-one)" "${ROOT}/status.out"

poll
check "after a start that ran nothing on try 1, the poll starts try 2 and says so" test "$(said wlr-one)" == "$(again_at wlr-one 2)"
check "it ran swarm.sh review-agent detached, with its output in a file that has the agent's start" \
  grep -q '^review-wlr-one w:r[12] ' <<< "$(restarted wlr-one)"
check "herdr's log has one agent start, and the command's first try is 2 (SWARM_START_TRY), after the restart line" \
  test "$(starts wlr-one)|$(revents wlr-one | tail -3)" == "1|review-agent:restart started (try 2 of 3)
review-agent:try $(began 2)
review-agent ok"
check "a command cut off after try 1: the poll starts try 2, on its brief's PR" test "$(said wlr-cut)" == "$(again_at wlr-cut 2)"
check "and writes its restart line before the start's own lines; herdr's log has one agent start" \
  test "$(restarted wlr-cut > /dev/null; revents wlr-cut)|$(starts wlr-cut)" == "review-agent:try $(began 1)
review-agent $(ran wlr-cut 1)
review-agent interrupted
review-agent:restart started (try 2 of 3)
review-agent:try $(began 2)
review-agent ok|1"
check "a restart that left no line of its own still spent try 2: the poll starts try 3, once" \
  test "$(said wlr-killed)|$(restarted wlr-killed > /dev/null && starts wlr-killed)" == "$(again_at wlr-killed 3)|1"
check "after try 3 of 3 the poll starts nothing, and the line is as today" test "$(said wlr-spent)|$(starts wlr-spent)" == "$(today wlr-spent)|0"
check "a failure outside the retry class starts nothing, and the line is as today" test "$(said wlr-out)|$(starts wlr-out)" == "$(today wlr-out)|0"
check "with no PR URL known, nothing is started and the exit finds the PR first, as today" test "$(said wlr-nourl)|$(starts wlr-nourl)" == \
  "no-review: wlr-nourl, exit: gh pr list -R ${ROOT}/svc.git --head story/wlr-nourl, then swarm.sh review-agent wlr-nourl <PR URL>, or the fallback reviewer|0"
check "two restarts killed before a line of their own: the poll stops at 3 in all, and the line is as today" \
  test "$(said wlr-twice)|$(starts wlr-twice)" == "$(today wlr-twice)|0"
check "a restart lock another poll holds: nothing is started, and the line is as today" \
  test "$(said wlr-locked)|$(starts wlr-locked)" == "$(today wlr-locked)|0"
check "a last restart whose command still runs: no next try, and the line is as today" \
  test "$(said wlr-running)|$(starts wlr-running)" == "$(today wlr-running)|0"
check "a try cut off mid-start starts no agent and names the lead's check" test "$(said wlr-mid)|$(starts wlr-mid)" == \
  "no-review: wlr-mid $(rurl wlr-mid) (try 2 of 3 was cut off mid-start and may have sent the brief), exit: check that no pane holds review-wlr-mid (swarm.sh status, then swarm.sh tidy for an empty one), then swarm.sh review-agent wlr-mid $(rurl wlr-mid), or the fallback reviewer|0"
poll
check "a second poll starts nothing more, for any case" test "$(starts)|$(restarts)" == "3|7"
rm -rf "${P}/.swarm/briefs" "${P}/.swarm/reviews" "${P}/.swarm/agents.tsv" "${P}/.swarm/state"/wlr-* "${FX}/agents" "${B}/README.md" "${P}/docs/epics"

# --- no change: a short timeout.
fresh
start 3000
check "with no change it returns at its timeout" returned 50
check "at its timeout it exits 1 and prints exactly one timeout: line" test "$(out)|$(rc)" == "$(timed_out 1)|1"
check "events.tsv gains no line while it waits" test -z "$(events)"
check "the timeout: line is no queue item: not in seen, not logged" no_exit_lines

# --- a failed queue read: a copy of the plugin whose lead_queue prints a line, then fails with 7. The run
# ends on that poll with lead_queue's own status and one wait-failed: line on stdout, never as a timeout,
# and seen keeps the last good read, not the failed read's line.
QF="${ROOT}/plugin-qf"; mkdir -p "${QF}"
cp -R "${SWARM%/bin/swarm.sh}/bin" "${SWARM%/bin/swarm.sh}/.claude-plugin" "${QF}/"; copy_lists "${SWARM%/bin/swarm.sh}" "${QF}"
printf '\nlead_queue() { echo "held: qf (a partial read)"; return 7; }\n' >> "${QF}/bin/lib/lifecycle.sh"
fresh; lead 0; cp "${P}/.swarm/lead/seen" "${ROOT}/seen.before"; again
t0=${SECONDS}
(cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=1 \
  bash "${QF}/bin/swarm.sh" wait --lead 20000 > "${ROOT}/out" 2> "${ROOT}/err") && echo 0 > "${ROOT}/rc" || echo $? > "${ROOT}/rc"
check "a poll whose lead_queue fails ends the run on that poll, with lead_queue's status" test "$(rc)" == 7 -a $((SECONDS - t0)) -le 10
check "it prints one wait-failed: line on stdout, and nothing else there" test "$(out)" == "wait-failed: exit 7, exit: swarm.sh wait --lead"
check "seen keeps the last good read, without the failed read's line" cmp -s "${ROOT}/seen.before" "${P}/.swarm/lead/seen"
check "the wait-failed: line is no queue item: not in seen, not logged" no_exit_lines

# --- a _lead-queue entry that fails: a stand-in binary runs make test's for every entry but _lead-queue, which
# exits 1. lead_queue is that entry's one binary_run line, so the poll ends with its status and one wait-failed:
# line, and seen stays as the last good poll left it. A story is held since that poll, so seen would change had a
# wrapper that swallowed the failure written the queue: this goes red.
[[ -x "${SWARMDEV_BIN:-}" ]] || { echo "FAIL SWARMDEV_BIN names no binary: run this test through make test, which builds one"; exit 1; }
QB="${ROOT}/queue-fail-bin"; mkdir -p "${QB}"
# shellcheck disable=SC2016 # the stand-in's own $1 and $@
printf '#!/bin/sh\n[ "$1" != _lead-queue ] || { echo "swarm: _lead-queue: made to fail" >&2; exit 1; }\nexec "%s" "$@"\n' "${SWARMDEV_BIN}" > "${QB}/swarm"
chmod +x "${QB}/swarm"
fresh; lead 0; cp "${P}/.swarm/lead/seen" "${ROOT}/seen.before"; again
held qb "a call the user must make"
t0=${SECONDS}
lead SWARMDEV_BIN="${QB}/swarm" 20000
check "a _lead-queue entry that fails ends the run on that poll, with the entry's status" test "$(rc)" == 1 -a $((SECONDS - t0)) -le 10
check "it prints one wait-failed: line, and not the new held: line" failed_with 1
check "seen keeps the last good read" cmp -s "${ROOT}/seen.before" "${P}/.swarm/lead/seen"
rm -f "${B}/qb.md"

# --- a failed read inside the real lead_queue, no stub: each file below cannot be read, so a $(...) in it fails
# (a die, or awk's error), and the poll ends as above, with that read's status, never on a queue missing what
# it skipped.
# unread <what> <file> — make <file> unreadable after a good first read, run wait --lead, and check the run.
unread() {
  lead 0; cp "${P}/.swarm/lead/seen" "${ROOT}/seen.before"; again
  chmod 000 "$2"
  (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=1 \
    bash "${SWARM}" wait --lead 3000 > "${ROOT}/out" 2> "${ROOT}/err") && echo 0 > "${ROOT}/rc" || echo $? > "${ROOT}/rc"
  chmod 644 "$2"
  check "$1: one wait-failed: line for its non-zero exit, no timeout: line" failed_nonzero
  check "$1: seen stays as the last good read left it" cmp -s "${ROOT}/seen.before" "${P}/.swarm/lead/seen"
}
# A story's board-state file: protected_holds' awk fails on it, and so would held_for's read (state_value's die).
fresh; mkdir -p "${P}/.swarm/board-state/stories"; printf 'status: ready\nstatus@base: ready\n' > "${P}/.swarm/board-state/stories/h"
unread "a story's board-state file it cannot read" "${P}/.swarm/board-state/stories/h"
check "its stderr names the file" grep -q '.swarm/board-state/stories/h' "${ROOT}/err"
rm -rf "${P}/.swarm/board-state"
# An epic's board-state file: protected_holds reads it first and fails the queue. waiting_on_user's fm read of the
# epic's status, later in lead_queue, also dies on it, but inside a $(...) whose failure lead_queue never sees.
fresh; mkdir -p "${P}/docs/epics" "${P}/.swarm/board-state/epics"; printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/e.md"
printf 'status: active\nstatus@base: active\n' > "${P}/.swarm/board-state/epics/e"
unread "an epic's board-state file it cannot read" "${P}/.swarm/board-state/epics/e"
rm -rf "${P}/.swarm/board-state" "${P}/docs/epics"
# A story file: only held_for's read fails on it (get_fm's awk; protected_holds reads no story file).
fresh; unread "a story file it cannot read" "${B}/h.md"
# A state file a merge's reconcile removes between protected_holds' list and its awk is gone, not unreadable: the
# poll reads the holds again and goes on. A poll's protected_holds reads with urls= empty are the heads pass's
# (lead_heads, every poll here) and then lead_queue's: the awk stub counts them in ${ROOT}/gonest/n and removes
# the file at the second, never at the heads pass's read of the hold URLs (urls=urls).
fresh; mkdir -p "${P}/.swarm/board-state/stories" "${ROOT}/gonest"; ST_H="${P}/.swarm/board-state/stories/h"
printf 'status: ready\nstatus@base: ready\n' > "${ST_H}"
printf '#!/bin/sh\nREAL="%s"; V="%s"; N="%s"\n' "$(command -v awk)" "${ST_H}" "${ROOT}/gonest/n" > "${ROOT}/gonest/awk"
cat >> "${ROOT}/gonest/awk" <<'STUB'
u=""; v=""
for a in "$@"; do [ "${a}" != "urls=" ] || u=1; [ "${a}" != "${V}" ] || v=1; done
if [ -n "${u}" ] && [ -n "${v}" ]; then
  echo x >> "${N}"
  [ "$(wc -l < "${N}")" -ne 2 ] || rm -f "${V}"
fi
exec "${REAL}" "$@"
STUB
chmod +x "${ROOT}/gonest/awk"
lead 0; again
lead PATH="${ROOT}/gonest:${ROOT}/bin:${PATH}" 0
check "a state file gone at protected_holds' read: it went at lead_queue's read" test ! -e "${ST_H}" -a "$(wc -l < "${ROOT}/gonest/n" | tr -d ' ')" == 2
check "a state file gone at protected_holds' read: the poll goes on, with nothing new" test "$(out)|$(rc)" == "|1"
rm -rf "${P}/.swarm/board-state" "${ROOT}/gonest"

# --- INT and HUP from outside end a run as a TERM does: one wait-failed: line, the signal's exit code, and no pid
# file left. Untrapped, bash 3.2 ran its EXIT trap with the wrong $?: an INT gave `wait-failed: exit 129` and exit
# 129, a HUP no line. A job a script starts with & ignores INT, which bash cannot then trap: perl puts both back
# to the default first.
for sig in INT:130 HUP:129; do
  fresh; before="$(seen_id)"
  # shellcheck disable=SC2016 # $SIG, @ARGV and $! are perl's
  (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=1 \
    perl -e '$SIG{INT} = $SIG{HUP} = "DEFAULT"; exec @ARGV or die "exec: $!"' bash "${SWARM}" wait --lead 20000 > "${ROOT}/out" 2>&1) 2>/dev/null \
    && echo 0 > "${ROOT}/rc" || echo $? > "${ROOT}/rc" &
  lpid=$!
  must "the ${sig%:*} run read the board once" first_read "${before}"
  held_pid="$(cat "${P}/.swarm/lead/pid" 2>/dev/null)" || held_pid=""
  check "the ${sig%:*} run holds the pid file" test -n "${held_pid}"
  [[ -z "${held_pid}" ]] || kill "-${sig%:*}" "${held_pid}" 2>/dev/null || true
  check "${sig%:*} from outside ends the run within 5 s" returned 50
  check "it prints one wait-failed: exit ${sig#*:} line and exits ${sig#*:}" failed_with "${sig#*:}"
  check "it leaves no pid file after ${sig%:*}" test ! -e "${P}/.swarm/lead/pid"
done
# A closed terminal leaves the run no stdout, so its exit line cannot be written: the run still exits with the
# signal's code, never set -e's 1 for the failed write. HUP (lead_exit's wait-failed: line) and USR1 (lead_signal's
# replaced: line) each write one.
for sig in HUP:129 USR1:143; do
  fresh; before="$(seen_id)"
  # shellcheck disable=SC2016 # $SIG, @ARGV and $! are perl's
  (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me SWARM_LEAD_POLL=1 SWARM_LEAD_HEADS_EVERY=1 \
    perl -e '$SIG{INT} = $SIG{HUP} = "DEFAULT"; exec @ARGV or die "exec: $!"' bash "${SWARM}" wait --lead 20000 >&- 2> "${ROOT}/err") 2>/dev/null \
    && echo 0 > "${ROOT}/rc" || echo $? > "${ROOT}/rc" &
  lpid=$!
  must "the ${sig%:*} run with no stdout read the board once" first_read "${before}"
  held_pid="$(cat "${P}/.swarm/lead/pid" 2>/dev/null)" || held_pid=""
  check "the ${sig%:*} run with no stdout holds the pid file" test -n "${held_pid}"
  [[ -z "${held_pid}" ]] || kill "-${sig%:*}" "${held_pid}" 2>/dev/null || true
  check "${sig%:*} to a run with no stdout ends it within 5 s" returned 50
  check "${sig%:*} to a run with no stdout still exits ${sig#*:}" test "$(rc)" == "${sig#*:}"
done

# --- a running conductor does not hide a new held story, and a poll asks herdr only for its agent list.
fresh
start 20000
held n cleared-on-error
check "with a conductor running, a new held story still wakes it" returned 25
check "it prints the new held story" test "$(out)" == "held: n (cleared-on-error)"
# wait --lead 0 reads the queue exactly once.
rm -f "${ROOT}/herdr.log"; again; lead 0; again; lead 0
check "one herdr agent list per poll, no per-pane read" test "$(cat "${ROOT}/herdr.log")" == "agent list"$'\n'"agent list"

# --- close still finds a story's pane by its tab record, with that slug in wait --lead's seen file.
printf 'w:c conduct-e\nw:n n\n' > "${P}/.swarm/state/tab-n"
(cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me bash "${SWARM}" close n > /dev/null 2>&1) || true
check "close on a slug wait --lead saw still closes its pane" grep -qx 'pane close w:n' "${ROOT}/herdr.log"
check "and leaves wait --lead's seen file as it was" grep -qx 'held: n (cleared-on-error)' "${P}/.swarm/lead/seen"
rm -f "${P}/.swarm/state/tab-n"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
