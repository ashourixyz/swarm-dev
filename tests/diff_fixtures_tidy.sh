# shellcheck shell=bash
# diff_fixtures_tidy.sh — tests/diff_run.sh's fixtures for swarm.sh tidy --yes's first half, tidy_panes
# (bin/lib/lifecycle.sh): the panes it lists and closes, from this project's tab records and herdr's
# agent and pane lists. Each runs in a git project with no worktrees, from the lead's pane (w:1), with a
# herdr stub (tidy_stub) that answers the two lists from files under ROOT and closes every pane but one
# named in ${ROOT}/stuck. So which panes are closed, the records left and the pane-closed lines are
# compared between a base that picks the panes with bin/lib/tidy_panes.py and a head that runs the
# binary's _tidy-panes entry. fx_tidy_panes_body runs that pick alone. diff_run.sh sources this file,
# and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# tidy_project — the project, its empty tab record folder, the stub and the command: tidy --yes from
# w:1. A fixture writes the records with tidy_record and herdr's lists with tidy_lists. A tree with the
# _tidy-panes marker builds its binary here, so the command itself builds nothing.
tidy_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/.swarm/state"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"; : > "${ROOT}/stuck"
  tidy_stub
  [[ ! -f "${TREE}/bin/ported/_tidy-panes" ]] || tidy_bin > /dev/null
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=(HERDR_ENV=1 HERDR_PANE_ID=w:1)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" tidy --yes)
  FX_CALLS=("herdr agent list" "herdr pane list")
}

# tidy_stub — write ${ROOT}/herdr-stub: `agent list` and `pane list` print ${ROOT}/agents.json and
# ${ROOT}/panes.json, `pane close <id>` fails for an id on a line of ${ROOT}/stuck and succeeds for any
# other, and every other call fails.
tidy_stub() {
  printf '#!/bin/sh\nI="%s"\n' "${ROOT}" > "${ROOT}/herdr-stub"
  cat >> "${ROOT}/herdr-stub" <<'STUB'
case "$1 $2" in
  "agent list") cat "$I/agents.json" ;;
  "pane list") cat "$I/panes.json" ;;
  "pane close") ! grep -qxF -- "$3" "$I/stuck" ;;
  *) exit 1 ;;
esac
STUB
  chmod +x "${ROOT}/herdr-stub"
}

# tidy_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make
# test's.
# shellcheck disable=SC2016 # the inner bash expands $1
tidy_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}" )
}

# tidy_record <tab> <line>... — the tab record file <tab>, one "<pane> <name>" line each.
tidy_record() {
  local tab="$1"; shift
  printf '%s\n' "$@" > "${P}/.swarm/state/${tab}"
}

# tidy_lists <agents> <pane id>... — herdr's agent list, its agents the JSON objects <agents> joins,
# and its pane list, one pane for each id.
tidy_lists() {
  local agents="$1" ids="" id; shift
  for id in "$@"; do ids+="${ids:+,}{\"pane_id\":\"${id}\"}"; done
  printf '{"result":{"agents":[%s]}}\n' "${agents}" > "${ROOT}/agents.json"
  printf '{"result":{"panes":[%s]}}\n' "${ids}" > "${ROOT}/panes.json"
}

# tidy_agent <pane> <name> <status> — one agent of herdr's list, as tidy_lists joins them.
tidy_agent() { printf '{"pane_id":"%s","name":"%s","agent_status":"%s"}' "$1" "$2" "$3"; }

# tidy_mixed — the records and lists fx_tidy and fx_tidy_panes_body share. Listed: w:2 (no agent),
# w:3 and w:4 (retired, and herdr refuses to close w:4), and w:5, whose agent herdr names "" and whose
# record names sd-done. Kept: w:1, the pane tidy runs in, with no agent; w:6, an idle agent; w:7, a
# live pane no record names; and w:8, in a .tmp record.
tidy_mixed() {
  tidy_record ta "w:1 lead" "w:2 sa" "w:3 sb" "w:4 sc"
  tidy_record tb "w:5 sd-done" "w:6 se"
  tidy_record tc.tmp "w:8 sf"
  tidy_lists "$(tidy_agent w:3 sb-done idle),$(tidy_agent w:4 sc-done idle),$(tidy_agent w:5 "" idle),$(tidy_agent w:6 se idle)" \
    w:1 w:2 w:3 w:4 w:5 w:6 w:7 w:8
  echo w:4 > "${ROOT}/stuck"
}

# tidy_one <agents> <pane id>... — one record, w:2 for agent sa, in tab ta, with the lists as given.
tidy_one() { tidy_record ta "w:2 sa"; tidy_lists "$@"; }

# Three panes closed, one herdr refuses to close, and four kept: the listed lines, the records left,
# the pane-closed lines and `closed 3`.
fx_tidy() { tidy_project; tidy_mixed; FX_EXPECT="closed 3"; }

# Each of these closes nothing.
# A -done agent herdr has working: in a turn, so not retired.
fx_tidy_done_working() { tidy_project; tidy_record ta "w:2 sa-done"; tidy_lists "$(tidy_agent w:2 sa-done working)" w:1 w:2; }
# A -done agent herdr has blocked: on a prompt, so not retired.
fx_tidy_done_blocked() { tidy_project; tidy_record ta "w:2 sa-done"; tidy_lists "$(tidy_agent w:2 sa-done blocked)" w:1 w:2; }
# An idle agent with a plain name.
fx_tidy_plain_idle() { tidy_project; tidy_one "$(tidy_agent w:2 sa idle)" w:1 w:2; }
# An agent herdr has done, with a plain name: done is not retired.
fx_tidy_plain_done() { tidy_project; tidy_one "$(tidy_agent w:2 sa "done")" w:1 w:2; }
# A recorded pane with no agent that herdr's pane list no longer has.
fx_tidy_not_live() { tidy_project; tidy_one "" w:1; }

# An agent list tidy cannot read: it exits 1 with its die line and closes nothing, though w:2 would
# be empty if the list read as no agents.
fx_tidy_agents_not_json() { tidy_project; tidy_one "" w:1 w:2; echo 'herdr: not a list' > "${ROOT}/agents.json"; }
fx_tidy_agents_no_result() { tidy_project; tidy_one "" w:1 w:2; echo '{"result":{}}' > "${ROOT}/agents.json"; }
fx_tidy_agents_null() { tidy_project; tidy_one "" w:1 w:2; echo '{"result":{"agents":null}}' > "${ROOT}/agents.json"; }
# An idle agent with a plain name whose status is an object: tidy_panes.py's dict lookup raised on it,
# so tidy exits 1 with its die line and closes nothing, not even w:3, which has no agent.
fx_tidy_status_object() {
  tidy_project; tidy_record ta "w:2 sa" "w:3 sb"
  tidy_lists '{"pane_id":"w:2","name":"sa","agent_status":{"state":"idle"}}' w:1 w:2 w:3
}

# The pick alone, on fx_tidy's records and lists: the binary's _tidy-panes run directly, with the frame
# bin/swarm.sh would hand it and own_panes' ids, on a tree with its marker, so the run starts nothing
# but the binary; tidy_panes.py on an older tree. A tree with cmd/swarm/stdin_lists.go takes the two
# lists on stdin, a NUL between them; an older one takes them as arguments. Four lines, and exit 0.
fx_tidy_panes_body() {
  local bin
  tidy_project; tidy_mixed
  local own="SWARM_OWN=w:1 w:2 w:3 w:4 w:5 w:6 w:8" agents panes
  agents="$(cat "${ROOT}/agents.json")"; panes="$(cat "${ROOT}/panes.json")"
  if [[ -f "${TREE}/bin/ported/_tidy-panes" ]]; then
    bin="$(tidy_bin)"
    FX_ENV=("${own}" "SWARMDEV_PROJECT=${P}" "SWARMDEV_BOARD=${P}/docs")
    if [[ -f "${TREE}/cmd/swarm/stdin_lists.go" ]]; then
      printf '%s\0%s' "${agents}" "${panes}" > "${ROOT}/lists.in"
      FX_STDIN="${ROOT}/lists.in"
      FX_CMD=("${bin}" _tidy-panes "${P}/.swarm/state" w:1)
    else
      FX_CMD=("${bin}" _tidy-panes "${P}/.swarm/state" "${agents}" "${panes}" w:1)
    fi
  else
    FX_ENV=("${own}")
    FX_CMD=(python3 "${TREE}/bin/lib/tidy_panes.py" "${P}/.swarm/state" "${agents}" "${panes}" w:1)
  fi
  FX_CALLS=()
  FX_EXPECT=$'w:5\tsd-done\tretired\ttb'
}

# The done-agent rule (internal/drive's DoneOffBoard): one done or idle agent, off or on origin's board,
# whose session log shows what it still runs in the background. CLAUDE_CONFIG_DIR names
# ${ROOT}/claude, which holds the fake session logs, so no fixture reads ~/.claude/projects.

# tidy_board <slug>... — origin's board as the clone last fetched it: one commit on main holding
# docs/stories/<slug>.md, a story in review, for each slug, named by refs/remotes/origin/main and by
# refs/remotes/origin/HEAD, which is how tidy picks the base when base_branches is empty. The commit
# gets diff_gate_git_env's fixed author.
tidy_board() {
  local s
  diff_gate_git_env
  mkdir -p "${P}/docs/stories"
  for s in "$@"; do printf -- '---\nstatus: review\n---\n' > "${P}/docs/stories/${s}.md"; done
  git -C "${P}" add docs
  git -C "${P}" commit -q -m board
  git -C "${P}" update-ref refs/remotes/origin/main HEAD
  git -C "${P}" symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
}

# tidy_session <sid> <command> — session <sid>'s log under ${ROOT}/claude/projects: a background Bash
# task that runs <command>, then the turn's end. The launch names no output file, so the task is live.
tidy_session() {
  mkdir -p "${ROOT}/claude/projects/p"
  printf '%s\n' \
    '{"type":"assistant","message":{"content":[{"type":"tool_use","id":"u1","name":"Bash","input":{"command":"'"$2"'","run_in_background":true}}]}}' \
    '{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"u1","content":"Command running in background with ID: b1"}]},"toolUseResult":{"backgroundTaskId":"b1"}}' \
    '{"type":"assistant","message":{"content":[{"type":"text","text":"waiting"}],"stop_reason":"end_turn"}}' \
    > "${ROOT}/claude/projects/p/$1.jsonl"
}

# tidy_live <record> <slug> <command> <on-board>... — one idle agent, <record> at w:2 in tab epic-a,
# in the worktree folder worktree_for names for <slug>, ${ROOT}/proj-wt/<slug>. The folder does not
# exist, so it holds nothing to lose. agents.tsv names its session, s1, whose log ran <command> in the
# background; a <command> of "" writes no log. origin's board holds the stories <on-board> names.
tidy_live() {
  local rec="$1" slug="$2" cmd="$3"; shift 3
  tidy_project; tidy_board "$@"
  tidy_record epic-a "w:2 ${rec}"
  tidy_lists "$(printf '{"pane_id":"w:2","name":"%s","agent_status":"idle","cwd":"%s/proj-wt/%s"}' "${rec}" "${ROOT}" "${slug}")" w:1 w:2
  printf '2026-12-14\tcode\t%s\tclaude\topus\thigh\ts1\n' "${rec}" > "${P}/.swarm/agents.tsv"
  [[ -z "${cmd}" ]] || tidy_session s1 "${cmd}"
  FX_ENV+=("CLAUDE_CONFIG_DIR=${ROOT}/claude")
}

# (a) Only a swarm.sh watch live, its story off the board: closed, as main closes it.
fx_tidy_watcher_gone() { tidy_live watcher watcher "swarm.sh watch --epic e" other; }
# (b) The same with its story on the board: kept, and not listed.
fx_tidy_watcher_on_board() { tidy_live watcher watcher "swarm.sh watch --epic e" watcher; }
# (c) A review agent waiting on its builder with a background swarm.sh wait --stall, its story in
# review: kept, and not listed.
fx_tidy_review_waits_builder() { tidy_live review-builder builder "swarm.sh wait --stall builder" builder; }
# (d) A review agent whose background swarm.sh merge still runs, its story off the board: kept and
# named, where main closed it mid-merge.
fx_tidy_live_merge() { tidy_live review-merger merger "swarm.sh merge https://github.com/o/r/pull/1" other; }
# (e) A background make test still runs, its story off the board: kept and named, where main closed it.
fx_tidy_live_test() { tidy_live tester tester "make test TESTS=tests/x_test.sh" other; }
# (f) No session log, its story off the board: kept, naming why, where main closed it.
fx_tidy_no_log() { tidy_live nolog nolog "" other; }
