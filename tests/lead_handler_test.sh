#!/usr/bin/env bash
# lead_handler_test.sh — every kind of line wait --lead prints has an arm in /swarm-dev:swarm's wait --lead
# handler (commands/swarm.md). For each kind on KINDS it builds a board that makes lead_queue print that
# kind, reads the queue once (`swarm.sh wait --lead 0`), and checks the line came out and that the handler
# names it as a backticked `<kind>: ` line. A kind on GAPS is a known gap, printed but not yet handled.
# Both lists are |-separated, as a kind may hold a space.
# gh is a stub answering a green head, whose pr list prints ${ROOT}/prs.json (no PR when it is missing) and
# repo view the origin's owner/name;
# herdr a stub listing ${ROOT}/agents (no agent when it is missing), whose agent read prints ${ROOT}/pane.txt.
# The story, epic and PR (lh-s, pull/4113) are named by no other test: the no-agent and prompt readers match the
# whole machine's process list, so another test's swarm.sh process naming them (no_agent_test.sh's wait-pr on
# pull/41, a tell to s) silences a case while the two files run at once.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

HOME_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${HOME_DIR}/bin/swarm.sh"
KINDS="held|escalated|merge|kept|no-agent|no-review|step-up failed|unsent brief|idle|prompt|unmerged|conflict|planned|plan-missing|plan-stalled"
KINDS+="|unread"
KINDS+="|idle-builder"
GAPS=""   # none now: every kind has its arm
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
P="${ROOT}/proj"; B="${P}/docs/stories"
H=1111111111111111111111111111111111111111; URL=https://github.com/na-owner/na-repo/pull/4113
mkdir -p "${P}/.claude/swarm" "${B}" "${P}/.swarm/state" "${ROOT}/bin"
git -C "${P}" init -q
git -C "${P}" remote add origin https://github.com/na-owner/na-repo.git

printf '#!/bin/sh\nH="%s"\nR="%s"\n' "${H}" "${ROOT}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
case "$*" in
  "pr list"*) cat "${R}/prs.json" 2>/dev/null || echo '[]' ;;
  "repo view"*) echo na-owner/na-repo ;;
  # The heads pass's read of a PR's head (gh pr view --json headRefOid,state,baseRefName,changedFiles) gets its fields.
  # With ${R}/unread there, it fails, so the heads pass cannot read the head.
  "pr view"*baseRefName*) read -r _ || true; [ ! -e "${R}/unread" ] || exit 1; echo "${H} OPEN main 1" ;;
  "pr view"*) read -r _ || true; echo "${H}" ;;
  # The heads pass's read of a PR's review threads: none open, at the head.
  "api graphql "*reviewThreads*) printf '{"data":{"repository":{"pullRequest":{"headRefOid":"%s","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[]}}}}}\n' "${H}" ;;
  *check-runs*) echo '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"success","html_url":"u"}]}' ;;
  *status*) echo '{"total_count":0,"statuses":[]}' ;;
  # No merge ref (a 422) and no .github/workflows at the head (a 404): ci_gate head waits on no pull_request workflow.
  *commits/refs/pull/*) echo "gh: No commit found (HTTP 422)" >&2; exit 1 ;;
  *"contents/.github/workflows?ref="*) echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
  *) exit 1 ;;
esac
STUB
printf '#!/bin/sh\nR="%s"\n' "${ROOT}" > "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'STUB'
case "$1 $2" in
  "agent list") printf '{"result":{"agents":[%s]}}\n' "$(cat "${R}/agents" 2>/dev/null)" ;;
  "agent read") cat "${R}/pane.txt" 2>/dev/null ;;
  *) echo '{"result":{}}' ;;
esac
STUB
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/herdr"

fails=0
check() { local name="$1"; shift; if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi; }
story() { { echo ---; printf '%s\n' "${@:2}"; echo ---; echo; echo "# $1"; } > "${B}/$1.md"; }
ev() { printf '%s\t%s\t%s\t-\t%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1" "$2" "${3:-ok}" >> "${P}/.swarm/events.tsv"; }

# pr_json <mergeable> — gh pr list's one PR: story lh-s's, opened two hours ago, its one check passed.
pr_json() {
  printf '[{"url":"%s","headRefName":"story/lh-s","headRefOid":"%s","mergeable":"%s","createdAt":"%s","statusCheckRollup":[{"__typename":"CheckRun","status":"COMPLETED","conclusion":"SUCCESS"}]}]\n' \
    "${URL}" "${H}" "$1" "$(perl -MPOSIX -e 'print strftime("%Y-%m-%dT%H:%M:%SZ", gmtime(time - 7200))')" > "${ROOT}/prs.json"
}

# board <kind> — a board on which lead_queue prints a line of <kind>, and nothing else.
board() {
  rm -rf "${B:?}"/*.md "${P}/.swarm/events.tsv" "${P}/.swarm/lead" "${P}/.swarm/briefs" "${ROOT}/proj-wt" \
    "${ROOT}/agents" "${ROOT}/pane.txt" "${P}/.swarm/state/tab" "${ROOT}/prs.json" "${P}/.swarm/reviews" \
    "${P}/.swarm/state/scope-lh-s" "${P}/.swarm/lh-s" "${P}/docs/epics" "${ROOT}/unread"
  mkdir -p "${P}/.swarm/lead"; : > "${P}/.swarm/lead/seen"
  echo "merge = human" > "${P}/.claude/swarm/config"
  case "$1" in
    held) story lh-s "kind: lead" "status: ready" "escalated_from: code" "held_for: paused" ;;
    escalated) story lh-s "kind: lead" "status: ready" "escalated_from: code" ;;
    merge) story lh-s "kind: code" "status: review" "prs: ${URL}" ;;
    # A story in review whose PR's head the heads pass cannot read: gh pr view fails.
    unread) story lh-s "kind: code" "status: review" "prs: ${URL}"; : > "${ROOT}/unread" ;;
    kept) story lh-s "kind: code" "status: review" "prs: ${URL}" "kept: 2026-10-25 close stalled (not reviewed)" ;;
    no-agent) story lh-s "kind: code" "status: ready"; ev story lh-s; mkdir -p "${ROOT}/proj-wt/lh-s"; ev close lh-s ;;
    # A review agent whose start failed after its brief, its builder at work in pane w:p1.
    no-review) story lh-s "kind: code" "status: ready"; ev story lh-s; mkdir -p "${P}/.swarm/briefs"
               echo "Review ${URL}, the PR of story lh-s, at its head ${H}, in this worktree." > "${P}/.swarm/briefs/review-lh-s.md"
               ev review-agent lh-s "review-agent: review-lh-s did not start"; echo "w:p1 lh-s" > "${P}/.swarm/state/tab"
               echo '{"name":"lh-s","agent_status":"working","pane_id":"w:p1"}' > "${ROOT}/agents" ;;
    # A failed step-up's marker, its pid (above every system's limit) gone.
    "step-up failed") story lh-s "kind: code" "status: ready"; ev story lh-s; mkdir -p "${ROOT}/proj-wt/lh-s" "${P}/.swarm/briefs"
                      printf 'stalled opus fable code\npid 999999999\n' > "${P}/.swarm/briefs/lh-s.step-up"; ev step-up:failed lh-s "ok (start failed)" ;;
    # A brief the resend did not send: its marker, and its builder idle in pane w:p1 with the paste in its box.
    "unsent brief") story lh-s "kind: code" "status: ready"; mkdir -p "${P}/.swarm/briefs"
                    printf 'lh-s w:p1 builder\npid 999999999\n' > "${P}/.swarm/briefs/lh-s.unsent"; echo "w:p1 lh-s" > "${P}/.swarm/state/tab"
                    echo '{"name":"lh-s","agent_status":"idle","pane_id":"w:p1"}' > "${ROOT}/agents"
                    printf '────────────────\n❯ [Pasted text #1 +40 lines]\n────────────────\n' > "${ROOT}/pane.txt" ;;
    # A blocked story whose dependency, still to build, shares no file in touches with it.
    idle) story lh-s "kind: code" "status: blocked" "depends_on: [d]" "touches: [a.sh]"
          story d "kind: code" "status: ready" "touches: [b.sh]" ;;
    # An agent blocked on a permission prompt in pane w:p1.
    prompt) story lh-s "kind: code" "status: ready"; echo "w:p1 lh-s" > "${P}/.swarm/state/tab"
            echo '{"name":"lh-s","agent_status":"blocked","pane_id":"w:p1"}' > "${ROOT}/agents"
            cp "${HOME_DIR}/tests/fixtures/panes/prompt.txt" "${ROOT}/pane.txt" ;;
    # A ready story's PR, reviewed on its green head two hours ago and still open.
    unmerged) story lh-s "kind: code" "status: ready"; mkdir -p "${P}/.swarm/reviews"
              printf 'head: %s\n\n## Findings\n\nnone\n' "${H}" > "${P}/.swarm/reviews/lh-s.md"
              perl -e 'my $t = time - 7200; utime $t, $t, shift' "${P}/.swarm/reviews/lh-s.md"
              pr_json MERGEABLE ;;
    # Its conflict an earlier heads pass read half an hour ago, so this one prints its conflict: line.
    conflict) story lh-s "kind: code" "status: ready"; pr_json CONFLICTING
              t=$(( $(date +%s) - 1800 )); echo "lh-s ${H} ${t} ${t}" > "${P}/.swarm/lead/pr-heads" ;;
    # A plan swarm for epic lh-s whose one agent, survey, wrote its output after the epic file.
    planned) mkdir -p "${P}/docs/epics" "${P}/.swarm/lh-s"; printf -- '---\nstatus: active\n---\n\n# lh-s\n' > "${P}/docs/epics/lh-s.md"
             perl -e 'my $t = time - 3600; utime $t, $t, shift' "${P}/docs/epics/lh-s.md"
             echo "w:p1 survey-lh-s" > "${P}/.swarm/state/scope-lh-s"; echo '{"summary":"s","facts":[]}' > "${P}/.swarm/lh-s/survey.json" ;;
    # The same plan swarm, its critic started half an hour ago (its mark), not running and with no output.
    plan-missing) mkdir -p "${P}/docs/epics" "${P}/.swarm/lh-s/started"; printf -- '---\nstatus: active\n---\n\n# lh-s\n' > "${P}/docs/epics/lh-s.md"
                  perl -e 'my $t = time - 3600; utime $t, $t, shift' "${P}/docs/epics/lh-s.md"
                  echo "w:p1 survey-lh-s" > "${P}/.swarm/state/scope-lh-s"; echo '{"summary":"s","facts":[]}' > "${P}/.swarm/lh-s/survey.json"
                  touch "${P}/.swarm/lh-s/started/critic"; perl -e 'my $t = time - 1800; utime $t, $t, shift' "${P}/.swarm/lh-s/started/critic" ;;
    # The same plan swarm, its survey working in pane w:p1 with a .partial unchanged for 61 minutes.
    plan-stalled) mkdir -p "${P}/docs/epics" "${P}/.swarm/lh-s/started"; printf -- '---\nstatus: active\n---\n\n# lh-s\n' > "${P}/docs/epics/lh-s.md"
                  perl -e 'my $t = time - 10800; utime $t, $t, shift' "${P}/docs/epics/lh-s.md"
                  echo "w:p1 survey-lh-s" > "${P}/.swarm/state/scope-lh-s"; touch "${P}/.swarm/lh-s/started/survey-lh-s"
                  echo '{"summary":"s"}' > "${P}/.swarm/lh-s/survey.json.partial"
                  perl -e 'my $t = time - 3660; utime $t, $t, @ARGV' "${P}/.swarm/lh-s/started/survey-lh-s" "${P}/.swarm/lh-s/survey.json.partial"
                  echo '{"name":"survey-lh-s","agent_status":"working","pane_id":"w:p1"}' > "${ROOT}/agents" ;;
    # A ready story's builder idle in pane w:p1 for an hour (its record), with an untracked file in its worktree.
    idle-builder) story lh-s "kind: code" "status: ready"; echo "w:p1 lh-s" > "${P}/.swarm/state/tab"
                  echo '{"name":"lh-s","agent_status":"idle","pane_id":"w:p1"}' > "${ROOT}/agents"
                  git init -q "${ROOT}/proj-wt/lh-s"; echo edit > "${ROOT}/proj-wt/lh-s/edit.txt"
                  echo "lh-s - $(( $(date +%s) - 3600 ))" > "${P}/.swarm/lead/idle-builders" ;;
    *) echo "FAIL no board for kind ${1}: add one"; fails=$((fails + 1)) ;;
  esac
}

# The handler: the paragraph of commands/swarm.md that starts wait --lead beside the conductor's wait.
handler="$(awk '/also run `swarm.sh wait --lead`/ { s = 1 } s && /^[[:space:]]*$/ { exit } s' "${HOME_DIR}/commands/swarm.md")"
check "the wait --lead handler is found in commands/swarm.md" test -n "${handler}"

while IFS= read -r kind; do
  board "${kind}"
  out="$(cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 bash "${SWARM}" wait --lead 0 2>&1)" || true
  check "wait --lead prints a ${kind}: line" grep -q "^${kind}: lh-s" <<< "${out}"
  while IFS= read -r line; do
    [[ -n "${line}" && "|${KINDS}|" != *"|${line%%: *}|"* ]] || continue
    echo "FAIL wait --lead printed '${line%%: *}', a kind not on KINDS: add it, and an arm for it"; fails=$((fails + 1))
  done <<< "${out}"
  if [[ "|${GAPS}|" == *"|${kind}|"* ]]; then
    echo "gap  ${kind}: has no arm yet (GAPS)"
  else
    # shellcheck disable=SC2016 # the backtick is the Markdown's own
    check "the wait --lead handler has an arm for ${kind}: lines" grep -qF '`'"${kind}"': ' <<< "${handler}"
  fi
done < <(tr '|' '\n' <<< "${KINDS}")

# The plan-hld arm reads grants from origin's copy (the plan worktree), after the step that makes it.
# shellcheck disable=SC2016 # the backticks are the Markdown's own
planarm="$(tr '\n' ' ' < "${HOME_DIR}/commands/swarm.md" | tr -s ' ' | sed -n 's/.*\(- `plan-hld <hld>`: follow\)/\1/p' | cut -c1-1200)"
# shellcheck disable=SC2016 # the backticks are the Markdown's own
check "the plan-hld arm reads grants from origin's copy, after /plan-hld makes its worktree" grep -qE 'Read the grants from origin.s copy of the HLD, never the main checkout.s.* once `/plan-hld` has made its plan worktree `<wt>` .* run `SWARM_PROJECT=<wt> swarm\.sh grants <hld>`' <<< "${planarm}"

# The gate handler: the `gate` arm of commands/swarm.md, its lines joined. next's gate line for a later
# epic says to write agreed: <today> as it goes active, and the arm tells the lead the same, since the
# epic guard refuses a later epic set active with no ticket (epic_unticketed).
gate="$(awk '/^   - `gate`: / { s = 1 } s && /^   - `done`: / { exit } s' "${HOME_DIR}/commands/swarm.md" | tr '\n' ' ' | tr -s ' ')"
check "the gate handler is found in commands/swarm.md" test -n "${gate}"
# Less the planned board's epic lh-s and its plan, which next would name before the gate.
rm -rf "${B:?}"/*.md "${P}/.swarm/events.tsv" "${P}/docs/epics" "${P}/.swarm/state/scope-lh-s" "${P}/.swarm/lh-s"; mkdir -p "${P}/docs/epics"
printf -- '---\nstatus: later\n---\n\n# e\n' > "${P}/docs/epics/e.md"
# Agreed and parked today: its agreed: date is at the base already, so it is no ticket.
printf -- '---\nstatus: later\nagreed: %s\n---\n\n# p\n' "$(date +%F)" > "${P}/docs/epics/p.md"
out="$(cd "${P}" && env -u SWARM_PROJECT -u HERDR_ENV PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" next 2>&1)" || true
check "next's gate line for a later epic says to set it active with agreed: <today>" \
  grep -qxF '  later epic: e (set it active with agreed: <today> to start it)' <<< "${out}"
check "next's gate line for a later epic agreed today says to drop its agreed: line in a board PR first" \
  grep -qxF '  later epic: p (it was agreed today, so drop its agreed: line in one board PR, then set it active with agreed: <today> in the next)' <<< "${out}"
# shellcheck disable=SC2016 # the backticks are the Markdown's own
check "the gate handler tells the lead to write agreed: <today> as it sets a later epic active" \
  grep -qF 'a later epic: on the user'"'"'s go, set it `active` and write `agreed: <today>` (today'"'"'s date) in the same edit' <<< "${gate}"
# shellcheck disable=SC2016 # the backticks are the Markdown's own
check "the gate handler says what to do for a later epic agreed and parked today" \
  grep -qF 'If it already has `agreed: <today>` (agreed and parked today) on a board in the repo, that date is no ticket: drop the line in one board PR, then set it `active` with `agreed: <today>` in the next' <<< "${gate}"
# A board outside a repo has no board PR and no epic guard: the same epic gets the plain line.
X="${ROOT}/nogit"; mkdir -p "${X}/.claude/swarm" "${X}/docs/stories" "${X}/docs/epics"; : > "${X}/.claude/swarm/config"
cp "${P}/docs/epics/p.md" "${X}/docs/epics/p.md"
out="$(cd "${X}" && env -u SWARM_PROJECT -u HERDR_ENV PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" next 2>&1)" || true
check "next's gate line for a later epic agreed today, on a board outside a repo, names no board PR" \
  grep -qxF '  later epic: p (set it active with agreed: <today> to start it)' <<< "${out}"
# A draft under lead_epics = on is the lead's: next's gate line says so, and the arm reads the setting
# through swarm.sh config, which takes the default and a bad value as swarm.sh does, not from the file.
printf -- '---\nstatus: draft\n---\n\n# e\n' > "${P}/docs/epics/e.md"
printf 'merge = human\nlead_epics = on\n' > "${P}/.claude/swarm/config"
out="$(cd "${P}" && env -u SWARM_PROJECT -u HERDR_ENV PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" next 2>&1)" || true
check "next's gate line for a draft under lead_epics = on says the lead sets it active" \
  grep -qxF '  draft epic: e, the lead sets it active (lead_epics = on)' <<< "${out}"
# shellcheck disable=SC2016 # the backticks are the Markdown's own
check "the gate handler reads lead_epics with swarm.sh config" grep -qF '`lead_epics` is `on` (`swarm.sh config lead_epics` prints it)' <<< "${gate}"
# shellcheck disable=SC2016 # the backticks are the Markdown's own
check "the gate handler names next's lead line for a draft" grep -qF '`draft epic: <slug>, the lead sets it active (<why>)`' <<< "${gate}"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
