# shellcheck shell=bash
# diff_fixtures_outcomes_join.sh — tests/diff_run.sh's fixtures for the join behind swarm.sh outcomes:
# the binary's _outcomes-join entry against bin/lib/outcomes_join.py, the helper it replaces. Each
# runs over outcomes_scene's project (tests/diff_fixtures_outcomes.sh), with the environment
# outcomes_report (bin/lib/reports.sh) hands the join. A tree with the entry's marker under
# bin/ported/ runs `swarm.sh _outcomes-join`; an older tree runs the Python with the same environment
# and, as swarm.sh puts it first on PATH, bin/gh-shim, so the gh call log is compared too.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# OJ_HEADER: the join's header line, which its run prints first (FX_EXPECT).
OJ_HEADER="$(printf '%s\t' date slug kind risk role model effort cost_usd tokens tells_findings tells_nudge \
  tells_resume closes findings_fixed pr pr_state attempts started tokens_input tokens_cache_write tokens_cache_read \
  tokens_output close_cause escalate_at dialog_at dialog escalated_at reset_at drop_at epic merged_at story_merged \
  findings_declined findings_fixed_by findings_declined_by pr_created_at start_to_pr_min pr_to_merge_min main_merges \
  subagent_cost_usd subagent_cost_by_model subagent_tokens building_min ci_min review_wait_min fixing_min \
  merge_wait_min rework held_min ready_wait_min green_to_review_min)"
OJ_HEADER="${OJ_HEADER%$'\t'}"
# OJ_BUILDER_ROLES: bash's BUILDER_ROLES (bin/swarm.sh), which outcomes_rows reads the builds by.
OJ_BUILDER_ROLES="code code-risky code-sonnet docs chore escalate verify"
# OJ_DAMAGED: a row of three columns, as a tab in a cwd leaves one: the join skips it with a line on
# stderr that quotes its first 80 characters, its quotes and tab escaped.
OJ_DAMAGED=$'2026-11-20\tdamaged\tcwd /tmp/it\'s a "tab" here, \xc3\xa9, and a tail past the eighty characters the line keeps'

# oj_meta <slug> <kind> <risk> <epic> — the slug's SWARM_META line as outcomes_report builds it for a
# story gh answered for: its PRs as the scene's gh stub lists them, each PR's first eight fields
# space-separated and the PRs joined by commas.
oj_meta() {
  local prs
  prs="$("${ROOT}/bin/gh" pr list --head "story/$1" | cut -f1-8 | tr '\t' ' ' | paste -sd, -)"
  printf '%s\t%s\t%s\t%s\t%s\t1\n' "$1" "$2" "$3" "${prs}" "$4"
}

# fx_outcomes_join_body — the join over outcomes_scene: every build's row, rework from the merged
# search, the findings joined to the latest build on their PR (delta's escalate build takes the
# code-review finding on #4), the damaged row skipped on stderr, and after a blank line the
# recurring block. SWARM_ROWS is outcomes_rows' output over the scene, as outcomes_report reads it,
# with OJ_DAMAGED after it; SWARM_META is each slug's line, and the cut name's with no story.
fx_outcomes_join_body() {
  local P="${ROOT}/proj" meta rows
  outcomes_scene
  meta="$(oj_meta alpha code low e1; oj_meta beta code '' e1; oj_meta delta code high e2; oj_meta gamma code '' e2
    printf '%s\t\t\t\t\t\n' "${OUTCOMES_CUT}"; oj_meta "${OUTCOMES_LONG}" docs '' e2)"
  rows="$(TZ=UTC SWARM_DASH_NOW="${OUTCOMES_NOW}" SWARM_ESCALATE_MODEL=fable python3 "${TREE}/bin/lib/outcomes_rows.py" \
    "${P}/.swarm/agents.tsv" "${P}/.swarm/events.tsv" 0000-00-00 "${ROOT}/claude-config/projects" "${OJ_BUILDER_ROLES}" \
    "${P}/.swarm/sessions")"
  FX_ENV+=("SWARM_META=${meta}" "SWARM_ROWS=${rows}"$'\n'"${OJ_DAMAGED}" SWARM_REWORK_SINCE= \
    SWARM_BACKLOG_CONDUCTOR=conduct-backlog-proj SWARM_GH_CACHE="${P}/.swarm/gh-cache" SWARM_GH_FRESH= \
    "SWARM_FINDING_REVIEWERS=codex fallback code-review ci conductor lead skeptic critic split-critic escaped")
  FX_CALLS=("gh pr list -R o/r --state merged --limit 1000")
  FX_EXPECT="${OJ_HEADER}"
  local args=("${P}/.swarm/findings.tsv" "${P}/docs" "${P}/.swarm/events.tsv")
  if [[ -f "${TREE}/bin/ported/_outcomes-join" ]]; then
    FX_CMD=(bash "${TREE}/bin/swarm.sh" _outcomes-join "${args[@]}")
  else
    # shellcheck disable=SC2016 # the inner bash expands its own arguments
    FX_CMD=(bash -c 'PATH="$1:${PATH}" SWARM_GH_LOG="$2" SWARM_GH_VIA="swarm.sh outcomes-join" exec python3 "${@:3}"' _
      "${TREE}/bin/gh-shim" "${P}/.swarm/gh-calls.tsv" "${TREE}/bin/lib/outcomes_join.py" "${args[@]}")
  fi
}

# fx_outcomes_join_body_gh_down — the same, with every gh call failing (no FX_GH): the merged search
# fails, so rework is left empty with its line on stderr, and every row and the block still print.
fx_outcomes_join_body_gh_down() {
  fx_outcomes_join_body
  FX_GH=""
}
