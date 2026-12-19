# shellcheck shell=bash
# diff_fixtures_tidy.sh — tests/diff_run.sh's fixtures for swarm.sh tidy --yes's first half, tidy_panes
# (bin/lib/lifecycle.sh): the panes it lists and closes, from this project's tab records and herdr's
# agent and pane lists. Each runs in a git project with no worktrees, from the lead's pane (w:1), with a
# herdr stub (tidy_stub) that answers the two lists from files under ROOT and closes every pane but one
# named in ${ROOT}/stuck. So which panes are closed, the records left and the pane-closed lines are
# compared between a base that picks the panes with bin/lib/tidy_panes.py and a head that runs the
# binary's _tidy-panes entry. fx_tidy_panes_body runs that pick alone. Below them, tidy's second half,
# tidy_worktrees, gets a project with worktrees (fx_tidy_worktrees, fx_tidy_worktrees_yes), and
# tidy --board a board in git and one outside it (fx_tidy_board, fx_tidy_board_nogit); the two body
# fixtures run the binary's tidy alone once bin/ported/tidy is there. diff_run.sh sources this file,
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

# tidy's second half, tidy_worktrees: the worktrees under <repo>-wt/ it removes and keeps. The project
# has a bare origin at ${ROOT}/proj.git, and its gh stub (tidy_gh) lists the heads in
# ${ROOT}/open-heads as the open PRs. Commits get diff_gate_git_env's fixed author and date, so each
# kept line's short HEAD is the same on both trees.

# tidy_gh — write ${ROOT}/gh-stub: `pr list` prints ${ROOT}/open-heads, and every other call fails.
tidy_gh() {
  # shellcheck disable=SC2016 # the stub expands $1 and $2
  printf '#!/bin/sh\n[ "$1 $2" = "pr list" ] || exit 1\ncat %q\n' "${ROOT}/open-heads" > "${ROOT}/gh-stub"
  chmod +x "${ROOT}/gh-stub"
  : > "${ROOT}/open-heads"
}

# tidy_wt_project — tidy_project's project on main, its board holding the story aboard, *.bin ignored,
# pushed to its origin; and the worktrees, each made by tidy_wt. The command is tidy, from w:1.
tidy_wt_project() {
  tidy_project
  diff_gate_git_env
  git -C "${P}" symbolic-ref HEAD refs/heads/main
  mkdir -p "${P}/docs/stories"
  echo '*.bin' > "${P}/.gitignore"
  printf -- '---\nstatus: ready\n---\n' > "${P}/docs/stories/aboard.md"
  git -C "${P}" add .gitignore docs
  git -C "${P}" commit -q -m init
  git init -q --bare "${ROOT}/proj.git"
  git -C "${ROOT}/proj.git" symbolic-ref HEAD refs/heads/main
  git -C "${P}" remote add origin "${ROOT}/proj.git"
  git -C "${P}" push -q -u origin main
  tidy_gh
  echo '{"result":{"agents":[]}}' > "${ROOT}/agents.json"
  FX_GH="${ROOT}/gh-stub"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" tidy)
}

# tidy_wt <name> <branch> [reason]... — the worktree ${ROOT}/proj-wt/<name> on a new <branch> from
# origin/main, which hits each reason given and nothing more: locked (git locks it), pane (pane
# w:<n> is open in it, n its place in herdr's list), pr (its branch's PR is open), dirty (it holds an
# untracked file) and ahead (it has a commit origin lacks, made before the untracked file). The panes
# gather in TIDY_PANES, which tidy_wt_all writes to herdr's pane list after w:1, tidy's own.
tidy_wt() {
  local name="$1" branch="$2" w="${ROOT}/proj-wt/$1" r panes; shift 2
  git -C "${P}" worktree add -q -b "${branch}" "${w}" origin/main
  for r in "$@"; do
    case "${r}" in
      locked) git -C "${P}" worktree lock "${w}" ;;
      pane) TIDY_PANE_N=$((TIDY_PANE_N + 1)); TIDY_PANES+=",{\"pane_id\":\"w:${TIDY_PANE_N}\",\"cwd\":\"${w}\"}" ;;
      pr) echo "${branch}" >> "${ROOT}/open-heads" ;;
      ahead) echo "${name}" > "${w}/f-${name}"; git -C "${w}" add -A; git -C "${w}" commit -q -m "${name}" ;;
      dirty) echo scratch > "${w}/scratch.txt" ;;
    esac
  done
}

# tidy_wt_all — one removable worktree, gone: its story off the board, clean, HEAD on origin/main,
# holding big.bin, an ignored 1.5 MB file, so the freed size is in MB. Then one kept for each reason,
# in tidy_worktrees' order, each also hitting every later reason, so a swap of two reasons changes
# the reason a line names: aboard (its story is on the board), locked, bprnew (a board/ branch origin
# has no ref for: its board PR is not opened yet), pane, pr, dirty and ahead (HEAD not on origin).
# The first three are board/ branches with no origin ref, so the board-PR reason is a later reason
# of the first two too.
tidy_wt_all() {
  TIDY_PANES='{"pane_id":"w:1"}' TIDY_PANE_N=1
  tidy_wt gone story/gone
  head -c 1572864 /dev/zero > "${ROOT}/proj-wt/gone/big.bin"
  tidy_wt aboard board/aboard locked pane pr ahead dirty
  tidy_wt locked board/locked locked pane pr ahead dirty
  tidy_wt bprnew board/bprnew pane pr ahead dirty
  tidy_wt pane story/pane pane pr ahead dirty
  tidy_wt pr story/pr pr ahead dirty
  tidy_wt dirty story/dirty ahead dirty
  tidy_wt ahead story/ahead ahead
  printf '{"result":{"panes":[%s]}}\n' "${TIDY_PANES}" > "${ROOT}/panes.json"
}

# tidy alone: gone listed to remove, the seven kept each with its first reason, and nothing removed.
fx_tidy_worktrees() {
  tidy_wt_project; tidy_wt_all
  FX_CALLS+=("gh pr list")
  FX_EXPECT="(swarm.sh tidy --yes removes the 1 marked remove)"
}
# tidy --yes: gone removed, the count and the freed size line.
fx_tidy_worktrees_yes() {
  tidy_wt_project; tidy_wt_all
  FX_CMD=(bash "${TREE}/bin/swarm.sh" tidy --yes)
  FX_CALLS+=("gh pr list")
  FX_EXPECT="removed 1 of 1 worktrees, freed 1 MB"
}

# tidy --board: the stories and epics to go through with the user, then the lead's decided calls.
# The clock is pinned at TIDY_NOW: SWARM_DASH_NOW pins the binary's (internal/clock), and a date stub
# first on the command's PATH answers the bash's `date +%s` and `date +%Y-%m-%d` from it. Commits are
# dated whole days before it, so every age and day is the same on both trees, on any day.

# TIDY_NOW: the pinned instant, 2026-12-01T12:00:00Z in epoch seconds.
TIDY_NOW=1796126400

# tidy_board_project — a project whose board, docs/, is in git or not (tidy_board_item writes it).
# The command is tidy --board, outside herdr, with the clock pinned, and makes no call.
tidy_board_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/docs/epics"
  : > "${P}/.claude/swarm/config"
  # The board lists no README.md, and one keeps stories/ in git once its last story is deleted.
  echo board > "${P}/docs/stories/README.md"
  mkdir -p "${ROOT}/clock"
  # shellcheck disable=SC2016 # the stub expands $* and $@
  printf '#!/bin/sh\ncase "$*" in\n  +%%s) echo %s ;;\n  +%%Y-%%m-%%d) echo 2026-12-01 ;;\n  *) exec %q "$@" ;;\nesac\n' \
    "${TIDY_NOW}" "$(command -v date)" > "${ROOT}/clock/date"
  chmod +x "${ROOT}/clock/date"
  FX_ENV=("SWARM_DASH_NOW=${TIDY_NOW}" "PATH=${ROOT}/clock:${PATH}")
  FX_CWD="${P}"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" tidy --board)
  FX_CALLS=()
}

# tidy_board_item <stories|epics>/<slug> <status> [<key: value>...] — a story or epic file.
tidy_board_item() {
  local f="${P}/docs/$1.md" st="$2" kv; shift 2
  { echo ---; echo "status: ${st}"; for kv in "$@"; do echo "${kv}"; done; echo ---; echo; echo "# ${f##*/}"; } > "${f}"
}

# tidy_board_commit <days> <message> — commit everything, dated <days> whole days before TIDY_NOW.
tidy_board_commit() {
  local t=$(( TIDY_NOW - $1 * 86400 ))
  git -C "${P}" add -A
  GIT_COMMITTER_DATE="${t} +0000" GIT_AUTHOR_DATE="${t} +0000" git -C "${P}" commit -q -m "$2"
}

# tidy_board_decided_lists — a "Decided by the lead" list in each epic: the older day in built, the
# epic the shell lists first, so only the newest-first sort puts live's on top; an indented line goes
# on with its item, and a "- " line after the blank line is no call.
tidy_board_decided_lists() {
  printf '%s\n' '' '**Decided by the lead (2026-12-06), as the plan proposed; the user may overrule any of these:**' \
    '- split the epic in two,' '  as the plan proposed.' '- keep the cap at 300 lines.' '' '- not a call.' >> "${P}/docs/epics/built.md"
  printf '%s\n' '' '**Decided by the lead (2026-12-07):**' '- add port-close to its depends_on.' >> "${P}/docs/epics/live.md"
}

# In git. Listed: old-later (later, unchanged for exactly TIDY_BOARD_DAYS), orphan (its epic is off the
# board), dangling (a depends_on git never had; the one that left the board, and a hand step, are no
# reason) and built (an active epic whose one story merged). Not listed: new-later (blocked, unchanged
# for a day less) and live (an epic with a story on the board). Then the decided calls, newest first.
fx_tidy_board() {
  tidy_board_project
  diff_gate_git_env
  git -C "${P}" init -q
  git -C "${P}" symbolic-ref HEAD refs/heads/main
  tidy_board_item epics/built active
  tidy_board_item epics/live active
  tidy_board_item stories/s-built "done" "epic: built"
  tidy_board_decided_lists
  tidy_board_commit 60 init
  git -C "${P}" rm -q docs/stories/s-built.md
  tidy_board_commit 40 "Merge pull request #1 from o/story/s-built"
  tidy_board_item stories/old-later later
  tidy_board_commit 30 "park old-later"
  tidy_board_item stories/new-later blocked
  tidy_board_commit 29 "park new-later"
  tidy_board_item stories/orphan ready "epic: gone-epic"
  tidy_board_item stories/dangling ready "epic: live" "depends_on: [never-was, s-built, operator:hand-step]"
  tidy_board_commit 2 "plan orphan and dangling"
  FX_EXPECT="board: 4 of 6 stories and epics to go through with the user:"
}
# Outside git: no age judged (old-later is not listed), and a depends_on not on the board reads as
# gone, s-built too.
fx_tidy_board_nogit() {
  tidy_board_project
  tidy_board_item epics/live active
  tidy_board_item stories/old-later later
  tidy_board_item stories/dangling ready "epic: live" "depends_on: [s-built, operator:hand-step]"
  FX_EXPECT="board: 1 of 3 stories and epics to go through with the user:"
}

# tidy_body <line> <arg>... — the binary's tidy run directly, with <arg>... and the frame that tree's
# swarm.sh hands it, on a tree with bin/ported/tidy: the frame is read in the build through a stand-in
# binary that writes its environment for tidy and passes every other call to the real one, as
# fx_archive_body reads _archive's. Its stdout keeps only <line>, which is the FX_EXPECT, its exit 0.
# A tree without the marker runs no tidy and prints <line>, so the two trees match; against such a
# tree, the body's removals are the port's allow entry's to name.
tidy_body() {
  local want="$1" bin line; shift
  FX_EXPECT="${want}"
  if [[ ! -f "${TREE}/bin/ported/tidy" ]]; then FX_CMD=(echo "${want}"); FX_CALLS=(); return 0; fi
  bin="$(tidy_bin)"
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" = tidy ] || exec %q "$@"\nenv > %q\n' "${bin}" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  (cd "${FX_CWD}" && env ${FX_ENV[@]+"${FX_ENV[@]}"} SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${P}" \
    bash "${TREE}/bin/swarm.sh" tidy "$@" > /dev/null 2>&1) || true
  while IFS= read -r line; do
    case "${line}" in SWARMDEV_BIN=*) ;; SWARMDEV_*) FX_ENV+=("${line}") ;; esac
  done < "${ROOT}/frame.env"
  rm -f "${ROOT}/frame.env" "${ROOT}/frame-dump"
  # shellcheck disable=SC2016 # the inner bash expands $1, $2 and $@
  FX_CMD=(bash -c 'w="$1" b="$2"; shift 2; (exec -a swarm.sh "$b" tidy "$@") 2> /dev/null | grep -xF -- "$w"; exit 0' _ "${want}" "${bin}" "$@")
}
# fx_tidy_worktrees_yes's worktrees, removed by the binary's tidy --yes.
fx_tidy_worktrees_body() { tidy_wt_project; tidy_wt_all; tidy_body "removed 1 of 1 worktrees, freed 1 MB" --yes; }
# fx_tidy_board's board, read by the binary's tidy --board.
fx_tidy_board_body() { fx_tidy_board; tidy_body "board: 4 of 6 stories and epics to go through with the user:" --board; }
