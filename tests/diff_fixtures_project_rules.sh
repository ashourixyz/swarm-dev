# shellcheck shell=bash
# diff_fixtures_project_rules.sh — tests/diff_run.sh's fixtures for the rules every brief ends with
# (project_rules, bin/lib/build.sh): swarm-dev's rules.md, the project's brief, then each lesson-tagged
# line of its AGENTS.md, CLAUDE.md and .claude/CLAUDE.md once. A base that printed them in bash, with
# grep and awk, and a head that runs the binary's `_rule project-rules` must print the same brief, say
# the same on stderr and write the same files. The review fixtures run `swarm.sh _review-brief`, the
# fallback ones codex-review's fallback reviewer, whose brief (codexreview's Brief) lands in the files
# stream; each on a project whose brief lacks its final newline and whose AGENTS.md and CLAUDE.md hold
# the same lesson line (project_rules_files), and each once from a plugin copy with no rules.md.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# PROJECT_RULES_PR: the PR the review fixtures' brief is for.
PROJECT_RULES_PR=https://github.com/o/r/pull/1

# project_rules_files <project> — the project's brief, with no final newline; AGENTS.md and CLAUDE.md,
# each with the same lesson line, beside a plain line and a second lesson line in CLAUDE.md; and a
# lesson line in .claude/CLAUDE.md, the last a brief carries.
project_rules_files() {
  mkdir -p "$1/.claude/swarm"
  printf 'PR-BRIEF: run make check before you push' > "$1/.claude/swarm/brief.md"
  printf '%s\n' '# Agents' '- the shared rule <!-- lesson: pr-shared -->' 'a plain line, no tag' > "$1/AGENTS.md"
  printf '%s\n' 'See AGENTS.md.' '- the shared rule <!-- lesson: pr-shared -->' '- the claude rule <!--lesson:pr-claude-->' \
    > "$1/CLAUDE.md"
  printf '%s\n' '- the nested rule <!-- lesson: pr-nested -->' > "$1/.claude/CLAUDE.md"
}

# project_rules_plugin [norules] — PR_HOME, the plugin root the command's swarm.sh runs from: the tree,
# or with norules a copy of its bin/, hooks/, plugin manifest and agent env lists with no rules.md,
# which runs the tree's own binary (SWARMDEV_BIN, added to FX_ENV).
project_rules_plugin() {
  local f
  PR_HOME="${TREE}"
  [[ "${1:-}" == norules ]] || return 0
  PR_HOME="${ROOT}/norules"
  mkdir -p "${PR_HOME}/internal/agentenv"
  for f in bin hooks .claude-plugin; do [[ ! -d "${TREE}/${f}" ]] || cp -R "${TREE}/${f}" "${PR_HOME}/"; done
  [[ ! -f "${TREE}/internal/agentenv/lists.txt" ]] || cp "${TREE}/internal/agentenv/lists.txt" "${PR_HOME}/internal/agentenv/"
  FX_ENV+=("SWARMDEV_BIN=$(reader_plugin_bin)")
}

# project_rules_review [norules] — diff_fixtures_cmds.sh's empty project with story s1 of epic e in
# review (an epic's conductor, conduct-e, as the backlog's name hashes the fixture root, which differs
# between the trees) and project_rules_files' files; the command is `swarm.sh _review-brief s1` for
# PROJECT_RULES_PR, from the plugin root project_rules_plugin gives.
project_rules_review() {
  diff_empty_project
  mkdir -p "${ROOT}/proj/docs/stories" "${ROOT}/proj/docs/epics"
  printf '%s\n' '---' 'status: review' 'kind: code' 'epic: e' 'touches: [a.sh]' '---' '' '# s1' '' '**Done when:**' \
    '- it holds' > "${ROOT}/proj/docs/stories/s1.md"
  printf '%s\n' '---' 'status: active' '---' '' '# e' > "${ROOT}/proj/docs/epics/e.md"
  project_rules_files "${ROOT}/proj"
  FX_ENV=()
  project_rules_plugin "$@"
  FX_CMD=(bash "${PR_HOME}/bin/swarm.sh" _review-brief s1 "${PROJECT_RULES_PR}" main "${ROOT}/proj/.swarm/reviews/s1.md" abc1234 1)
}

# The review agent's brief, ending with rules.md, the brief and the three lesson lines.
fx_project_rules_review() { project_rules_review; }
# The same from a plugin with no rules.md: the brief without it, and the missing line on stderr.
fx_project_rules_review_no_rules() { project_rules_review norules; }

# project_rules_fallback [norules] — fx_start_fallback (diff_fixtures_start_callers.sh): codex-review for
# story s with codex at its usage limit, whose fallback reviewer's brief .swarm/briefs/fallback/s.md the
# files stream holds; with project_rules_files' files, run from the plugin root project_rules_plugin
# gives, its stderr through fx_start_fallback's mask.
# shellcheck disable=SC2016 # the inner bash expands $@
project_rules_fallback() {
  fx_start_fallback
  project_rules_files "${P}"
  project_rules_plugin "$@"
  FX_CMD=(bash -c 'exec 2> >(sed -E "s/within [0-9]+ s$/within <n> s/" >&2); exec bash "$@"' _
    "${PR_HOME}/bin/swarm.sh" codex-review main)
}

# The fallback reviewer's brief, ending with the same rules.
fx_project_rules_fallback() { project_rules_fallback; }
# The same from a plugin with no rules.md: the brief is still written, and the fallback's line says why.
fx_project_rules_fallback_no_rules() { project_rules_fallback norules; }

# The body: the rules alone, on project_rules_files' files with the tree's rules.md, run without
# swarm.sh, whose own start runs awk (its SWARM_SLEEP_SCALE check), so tests/nopy_list.txt can bar awk
# for them. A tree with bin/ported/_rule runs its binary directly with the frame set here; one without
# it runs bash's project_rules with build.sh sourced and the three names swarm.sh sets. Either prints
# the nested lesson line last, which FX_EXPECT names.
fx_project_rules_body() {
  local p
  diff_empty_project
  project_rules_files "${ROOT}/proj"
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_EXPECT='- the nested rule <!-- lesson: pr-nested -->'
  if [[ ! -f "${TREE}/bin/ported/_rule" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands its arguments
    FX_CMD=(bash -c 'SWARM_HOME="$1"; PROJECT_DIR="$2"; PROJECT_BRIEF="$2/.claude/swarm/brief.md"
      . "$1/bin/lib/build.sh" && project_rules' _ "${TREE}" "${p}")
    return 0
  fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs")
  FX_CMD=("$(reader_plugin_bin)" _rule project-rules "${p}/.claude/swarm/brief.md")
}
