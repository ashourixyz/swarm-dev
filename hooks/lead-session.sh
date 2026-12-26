# shellcheck shell=bash
# lead-session.sh — sourced by swarm.sh's bin/lib/lifecycle.sh, to tell the lead's session from any other.
# No hook sources it: the binary's _lead-stop and _user-caught-reminder tell the lead apart in-process.

# lead_project <dir> — print the swarm project whose lead's session runs in <dir>, or fail. The swarm binary
# decides (`_lead-project`, internal/leadsession): the lead is no agent (an agent's environment has
# SWARM_AGENT, a Claude agent's and a `claude -p` it runs, or SWARM_GH_CALLER, every agent's, clean_env's);
# it runs outside any linked worktree, so the user's own worktree sessions are not the lead either; and it
# is in a swarm project, $SWARM_PROJECT, else the nearest folder at or above <dir> with
# .claude/swarm/config, as find_project looks. This wrapper hands the binary those three values, so the
# binary reads none of them. It finds the binary with bin/lib/binary.sh's binary_find from the plugin root
# above this file, sourcing binary.sh when no swarm.sh lib has, and so never fetches or builds one: with no
# binary, or one that fails, it fails, so lead_caller and lead_rename take the session for no lead's. The
# binary's stderr is dropped, as git's was.
lead_project() {
  local here="${BASH_SOURCE[0]%/*}" bin
  [[ "${here}" != "${BASH_SOURCE[0]}" ]] || here=.
  # shellcheck source=bin/lib/binary.sh
  declare -F binary_find > /dev/null || source "${here}/../bin/lib/binary.sh" 2> /dev/null || return 1
  bin="$(binary_find "${here}/.." 2> /dev/null)" || return 1
  [[ "${bin}" == */* ]] || bin="./${bin}"
  "${bin}" _lead-project "$1" "${SWARM_AGENT:-}" "${SWARM_GH_CALLER:-}" "${SWARM_PROJECT:-}" 2> /dev/null
}
