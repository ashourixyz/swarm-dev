# shellcheck shell=bash
# diff_fixtures_rules.sh — tests/speed_run.sh's fixtures for the review and conduct briefs under each
# setting value that changes a line of the rules in bin/lib/build.sh (merge, merge_costs, sign_commits,
# goal, escalate_after, escalate_ladder, step_up_findings, max_load, stack_on_clash, codex,
# builder_codex, demote_kinds, review_verify, and the review round). A base and a head that port a
# rule must give the same brief, byte for byte. The review fixtures run `swarm.sh _review-brief` and
# the builder ones `swarm.sh _brief`, each brief on stdout; the conduct fixtures run `swarm.sh conduct e` or `conduct --backlog`, whose
# brief is .swarm/briefs/conduct-*.md in the files stream. Each runs in diff_fixtures_start_callers.sh's callers_project, with
# diff_fixtures_start.sh's claude stub; a conduct fixture answers no herdr call, so conduct writes its
# brief and then dies at its workspace, with no agent start whose timing could differ between runs.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# rules_project <status> <config line>... — callers_project's code story s of epic e with <status>, its
# config the <config line>s, written after the commit, so the project's head (which a brief names) is
# the same for every setting; under merge = agent the user's settings allow swarm.sh merge, which
# conduct's merge-rule check needs.
rules_project() {
  callers_project "$1" code
  shift 2
  printf '%s\n' "$@" > "${P}/.claude/swarm/config"
  [[ " $* " != *" merge = agent "* ]] \
    || merge_rule_settings "${ROOT}/claude-config/settings.json" '"Bash(swarm.sh merge *)"'
}

# rules_review <round> <config line>... — the review brief of story s's PR, CALLERS_PR, at its head on
# base main, for <round>. Story s is in review, so the head the brief
# names is its own.
rules_review() {
  local round="$1"; shift
  rules_project review code "$@"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" _review-brief s "${CALLERS_PR}" main "${P}/.swarm/reviews/s.md"
    "$(git -C "${P}" rev-parse HEAD)" "${round}")
}

# The review brief, round 1 and round 2 (the round cap), with each setting it reads.
fx_rules_review_r1() { rules_review 1; }
