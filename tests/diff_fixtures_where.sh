# shellcheck shell=bash
# diff_fixtures_where.sh — tests/speed_run.sh's fixtures for `swarm.sh where <agent>`: where reads
# herdr's agent, pane, workspace and tab lists, finds the agent among this project's panes and gives
# its pane, workspace label and tab label. A base that runs where in bash and a head that runs the
# binary's where entry (cmd/swarm/where.go) must print the same line, exit the same way and make the
# same herdr calls. Each fixture runs where in a project whose tab record (.swarm/state/rec) names the
# panes it opened, with a herdr stub that answers each list from a file. speed_run.sh sources this file,
# and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# WHERE_AGENTS: herdr's agent list for the fixtures that find s1: another project's s1 first (its pane
# w2:p1 is in no tab record here), then s2, then this project's s1, whose entry names no tab, so its
# tab id comes from the pane list.
WHERE_AGENTS='{"result":{"agents":[{"name":"s1","pane_id":"w2:p1","tab_id":"w2:t1","workspace_id":"w2"},{"name":"s2","pane_id":"w1:p2"},{"name":"s1","pane_id":"w1:p1","workspace_id":"w1"}]}}'
# WHERE_PANES: herdr's pane list, which gives w1:p1's tab.
WHERE_PANES='{"result":{"panes":[{"pane_id":"w2:p1","tab_id":"w2:t1","workspace_id":"w2"},{"pane_id":"w1:p1","tab_id":"w1:t3","workspace_id":"w1"}]}}'
# WHERE_WS: herdr's workspace list, both workspaces labelled.
WHERE_WS='{"result":{"workspaces":[{"workspace_id":"w2","label":"other · e2"},{"workspace_id":"w1","label":"proj · e1"}]}}'
# WHERE_TABS: herdr's tab list, every tab labelled.
WHERE_TABS='{"result":{"tabs":[{"tab_id":"w2:t1","label":"e2"},{"tab_id":"w1:t3","label":"e1-2"}]}}'

# where_project <agents> <panes> <workspaces> <tabs> — the project, its tab record naming w1:p1 and
# w1:p2, and the herdr stub, which prints each list's text as given and an empty result for any other
# call. The command is `swarm.sh where s1` from the project. A head tree's binary is built here, in
# the fixture's build, so the run times where and not the build.
where_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/.swarm/state" "${ROOT}/lists"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"
  printf 'w1:p1 s1\nw1:p2 s2\n' > "${P}/.swarm/state/rec"
  printf '%s\n' "$1" > "${ROOT}/lists/agent"; printf '%s\n' "$2" > "${ROOT}/lists/pane"
  printf '%s\n' "$3" > "${ROOT}/lists/workspace"; printf '%s\n' "$4" > "${ROOT}/lists/tab"
  { printf '#!/bin/sh\nL=%q\n' "${ROOT}/lists"
    cat <<'STUB'
if [ "$2" = list ] && [ -f "${L}/$1" ]; then cat "${L}/$1"; else echo '{"result":{}}'; fi
STUB
  } > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/herdr-stub"
  ! tree_runs "${TREE}" _agent-where && ! tree_runs "${TREE}" where || where_bin > /dev/null 2>&1 || true
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" where s1)
  FX_CALLS=("herdr agent list" "herdr pane list" "herdr workspace list" "herdr tab list")
}

# where_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as speed_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
where_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" )
}

# This project's s1, past another project's s1 and an s2: its pane, its workspace's label and its tab's
# label, the tab id from herdr's pane list. Exit 0.
fx_where() { where_project "${WHERE_AGENTS}" "${WHERE_PANES}" "${WHERE_WS}" "${WHERE_TABS}"; }

# The own panes cases. Own panes are own_panes': each regular file of the state dir, *.tmp files among
# them, and only lines of one or two fields whose first is a pane id.
