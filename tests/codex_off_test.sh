#!/usr/bin/env bash
# codex_off_test.sh — codex = off, for a project whose PRs already have a review bot. The builder's brief
# names no codex-review and has the PR body say `codex: off (review bot)`. codex-review prints
# `codex skipped: off`, exits 0 and starts no codex, for a story or none (a planning pass's, or a call by
# hand). The review agent's brief triages the review bot from both comment stores, after a wait for
# the bot's review bounded by codex_minutes, which the binary's _bot-review runs (internal/review's
# BotWait, whose Go tests time it). With codex on, set or not, both briefs keep the codex loop, and
# both end the round's last gate with the PR's open review-bot threads. codex is a stub on PATH.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo "no, got: $2"; fi; }
lacks() { if grep -qF -- "$1" <<< "$2"; then echo "has '$1'"; else echo yes; fi; }

# The codex on PATH: it logs each call as one line (its first two words: a story's prompt spans lines),
# so a run that starts codex leaves a line in codex-calls.
BIN="${ROOT}/bin"; mkdir -p "${BIN}"
# shellcheck disable=SC2016 # the stub's own $1 and $2, expanded when it runs
printf '#!/bin/sh\necho "$1 $2" >> "%s/codex-calls"\necho "codex reviewed"\n' "${ROOT}" > "${BIN}/codex"
chmod +x "${BIN}/codex"

p="${ROOT}/proj"; PR=https://github.com/o/r/pull/7; HEAD_SHA=0123456789abcdef0123456789abcdef01234567
mkdir -p "${p}/.claude/swarm" "${p}/docs/stories"
git -c init.defaultBranch=main init -q "${p}"
printf '%s\n' --- "status: ready" "kind: code" "touches: [x.sh]" --- "" "# s1" "" "**Done when:**" "- it holds" > "${p}/docs/stories/s1.md"
cfg() { printf '%s\n' "$@" > "${p}/.claude/swarm/config"; }
# sw <arg>... — swarm.sh in the project, with none of the caller's story, PR or agent.
sw() { (cd "${p}" && env -u SWARM_PROJECT -u HERDR_ENV -u SWARM_STORY -u SWARM_PR -u SWARM_AGENT PATH="${BIN}:${PATH}" bash "${SWARM}" "$@" 2>&1); }
builder() { sw _brief s1; }
reviewer() { sw _review-brief s1 "${PR}" main "${p}/.swarm/reviews/s1.md" "${HEAD_SHA}" "${1:-1}"; }
flat() { tr -s '[:space:]' ' ' <<< "$1"; }
# review [story] — codex-review main, for that story when one is named: sets out and rc, and calls,
# the codex calls it made.
review() {
  rm -f "${ROOT}/codex-calls"; rc=0
  out="$(cd "${p}" && env -u SWARM_PROJECT -u HERDR_ENV -u SWARM_STORY -u SWARM_PR -u SWARM_AGENT ${1:+"SWARM_STORY=$1"} \
    SWARM_CODEX_SECONDS=30 PATH="${BIN}:${PATH}" bash "${SWARM}" codex-review main 2>&1)" || rc=$?
  calls=0; [[ ! -f "${ROOT}/codex-calls" ]] || calls="$(wc -l < "${ROOT}/codex-calls" | tr -d ' ')"
}

SW="SWARM_PROJECT=${p} ${SWARM}"
LOOP="Run \`SWARM_STORY=s1 ${SW} codex-review main\` before committing; fix real findings, decline nits with a reason, converge on one clean pass, and record the loop in the PR body."
BODY_GATE="Then check the PR body, the round's last gate."
BOT_GATE="Then triage the review bot, the round's last gate."
ON_ROUND="its gates are the green step, the dropped-lines check and the PR body's codex loop, and you run no codex: the builder ran it."
OFF_ROUND="its gates are the green step, the dropped-lines check and the review bot's comments, and you run no codex: codex is off."

# --- codex on, by default and when set: the builder runs codex on its story and records the loop, and the
# review agent checks the PR body for it. If on came to differ from no setting, or a brief lost its codex
# loop, a project that never set codex would lose codex's review, and this goes red.
cfg ""
b_default="$(builder)"; r_default="$(reviewer)"; r2_default="$(reviewer 2)"
cfg "codex = on"
check "codex = on gives the same builder, review and round-2 briefs as no setting" "same|same|same" \
  "$([[ "$(builder)" == "${b_default}" ]] && echo same || echo differ)|$([[ "$(reviewer)" == "${r_default}" ]] && echo same || echo differ)|$([[ "$(reviewer 2)" == "${r2_default}" ]] && echo same || echo differ)"
check "with codex on, the builder runs codex-review on its story before it commits and records the loop" "yes|yes" \
  "$(has "${LOOP}" "$(flat "${b_default}")")|$(lacks "codex: off (review bot)" "${b_default}")"
check "with codex on, the review agent's last gate is the PR body's codex loop, with no review bot step" "yes|yes|yes|yes" \
  "$(has "${BODY_GATE}" "${r_default}")|$(has "${ON_ROUND}" "${r2_default}")|$(lacks "${BOT_GATE}" "${r_default}")|$(lacks "issues/7/comments" "${r_default}")"
review s1
check "with codex on, codex-review for a story runs codex (the stub logs its call)" "0|1" "${rc}|${calls}"

# --- codex off: no codex in the builder's brief, a PR body line in its place, and codex-review for a
# story a no-op. If story_brief kept its codex loop, or codex-review ran codex anyway, a project with a
# review bot would pay for both reviews, and this goes red.
cfg "codex = off" "codex_minutes = 7"
b_off="$(builder)"
check "with codex off, the builder's brief names no codex-review and has the PR body say codex: off (review bot)" "0|yes" \
  "$(grep -c 'codex-review' <<< "${b_off}" || true)|$(has "Write \`codex: off (review bot)\` in the PR body, where the record of a codex loop would go." "$(flat "${b_off}")")"
review s1
check "with codex off, codex-review for a story prints codex skipped: off, exits 0 and starts no codex" "codex skipped: off|0|0" \
  "${out}|${rc}|${calls}"
check "its events.tsv line says codex=off, for that story" "yes|yes" \
  "$(has "codex=off" "$(grep -F codex-review "${p}/.swarm/events.tsv" | tail -1)")|$(has "slug=s1" "$(grep -F codex-review "${p}/.swarm/events.tsv" | tail -1)")"
# The bare call, as a planning pass or a call by hand makes it: codex = off holds for it too.
review
check "with codex off, codex-review main with no story prints codex skipped: off, exits 0 and starts no codex" "codex skipped: off|0|0" \
  "${out}|${rc}|${calls}"

# --- codex off: the review agent triages the review bot in codex's place. If its brief kept the PR body
# check, it would stop every PR for a codex loop no builder ran; if it read one store only, or waited
# with no bound, bot findings would be missed or the review would hang. Each goes red here.
r_off="$(reviewer)"; f_off="$(flat "${r_off}")"
check "with codex off, the review agent's last gate is the review bot, not the PR body's codex loop" "yes|yes|yes" \
  "$(has "${BOT_GATE}" "${r_off}")|$(lacks "${BODY_GATE}" "${r_off}")|$(has "${OFF_ROUND}" "$(reviewer 2)")"
# A finding the builder left open must come back on the next round, or a partial fix passes unseen.
check "it reads both comment stores, triages each bot comment as a finding from ci, skips one that raises no point, and keeps an open one" "yes|yes|yes|yes|yes" \
  "$(has "\`gh api --paginate repos/o/r/issues/7/comments\` (the PR's conversation) and \`gh api --paginate repos/o/r/pulls/7/comments\` (the inline comments, each on a file:line)" "${f_off}")|$(has "Each comment there by a bot that raises a point about the PR's code is a finding from ci: read the code it names to judge it, then fix or decline it as any finding below, logged with \`--reviewer ci\`." "${f_off}")|$(has "One that raises no point about the code (a summary, a walkthrough, a status or usage notice) is no finding: never nudge, rebut or log it." "${f_off}")|$(has "Log a review bot's finding as fixed once the code it names, read at that head, no longer has what the bot raised." "${f_off}")|$(has "One you logged as fixed or declined in an earlier round of this session is done: skip it. One you sent the builder that is still open is a finding again." "${f_off}")"
check "its wait for the bot's review is bounded by codex_minutes, and with none it goes on and hands over no review bot review on the head" "yes|yes|yes" \
  "$(has "First wait for a bot's review of ${HEAD_SHA}, for at most 7 minutes (\`codex_minutes\`), with this one command in the background (Bash run_in_background)" "${f_off}")|$(has "On that line, go on without a review, and pass the line on, as your review's second line and in your reply" "${f_off}")|$(has "when no bot review of ${HEAD_SHA} came in time, its second is \`no review bot review on ${HEAD_SHA}\`." "${f_off}")"

# The wait is the binary's (internal/review's BotWait; its Go tests time it on a fake clock). If the brief
# gave the old shell loop, or a command that names another PR or head, the agent would wait on nothing.
check "the brief gives the wait as one command on its own line: _bot-review on the PR and its head" "1|yes" \
  "$(grep -cxF "\`${SW} _bot-review ${PR} ${HEAD_SHA}\`" <<< "${r_off}" || true)|$(lacks 'r=""; ok=""' "${r_off}")"
# A review bot's inline thread left open is a point nobody answered. With codex on, nothing else reads a
# bot's comments, so if either brief lost the threads step, a pass could come with one open: red here.
check "with codex on or off, the round's last gate ends with the PR's open review-bot threads, resolved once logged" "yes|yes|yes" \
  "$(has "run \`${SW} _review-threads ${PR}\`." "$(flat "${r_default}")")|$(has "run \`${SW} _review-threads ${PR}\`." "${f_off}")|$(has "\`${SW} _review-threads --resolve ${PR} <id> <that file>\`" "${f_off}")"
check "the brief stops on a second failed wait, and on a comment store that cannot be read twice" "yes|yes" \
  "$(has "It prints \`could not read the reviews of ${HEAD_SHA}\` and exits 1 when every read of GitHub failed, which is no answer: run it once more, and on a second such line stop with that line as the why, as above." "${f_off}")|$(has "When one of these reads fails, run it once more: a second failure leaves the bots' findings unread, so stop with \`stopped: could not read the bots' comments: <gh's last line>\`, as above." "${f_off}")"

if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
