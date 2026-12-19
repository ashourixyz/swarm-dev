# shellcheck shell=bash
# diff_fixtures_brief.sh — tests/diff_run.sh's fixtures for the builder's brief: `swarm.sh _brief <slug>`
# (story_brief, bin/lib/build.sh), the same command on both trees, its stdout (the brief) and stderr
# compared byte for byte. Each runs from a copy of the tree's bin/ at ${ROOT}/plugin, beside the tree's
# plugin.json and a rules.md the fixture writes (BRIEF_RULES), so SWARM_HOME and the rules text are the
# same on both trees and a change to the repo's own rules.md never shows here. The copy runs the tree's
# own binary (SWARMDEV_BIN, diff_fixtures_plugin.sh's reader_plugin_bin). The project is a git repo at
# ${ROOT}/proj with its board under docs/ and story s1; one fixture per setting or board shape that
# changes a line of the brief. fx_brief_body runs the entry alone on the tree's binary. diff_run.sh
# sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a
# fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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

# brief_epic <slug> [<front matter line>...] — an active epic on the board.
brief_epic() {
  local slug="$1"; shift
  printf '%s\n' --- "status: active" "$@" --- "" "# ${slug}" "" "**Done when:** its stories merge." > "${BB}/epics/${slug}.md"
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

# A story in an epic with a check: and another story: the plain cleanup line, then the check line.
fx_brief_epic_check() {
  brief_project
  brief_epic e "check: make lint"
  brief_story s1 "epic: e"; brief_story s2 "epic: e"
  brief_cmd
}

# The epic's last story: the cleanup line deletes the epic too.
fx_brief_epic_last() {
  brief_project
  brief_epic e
  brief_story s1 "epic: e"
  brief_cmd
}

# commit_trailers: the trailers line, one trailer a line, each trimmed.
fx_brief_trailers() {
  brief_project "commit_trailers = Co-Authored-By: A B <a@example.com> ;  Signed-off-by: C <c@example.com>"
  brief_cmd
}

# sign_commits = true: the sign rule's line.
fx_brief_sign() { brief_project "sign_commits = true"; brief_cmd; }

# codex on, set, and off: off drops the codex loop for the PR body's line.
fx_brief_codex_on() { brief_project "codex = on"; brief_cmd; }
fx_brief_codex_off() { brief_project "codex = off"; brief_cmd; }

# merge human, set, and agent: the merge rule's two sentences.
fx_brief_merge_human() { brief_project "merge = human"; brief_cmd; }
fx_brief_merge_agent() { brief_project "merge = agent"; brief_cmd; }

# A project brief without its final newline, and lesson-tagged lines in AGENTS.md, CLAUDE.md and
# .claude/CLAUDE.md, one of them in both AGENTS.md and CLAUDE.md, beside untagged lines: the brief, then
# each tagged line once, in file order.
fx_brief_project_rules() {
  brief_project
  printf '# Brief\n\n- Sign nothing.' > "${P}/.claude/swarm/brief.md"
  printf '%s\n' "# Agents" "- Shared rule. <!-- lesson: shared -->" "- An untagged line." "- Agents only. <!--lesson:agents-one-->" > "${P}/AGENTS.md"
  printf '%s\n' "- Claude only. <!-- lesson: claude-one -->" "- Shared rule. <!-- lesson: shared -->" "- <!-- lesson: Not-Lower --> skipped" > "${P}/CLAUDE.md"
  printf '%s\n' "- Dot claude. <!-- lesson: dot-claude -->" > "${P}/.claude/CLAUDE.md"
  brief_cmd
}

# A board outside the repo: the story by its full path, and a cleanup line that leaves it to the lead.
fx_brief_board_outside() {
  brief_project "board_dir = ${ROOT}/vault"
  BB="${ROOT}/vault"; mkdir -p "${BB}/stories"
  brief_story s1
  brief_cmd
}

# A story git does not track (as fix_main's is): its full path, and the cleanup line that leaves it to
# the lead.
fx_brief_untracked() {
  brief_project
  mv "${BB}/stories/s1.md" "${ROOT}/s1.md"
  brief_cmd
  mv "${ROOT}/s1.md" "${BB}/stories/s1.md"
}

# No rules.md in the plugin: the brief carries none of its rules, and stderr says so.
fx_brief_no_rules() { brief_project; rm "${ROOT}/plugin/rules.md"; brief_cmd; }

# The body: _brief s1 on fx_brief_epic_check's project, run as the tree's binary. Its frame is the one
# the tree's swarm.sh hands the binary for _brief, read in the build through a stand-in binary: it
# passes every other call to the real one, and for _brief writes its SWARMDEV_ names alone and its
# arguments, and exits; both files go once read. So the run gets every setting and path swarm.sh would
# give it, SWARMDEV_HOME the plugin copy, never through swarm.sh, whose own start runs awk (port-frame's).
# A tree with no bin/ported/_brief runs nothing; on one with it, the command fails when the entry exits
# non-zero or prints nothing, and its stdout, stderr and status go nowhere else.
fx_brief_body() {
  local bin line args=()
  fx_brief_epic_check
  [[ -f "${TREE}/bin/ported/_brief" ]] || { FX_CMD=(true); FX_ENV=(); return 0; }
  bin="$(reader_plugin_bin)"
  # The stand-in writes the frame's own names alone, never the rest of the build's environment, which
  # holds the caller's: a token exported there must not land in a file.
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" = _brief ] || exec %q "$@"\nenv | grep "^SWARMDEV_" > %q\nprintf "%%s\\n" "$@" > %q\n' \
    "${bin}" "${ROOT}/frame.env" "${ROOT}/frame.args" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  (cd "${P}" && env -u CLAUDE_PROJECTS_DIR -u SWARM_GH_CACHE CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
    SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${P}" bash "${ROOT}/plugin/bin/swarm.sh" _brief s1 < /dev/null > /dev/null)
  FX_ENV=()
  while IFS= read -r line; do
    case "${line}" in SWARMDEV_BIN=*) ;; SWARMDEV_*) FX_ENV+=("${line}") ;; esac
  done < "${ROOT}/frame.env"
  while IFS= read -r line; do args+=("${line}"); done < "${ROOT}/frame.args"
  rm -f "${ROOT}/frame.env" "${ROOT}/frame.args" "${ROOT}/frame-dump"
  # shellcheck disable=SC2016 # the inner bash expands $@ and out
  FX_CMD=(bash -c 'out="$("$@" 2> /dev/null)" && [ -n "${out}" ]' _ "${bin}" "${args[@]}")
}
