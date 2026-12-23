# shellcheck shell=bash
# diff_fixtures_start_callers.sh — tests/diff_run.sh's fixtures for start_agent's callers other than
# `swarm.sh agent` (tests/diff_fixtures_start.sh has that one), each of which passes start_agent its own
# arguments: `swarm.sh story` (build_story: OUTER_START_RETRY and its own retry, the story's env: names),
# `swarm.sh review-agent` (OUTER_START_RETRY, its tee of start_agent's stderr), `swarm.sh conduct`
# (PANE_WORKSPACE, the conductor's workspace), `swarm.sh step-up` (a rung's model, start_agent's 8th
# argument), `swarm.sh restart` with no session to resume (restart_fresh) and codex-review's fallback
# reviewer (codexreview's Fallback). A base and a head that port the start must print the same lines, exit the
# same way, write the same files and make the same herdr and gh calls. Each fixture runs in
# callers_project's project with diff_fixtures_start.sh's herdr and claude stubs, whose session ids and
# readiness markers diff_run.sh masks. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# CALLERS_GIT_DATE: every fixture commit's date, so both trees' commits, which briefs name, have the same ids.
CALLERS_GIT_DATE=2026-11-01T00:00:00Z
# CALLERS_PR: the PR review-agent reviews.
CALLERS_PR=https://github.com/o/proj/pull/7

# callers_git <args> — git with a fixed name, email and date, no signing and no config of the user's.
callers_git() {
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_DATE="${CALLERS_GIT_DATE}" \
    GIT_COMMITTER_DATE="${CALLERS_GIT_DATE}" git -c user.name=t -c user.email=t@t -c init.defaultBranch=main \
    -c commit.gpgsign=false "$@"
}

# callers_project <status> <kind> [config line]... — the project ROOT/proj (P), a clone of
# ROOT/origin.git with one commit on main, its config the [config line]s, the brief ROOT/brief.md, and
# story s of epic e with <status>, <kind> and env: [FX_TOKEN], whose Done when has one item. The herdr stub (state in ROOT/h, H), the
# claude stub and the tree's binary as start_project makes them; a gh stub that answers each call with
# ROOT/gh's lines for it (`<call words>|<reply>`, the first whose words start the call), else exits 1.
# The command runs from the project in herdr pane w:lead of workspace w with no herdr socket, with
# FX_TOKEN set and naps cut to their floor. FX_CMD is the fixture's.
callers_project() {
  local status="$1" kind="$2"; shift 2
  P="${ROOT}/proj" H="${ROOT}/h"
  callers_git init -q --bare "${ROOT}/origin.git"
  callers_git clone -q "${ROOT}/origin.git" "${P}" 2>/dev/null
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/docs/epics" "${H}"
  printf '%s\n' "$@" > "${P}/.claude/swarm/config"
  printf '%s\n' --- "status: ${status}" "kind: ${kind}" "epic: e" "env: [FX_TOKEN]" "touches: [a.sh]" --- "" "# s" "" \
    "**Done when:**" "- s holds" > "${P}/docs/stories/s.md"
  printf '%s\n' --- "status: active" --- "" "# e" > "${P}/docs/epics/e.md"
  printf '%s\n' "Build story s." > "${ROOT}/brief.md"
  printf '%s\n' '.swarm/' > "${P}/.gitignore"
  callers_git -C "${P}" add -A
  callers_git -C "${P}" commit -qm init
  callers_git -C "${P}" push -q origin main 2>/dev/null
  start_herdr_stub "${ROOT}/herdr-stub" "${H}"
  start_claude_stub "${ROOT}/bin"
  : > "${ROOT}/gh"
  { printf '#!/bin/sh\nF=%q\n' "${ROOT}/gh"
    cat <<'STUB'
while IFS='|' read -r w r; do case "$* " in "$w "*) printf '%s\n' "$r"; exit 0 ;; esac; done < "$F"
exit 1
STUB
  } > "${ROOT}/gh-stub"
  chmod +x "${ROOT}/gh-stub"
  start_bin
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"; FX_GH="${ROOT}/gh-stub"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:lead FX_TOKEN=fx
    SWARM_SLEEP_SCALE=0.01 GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1)
}

# A build of story s whose first pane's shell never prints the marker: with OUTER_START_RETRY,
# start_agent tries no fresh pane of its own and dies, the pane closed; build_story logs a story event
# ending (try 1 of 3), naps, and starts it again in a fresh pane, which takes it. The launch wrapper
# exports FX_TOKEN, the story's env: name.
fx_start_story() {
  callers_project ready code
  echo 1 > "${H}/mark-fail"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" story s)
  FX_CALLS=("herdr pane wait-output" "herdr pane close w:1" "herdr agent start s" "herdr agent prompt")
}

# callers_worktree — story s's worktree ROOT/proj-wt/s on story/s at origin/main, which gh's pr view
# gives as CALLERS_PR's head.
callers_worktree() {
  callers_git -C "${P}" worktree add -q -b story/s "${ROOT}/proj-wt/s" origin/main 2>/dev/null
  echo "pr view|$(git -C "${P}" rev-parse HEAD)" >> "${ROOT}/gh"
}

# A review agent on story s's PR whose first pane's shell never prints the marker: with
# OuterRetry, the start dies, its stderr handed to reviewagent's StartFailed, which closes nothing
# more and ends (try 1 of 3); review-agent's start logs a review-agent event, naps, and starts it again in a
# fresh pane, which takes it, then records the PR's head.
fx_start_review_agent() {
  callers_project review code
  callers_worktree
  echo 1 > "${H}/mark-fail"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" review-agent s "${CALLERS_PR}")
  FX_CALLS=("gh pr view" "herdr pane wait-output" "herdr agent start review-s" "herdr agent prompt")
}

# The conductor of epic e: with no workspace yet, epic_workspace makes `proj · e` (L), and
# PANE_WORKSPACE opens the conductor's pane there, not in the lead's workspace w; its placeholder tab
# L:t is closed as the command exits.
fx_start_conduct() {
  callers_project ready code
  FX_CMD=(bash "${TREE}/bin/swarm.sh" conduct e)
  FX_CALLS=("herdr workspace create" "herdr tab create --workspace L" "herdr agent start conduct-e" "herdr tab close L:t")
}

# callers_builder <model> <session> — story s's worktree, and its builder's agents.tsv line: role
# <kind>'s builder (the story's kind) on <model> with <session> (- for none), which herdr no longer lists.
# gh lists no PR on story/s.
callers_builder() {
  callers_worktree
  mkdir -p "${P}/.swarm"
  printf '2026-11-01\t%s\ts\tclaude\t%s\tmedium\t%s\n' "$(sed -n 's/^kind: //p' "${P}/docs/stories/s.md")" "$1" "$2" \
    > "${P}/.swarm/agents.tsv"
  echo "pr list|[]" >> "${ROOT}/gh"
}

# A step-up of docs story s, built on sonnet, with escalate_ladder sonnet,opus: the rung is docs on opus
# (start_agent's 8th argument) at docs' own effort, in a fresh pane in tab e, with a handover brief.
fx_start_step_up() {
  callers_project ready docs "escalate_ladder = sonnet,opus"
  callers_builder sonnet -
  FX_CMD=(bash "${TREE}/bin/swarm.sh" step-up s no-pr)
  FX_CALLS=("gh pr list" "herdr agent start s --kind claude --pane w:1 --timeout 60000 -- --session-id <uuid-1> --model opus")
}

# A restart of story s whose builder, on sonnet, recorded no session: restart_fresh starts a fresh code
# builder on sonnet (start_agent's 8th argument, below code's own opus) with a handover brief.
fx_start_restart_fresh() {
  callers_project ready code
  callers_builder sonnet -
  FX_CMD=(bash "${TREE}/bin/swarm.sh" restart s)
  FX_CALLS=("gh pr list" "herdr agent start s --kind claude --pane w:1 --timeout 60000 -- --session-id <uuid-1> --model sonnet")
}

# codex-review for story s, from the project, with codex at its usage limit and fallback_reviewer =
# sonnet: codexreview's Fallback starts fallback-s (role review-fallback, with no file tools, commit or push) in
# a tab of its own, from the background; herdr writes its findings file once the brief is sent, and the
# command prints it under the fallback's line, then closes the agent. Its stderr goes through a sed
# that masks the seconds the fallback has (`within <n> s`), which is codex_minutes less the whole
# seconds codex took, so a and b can differ by one; the command is exec'd, so it is still the run's top.
# shellcheck disable=SC2016 # the inner bash expands $@
fx_start_fallback() {
  callers_project ready code "fallback_reviewer = sonnet"
  printf '%s\n' '#!/bin/sh' "echo \"ERROR: You've hit your usage limit.\"" 'exit 1' > "${ROOT}/bin/codex"
  { printf '#!/bin/sh\n'
    printf 'case "$1 $2" in "agent prompt") mkdir -p %q && echo "No findings." > %q ;; esac\n' \
      "${P}/.swarm/reviews/fallback" "${P}/.swarm/reviews/fallback/s.md"
    printf 'exec %q "$@"\n' "${ROOT}/herdr-stub"
  } > "${ROOT}/herdr-fallback"
  chmod +x "${ROOT}/bin/codex" "${ROOT}/herdr-fallback"
  FX_HERDR="${ROOT}/herdr-fallback"
  FX_ENV+=(SWARM_STORY=s SWARM_CODEX_SECONDS=600)
  FX_CMD=(bash -c 'exec 2> >(sed -E "s/within [0-9]+ s$/within <n> s/" >&2); exec bash "$@"' _
    "${TREE}/bin/swarm.sh" codex-review main)
  FX_CALLS=("herdr tab create --workspace w --cwd <root>/proj --label fallback-s" "herdr agent start fallback-s" "herdr agent prompt")
}
