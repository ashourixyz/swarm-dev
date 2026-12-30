# shellcheck shell=bash
# diff_fixtures_lead_noagent.sh — tests/speed_run.sh's fixtures for the lines wait --lead prints about a story no
# agent works on (bin/lib/lifecycle.sh's no_agent_lines): no-agent: (a ready story's restart and hold-only
# exits, a review story's merge and review-agent exits), step-up failed:, and its no-review: lines, and
# the cases where each must stay quiet (a PR held for the user, a tell pending, a step-up running, an upgrade
# running, a review round under way, herdr's list or ps failing). Two read the same lines through status's
# No agent rows (no_agent_from) and next's no-agent step. Each fixture is a project built by
# tests/diff_fixtures_lead_prs.sh's lp_project, with its gh, herdr and ps stubs and its poll.sh, which prints
# each `wait --lead` run's lines, its exit status and stderr, then .swarm/lead/seen. speed_run.sh sources every
# tests/diff_fixtures_*.sh before any fixture runs, so the lp_ helpers are there. Its header says what a
# fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# NA_AT: the time of every events.tsv line a fixture seeds, long past.
NA_AT=2026-12-01T00:00:00Z
# NA_GONE: a pid no process can have (past Linux's highest pid_max and macOS's 99999): a step-up that ended.
NA_GONE=4999999

# na_ev <command> <target> <outcome> — one more events.tsv line, as append_event writes it, at NA_AT.
na_ev() { printf '%s\t%s\t%s\t-\t%s\n' "${NA_AT}" "$1" "$2" "$3" >> "${P}/.swarm/events.tsv"; }
# na_builder <slug> — <slug>'s builder in agents.tsv (builder_model reads its model).
na_builder() { printf '2026-12-01\tcode\t%s\tclaude\topus\thigh\t-\n' "$1" >> "${P}/.swarm/agents.tsv"; }
# na_worktree <slug> — the story's worktree, where worktree_for puts it: beside the project, in proj-wt/.
na_worktree() { mkdir -p "${ROOT}/proj-wt/$1"; }
# na_pane <name> <pane> — a tab record of this project's (own_panes) for <name> in <pane>.
na_pane() { printf '%s %s\n' "$2" "$1" > "${P}/.swarm/state/$1"; }
# na_closed <slug> [front-matter line]... — a ready code story whose builder started, then closed: its
# builder line, its worktree, and an ok story and close line.
na_closed() {
  lp_item "$1" "kind: code" "status: ready" "${@:2}"
  na_builder "$1"; na_worktree "$1"
  na_ev story "$1" ok; na_ev close "$1" ok
}
# na_live <name> <pane>... — herdr lists conduct-e and these agents working, each in a pane this project opened.
na_live() {
  local a=()
  while [[ $# -ge 2 ]]; do a+=("$1" working "$2"); na_pane "$1" "$2"; shift 2; done
  lp_agents "${a[@]}"
}



# --- merge = human with an HLD merge grant (no_agent_granted). The swarm merges the story's PR, so it
# is no row of status's and no merge: line of the queue, and the heads pass reads no head of it: no
# gh pr view 7.





# --- the same lines through status and next.

# The speed case: one poll prints one no-agent: line and one no-review: line.
fx_lead_noagent_poll() {
  lp_project "merge = agent"
  na_closed na-pa
  lp_review na-pr "${LP_URL}"
  na_builder na-pr; na_ev story na-pr ok
  na_ev review-agent na-pr "review-agent: could not read ${LP_URL}'s head (gh pr view --json headRefOid); nothing was started"
  na_live na-pr w:b1
}
