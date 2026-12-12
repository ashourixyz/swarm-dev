# shellcheck shell=bash
# diff_fixtures_lead_queue.sh — tests/diff_run.sh's fixtures for the lines wait --lead's queue prints of its own
# (lead_queue, the binary's _lead-queue): the held: and escalated: lines, the rule each producer follows when
# its read fails (the no-agent lines' failed ps, the idle check's failure), the main-red: exit for a red base
# main_red does not pick, the plan lines' start grace under a raised SWARM_PROMPT_TIMEOUT_MS, the unpushed:
# lines and unsent_lines' unsent brief: for each role. Each builds on tests/diff_fixtures_lead_prs.sh's
# project (lp_project: origin o/r, the gh and ps stubs, poll.sh) and runs through
# tests/diff_fixtures_lead_stuck.sh's poll-ls.sh, which masks the epoch columns of .swarm/lead/held, bases, fixes,
# pr-heads and stuck that the runs wrote. Each runs one `swarm.sh wait --lead 0` poll, or two with a change
# between them, so the lines a poll prints, its exit status, its stderr, the seen file it leaves and the files
# it writes under .swarm/ are compared between two trees. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# LQ_PASTE: what herdr's read of an agent's pane shows while its brief sits unsent: the paste inside the input
# box's two borders (a paste above them is one Claude Code took).
LQ_PASTE=$'⏺ Ready.\n────────\n❯ [Pasted text #1 +40 lines]\n────────\n  ⏵⏵ auto mode on'
# LQ_PROMPT_MS: a raised SWARM_PROMPT_TIMEOUT_MS (10 minutes), which takes PLAN_START_GRACE from its default
# 10 minutes to 45.
LQ_PROMPT_MS=600000
# LQ_CODEX_AT: when each unpushed: builder's clean codex round was logged, long past queue_minutes.
LQ_CODEX_AT=2026-12-01T00:00:00Z

# lq_project — lp_project's project (merge = human), with lq_herdr_stub's herdr and the command: one
# wait --lead 0 poll through poll-ls.sh (ls_poll_script).
lq_project() {
  lp_project
  lq_herdr_stub; ls_poll_script
  ls_runs 0
}

# lq_herdr_stub — the herdr stub: `agent list` prints ${FXD}/agents (conduct-e working in w:c when it is
# missing); `agent read` prints ${FXD}/paste (lq_unsent writes LQ_PASTE there), and fails with none; anything
# else is an empty result.
lq_herdr_stub() {
  printf '#!/bin/sh\nFX=%s\n' "${FXD}" > "${ROOT}/herdr-stub"
  cat >> "${ROOT}/herdr-stub" <<'STUB'
case "$1 $2" in
  "agent list") cat "${FX}/agents" 2>/dev/null || echo '{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}]}}' ;;
  "agent read") cat "${FX}/paste" 2>/dev/null || { echo "herdr: no such pane" >&2; exit 1; } ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  chmod +x "${ROOT}/herdr-stub"
}

# lq_agents <name> <status> <pane>... — herdr lists exactly these agents, and each is in a pane this project
# opened (a tab record in .swarm/state, as own_panes reads them).
lq_agents() {
  local a=""
  while [[ $# -ge 3 ]]; do
    a+="${a:+,}{\"name\":\"$1\",\"agent_status\":\"$2\",\"pane_id\":\"$3\"}"
    echo "$3 $1" > "${P}/.swarm/state/$1"
    shift 3
  done
  printf '{"result":{"agents":[%s]}}\n' "${a}" > "${FXD}/agents"
}

# lq_held <slug> <why> — a story escalated to the lead and held for <why>: its held: line.
lq_held() { lp_item "$1" "kind: lead" "status: ready" "escalated_from: code" "held_for: $2"; }

# --- held: and escalated: lines (lead_queue's own loop over the board).

# One story held for the lead and one escalated with no hold: a held: line and an escalated: line.
fx_lead_queue_held() {
  lq_project
  lq_held lq-h "a call the user must make"
  lp_item lq-x "kind: lead" "status: ready" "escalated_from: code"
}

# --- each producer's rule for a read that fails.

# A ready story whose builder started (an ok story line, no close) and is in no pane, on a poll whose ps read
# fails: no_agent_lines cannot rule out a tell or a merge under way, so it returns 2 with no no-agent: line and
# writes no no-agent event, and the queue goes on: the held: line still prints, and the poll exits 0.
fx_lead_queue_ps_fails() {
  lq_project
  lq_held lq-ph "a call the user must make"
  lp_item lq-pn "kind: code" "status: ready"
  printf '2026-12-01T00:00:00Z\tstory\tlq-pn\tw:n\tok\n' >> "${P}/.swarm/events.tsv"
  touch "${FXD}/ps.fail"
}
# An active epic with no story and no plan: the first poll prints its idle: line. Between the polls the epic's
# board-state file becomes a folder, which the idle check cannot read: the second poll warns on stderr and keeps
# the idle: line the first saw, printing nothing again.
fx_lead_queue_idle_fails() {
  lq_project
  lp_epic e active
  lp_between "mkdir -p ${P}/.swarm/board-state/epics/e"
  ls_runs 0 0
}

# --- main-red: for a red base main_red does not pick (_main-red-lines).

# Two red bases, both with a buildable fix-main story and no build: main_red picks the newer red (bbbbbbb), so
# its line says next names it first, and the older one's says next names it after fix-main-bbbbbbb.
fx_lead_queue_main_red_pick() {
  local a=aaaaaaa111111111111111111111111111111111 b=bbbbbbb111111111111111111111111111111111
  lq_project
  lp_red "${a}" rel-a; lp_red "${b}" rel-b
  lp_item fix-main-aaaaaaa "kind: code" "status: ready"
  lp_item fix-main-bbbbbbb "kind: code" "status: ready"
  FX_CALLS+=("gh api --jq .sha repos/o/r/commits/rel-a")
}

# --- the plan lines' start grace (PLAN_START_GRACE) under a raised SWARM_PROMPT_TIMEOUT_MS.

# lq_plan <minutes> — active epic e, three hours old, its scope-e record listing survey-e in w:p1 and critic-e
# in w:p2, each with a start mark <minutes> old; survey-e wrote its output and works on, critic-e is in no pane
# and wrote none. The poll runs with SWARM_PROMPT_TIMEOUT_MS at LQ_PROMPT_MS.
lq_plan() {
  lp_epic e active; lp_old 180 "${P}/docs/epics/e.md"
  mkdir -p "${P}/.swarm/e/started"
  printf 'w:p1 survey-e\nw:p2 critic-e\n' > "${P}/.swarm/state/scope-e"
  touch "${P}/.swarm/e/started/survey-e" "${P}/.swarm/e/started/critic-e"
  lp_old "$1" "${P}/.swarm/e/started/survey-e" "${P}/.swarm/e/started/critic-e"
  echo '{"summary":"s","facts":[]}' > "${P}/.swarm/e/survey.json"
  lp_agents survey-e working w:p1
  FX_ENV+=("SWARM_PROMPT_TIMEOUT_MS=${LQ_PROMPT_MS}")
}
# critic-e's mark is 20 minutes old: past the default 10-minute grace, inside the 45 the raised timeout gives,
# so it is not yet called ended and no plan-missing: line prints. The held: line shows the poll ran.
fx_lead_queue_plan_grace() {
  lq_project
  lq_plan 20
  lq_held lq-pg "a call the user must make"
}
# critic-e's mark is an hour old, past the raised grace too: its plan-missing: line.
fx_lead_queue_plan_grace_past() {
  lq_project
  lq_plan 60
}

# --- unpushed: lines (the queue's own, cmd/swarm/lead_queue.go).

# lq_unpushed <slug> — a ready code story, its builder idle in w:u, a clean codex round for it at LQ_CODEX_AT,
# and its worktree ${ROOT}/proj-wt/<slug>: a git repository whose origin is o/r, with one commit no
# remote-tracking ref reaches.
lq_unpushed() {
  local w="${ROOT}/proj-wt/$1"
  lp_item "$1" "kind: code" "status: ready"
  lq_agents conduct-e working w:c "$1" idle w:u
  printf '%s\tcodex-review\tmain\tw:u\tok ~~ slug=%s role=code codex=reviewed findings=0\n' "${LQ_CODEX_AT}" "$1" >> "${P}/.swarm/events.tsv"
  mkdir -p "${w}"; ls_git -C "${w}" init -q
  ls_git -C "${w}" remote add origin https://github.com/o/r.git
  echo one > "${w}/a.txt"; ls_git -C "${w}" add a.txt
  GIT_AUTHOR_DATE="${LQ_CODEX_AT}" GIT_COMMITTER_DATE="${LQ_CODEX_AT}" ls_git -C "${w}" commit -q -m one
}
# A builder that sits on its commit past queue_minutes after a clean codex round: its unpushed: line.
fx_lead_queue_unpushed() {
  lq_project
  lq_unpushed lq-u
}
# The same builder pushes between the polls (origin/story/lq-pu moves to its commit, with a reflog entry newer
# than the round): the first poll prints the unpushed: line, the second prints none and the seen file drops it.
fx_lead_queue_unpushed_pushed() {
  local w="${ROOT}/proj-wt/lq-pu"
  lq_project
  lq_unpushed lq-pu
  lp_between "env -u GIT_CONFIG_COUNT -u GIT_CONFIG_PARAMETERS GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git -c user.name=Builder -c user.email=builder@example.test -C ${w} update-ref -m push refs/remotes/origin/story/lq-pu HEAD"
  ls_runs 0 0
}

# --- unsent brief: lines (unsent_lines), one fixture per role.

# lq_unsent <stem> <agent> <pane> <role> — the .unsent marker resend_pass writes for a brief its Enter did not
# send, its pid fixed. herdr's read of each pane shows the brief still in the box, so the pass keeps it.
lq_unsent() {
  mkdir -p "${P}/.swarm/briefs"
  printf '%s %s %s\npid 4242\n' "$2" "$3" "$4" > "${P}/.swarm/briefs/$1.unsent"
  printf '%s\n' "${LQ_PASTE}" > "${FXD}/paste"
}
# Three builders whose brief went unsent: one whose story is ready (its pane closed, then no_agent_exit's exit),
# one whose story is in review (a nudge once a wait on it returns), and one whose story left the board (its pane
# closed).
fx_lead_queue_unsent_builder() {
  lq_project
  lp_item lq-br "kind: code" "status: ready"
  lp_review lq-bv "${LP_URL}"
  lq_agents conduct-e working w:c lq-br idle w:b1 lq-bv idle w:b2 lq-bg idle w:b3
  lq_unsent lq-br lq-br w:b1 builder; lq_unsent lq-bv lq-bv w:b2 builder; lq_unsent lq-bg lq-bg w:b3 builder
  FX_CALLS+=("herdr agent read" "gh pr view 7")
}
# A review agent whose brief went unsent, its story in review with two PRs: its close, then a review agent for
# each PR.
fx_lead_queue_unsent_review() {
  lq_project
  lp_review lq-rv "${LP_URL}" "${LP_URL2}"
  lq_agents conduct-e working w:c review-lq-rv idle w:r
  lq_unsent review-lq-rv review-lq-rv w:r review
  FX_CALLS+=("herdr agent read" "gh pr view 7" "gh pr view 8")
}
# Epic e's conductor, idle with its brief unsent: its close, then conduct e.
fx_lead_queue_unsent_conductor() {
  lq_project
  lp_epic e active
  lq_agents conduct-e idle w:c
  lq_unsent conduct-e conduct-e w:c conductor
  FX_CALLS+=("herdr agent read")
}
# The backlog's conductor, idle with its brief unsent: conduct-backlog names no epic, so its close names the
# agent the marker records, then conduct --backlog.
fx_lead_queue_unsent_backlog() {
  lq_project
  lq_agents conduct-e working w:c conduct-bl-7 idle w:k
  lq_unsent conduct-backlog conduct-bl-7 w:k conductor
  FX_CALLS+=("herdr agent read")
}
