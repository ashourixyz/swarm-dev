# shellcheck shell=bash
# diff_fixtures_where.sh — tests/diff_run.sh's fixtures for `swarm.sh where <agent>`: where reads
# herdr's agent, pane, workspace and tab lists, finds the agent among this project's panes and gives
# its pane, workspace label and tab label. A base that runs where in bash and a head that runs the
# binary's where entry (cmd/swarm/where.go) must print the same line, exit the same way and make the
# same herdr calls. Each fixture runs where in a project whose tab record (.swarm/state/rec) names the
# panes it opened, with a herdr stub that answers each list from a file. diff_run.sh sources this file,
# and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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
  [[ ! -f "${TREE}/bin/ported/_agent-where" && ! -f "${TREE}/bin/ported/where" ]] || where_bin > /dev/null 2>&1 || true
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" where s1)
  FX_CALLS=("herdr agent list" "herdr pane list" "herdr workspace list" "herdr tab list")
}

# where_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
where_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}" )
}

# This project's s1, past another project's s1 and an s2: its pane, its workspace's label and its tab's
# label, the tab id from herdr's pane list. Exit 0.
fx_where() { where_project "${WHERE_AGENTS}" "${WHERE_PANES}" "${WHERE_WS}" "${WHERE_TABS}"; }

# A tab herdr gives no label for: the tab is the name of the tab record that holds the pane (rec),
# with herdr's tab id.
fx_where_tab_unlabelled() {
  where_project "${WHERE_AGENTS}" "${WHERE_PANES}" "${WHERE_WS}" '{"result":{"tabs":[{"tab_id":"w1:t3"}]}}'
}

# A workspace list that is not JSON: the workspace is -, and the tab keeps its label.
fx_where_ws_not_json() { where_project "${WHERE_AGENTS}" "${WHERE_PANES}" 'not json' "${WHERE_TABS}"; }

# s1 only in another project's pane: where fails, saying herdr lists no s1 in this project's panes, and
# reads no list after the agent list.
fx_where_other_project() {
  where_project '{"result":{"agents":[{"name":"s1","pane_id":"w2:p1"}]}}' "${WHERE_PANES}" "${WHERE_WS}" "${WHERE_TABS}"
  FX_CALLS=("herdr agent list")
}

# An agent list that is not JSON: where fails, saying so, and reads no other list.
fx_where_agents_not_json() {
  where_project 'not json' "${WHERE_PANES}" "${WHERE_WS}" "${WHERE_TABS}"
  FX_CALLS=("herdr agent list")
}

# An agent list whose first agent is no object: the Python raised and the Go stops on stderr, both
# with nothing on stdout, so where fails with its own line, that herdr gave a list it could not read.
fx_where_agent_not_object() {
  where_project '{"result":{"agents":[7,{"name":"s1","pane_id":"w1:p1"}]}}' "${WHERE_PANES}" "${WHERE_WS}" "${WHERE_TABS}"
  FX_CALLS=("herdr agent list")
}

# s1 as S1: where finds this project's s1 and prints the name cut as agent_name cuts it, s1.
fx_where_name_cut() {
  where_project "${WHERE_AGENTS}" "${WHERE_PANES}" "${WHERE_WS}" "${WHERE_TABS}"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" where S1)
}

# The own panes cases. Own panes are own_panes': each regular file of the state dir, *.tmp files among
# them, and only lines of one or two fields whose first is a pane id.

# s1's pane recorded only in a *.tmp file of the state dir: own_panes takes it, so where finds s1.
fx_where_tmp_record() {
  where_project "${WHERE_AGENTS}" "${WHERE_PANES}" "${WHERE_WS}" "${WHERE_TABS}"
  printf 'w1:p2 s2\n' > "${P}/.swarm/state/rec"
  printf 'w1:p1 s1\n' > "${P}/.swarm/state/rec.tmp"
}

# s1's pane on a line of three fields, which is no tab record: where finds no s1 in this project's
# panes and reads no list after the agent list.
fx_where_three_fields() {
  where_project "${WHERE_AGENTS}" "${WHERE_PANES}" "${WHERE_WS}" "${WHERE_TABS}"
  printf 'w1:p1 s1 extra\nw1:p2 s2\n' > "${P}/.swarm/state/rec"
  FX_CALLS=("herdr agent list")
}

# s1 in a pane another project's tab record holds: that project's records are not this one's, so where
# finds no s1 here and reads no list after the agent list.
fx_where_other_records() {
  where_project '{"result":{"agents":[{"name":"s1","pane_id":"w2:p1"}]}}' "${WHERE_PANES}" "${WHERE_WS}" "${WHERE_TABS}"
  mkdir -p "${ROOT}/other/.claude/swarm" "${ROOT}/other/.swarm/state"
  : > "${ROOT}/other/.claude/swarm/config"
  printf 'w2:p1 s1\n' > "${ROOT}/other/.swarm/state/rec"
  FX_CALLS=("herdr agent list")
}

# The body: swarm.sh _agent-where on fx_where's lists, which a head tree runs in the binary, with its
# stdout, stderr and exit status dropped, so tests/nopy_list.txt can bar python3 for it. A tree with no
# bin/ported/_agent-where runs nothing, so both trees match.
fx_agent_where_body() {
  where_project "${WHERE_AGENTS}" "${WHERE_PANES}" "${WHERE_WS}" "${WHERE_TABS}"
  FX_CALLS=()
  if [[ -f "${TREE}/bin/ported/_agent-where" ]]; then
    FX_ENV=("SWARM_TABS=${WHERE_TABS}")
    # shellcheck disable=SC2016 # the inner bash expands $@
    FX_CMD=(bash -c 'bash "$@" > /dev/null 2>&1; exit 0' _ "${TREE}/bin/swarm.sh" _agent-where s1 \
      "$(printf 'w1:p1\nw1:p2')" "${P}/.swarm/state" "${WHERE_AGENTS}" "${WHERE_PANES}" "${WHERE_WS}")
  else
    FX_CMD=(true)
  fi
}
