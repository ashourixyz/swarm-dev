# shellcheck shell=bash
# lead-session.sh — sourced by the hooks that act only in the lead's session (lead-stop.sh,
# user-caught-reminder.sh), so both tell the lead apart the same way: lead_project "$(session_dir <cwd>)".

# lead_project <dir> — print the swarm project whose lead's session runs in <dir> (session_dir's folder),
# or fail. The swarm binary decides (`_lead-project`, internal/leadsession): the lead is no agent (an
# agent's environment has SWARM_AGENT, a Claude agent's and a `claude -p` it runs, or SWARM_GH_CALLER,
# every agent's, clean_env's); it runs outside any linked worktree, so the user's own worktree
# sessions are not the lead either; and it is in a swarm project, $SWARM_PROJECT, else the nearest folder
# at or above <dir> with .claude/swarm/config, as find_project looks. This wrapper hands the binary those
# three values, so the binary reads none of them. It finds the binary with bin/lib/binary.sh's
# binary_find from the plugin root above this file, sourcing binary.sh when no swarm.sh lib has, and so
# never fetches or builds one: with no binary, or one that fails, it fails, so lead-stop.sh allows the
# stop and user-caught-reminder.sh says nothing. The binary's stderr is dropped, as git's was.
lead_project() {
  local here="${BASH_SOURCE[0]%/*}" bin
  [[ "${here}" != "${BASH_SOURCE[0]}" ]] || here=.
  # shellcheck source=bin/lib/binary.sh
  declare -F binary_find > /dev/null || source "${here}/../bin/lib/binary.sh" 2> /dev/null || return 1
  bin="$(binary_find "${here}/.." 2> /dev/null)" || return 1
  [[ "${bin}" == */* ]] || bin="./${bin}"
  "${bin}" _lead-project "$1" "${SWARM_AGENT:-}" "${SWARM_GH_CALLER:-}" "${SWARM_PROJECT:-}" 2> /dev/null
}

# session_dir <cwd> — print the folder a hook looks for the lead from, or fail: the folder the session
# started in (CLAUDE_PROJECT_DIR, which Claude Code sets for each hook it runs), else <cwd>, the hook
# input's cwd. The cwd is the shell's folder, which moves when the lead cd's somewhere to read docs.
# It fails when that folder is in a plugin copy, under <config dir>/plugins/cache/ or
# plugins/marketplaces/ (CLAUDE_CONFIG_DIR, else ~/.claude): the marketplace clone is swarm-dev's own
# repo, whose board is no project of the lead's. Paths compare physically, as lead_project prints them.
# The swarm binary decides (`_session-dir`, internal/leadsession's SessionDir). This wrapper hands it
# CLAUDE_PROJECT_DIR, CLAUDE_CONFIG_DIR and HOME, so the binary reads none of them, and finds it as
# lead_project does, never fetching or building one: with no binary, or one that fails, it fails, so
# lead-stop.sh allows the stop and user-caught-reminder.sh says nothing.
session_dir() {
  local here="${BASH_SOURCE[0]%/*}" bin
  [[ "${here}" != "${BASH_SOURCE[0]}" ]] || here=.
  # shellcheck source=bin/lib/binary.sh
  declare -F binary_find > /dev/null || source "${here}/../bin/lib/binary.sh" 2> /dev/null || return 1
  bin="$(binary_find "${here}/.." 2> /dev/null)" || return 1
  [[ "${bin}" == */* ]] || bin="./${bin}"
  "${bin}" _session-dir "$1" "${CLAUDE_PROJECT_DIR:-}" "${CLAUDE_CONFIG_DIR:-}" "${HOME:-}" 2> /dev/null
}
