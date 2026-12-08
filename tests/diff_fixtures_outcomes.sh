# shellcheck shell=bash
# diff_fixtures_outcomes.sh — tests/diff_run.sh's fixtures for swarm.sh outcomes, and for flow's sections
# that read outcomes' rows. Each runs on outcomes_scene's project, with TZ=UTC and SWARM_DASH_NOW
# pinning today, so a build with no session log starts at a known time and the recurring block and
# rework read the same day on each tree. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# OUTCOMES_NOW: today, 2026-11-20T12:00:00Z in epoch seconds, as SWARM_DASH_NOW takes it.
OUTCOMES_NOW=1795176000
# OUTCOMES_LONG: a slug past the 32 characters agents.tsv keeps of a name; OUTCOMES_CUT is what it keeps.
OUTCOMES_LONG=outcomes-story-with-a-name-past-thirty-two
OUTCOMES_CUT="${OUTCOMES_LONG:0:32}"
OUTCOMES_PR=https://github.com/o/r/pull

# outcomes_git <date> <git args>... — git in the project, with no user config, a fixed author and
# both dates pinned to <date>, so each commit is the same on each tree and no signer is asked.
outcomes_git() {
  local when="$1"; shift
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t \
    GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t GIT_AUTHOR_DATE="${when}" GIT_COMMITTER_DATE="${when}" \
    git -C "${ROOT}/proj" "$@"
}

# outcomes_story <slug> <status> <front matter line>... — a story file on the board.
outcomes_story() {
  local slug="$1" status="$2"; shift 2
  printf '%s\n' '---' "$@" "status: ${status}" '---' '' "# ${slug}" > "${ROOT}/proj/docs/stories/${slug}.md"
}

# outcomes_session <file> <slug> <start> <message id> <model> <input> <output> [pull URL...] — a session
# log: a first line with the worktree cwd and the start, one turn with its usage, then a tool result
# naming each URL, as gh pr create prints it.
outcomes_session() {
  local u cwd="${ROOT}/proj-wt/$2"
  mkdir -p "$(dirname "$1")"
  {
    printf '{"type":"user","cwd":"%s","timestamp":"%s"}\n' "${cwd}" "$3"
    printf '{"cwd":"%s","timestamp":"%s","message":{"id":"%s","model":"%s","usage":{"input_tokens":%s,"cache_creation_input_tokens":1000,"cache_read_input_tokens":20000,"output_tokens":%s}}}\n' \
      "${cwd}" "$3" "$4" "$5" "$6" "$7"
    for u in "${@:8}"; do printf '{"type":"user","message":{"content":[{"type":"tool_result","content":"%s\\n"}]}}\n' "${u}"; done
  } > "$1"
}

# outcomes_rows_to <file> <row>... — write a TSV file, each <row> a line with | between its cells.
outcomes_rows_to() {
  local f="$1" r; shift
  for r in "$@"; do printf '%s\n' "${r//|/$'\t'}"; done > "${f}"
}

# outcomes_scene — the project every fixture here reads, with the command's cwd in it and FX_GH the
# stub below. Its builders, in agents.tsv:
#   alpha    one build, epic e1, readied by a board commit under e1's conductor run: held and
#            ready_wait, a PR whose review, tells and checks split time_in_state, review rounds after
#            its green, a subagents/ folder beside its session log; a merge deleted its story
#   beta     a step-up pair (sonnet, then opus), readied by an unblock event; a later fix PR names its
#            PR (rework 1); the opus build's log holds a sidechain turn
#   gamma    a retry after a close:stalled, its first session only in close's .jsonl.gz copy; readied,
#            then blocked by a board commit before it started (held unknown); an escaped finding
#            reworks its PR
#   delta    a build after e2's conductor run ended in a report (held 0), then an escalate build with
#            an escalate, dialog, escalated and reset, after its PR merged
#   OUTCOMES_LONG  a slug past 32 characters: a build whose log names it, then an escalate build with
#            no session log, kept under the cut name, whose escalate cycle ends in a drop
# plus a conductor, which is no builder. events.tsv holds each tell kind, a refused tell, a bare review
# and one that names its PR, review-agent and review-agent:next rounds, and a line whose time does not
# parse. findings.tsv holds fixed, declined and escaped rows, and test-gap fixed on 3 PRs today, whose
# check story a merge deleted.
outcomes_scene() {
  local P="${ROOT}/proj" S="${ROOT}/claude-config/projects/p" side kept merge
  mkdir -p "${P}/.claude/swarm" "${P}/.swarm/sessions" "${P}/docs/stories" "${ROOT}/bin"
  : > "${P}/.claude/swarm/config"
  outcomes_git 2026-11-01T08:00:00Z init -q
  outcomes_story alpha ready "kind: code" "risk: low" "epic: e1"
  outcomes_story beta draft "kind: code" "epic: e1"
  outcomes_story gamma ready "kind: code" "epic: e2"
  outcomes_story delta ready "kind: code" "risk: high" "epic: e2"
  outcomes_story "${OUTCOMES_LONG}" ready "kind: docs" "epic: e2"
  outcomes_story check-test-gap ready "kind: code" "checks: test-gap"
  outcomes_git 2026-11-01T08:00:00Z add -A
  outcomes_git 2026-11-01T08:00:00Z commit -qm "Add the stories"
  outcomes_story gamma blocked "kind: code" "epic: e2"
  outcomes_git 2026-11-05T09:00:00Z commit -qam "Block gamma"
  # A merge commit whose second parent deletes alpha and the check story, as a PR merge does.
  outcomes_git 2026-11-10T12:00:00Z rm -q docs/stories/alpha.md docs/stories/check-test-gap.md
  kept="$(outcomes_git 2026-11-10T12:00:00Z write-tree)"
  side="$(outcomes_git 2026-11-10T11:00:00Z commit-tree "${kept}" -p HEAD -m "Finish alpha and the test-gap check")"
  merge="$(outcomes_git 2026-11-10T12:00:00Z commit-tree "${kept}" -p HEAD -p "${side}" -m "Merge pull request #8 from o/story/check-test-gap")"
  outcomes_git 2026-11-10T12:00:00Z update-ref HEAD "${merge}"

  outcomes_session "${S}/sa.jsonl" alpha 2026-11-02T10:00:00Z m-sa claude-opus-5-5 100000 10000 "${OUTCOMES_PR}/1"
  outcomes_session "${S}/sa/subagents/agent-1.jsonl" alpha 2026-11-02T10:30:00Z m-sa-sub claude-haiku-5-5 200000 5000
  outcomes_session "${S}/sb1.jsonl" beta 2026-11-04T09:00:00Z m-sb1 claude-sonnet-5-5 50000 5000
  outcomes_session "${S}/sb2.jsonl" beta 2026-11-04T11:00:00Z m-sb2 claude-opus-5-5 80000 8000 "${OUTCOMES_PR}/2"
  printf '{"isSidechain":true,"message":{"id":"m-sb2-side","model":"claude-sonnet-5-5","usage":{"input_tokens":30000,"output_tokens":3000}}}\n' >> "${S}/sb2.jsonl"
  outcomes_session "${ROOT}/sg1.jsonl" gamma 2026-11-06T09:00:00Z m-sg1 claude-opus-5-5 60000 6000
  gzip -n -c "${ROOT}/sg1.jsonl" > "${P}/.swarm/sessions/gamma-sg1.jsonl.gz"
  rm "${ROOT}/sg1.jsonl"
  outcomes_session "${S}/sg2.jsonl" gamma 2026-11-07T09:00:00Z m-sg2 claude-opus-5-5 70000 7000 "${OUTCOMES_PR}/3"
  outcomes_session "${S}/sd1.jsonl" delta 2026-11-08T09:00:00Z m-sd1 claude-opus-5-5 90000 9000 "${OUTCOMES_PR}/4"
  outcomes_session "${S}/sd2.jsonl" delta 2026-11-16T09:00:00Z m-sd2 claude-fable-5-2 40000 4000 "${OUTCOMES_PR}/4"
  outcomes_session "${S}/sl1.jsonl" "${OUTCOMES_LONG}" 2026-11-11T09:00:00Z m-sl1 claude-opus-5-5 20000 2000 "${OUTCOMES_PR}/5"

  outcomes_rows_to "${P}/.swarm/agents.tsv" \
    "2026-11-02|code|alpha|claude|opus|high|sa" \
    "2026-11-01|conduct|conduct-e1|claude|opus|high|sc" \
    "2026-11-04|code-sonnet|beta|claude|sonnet|medium|sb1" \
    "2026-11-04|code|beta|claude|opus|high|sb2" \
    "2026-11-06|code|gamma|claude|opus|high|sg1" \
    "2026-11-07|code|gamma|claude|opus|high|sg2" \
    "2026-11-08|code|delta|claude|opus|high|sd1" \
    "2026-11-11|code-risky|${OUTCOMES_CUT}|claude|opus|xhigh|sl1" \
    "2026-11-16|escalate|delta|claude|fable|xhigh|sd2" \
    "2026-11-16|escalate|${OUTCOMES_CUT}|claude|fable|xhigh|-"
  outcomes_rows_to "${P}/.swarm/events.tsv" \
    "2026-11-01T09:00:00Z|conduct|e1|w:1|ok" \
    "2026-11-01T09:00:00Z|conduct|e2|w:1|ok" \
    "2026-11-02T11:00:00Z|tell:nudge|alpha|w:1|ok" \
    "2026-11-02T11:30:00Z|tell:resume|alpha|w:1|ok" \
    "2026-11-02T12:40:00Z|review-agent|alpha|w:1|ok" \
    "2026-11-02T13:00:00Z|tell:findings|alpha|w:1|ok" \
    "2026-11-02T13:10:00Z|tell|alpha|w:1|ok" \
    "2026-11-02T13:20:00Z|tell:findings|alpha|w:1|swarm: alpha is still working" \
    "2026-11-02T13:40:00Z|review-agent:next|alpha|w:1|ok (round 2)" \
    "2026-11-02T14:00:00Z|review|alpha|w:1|ok (${OUTCOMES_PR}/1)" \
    "2026-11-02T15:10:00Z|close|alpha|w:1|ok" \
    "2026-11-03T10:00:00Z|unblock|beta|w:1|ok" \
    "2026-11-04T11:00:00Z|escalate|beta|w:1|ok (stalled: sonnet -> opus)" \
    "2026-11-05T00:00:00Z|report|e2|w:1|ok (2026-11-05T00:00:00Z)" \
    "2026-11-06T11:00:00Z|close:stalled|gamma|w:1|ok" \
    "2026-11-07T11:30:00Z|review|gamma|w:1|ok" \
    "2026-11-16T00:00:30Z|escalate|${OUTCOMES_LONG}|w:1|ok (attempt 2)" \
    "2026-11-16T02:00:00Z|drop|${OUTCOMES_LONG}|w:1|ok" \
    "2026-11-16T08:59:00Z|escalate|delta|w:1|ok (attempt 2)" \
    "2026-11-16T09:05:00Z|dialog|delta|w:1|ok (accepted)" \
    "2026-11-16T09:10:00Z|escalated|delta|w:1|ok" \
    "2026-11-16T09:30:00Z|reset|delta|w:1|ok" \
    "yesterday|tell:nudge|alpha|w:1|ok"
  outcomes_rows_to "${P}/.swarm/findings.tsv" \
    "2026-11-02|missing-case|${OUTCOMES_PR}/1|the retry is untested|fixed|codex" \
    "2026-11-02|nit|o/r#1|a name could be shorter|declined|fallback|nit|1|" \
    "2026-11-09|regression|o/r#3|the merge broke the retry|escaped|escaped" \
    "2026-11-20|test-gap|o/r#1|no test for the cut|fixed|codex" \
    "2026-11-20|test-gap|o/r#2|no test for the rung|fixed|codex" \
    "2026-11-20|test-gap|${OUTCOMES_PR}/4|no test for the reset|fixed|code-review"

  # gh's answers: per story, `gh pr list --head story/<slug>` as its --jq prints it (url, state,
  # mergedAt, createdAt, main_merges, checks, commits, closedAt, checks still running), and rework's
  # merged search of o/r, where #9 fixes #2.
  # shellcheck disable=SC2016 # the stub's own shell expands $3 and $4
  printf '%s\n' '#!/bin/sh' '[ "$1 $2" = "pr list" ] || exit 1' 'case "$3 $4" in' \
    "  '--head story/alpha') printf '${OUTCOMES_PR}/1\\tMERGED\\t2026-11-02T15:00:00Z\\t2026-11-02T12:00:00Z\\t1\\t2026-11-02T12:05:00Z/2026-11-02T12:35:00Z/SUCCESS;2026-11-02T12:06:00Z//SUCCESS\\t2026-11-02T11:50:00Z;2026-11-02T13:30:00Z\\t2026-11-02T15:00:00Z\\t0\\n' ;;" \
    "  '--head story/beta') printf '${OUTCOMES_PR}/2\\tMERGED\\t2026-11-05T10:00:00Z\\t2026-11-04T12:00:00Z\\t0\\t2026-11-04T12:05:00Z/2026-11-04T12:25:00Z/SUCCESS\\t2026-11-04T11:50:00Z\\t2026-11-05T10:00:00Z\\t0\\n' ;;" \
    "  '--head story/gamma') printf '${OUTCOMES_PR}/3\\tMERGED\\t2026-11-07T12:00:00Z\\t2026-11-07T10:00:00Z\\t0\\t2026-11-07T10:05:00Z/2026-11-07T10:20:00Z/SUCCESS\\t2026-11-07T09:50:00Z\\t2026-11-07T12:00:00Z\\t0\\n' ;;" \
    "  '--head story/delta') printf '${OUTCOMES_PR}/4\\tMERGED\\t2026-11-08T15:00:00Z\\t2026-11-08T11:00:00Z\\t0\\t2026-11-08T11:05:00Z/2026-11-08T11:30:00Z/FAILURE\\t2026-11-08T10:50:00Z\\t2026-11-08T15:00:00Z\\t0\\n' ;;" \
    "  '--head story/${OUTCOMES_LONG}') printf '${OUTCOMES_PR}/5\\tMERGED\\t2026-11-17T10:00:00Z\\t2026-11-11T10:00:00Z\\t0\\t\\t2026-11-11T09:50:00Z\\t2026-11-17T10:00:00Z\\t0\\n' ;;" \
    "  '-R o/r') echo '[{\"url\":\"${OUTCOMES_PR}/9\",\"mergedAt\":\"2026-11-06T10:00:00Z\",\"title\":\"Fix the rung\",\"body\":\"Fixes ${OUTCOMES_PR}/2\",\"files\":[{\"path\":\"bin/a.sh\"}]},{\"url\":\"${OUTCOMES_PR}/1\",\"mergedAt\":\"2026-11-02T15:00:00Z\",\"title\":\"Alpha\",\"body\":\"\",\"files\":[]}]' ;;" \
    'esac' > "${ROOT}/bin/gh"
  chmod +x "${ROOT}/bin/gh"
  FX_CWD="${P}"; FX_GH="${ROOT}/bin/gh"
  FX_ENV=(TZ=UTC SWARM_DASH_NOW="${OUTCOMES_NOW}")
  # Every builder's slug is asked for, the cut name too, as a build with no log keeps it. A named call
  # matches a line's start up to a space, so the merged search's range, after --json, is the calls
  # stream's to compare.
  FX_CALLS=("gh pr list --head story/alpha" "gh pr list --head story/beta" "gh pr list --head story/gamma"
    "gh pr list --head story/delta" "gh pr list --head story/${OUTCOMES_LONG}" "gh pr list --head story/${OUTCOMES_CUT}"
    "gh pr list -R o/r --state merged --limit 1000")
}

# Every row and the recurring block.
fx_outcomes() { outcomes_scene; FX_CMD=(bash "${TREE}/bin/swarm.sh" outcomes); }
# --since leaves the earlier rows out and bounds rework: delta's escalate build is in the window, but
# its PR merged more than REWORK_DAYS before it, so its rework is unknown (empty), where fx_outcomes
# has 0, and no merged search is made. Only the two slugs built in the window are asked for.
fx_outcomes_since() {
  outcomes_scene
  FX_CALLS=("gh pr list --head story/delta" "gh pr list --head story/${OUTCOMES_CUT}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" outcomes --since 2026-11-16)
}
# Every gh call fails (no FX_GH): no PR, so no rework search, and every row and the block still print.
fx_outcomes_gh_down() {
  outcomes_scene
  FX_GH=""
  FX_CALLS=("${FX_CALLS[@]:0:6}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" outcomes)
}
# flow over outcomes' rows: time_in_state reads the phases, held_min, ready_wait_min and
# green_to_review_min; model_fit reads cost, rework and the subagent columns. Neither calls gh, so the
# calls are outcomes'.
fx_outcomes_flow() {
  outcomes_scene
  FX_ENV+=(SWARM_FLOW_SECTIONS="time_in_state model_fit")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since 2026-11-01)
}
