# shellcheck shell=bash
# diff_fixtures_clash.sh — tests/diff_run.sh's fixtures for the name clash check every agent start runs
# (internal/start's Start, and start_conductor's through free_agent_name): herdr refuses a name past 32
# characters, so two full names that share their first 32 share one herdr agent, and a start whose cut
# another of the project's agents runs under, with another full name, is refused before its name is
# freed, naming the command (`<command>: <full> would run as <cut>, its first 32 characters ...`), and
# opens no pane. One fixture a clash, and one a start that goes on, for `swarm.sh agent`, `story`,
# `review-agent`, `conduct`, `step-up`, `step-up --resume` and `restart` (restart_fresh). Each runs in
# diff_fixtures_start_callers.sh's callers_project, or diff_fixtures_start.sh's start_project for agent,
# with their herdr and claude stubs. Past agent's, no fixture holds a brief's text (clash_cmd), so a
# change to a brief owes these fixtures no allow hunk: a start that goes on is seen to by herdr's agent
# start, which the stub refuses. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh,
# by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# Two slugs that share their first 32 characters, CLASH_CUT, and one that differs from them early, so
# review-<it> differs within 32 characters too.
CLASH_A=clash-start-with-a-slug-past-the-cut-one
CLASH_B=clash-start-with-a-slug-past-the-cut-two
CLASH_CUT=clash-start-with-a-slug-past-the
CLASH_APART=clash-other-with-a-slug-past-the-cut-two
# Two epics whose conductors, conduct-<epic>, share their first 32 characters, CLASH_CONDUCT.
CLASH_E1=clash-epic-past-the-cut-one
CLASH_E2=clash-epic-past-the-cut-two
CLASH_CONDUCT=conduct-clash-epic-past-the-cut-

# clash_holder <record-name> <agent-name> <status> <tab> [late] — the herdr stub's log off (its calls are
# in diff_run.sh's calls streams, and a start the clash stops would list each of its calls again there),
# and an agent of this project in pane w:9:
# tab <tab>'s record names it <record-name>, and herdr lists it as <agent-name> with <status>. With
# [late], herdr lists it only from its first `--version` call on (clash_late_stub), so a command's reads
# before its start's own checks do not see it.
clash_holder() {
  ln -sf /dev/null "${H}/log"   # the stub's own call log: diff_run.sh's calls streams hold each call already
  mkdir -p "${P}/.swarm/state"
  printf 'w:9 %s\n' "$1" >> "${P}/.swarm/state/$4"
  printf 'w:9 %s w\n' "${P}" >> "${H}/panes"
  if [[ -z "${5:-}" ]]; then printf '%s w:9 %s\n' "$2" "$3" >> "${H}/agents"; return; fi
  printf '%s w:9 %s\n' "$2" "$3" > "${H}/late"
  clash_late_stub
}

# clash_late_stub — FX_HERDR becomes a herdr that adds <H>/late's agent to herdr's list at its first
# `--version` call (start_agent's herdr check, after step-up's close and restart's reads), then runs
# the stub.
# shellcheck disable=SC2016 # the stub expands its own variables
clash_late_stub() {
  { printf '#!/bin/sh\nH=%q\n' "${H}"
    printf 'case "$1" in --version) [ ! -f "$H/late" ] || { cat "$H/late" >> "$H/agents"; rm -f "$H/late"; } ;; esac\n'
    printf 'exec %q "$@"\n' "${ROOT}/herdr-stub"
  } > "${ROOT}/herdr-late"
  chmod +x "${ROOT}/herdr-late"
  FX_HERDR="${ROOT}/herdr-late"
}

# clash_cmd <swarm.sh args>... — FX_CMD runs `swarm.sh <args>`, then removes the .md briefs it wrote
# under .swarm/briefs, and herdr's stub refuses the first two agent starts as agent_pane_busy (a start
# tries once more, then fails), so no brief is sent: the fixture holds no brief's text.
# shellcheck disable=SC2016 # the inner bash expands its own arguments
clash_cmd() {
  printf '%s\n' '{"error":{"code":"agent_pane_busy","message":"the pane is busy"}}' \
    '{"error":{"code":"agent_pane_busy","message":"the pane is busy"}}' > "${H}/start-fail"
  FX_CMD=(bash -c 'b=$1; shift; bash "$@"; rc=$?; rm -f "${b}"/*.md; exit "${rc}"' _ "${P}/.swarm/briefs"
    "${TREE}/bin/swarm.sh" "$@")
}

# clash_project <slug> <status> <kind> [config line]... — callers_project's project, with its story s
# moved to <slug> and pushed.
clash_project() {
  local slug="$1"; shift
  callers_project "$@"
  callers_git -C "${P}" mv docs/stories/s.md "docs/stories/${slug}.md"
  callers_git -C "${P}" commit -qm "story ${slug}"
  callers_git -C "${P}" push -q origin main 2>/dev/null
}

# clash_worktree <slug> — <slug>'s worktree ROOT/proj-wt/<slug> on story/<slug> at origin/main, which
# gh's pr view gives as CALLERS_PR's head.
clash_worktree() {
  callers_git -C "${P}" worktree add -q -b "story/$1" "${ROOT}/proj-wt/$1" origin/main 2>/dev/null
  echo "pr view|$(git -C "${P}" rev-parse HEAD)" >> "${ROOT}/gh"
}

# clash_builder <slug> <kind> <model> — <slug>'s worktree, and its builder's agents.tsv line under its
# agent name: <kind> on <model> with no session, which herdr no longer lists. gh lists no PR on it.
clash_builder() {
  clash_worktree "$1"
  mkdir -p "${P}/.swarm"
  printf '2026-11-01\t%s\t%s\tclaude\t%s\tmedium\t-\n' "$2" "${1:0:32}" "$3" > "${P}/.swarm/agents.tsv"
  echo "pr list|[]" >> "${ROOT}/gh"
}

# `swarm.sh agent` named CLASH_A while CLASH_B, idle, runs under their cut: refused before the name is
# freed, so CLASH_B is not retired.
fx_clash_agent() {
  start_project code "${CLASH_A}"
  clash_holder "${CLASH_B}" "${CLASH_CUT}" idle t
  FX_CALLS=("herdr agent list")
}

# `swarm.sh agent` named CLASH_A while its own earlier agent, idle, holds the cut: no clash, so it is
# retired and the new agent starts.
fx_clash_agent_own() {
  start_project code "${CLASH_A}"
  clash_holder "${CLASH_A}" "${CLASH_CUT}" idle t
  FX_CALLS+=("herdr agent rename w:9")
}

# `swarm.sh story` CLASH_A while CLASH_B's builder, idle, runs under their cut: Start refuses it.
fx_clash_story() {
  clash_project "${CLASH_A}" ready code
  clash_holder "${CLASH_B}" "${CLASH_CUT}" idle e
  clash_cmd story "${CLASH_A}"
  FX_CALLS=("herdr agent list")
}

# `swarm.sh story` CLASH_A while CLASH_APART, whose cut differs, runs: it starts.
fx_clash_story_apart() {
  clash_project "${CLASH_A}" ready code
  clash_holder "${CLASH_APART}" "${CLASH_APART:0:32}" idle e
  clash_cmd story "${CLASH_A}"
  FX_CALLS=("herdr agent start ${CLASH_CUT}")
}

# `swarm.sh review-agent` on CLASH_A's PR while review-<CLASH_B>, idle, runs under their cut: refused.
fx_clash_review_agent() {
  clash_project "${CLASH_A}" review code
  clash_worktree "${CLASH_A}"
  clash_holder "review-${CLASH_B}" "review-${CLASH_CUT:0:25}" idle e
  clash_cmd review-agent "${CLASH_A}" "${CALLERS_PR}"
  FX_CALLS=("herdr agent list")
}

# `swarm.sh review-agent` on CLASH_A's PR while review-<CLASH_APART> runs: it starts.
fx_clash_review_agent_apart() {
  clash_project "${CLASH_A}" review code
  clash_worktree "${CLASH_A}"
  clash_holder "review-${CLASH_APART}" "review-${CLASH_APART:0:25}" idle other
  clash_cmd review-agent "${CLASH_A}" "${CALLERS_PR}"
  FX_CALLS=("herdr agent start review-${CLASH_CUT:0:25}")
}

# clash_conduct <holder-epic> <status> — callers_project's project with epics CLASH_E1 and CLASH_E2,
# and <holder-epic>'s conductor running with <status> in its tab, its record line `conductor`, under
# CLASH_CONDUCT; the command is `swarm.sh conduct CLASH_E1`.
clash_conduct() {
  callers_project ready code
  printf '%s\n' --- "status: active" --- "" "# e" > "${P}/docs/epics/${CLASH_E1}.md"
  printf '%s\n' --- "status: active" --- "" "# e" > "${P}/docs/epics/${CLASH_E2}.md"
  clash_holder conductor "${CLASH_CONDUCT}" "$2" "$1"
  clash_cmd conduct "${CLASH_E1}"
}

# conduct CLASH_E1 while CLASH_E2's conductor works under their cut: refused before free_agent_name.
fx_clash_conduct_busy() { clash_conduct "${CLASH_E2}" working; FX_CALLS=("herdr agent list"); }

# conduct CLASH_E1 while CLASH_E2's conductor sits idle under their cut: refused, and never retired.
fx_clash_conduct_idle() { clash_conduct "${CLASH_E2}" idle; FX_CALLS=("herdr agent list"); }

# conduct CLASH_E1 while its own earlier conductor, which has reported, sits idle: its full name, read
# from its tab, is the new one's, so it is retired and the new conductor starts.
fx_clash_conduct_own() {
  clash_conduct "${CLASH_E1}" idle
  echo report > "${P}/.swarm/conduct-${CLASH_E1}.report.md"
  FX_CALLS=("herdr agent rename w:9" "herdr agent start ${CLASH_CONDUCT}")
}

# clash_step_up <holder> — a step-up of docs story CLASH_A, built on sonnet, with escalate_ladder
# sonnet,opus, while <holder> (its record and agent names) runs idle, listed only once the old builder
# is closed (late).
clash_step_up() {
  clash_project "${CLASH_A}" ready docs "escalate_ladder = sonnet,opus"
  clash_builder "${CLASH_A}" docs sonnet
  clash_holder "$1" "${1:0:32}" idle e late
  clash_cmd step-up "${CLASH_A}" no-pr
}

# A step-up of CLASH_A while CLASH_B runs under their cut: the rung is refused.
fx_clash_step_up() { clash_step_up "${CLASH_B}"; FX_CALLS=("herdr --version"); }

# A step-up of CLASH_A while CLASH_APART runs: the rung starts.
fx_clash_step_up_apart() { clash_step_up "${CLASH_APART}"; FX_CALLS=("herdr agent start ${CLASH_CUT}"); }

# clash_resume <holder> — step-up --resume of docs story CLASH_A, whose step-up closed its sonnet
# builder and left its marker for opus, while <holder> runs idle, listed only from start_agent's check.
clash_resume() {
  clash_project "${CLASH_A}" ready docs "escalate_ladder = sonnet,opus"
  clash_builder "${CLASH_A}" docs sonnet
  mkdir -p "${P}/.swarm/briefs"
  printf '%s\n' "no-pr sonnet opus docs" "pid 1" closed > "${P}/.swarm/briefs/${CLASH_A}.step-up"
  clash_holder "$1" "${1:0:32}" idle e late
  clash_cmd step-up --resume "${CLASH_A}"
}

# step-up --resume of CLASH_A while CLASH_B runs under their cut: the rung is refused.
fx_clash_resume() { clash_resume "${CLASH_B}"; FX_CALLS=("herdr --version"); }

# step-up --resume of CLASH_A while CLASH_APART runs: the rung starts.
fx_clash_resume_apart() { clash_resume "${CLASH_APART}"; FX_CALLS=("herdr agent start ${CLASH_CUT}"); }

# clash_restart <holder> — a restart of code story CLASH_A, whose sonnet builder recorded no session
# (restart_fresh), while <holder> runs idle, listed only from start_agent's check.
clash_restart() {
  clash_project "${CLASH_A}" ready code
  clash_builder "${CLASH_A}" code sonnet
  clash_holder "$1" "${1:0:32}" idle e late
  clash_cmd restart "${CLASH_A}"
}

# A restart of CLASH_A while CLASH_B runs under their cut: the fresh builder is refused.
fx_clash_restart() { clash_restart "${CLASH_B}"; FX_CALLS=("herdr --version"); }

# A restart of CLASH_A while CLASH_APART runs: the fresh builder starts.
fx_clash_restart_apart() { clash_restart "${CLASH_APART}"; FX_CALLS=("herdr agent start ${CLASH_CUT}"); }
