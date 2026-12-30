# shellcheck shell=bash
# diff_fixtures_session.sh — tests/speed_run.sh's fixture for session_for_pane (bin/lib/agents.sh): the
# Claude session id that herdr's agent list gives for a pane. require_claude, flow's lead row and
# upgrade's resume read it. A base tree runs its own bash function; a head tree with the binary's
# _session-for-pane entry (its marker under bin/ported/) runs the entry, straight from the binary,
# never through swarm.sh, whose frame starts awk. The entry needs no frame, so none is set.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# SESSION_LIST: what the herdr stub prints for herdr agent list: a session in w:1, a null
# agent_session in w:2, a session with no value in w:3, a null value (which Python printed as None) in
# w:4, and a pane_id that is the number 7.
SESSION_LIST='{"result":{"agents":[{"pane_id":"w:1","agent_session":{"value":"s-one"}},{"pane_id":"w:2","agent_session":null},{"pane_id":"w:3","agent_session":{"kind":"claude"}},{"pane_id":"w:4","agent_session":{"value":null}},{"pane_id":7,"agent_session":{"value":"s-seven"}}]}}'

# SESSION_LOOKUPS: what the command runs, given the lookup as its first word and its arguments after
# it: each pane of SESSION_LIST and one herdr does not list, then w:1 while herdr prints text that is
# not JSON, and while herdr fails. Each prints its pane, what the lookup printed as a caller's $( )
# reads it, and its exit status.
# shellcheck disable=SC2016 # the inner bash expands $1, $p and the rest
SESSION_LOOKUPS='
look() { local out rc=0; out="$("$@")" || rc=$?; printf "%s=%s exit=%s\n" "${p}" "${out}" "${rc}"; }
run="$1"; shift
for p in w:1 w:2 w:3 w:4 7 w:9; do look "${run}" "$@" "${p}"; done
p=w:1
SESSION_HERDR=not-json look "${run}" "$@" "${p}"
SESSION_HERDR=fail look "${run}" "$@" "${p}"
'

# session_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as speed_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
session_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" )
}
