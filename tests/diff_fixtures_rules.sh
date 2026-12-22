# shellcheck shell=bash
# diff_fixtures_rules.sh — tests/diff_run.sh's fixtures for the review and conduct briefs under each
# setting value that changes a line of the rules in bin/lib/build.sh (merge, merge_costs, sign_commits,
# goal, escalate_after, escalate_ladder, step_up_findings, max_load, stack_on_clash, codex,
# builder_codex, demote_kinds, review_verify, and the review round). A base and a head that port a
# rule must give the same brief, byte for byte. The review fixtures run `swarm.sh _review-brief` and
# the builder ones `swarm.sh _brief`, each brief on stdout; the conduct fixtures run `swarm.sh conduct e` or `conduct --backlog`, whose
# brief is .swarm/briefs/conduct-*.md in the files stream. Each runs in diff_fixtures_start_callers.sh's callers_project, with
# diff_fixtures_start.sh's claude stub; a conduct fixture answers no herdr call, so conduct writes its
# brief and then dies at its workspace, with no agent start whose timing could differ between runs.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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
# base main, for <round>. Story s is in review, as fx_start_review_agent's is, so the head the brief
# names is that fixture's too, and an allow entry's hunk for one fits the other.
rules_review() {
  local round="$1"; shift
  rules_project review code "$@"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" _review-brief s "${CALLERS_PR}" main "${P}/.swarm/reviews/s.md"
    "$(git -C "${P}" rev-parse HEAD)" "${round}")
}

# The review brief, round 1 and round 2 (the round cap), with each setting it reads.
fx_rules_review_r1() { rules_review 1; }
fx_rules_review_r2() { rules_review 2; }
fx_rules_review_demote_r1() { rules_review 1 "demote_kinds = duplicate-code,efficiency"; }
fx_rules_review_demote_r2() { rules_review 2 "demote_kinds = duplicate-code,efficiency"; }
fx_rules_review_agent() { rules_review 1 "merge = agent"; }
fx_rules_review_codex_off() { rules_review 1 "codex = off"; }
fx_rules_review_builder_codex_off() { rules_review 1 "builder_codex = off"; }
fx_rules_review_ladder() { rules_review 1 "escalate_ladder = sonnet,opus"; }
fx_rules_review_verify_r1() { rules_review 1 "review_verify = full"; }
fx_rules_review_verify_r2() { rules_review 2 "review_verify = full"; }

# The builder's brief of story s (`swarm.sh _brief`), under each merge setting: merge_rule, which
# neither the review brief nor the conductor's expands, is story_brief's.
fx_rules_builder_human() { rules_project ready code; FX_CMD=(bash "${TREE}/bin/swarm.sh" _brief s); }
fx_rules_builder_agent() { rules_project ready code "merge = agent"; FX_CMD=(bash "${TREE}/bin/swarm.sh" _brief s); }

# rules_conduct <config line>... — the conductor of epic e, up to its workspace, which no herdr makes.
rules_conduct() {
  rules_project ready code "$@"
  FX_HERDR=""
  FX_CMD=(bash "${TREE}/bin/swarm.sh" conduct e)
  FX_CALLS=("herdr workspace list")
}

# The epic conductor's brief under merge = human (the default) and each setting it reads.
fx_rules_conduct_human() { rules_conduct; }
fx_rules_conduct_agent() { rules_conduct "merge = agent"; }
fx_rules_conduct_agent_costs() { rules_conduct "merge = agent" "merge_costs = on"; }
fx_rules_conduct_sign() { rules_conduct "sign_commits = true"; }
fx_rules_conduct_goal() { rules_conduct "goal = 3"; }
fx_rules_conduct_escalate_off() { rules_conduct "escalate_after = 0"; }
fx_rules_conduct_ladder() { rules_conduct "escalate_ladder = sonnet,opus"; }
fx_rules_conduct_ladder_findings() { rules_conduct "escalate_ladder = sonnet,opus" "step_up_findings = 5"; }
fx_rules_conduct_max_load() { rules_conduct "max_load = 1.5"; }
fx_rules_conduct_stack() { rules_conduct "stack_on_clash = on"; }

# rules_backlog <config line>... — the backlog conductor, story s moved out of epic e, up to its
# workspace. Its name ends in a hash of the project's path (conductor_name), which each fixture root
# changes, so once conduct exits the brief's copies of it are masked as <hash>, conduct's exit kept.
rules_backlog() {
  rules_project ready code "$@"
  sed -i.bak '/^epic: e$/d' "${P}/docs/stories/s.md" && rm "${P}/docs/stories/s.md.bak"
  FX_HERDR=""
  # shellcheck disable=SC2016 # the inner bash expands $1 and $f
  FX_CMD=(bash -c 'bash "$1" conduct --backlog; rc=$?; f=.swarm/briefs/conduct-backlog.md
    sed -E "s/(conduct-backlog-proj-)[0-9a-f]{6}/\1<hash>/g" "$f" > "$f.t" && mv "$f.t" "$f"; exit "$rc"' _
    "${TREE}/bin/swarm.sh")
  FX_CALLS=("herdr workspace list")
}

# The backlog conductor's brief under each merge setting, and merge_costs.
fx_rules_backlog_human() { rules_backlog; }
fx_rules_backlog_agent() { rules_backlog "merge = agent"; }
fx_rules_backlog_agent_costs() { rules_backlog "merge = agent" "merge_costs = on"; }
