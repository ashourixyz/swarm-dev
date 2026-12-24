# shellcheck shell=bash
# diff_fixtures_lead_noagent.sh — tests/diff_run.sh's fixtures for the lines wait --lead prints about a story no
# agent works on (bin/lib/lifecycle.sh's no_agent_lines): no-agent: (a ready story's restart and hold-only
# exits, a review story's merge and review-agent exits), step-up failed:, and its no-review: lines, and
# the cases where each must stay quiet (a PR held for the user, a tell pending, a step-up running, an upgrade
# running, a review round under way, herdr's list or ps failing). Two read the same lines through status's
# No agent rows (no_agent_from) and next's no-agent step. Each fixture is a project built by
# tests/diff_fixtures_lead_prs.sh's lp_project, with its gh, herdr and ps stubs and its poll.sh, which prints
# each `wait --lead` run's lines, its exit status and stderr, then .swarm/lead/seen. diff_run.sh sources every
# tests/diff_fixtures_*.sh before any fixture runs, so the lp_ helpers are there. Its header says what a
# fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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
# na_handed <slug> <PR URL>... — a code story in review whose builder started, then closed, as the handover
# leaves it: its builder line, its worktree, and an ok story and close line.
na_handed() {
  lp_review "$@"
  na_builder "$1"; na_worktree "$1"
  na_ev story "$1" ok; na_ev close "$1" ok
}
# na_marker <slug> <pid> [closed] — the story's .step-up marker, as step_up_marker writes it: the rung line,
# `pid <pid>`, then `closed` once the old builder was closed.
na_marker() {
  mkdir -p "${P}/.swarm/briefs"
  { echo "stall opus opus code"; echo "pid $2"; [[ -z "${3:-}" ]] || echo closed; } > "${P}/.swarm/briefs/$1.step-up"
}
# na_brief <slug> <PR URL> — review-<slug>'s brief, whose first line names its PR (internal/noagent's ReviewBriefURL).
na_brief() {
  mkdir -p "${P}/.swarm/briefs"
  printf 'Review %s, the PR of story %s, for o/r.\n' "$2" "$1" > "${P}/.swarm/briefs/review-$1.md"
}
# na_live <name> <pane>... — herdr lists conduct-e and these agents working, each in a pane this project opened.
na_live() {
  local a=()
  while [[ $# -ge 2 ]]; do a+=("$1" working "$2"); na_pane "$1" "$2"; shift 2; done
  lp_agents "${a[@]}"
}
# na_grant — HLD h, agreed and granting merge, over active epic e.
na_grant() {
  mkdir -p "${P}/docs/hld"
  printf -- '---\nstatus: agreed\ngrants: [merge]\n---\n\n# h\n' > "${P}/docs/hld/h.md"
  lp_epic e active "hld: h"
}
# na_herdr_fails — herdr's agent list fails; every other call gets an empty result.
na_herdr_fails() {
  cat > "${ROOT}/herdr-stub" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "agent list") echo "herdr: no server" >&2; exit 1 ;;
  *) echo '{"result":{}}' ;;
esac
STUB
}
# na_ps_pids — the ps stub answers `ps -p <pid>` from ${FXD}/ps too (the read of a tree whose upgrade_holder is
# still bash; the binary's holder read, cmd/swarm/pid_lock.go's, reads the -A list), with that line's command, and fails for a pid it does
# not list; every other read is lp_ps_stub's.
na_ps_pids() {
  printf '#!/bin/sh\nFX=%s; PS=%s\n' "${FXD}" "$(command -v ps)" > "${ROOT}/bin/ps"
  cat >> "${ROOT}/bin/ps" <<'STUB'
case " $* " in
  *" -A "*) [ ! -e "${FX}/ps.fail" ] || exit 1; cat "${FX}/ps" 2>/dev/null; exit 0 ;;
  *" -p "*) p=""; prev=""; for a in "$@"; do [ "${prev}" != -p ] || p="${a}"; prev="${a}"; done
            awk -v p="${p}" '$1 == p { $1 = ""; sub(/^ /, ""); print; f = 1 } END { exit !f }' "${FX}/ps" 2>/dev/null ;;
  *) exec "${PS}" "$@" ;;
esac
STUB
}
# na_review_stub — the detached start of `swarm.sh review-agent` that a review restart makes is answered on
# PATH: python3 answers bash's (review_restart's nohup python3 ... execvp), and bash answers the binary's
# (internal/leadstart's Restart, which starts `bash <swarm.sh> review-agent` from PATH). Each prints the slug,
# the PR and SWARM_START_TRY, and starts nothing. Any other python3 or bash call is the real one's.
na_review_stub() {
  local t real
  for t in python3 bash; do
    real="$(command -v "${t}")"
    printf '#!/bin/sh\nREAL=%s\n' "${real}" > "${ROOT}/bin/${t}"
    cat >> "${ROOT}/bin/${t}" <<'STUB'
case " $* " in
  *" review-agent "*) for a in "$@"; do last2="${last1:-}"; last1="${a}"; done
                      echo "review-agent stub: ${last2} ${last1} try ${SWARM_START_TRY:-}"; exit 0 ;;
  *) exec "${REAL}" "$@" ;;
esac
STUB
    chmod +x "${ROOT}/bin/${t}"
  done
}
# na_mask_restart — run poll.sh, then mask the pid of review_restart's start in each .restart.pid file (its
# content a pid, though the file is not named pid), and exit as poll.sh did.
na_mask_restart() {
  cat > "${ROOT}/na-poll.sh" <<'POLL'
#!/usr/bin/env bash
rc=0; bash "$@" || rc=$?
for f in .swarm/lead/*.restart.pid; do [[ ! -f "${f}" ]] || perl -pi -e 's/^\d+$/<pid>/' "${f}"; done
exit "${rc}"
POLL
  FX_CMD=(bash "${ROOT}/na-poll.sh" "${FX_CMD[@]:1}")
}
# na_status [file] — the command line runs `swarm.sh status`, with [file] unreadable (mode 000) while it runs and
# readable again after, so diff_run.sh can read every file before and after. Then each epoch second in the
# second column of .swarm/panes/<agent> (pane_check's record of when the pane last changed) becomes <epoch>, as
# a run on each tree writes its own. As root a mode-000 file stays readable, so the story is read and the
# fixture loses its point on both trees alike.
na_status() {
  cat > "${ROOT}/na-status.sh" <<'STATUS'
#!/usr/bin/env bash
f="$1"; shift
[[ -z "${f}" ]] || chmod 000 "${f}"
rc=0; bash "$@" || rc=$?
[[ -z "${f}" ]] || chmod 644 "${f}"
for p in .swarm/panes/*; do [[ ! -f "${p}" ]] || perl -pi -e 's/^([^\t]*\t)\d{10}(\t|$)/$1<epoch>$2/' "${p}"; done
exit "${rc}"
STATUS
  FX_CMD=(bash "${ROOT}/na-status.sh" "${1:-}" "${TREE}/bin/swarm.sh" status)
  FX_CALLS=("herdr agent list")
}

# --- no-agent: lines for a ready story (no_agent_exit's first branch).

# A ready story whose builder closed, with its worktree and builder on record: the restart exit.
fx_lead_noagent_restart() {
  lp_project
  na_closed na-r
}
# A ready story whose builder closed and whose worktree is gone, its story/<slug> branch left: a build
# record still, but restart would refuse it, so the hold exit alone.
fx_lead_noagent_hold_only() {
  lp_project
  lp_item na-h "kind: code" "status: ready"
  na_builder na-h
  na_ev story na-h ok; na_ev close na-h ok
  git -C "${P}" -c user.name=t -c user.email=t@t -c commit.gpgsign=false commit -q --allow-empty -m x
  git -C "${P}" branch story/na-h
}
# A ready story whose builder started and is gone with no event that says why: the first run writes the
# `no-agent <slug>` events.tsv line and prints nothing for it, and the second prints its no-agent: line.
fx_lead_noagent_event() {
  lp_project
  lp_item na-e "kind: code" "status: ready"
  na_builder na-e; na_worktree na-e
  na_ev story na-e ok
  lp_runs 0 0
}

# --- no-agent: lines for a review story under merge = agent (no_agent_exit's review branch).

# One PR, its review a pass on its head: the merge --head exit.
fx_lead_noagent_review_merge() {
  lp_project "merge = agent"
  na_handed na-m "${LP_URL}"
  lp_reviewed na-m "${LP_H}"
}
# Two PRs, which one head cannot pin: a review-agent exit for each.
fx_lead_noagent_review_two() {
  lp_project "merge = agent"
  na_handed na-two "${LP_URL}" "${LP_URL2}"
  lp_reviewed na-two "${LP_H}"
}
# The same PR held for the user by another story's costs: money (internal/noagent's Theirs, pr_held): no no-agent:
# line for it.
fx_lead_noagent_held_money() {
  lp_project "merge = agent"
  na_handed na-hm "${LP_URL}"
  lp_reviewed na-hm "${LP_H}"
  lp_item na-pay "kind: code" "status: done" "costs: money" "prs: ${LP_URL}"
  FX_CALLS+=("gh pr view 7")
}
# The same PR listed by a story file that cannot be read: pr_held fails closed, so no no-agent: line. Read
# through status, since wait --lead's queue stops at the story it cannot read before no_agent_lines runs.
fx_lead_noagent_held_unreadable() {
  lp_project "merge = agent"
  na_handed na-hu "${LP_URL}"
  lp_reviewed na-hu "${LP_H}"
  lp_item na-lock "kind: code" "status: done" "prs: ${LP_URL}"
  na_status "${P}/docs/stories/na-lock.md"
}

# --- merge = human with an HLD merge grant (no_agent_granted). The swarm merges the story's PR, so it
# is no row of status's and no merge: line of the queue, and the heads pass reads no head of it: no
# gh pr view 7.

# Before the handover close: the builder started and went with no close, so its no-agent: line.
fx_lead_noagent_granted_before() {
  lp_project
  na_grant
  lp_review na-gb "${LP_URL}" "epic: e"
  na_builder na-gb; na_worktree na-gb
  na_ev story na-gb ok; na_ev no-agent na-gb ok
}
# After the handover close: no no-agent: line, and the review agent that started and went gets no-review:.
fx_lead_noagent_granted_after() {
  lp_project
  na_grant
  na_handed na-ga "${LP_URL}" "epic: e"
  na_ev review-agent na-ga ok; na_brief na-ga "${LP_URL}"
  echo "${LP_H}" > "${P}/.swarm/reviews/na-ga.head"
}

# --- the quiet cases: something answers for the story.

# A tell to its builder pending in ps (internal/noagent's Busy): no no-agent: line.
fx_lead_noagent_tell_pending() {
  lp_project
  na_closed na-t
  echo "4100 bash /x/bin/swarm.sh tell na-t nudge /tmp/n" > "${FXD}/ps"
}
# An upgrade of every agent running here (upgrade_holder): no no-agent: line for the story it restarts, and
# a failed step-up is still reported.
fx_lead_noagent_upgrade() {
  lp_project
  na_ps_pids
  na_closed na-up
  na_closed na-us; na_marker na-us "${NA_GONE}"
  echo "4200 bash /x/bin/swarm.sh upgrade" > "${FXD}/ps"
  echo "4200 - /x/upgrade.log" > "${P}/.swarm/upgrade.pid"
}

# --- step-up failed: lines (a ready story's .step-up marker).

# The marker's step-up still runs (internal/noagent's StepUpRunning): no line.
fx_lead_noagent_stepup_runs() {
  lp_project
  na_closed na-sr; na_marker na-sr 4300
  echo "4300 bash /x/bin/swarm.sh _step-up na-sr stall" > "${FXD}/ps"
}
# The marker's step-up has ended: its step-up failed: line.
fx_lead_noagent_stepup_ended() {
  lp_project
  na_closed na-se; na_marker na-se "${NA_GONE}"
}
# A pane listed under each builder's name: one marker says closed, so that pane is the new rung's and the
# step-up failed: line stands; the other does not, so the pane may be the old builder and no line.
fx_lead_noagent_stepup_closed() {
  lp_project
  na_closed na-sc; na_marker na-sc "${NA_GONE}" closed
  na_closed na-so; na_marker na-so "${NA_GONE}"
  na_live na-sc w:b1 na-so w:b2
}

# --- no-review: lines, each with its builder listed, so no no-agent: line comes first.

# A start that failed naming its PR: the review-agent exit for that PR.
fx_lead_noagent_review_failed() {
  lp_project "merge = agent"
  lp_review na-rf "${LP_URL}"
  na_builder na-rf; na_ev story na-rf ok
  na_ev review-agent na-rf "review-agent: could not read ${LP_URL}'s head (gh pr view --json headRefOid); nothing was started"
  na_live na-rf w:b1
}
# A review agent that started, then went with its review not written: the review-agent exit for the PR its
# brief names.
fx_lead_noagent_review_went() {
  lp_project "merge = agent"
  lp_review na-rw "${LP_URL}"
  na_builder na-rw; na_ev story na-rw ok
  na_ev review-agent na-rw ok; na_brief na-rw "${LP_URL}"
  echo "${LP_H}" > "${P}/.swarm/reviews/na-rw.head"
  na_live na-rw w:b1
}
# A start cut short with tries left: the poll starts try 2 (python3's review-agent stub answers it) and says
# `(started 2 of 3)`.
fx_lead_noagent_review_restart() {
  lp_project "merge = agent"
  na_review_stub
  lp_review na-rr "${LP_URL}"
  na_builder na-rr; na_ev story na-rr ok
  na_brief na-rr "${LP_URL}"
  na_ev review-agent:try na-rr "(try 1 of 3) started"
  na_ev review-agent na-rr "review-agent: review-na-rr did not start (try 1 of 3)"
  na_live na-rr w:b1
  na_mask_restart
}
# Try 2 began and has no outcome, so it may have sent the brief: the line says so, names the lead's check,
# and starts nothing.
fx_lead_noagent_review_cutoff() {
  lp_project "merge = agent"
  lp_review na-rc "${LP_URL}"
  na_builder na-rc; na_ev story na-rc ok
  na_brief na-rc "${LP_URL}"
  na_ev review-agent:try na-rc "(try 1 of 3) started"
  na_ev review-agent na-rc "review-agent: review-na-rc did not start (try 1 of 3)"
  na_ev review-agent:try na-rc "(try 2 of 3) started"
  na_live na-rc w:b1
}

# --- the list could not be checked (no_agent_lines returns 2): no line.

# herdr's agent list fails.
fx_lead_noagent_herdr_fails() {
  lp_project
  na_closed na-hf
  na_herdr_fails
}
# ps fails.
fx_lead_noagent_ps_fails() {
  lp_project
  na_closed na-pf
  touch "${FXD}/ps.fail"
}

# --- the same lines through status and next.

# status's No agent rows (no_agent_from): a no-agent: row and a step-up failed: row.
fx_lead_noagent_status() {
  lp_project
  na_closed na-st
  na_closed na-ss; na_marker na-ss "${NA_GONE}"
  na_status
}
# next names the no-agent step. The story is in epic e, whose conductor runs, so next starts no conductor.
fx_lead_noagent_next() {
  lp_project
  lp_epic e active
  na_closed na-nx "epic: e"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" next)
  FX_CALLS=("herdr agent list")
}

# The speed case: one poll prints one no-agent: line and one no-review: line.
fx_lead_noagent_poll() {
  lp_project "merge = agent"
  na_closed na-pa
  lp_review na-pr "${LP_URL}"
  na_builder na-pr; na_ev story na-pr ok
  na_ev review-agent na-pr "review-agent: could not read ${LP_URL}'s head (gh pr view --json headRefOid); nothing was started"
  na_live na-pr w:b1
}
