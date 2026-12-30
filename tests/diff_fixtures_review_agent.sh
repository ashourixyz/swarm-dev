# shellcheck shell=bash
# diff_fixtures_review_agent.sh — tests/speed_run.sh's fixtures for `swarm.sh review-agent` past its plain
# start (the plain one is covered elsewhere, and OUTER_START_RETRY):
# --next (reviewagent's Next), --recheck (Recheck), a start that fails (StartFailed) and a pane with
# no herdr (require_herdr). A base and a head that port review-agent must print the same lines, exit the
# same way, write the same files under .swarm/reviews and .swarm/briefs and the same events.tsv lines, and
# make the same gh and herdr calls. The --next and start fixtures run in callers_project's project, with a
# gh stub that gives the PR's head; the --recheck ones in diff_ci_gate_project's, whose gh stub gives the
# PR's head, its base and its changed file count too. A fixture that runs
# review-agent more than once runs it from one bash -c, which prints `exit <n>` after each run.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034,SC2154 # speed_run.sh reads the FX_ settings; merge_fixture.sh sets FX and the rest

# review_events <command>|<outcome>... — append each as one of story s's events.tsv lines, at
# CALLERS_GIT_DATE in pane w:lead.
review_events() {
  local e
  for e in "$@"; do printf '%s\t%s\ts\tw:lead\t%s\n' "${CALLERS_GIT_DATE}" "${e%%|*}" "${e#*|}"; done >> "${P}/.swarm/events.tsv"
}

# review_project <command>|<outcome>... — callers_project's project with story s in review, its worktree
# ROOT/proj-wt/s on story/s at origin/main (HEAD0), whose head gh's pr view gives (ROOT/gh's line, which
# a fixture may put another before), round 1's findings file .swarm/reviews/s.md with s.head at HEAD0,
# review-s listed by herdr in the command's pane w:lead and in tab e's record, and events.tsv holding
# the build's start, round 1's ok review-agent start, then each <command>|<outcome>.
review_project() {
  callers_project review code
  callers_git -C "${P}" worktree add -q -b story/s "${ROOT}/proj-wt/s" origin/main 2>/dev/null
  HEAD0="$(git -C "${P}" rev-parse HEAD)"
  echo "pr view|${HEAD0}" >> "${ROOT}/gh"
  mkdir -p "${P}/.swarm/reviews" "${P}/.swarm/state"
  echo "w:lead review-s" > "${P}/.swarm/state/e"
  echo "review-s w:lead idle" >> "${H}/agents"
  echo "${HEAD0}" > "${P}/.swarm/reviews/s.head"
  printf '%s\n' "head: ${HEAD0}" "" "## Findings" "" "a.sh:1 misstates it" > "${P}/.swarm/reviews/s.md"
  review_events "story|ok" "review-agent|ok ~~ round=1"
  [[ $# -eq 0 ]] || review_events "$@"
}

# --next after round 1's findings went to the builder (a tell:findings ok): round 2 on the same head, its
# findings file put aside as s.md.prev, s.head written again, and the round's lines with round 2's cap.
fx_review_next_round2() {
  review_project "tell:findings|ok"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" review-agent --next s "${CALLERS_PR}")
  FX_CALLS=("herdr agent list" "gh pr view")
}

# REVIEW_LINE3: the awk program of a wording fix that rewrites doc.md's line 3 alone.
# shellcheck disable=SC2016 # awk's own fields
REVIEW_LINE3='$0 == "line 3" { $0 = "line three" } { print }'

# REVIEW_EARLIER: the head an earlier review's findings file names, one the PR has left.
REVIEW_EARLIER=1111111111111111111111111111111111111111

# REVIEW_NOT_FOUND: herdr's refusal of an agent start in a pane it cannot find, which a start tries again.
REVIEW_NOT_FOUND='{"error":{"code":"pane_not_found","message":"pane not found"}}'
