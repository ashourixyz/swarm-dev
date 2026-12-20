# shellcheck shell=bash
# diff_fixtures_story_refusals.sh — tests/diff_run.sh's fixtures for the refusals of `swarm.sh story
# <slug>` (build_story, bin/lib/build.sh) that no other test covers, so a port of it cannot lose one and
# stay green: a story under the lead's hold, kind: operator, three arguments, each reason old_build_hold
# gives that tests/backlog_test.sh does not reach, on a clean, pushed old worktree, and the retry loop's
# two stops after a first try that ran nothing. A base and a head that port story must print the same
# refusal, exit the same way, write the same files and make the same gh and herdr calls. Each runs in
# tests/diff_fixtures_start_callers.sh's callers_project, with diff_fixtures_start.sh's herdr and claude
# stubs, an old build being callers_worktree's ROOT/proj-wt/s on story/s at origin/main (clean, every
# commit on origin). Its command prints, once swarm.sh has exited, the project's branches and worktrees, which
# the files stream leaves out with .git (refusal_cmd).
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# refusal_cmd <args>... — `swarm.sh <args>` from the project, then, on stdout, the project's local
# branches and `git worktree list --porcelain`, exiting as swarm.sh did.
# shellcheck disable=SC2016 # the inner bash expands its own variables
refusal_cmd() {
  FX_CMD=(bash -c 'rc=0; bash "$@" || rc=$?
    git for-each-ref --format="branch %(refname:short) %(objectname)" refs/heads
    git worktree list --porcelain; exit "${rc}"' _ "${TREE}/bin/swarm.sh" "$@")
}

# refusal_herdr <arms> — the herdr stub, with the case arms <arms> over "$1 $2" run first: an arm that
# exits answers the call itself, and one that does not goes on to the stub. State in H, as the stub's.
refusal_herdr() {
  { printf '#!/bin/sh\nH=%q\n' "${H}"
    printf 'case "$1 $2" in %s esac\n' "$1"
    printf 'exec %q "$@"\n' "${ROOT}/herdr-stub"
  } > "${ROOT}/herdr-refusal"
  chmod +x "${ROOT}/herdr-refusal"
  FX_HERDR="${ROOT}/herdr-refusal"
}

# A ready story under `hold --lead`: refused as held by the lead, nothing made.
fx_story_refuse_lead_hold() {
  callers_project ready code
  mkdir -p "${P}/.swarm"
  printf '2026-11-01T00:00:00Z\thold\ts\t-\tlead (waits for the design)\n' > "${P}/.swarm/events.tsv"
  refusal_cmd story s
}

# kind: operator: refused as now kind: lead, nothing made.
fx_story_refuse_operator() {
  callers_project ready operator
  refusal_cmd story s
}

# Three arguments: refused as too many, before any story is read.
fx_story_refuse_args() {
  callers_project ready code
  refusal_cmd story s --strict x
}

# The old build's builder s is still in herdr: refused, the old worktree and branch as they were.
fx_story_refuse_old_agent() {
  callers_project ready code
  callers_worktree
  echo "s w:9 idle" > "${H}/agents"
  refusal_cmd story s
  FX_CALLS=("herdr agent list")
}

# herdr lists no agents (agent list fails): refused, as whether its builder runs is unknown.
fx_story_refuse_old_no_agents() {
  callers_project ready code
  callers_worktree
  refusal_herdr '"agent list") exit 1 ;;'
  refusal_cmd story s
  FX_CALLS=("herdr agent list")
}

# herdr lists no panes (pane list fails): refused, as whether a pane is open in the worktree is unknown.
fx_story_refuse_old_no_panes() {
  callers_project ready code
  callers_worktree
  refusal_herdr '"pane list") exit 1 ;;'
  refusal_cmd story s
  FX_CALLS=("herdr agent list" "herdr pane list")
}

# The old worktree's folder is one git does not know: refused, the folder left as it was.
fx_story_refuse_old_unknown() {
  callers_project ready code
  mkdir -p "${ROOT}/proj-wt/s"; echo old > "${ROOT}/proj-wt/s/old.txt"
  refusal_cmd story s
  FX_CALLS=("herdr agent list" "herdr pane list")
}

# The old worktree is locked: refused, still locked.
fx_story_refuse_old_locked() {
  callers_project ready code
  callers_worktree
  callers_git -C "${P}" worktree lock "${ROOT}/proj-wt/s"
  refusal_cmd story s
  FX_CALLS=("herdr agent list" "herdr pane list")
}

# gh cannot list the open PRs on story/s (its stub answers only pr view): refused, the old build as it was.
fx_story_refuse_old_no_gh() {
  callers_project ready code
  callers_worktree
  refusal_cmd story s
  FX_CALLS=("herdr agent list" "herdr pane list" "gh pr list -R <root>/origin.git --head story/s")
}

# The first try ran nothing (its pane's shell never printed the marker) and herdr then cannot list its
# agents: no second start; the worktree, branch and brief stay.
fx_story_refuse_retry_unlisted() {
  callers_project ready code
  echo 1 > "${H}/mark-fail"
  refusal_herdr '"agent list"|"pane list") [ ! -e "$H/closed" ] || exit 1 ;; "pane close") : > "$H/closed" ;;'
  refusal_cmd story s
  FX_CALLS=("herdr pane wait-output" "herdr pane close w:1" "herdr agent list")
}

# The first try ran nothing, and herdr answers its own close of the pane but still lists it, then
# refuses build_story's close of it: no second start; the worktree, branch and brief stay.
fx_story_refuse_retry_pane() {
  callers_project ready code
  echo 1 > "${H}/mark-fail"
  refusal_herdr '"pane close") [ ! -e "$H/closed" ] || exit 1; : > "$H/closed"; echo "{\"result\":{}}"; exit 0 ;;'
  refusal_cmd story s
  FX_CALLS=("herdr pane wait-output" "herdr pane close w:1" "herdr agent list" "herdr pane list")
}
