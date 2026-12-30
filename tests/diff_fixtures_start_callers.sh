# shellcheck shell=bash
# diff_fixtures_start_callers.sh — tests/speed_run.sh's fixtures for start_agent's callers other than
# `swarm.sh agent` (tests/diff_fixtures_start.sh has that one), each of which passes start_agent its own
# arguments: `swarm.sh story` (build_story: OUTER_START_RETRY and its own retry, the story's env: names),
# `swarm.sh review-agent` (OUTER_START_RETRY, its tee of start_agent's stderr), `swarm.sh conduct`
# (PANE_WORKSPACE, the conductor's workspace), `swarm.sh step-up` (a rung's model, start_agent's 8th
# argument), `swarm.sh restart` with no session to resume (restart_fresh) and codex-review's fallback
# reviewer (codexreview's Fallback). A base and a head that port the start must print the same lines, exit the
# same way, write the same files and make the same herdr and gh calls. Each fixture runs in
# callers_project's project with diff_fixtures_start.sh's herdr and claude stubs, whose session ids and
# readiness markers speed_run.sh masks. speed_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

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

# callers_worktree — story s's worktree ROOT/proj-wt/s on story/s at origin/main, which gh's pr view
# gives as CALLERS_PR's head.
callers_worktree() {
  callers_git -C "${P}" worktree add -q -b story/s "${ROOT}/proj-wt/s" origin/main 2>/dev/null
  echo "pr view|$(git -C "${P}" rev-parse HEAD)" >> "${ROOT}/gh"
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
