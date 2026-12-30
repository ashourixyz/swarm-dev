# shellcheck shell=bash
# diff_fixtures_brief.sh — tests/speed_run.sh's fixtures for the builder's brief: `swarm.sh _brief <slug>`
# (story_brief, bin/lib/build.sh), the same command on both trees, its stdout (the brief) and stderr
# compared byte for byte. Each runs from a copy of the tree's bin/ at ${ROOT}/plugin, beside the tree's
# plugin.json and a rules.md the fixture writes (BRIEF_RULES), so SWARM_HOME and the rules text are the
# same on both trees and a change to the repo's own rules.md never shows here. The copy runs the tree's
# own binary (SWARMDEV_BIN, diff_fixtures_plugin.sh's reader_plugin_bin). The project is a git repo at
# ${ROOT}/proj with its board under docs/ and story s1; one fixture per setting or board shape that
# changes a line of the brief. speed_run.sh
# sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a
# fixture sets.
# shellcheck disable=SC2119,SC2120 # a helper's optional argument that no fixture passes now
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# BRIEF_RULES: the plugin copy's rules.md, a line and a list item, as the real one has.
BRIEF_RULES='# swarm-dev rules (fixture)

- A pinned rule line.'

# brief_git <args>... — git in the fixture's build: no user config, a fixed author, no signing.
brief_git() { git -c user.name=t -c user.email=t@t -c commit.gpgsign=false -c init.defaultBranch=main "$@"; }

# brief_project [<config line>...] — the project at ${ROOT}/proj, a git repo whose board is docs/ (BB),
# its config those lines, and story s1 (code, touches x.sh, a Done when); and the plugin copy at
# ${ROOT}/plugin. Nothing is committed yet: brief_cmd commits. The command is the copy's
# swarm.sh _brief s1, from the project.
brief_project() {
  local home="${ROOT}/plugin"
  P="${ROOT}/proj"; BB="${P}/docs"
  mkdir -p "${P}/.claude/swarm" "${BB}/stories" "${BB}/epics" "${home}/.claude-plugin"
  brief_git init -q "${P}"
  if [[ $# -gt 0 ]]; then printf '%s\n' "$@" > "${P}/.claude/swarm/config"; else : > "${P}/.claude/swarm/config"; fi
  brief_story s1
  cp -R "${TREE}/bin" "${home}/"
  cp "${TREE}/.claude-plugin/plugin.json" "${home}/.claude-plugin/"
  # bin/lib/agents.sh reads the agents' environment lists from beside bin/.
  [[ ! -f "${TREE}/internal/agentenv/lists.txt" ]] || { mkdir -p "${home}/internal/agentenv"; cp "${TREE}/internal/agentenv/lists.txt" "${home}/internal/agentenv/"; }
  printf '%s\n' "${BRIEF_RULES}" > "${home}/rules.md"
  FX_CWD="${P}"
  FX_ENV=("SWARMDEV_BIN=$(reader_plugin_bin)")
}

# brief_story <slug> [<front matter line>...] — a code story on the board, touching x.sh, with those
# lines added to its front matter.
brief_story() {
  local slug="$1"; shift
  printf '%s\n' --- "status: ready" "kind: code" "touches: [x.sh]" "$@" --- "" "# ${slug}" "" "**Done when:**" "- it holds" > "${BB}/stories/${slug}.md"
}

# brief_cmd [<slug>] — commit every file in the project, then the command: the copy's swarm.sh _brief
# <slug> (s1 by default).
brief_cmd() {
  brief_git -C "${P}" add -A
  brief_git -C "${P}" commit -q -m init
  FX_CMD=(bash "${ROOT}/plugin/bin/swarm.sh" _brief "${1:-s1}")
}

# A story with no epic and no settings: the plain cleanup line, merge = human's rule, codex on.
fx_brief_plain() { brief_project; brief_cmd; }
