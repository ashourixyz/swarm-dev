#!/usr/bin/env bash
# lead_stop_test.sh — hooks/lead-stop.sh against stubs. The hook, alone in its hooks/ (it sources
# nothing), is copied beside a bin/swarm.sh stub that prints $STUB_NEXT for _step (next's step) and
# $STUB_BOARD for config board_dir (_step sleeps $STUB_SLEEP first, or exits 1 after with STUB_FAIL, and
# writes the file $STUB_WRITE when set; config board_dir sleeps $STUB_CONFIG_SLEEP, or fails with
# STUB_CONFIG_FAIL). config lead_stop prints on, or with STUB_REAL_CONFIG runs the real swarm.sh, so the
# project's config sets it. And a
# herdr stub named by HERDR_BIN_PATH, whose agent list is $STUB_AGENTS, which the hook's binary (make
# test's SWARMDEV_BIN) runs; the herdr first on PATH logs path-herdr and fails. `agents` writes the project's
# .swarm/state panes and STUB_AGENTS together. Each stub records the command it ran; every case
# checks the hook's stdout and, in run, the events.tsv line it left, read for its outcome (its
# role= and version= tail aside). The copy's plugin.json is the repo's.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

HOOK="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/hooks/lead-stop.sh"
LIB="$(dirname "${HOOK}")/../bin/lib" PLUGIN_JSON="$(dirname "${HOOK}")/../.claude-plugin/plugin.json"
VERSION="$(python3 -c 'import json, sys; print(json.load(open(sys.argv[1]))["version"])' "${PLUGIN_JSON}")"
root="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${root}"' EXIT
root="$(cd "${root}" && pwd -P)"   # as git prints it, so paths compare
export CLAUDE_CONFIG_DIR="${root}/claude-config"   # under its own root, so parallel runs share no ~/.claude
project="${root}/project"
mkdir -p "${root}/plugin/hooks" "${root}/plugin/bin/lib" "${root}/plugin/.claude-plugin" "${root}/herdr-bin" "${root}/path-bin" "${project}/.claude/swarm" "${project}/docs/stories" "${project}/docs/epics"
: > "${project}/.claude/swarm/config"
cp "${HOOK}" "${root}/plugin/hooks/"
cp "${LIB}/binary.sh" "${root}/plugin/bin/lib/"   # so a hook that fetched or built through binary.sh shows in the no-binary case
cp "${PLUGIN_JSON}" "${root}/plugin/.claude-plugin/"
cat > "${root}/plugin/bin/swarm.sh" <<'EOF'
#!/usr/bin/env bash
echo "$*" >> "${STUB_RAN}"; echo "${SWARM_PROJECT}" > "${STUB_RAN}.project"
case "$1 ${2:-}" in
  "_step "*) [[ -z "${STUB_SLEEP:-}" ]] || sleep "${STUB_SLEEP}"
        [[ -z "${STUB_WRITE:-}" ]] || echo written > "${STUB_WRITE}"
        printf '%s\nwhy\n' "${STUB_NEXT}"
        [[ -z "${STUB_FAIL:-}" ]] || exit 1 ;;   # after its line, so only the exit status says it failed
  "config lead_stop") [[ -z "${STUB_REAL_CONFIG:-}" ]] || exec "${STUB_REAL_CONFIG}" "$@"
          echo on ;;
  "config board_dir") [[ -z "${STUB_CONFIG_SLEEP:-}" ]] || sleep "${STUB_CONFIG_SLEEP}"
          [[ -z "${STUB_CONFIG_FAIL:-}" ]] || exit 1
          echo "${STUB_BOARD}" ;;
esac
EOF
cat > "${root}/herdr-bin/herdr" <<'EOF'
#!/usr/bin/env bash
echo herdr >> "${STUB_RAN}"
[[ -z "${STUB_HERDR_FAIL:-}" ]] || exit 1
printf '{"result":{"agents":%s}}\n' "${STUB_AGENTS:-[]}"
EOF
cat > "${root}/path-bin/herdr" <<'EOF'
#!/bin/sh
echo path-herdr >> "${STUB_RAN}"
exit 1
EOF
chmod +x "${root}/plugin/bin/swarm.sh" "${root}/herdr-bin/herdr" "${root}/path-bin/herdr"
# A total deadline of 45 x 0.05 = 2.25 seconds.
export STUB_RAN="${root}/ran" STUB_BOARD="${project}/docs" SWARM_SLEEP_SCALE=0.05 HERDR_ENV=1 HERDR_BIN_PATH="${root}/herdr-bin/herdr"
export PATH="${root}/path-bin:${PATH}" SWARMDEV_BIN="${SWARMDEV_BIN:?make test hands every test the swarm binary in SWARMDEV_BIN}"
unset SWARM_AGENT SWARM_GH_CALLER SWARM_PROJECT CLAUDE_PROJECT_DIR CLAUDE_PID   # a hook's, or a builder's for make test
fails=0 cases=0

check() { # <name> <test...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi
}

# agents [<name> <tab> <status>]... — herdr runs each agent in a pane of tab <tab> (a .swarm/state
# line); status EMPTY writes the pane with no agent in it. Read by the next run, which clears them.
agents() {
  local json="" n=0
  mkdir -p "${project}/.swarm/state"
  while [[ $# -gt 0 ]]; do
    n=$((n + 1)); echo "w1:p${n} $1" >> "${project}/.swarm/state/$2"
    [[ "$3" == EMPTY ]] || json+="${json:+,}{\"name\":\"$1\",\"pane_id\":\"w1:p${n}\",\"agent_status\":\"$3\"}"
    shift 3
  done
  export STUB_AGENTS="[${json}]"
}

# read_events <file> <outcome|fields> — each line's command, target and outcome, space-separated, or
# its fields as sorted key=value pairs; nothing when <file> is missing. The outcome column is the text
# up to its first " ~~ ", and the fields are the key=value words after it, a later key winning, as
# append_event writes them.
read_events() {
  python3 -c 'import os, sys
for l in open(sys.argv[1]).read().splitlines() if os.path.exists(sys.argv[1]) else ():
    r = l.split("\t"); o, _, t = (r[4] if len(r) > 4 else "").partition(" ~~ ")
    f = dict(w.partition("=")[::2] for w in t.split(" ") if "=" in w and not w.startswith("="))
    print(" ".join(r[1:3] + [o]) if sys.argv[2] == "outcome" else " ".join("%s=%s" % kv for kv in sorted(f.items())))' \
    "$1" "$2"
}

# run <events line, or nothing> [<stop_hook_active>] — the hook on a Stop input from $CWD (the
# project by default), its session_id $SESSION, empty when unset; stdout in out, the stubs' commands in
# ran, the line's fields in fields. It checks the one events.tsv line the run left in the project,
# read for its outcome, or that it left none, then clears the agents. It first removes the step the
# last run kept (.swarm/lead/stop-step), unless KEEP_STEP is set.
run() {
  local events="${project}/.swarm/events.tsv" ev
  rm -f "${events}" "${STUB_RAN}"
  [[ -n "${KEEP_STEP:-}" ]] || rm -f "${project}/.swarm/lead/stop-step"
  out="$(printf '{"hook_event_name":"Stop","cwd":"%s","stop_hook_active":%s,"session_id":"%s"}' "${CWD:-${project}}" \
    "${2:-false}" "${SESSION:-}" | "${root}/plugin/hooks/lead-stop.sh")"
  ev="$(read_events "${events}" outcome)"; fields="$(read_events "${events}" fields)"
  ran="$(cat "${STUB_RAN}" 2>/dev/null | tr '\n' ' ')" || ran=""
  cases=$((cases + 1))
  check "case ${cases} (${STUB_NEXT:-}) logs: ${1:-nothing}" [ "${ev}" = "$1" ]
  rm -rf "${project}/.swarm/state"; export STUB_AGENTS="[]"
}

# blocked <line> — out is the block decision naming <line>.
blocked() {
  [[ "$(python3 -c 'import json, sys; d = json.loads(sys.argv[1]); print(d["decision"], d["reason"])' "${out}" 2>/dev/null)" \
    == "block next says: $1. Start it now, or tell the user why it cannot start." ]]
}

STUB_NEXT="plan-epic X" run "lead-stop plan-epic blocked"
check "plan-epic with no agent blocks, naming the line" blocked "plan-epic X"
herdrs="$(tr ' ' '\n' <<< "${ran}" | grep herdr | tr '\n' ' ')" || herdrs=""
check "and lists the agents from the herdr HERDR_BIN_PATH names, not the one on PATH" [ "${herdrs}" = "herdr " ]
check "its line's fields are role=lead and version=, plugin.json's" [ "${fields}" = "role=lead version=${VERSION}" ]
mv "${root}/plugin/.claude-plugin/plugin.json" "${root}/plugin.json.off"
STUB_NEXT="plan-epic X" run "lead-stop plan-epic blocked"
check "with no plugin.json the line still carries role=lead, and no version=" [ "${fields}" = "role=lead" ]
mv "${root}/plugin.json.off" "${root}/plugin/.claude-plugin/plugin.json"

agents survey scope-X working
STUB_NEXT="plan-epic X" run "lead-stop plan-epic allowed"
check "plan-epic with survey in scope-X allows" [ -z "${out}" ]

agents survey scope-X EMPTY
STUB_NEXT="plan-epic X" run "lead-stop plan-epic blocked"
check "plan-epic with survey's pane empty blocks" blocked "plan-epic X"
agents survey scope-X unknown
STUB_NEXT="plan-epic X" run "lead-stop plan-epic blocked"
check "plan-epic with survey unknown to herdr blocks" blocked "plan-epic X"

STUB_NEXT="plan-epic X" STUB_HERDR_FAIL=1 run "lead-stop plan-epic allowed"
check "plan-epic when herdr's agent list fails allows" [ -z "${out}" ]
STUB_NEXT="plan-epic X" STUB_AGENTS='"junk"' run "lead-stop plan-epic allowed"
check "plan-epic when herdr's agent list is not one allows" [ -z "${out}" ]
STUB_NEXT="plan-epic X" HERDR_ENV='' run "lead-stop plan-epic allowed"
check "plan-epic outside herdr allows" [ -z "${out}" ]

agents conduct-e safer working
STUB_NEXT="conduct E" run "lead-stop conduct allowed"
check "conduct with its conductor working allows" [ -z "${out}" ]

agents other other working
STUB_NEXT="story s1" run "lead-stop story blocked"
check "story with only another agent blocks" blocked "story s1"
agents s1 elsewhere working
STUB_NEXT="story s1" run "lead-stop story allowed"
check "story with its builder working allows" [ -z "${out}" ]

long="a-story-slug-well-past-thirty-two-characters"
agents "${long:0:32}" epic working
STUB_NEXT="resume ${long}" run "lead-stop resume allowed"
check "resume with a slug past 32 characters finds its builder" [ -z "${out}" ]
agents "conduct-${long:0:24}" epic working
STUB_NEXT="conduct ${long}" run "lead-stop conduct allowed"
check "conduct with an epic past 24 characters finds its conductor" [ -z "${out}" ]
agents big_slug epic working
STUB_NEXT="story Big_Slug" run "lead-stop story allowed"
check "story finds its builder by agent_name's lowercase name" [ -z "${out}" ]

agents critic scope-X-2 working
STUB_NEXT="plan-epic X" run "lead-stop plan-epic allowed"
check "plan-epic with an agent in scope-X-2 allows" [ -z "${out}" ]
agents critic scope-X2 working other scope-X-y working
STUB_NEXT="plan-epic X" run "lead-stop plan-epic blocked"
check "plan-epic with agents in scope-X2 and scope-X-y only blocks" blocked "plan-epic X"
agents "" other working
STUB_NEXT="plan-epic X" run "lead-stop plan-epic blocked"
check "plan-epic with only a nameless agent elsewhere blocks" blocked "plan-epic X"

CWD="${project}/docs/stories" STUB_NEXT="plan-epic X" run "lead-stop plan-epic blocked"
check "from a folder inside the project it blocks as at its root" blocked "plan-epic X"
check "and runs swarm.sh on the project" [ "$(cat "${STUB_RAN}.project")" = "${project}" ]

# The lead's shell in a plugin copy, to read docs: the cache's copy and the marketplace clone both hold
# swarm-dev's own .claude/swarm/config. If the session folder (CLAUDE_PROJECT_DIR) stops coming first,
# the first case goes red; if the plugin-copy check goes, the hook runs next on swarm-dev's board.
cache="${CLAUDE_CONFIG_DIR}/plugins/cache/swarm-dev/swarm-dev/1.0.0" market="${CLAUDE_CONFIG_DIR}/plugins/marketplaces/swarm-dev"
mkdir -p "${cache}/.claude/swarm" "${cache}/docs" "${market}/.claude/swarm" "${market}/docs"
: > "${cache}/.claude/swarm/config"; : > "${market}/.claude/swarm/config"
CWD="${cache}/docs" CLAUDE_PROJECT_DIR="${project}" STUB_NEXT="plan-epic X" run "lead-stop plan-epic blocked"
check "with the shell in a plugin copy, the session's project is the one it reads" blocked "plan-epic X"
check "and runs swarm.sh on the session's project" [ "$(cat "${STUB_RAN}.project")" = "${project}" ]
CWD="${cache}/docs" STUB_NEXT="plan-epic X" run ""
check "with the shell in the plugin cache and no session folder it allows and runs nothing" [ -z "${out}${ran}" ]
check "and logs nothing in the copy" [ ! -e "${cache}/.swarm/events.tsv" ]
CWD="${market}" STUB_NEXT="plan-epic X" run ""
check "nor from the marketplace clone" [ -z "${out}${ran}" ]
CWD="${project}" CLAUDE_PROJECT_DIR="${market}" STUB_NEXT="plan-epic X" run ""
check "a session started in a plugin copy allows, wherever its shell is" [ -z "${out}${ran}" ]
CWD="${project}" CLAUDE_PROJECT_DIR="${project}" STUB_NEXT="plan-epic X" run "lead-stop plan-epic blocked"
check "a lead whose session and shell are both in its project blocks as before" blocked "plan-epic X"
rm -rf "${CLAUDE_CONFIG_DIR}/plugins"

agents survey scope-X idle
STUB_NEXT="plan-epic X" run "lead-stop plan-epic allowed"
check "plan-epic with survey idle in scope-X allows" [ -z "${out}" ]
mkdir -p "${project}/.swarm/X"; echo '{}' > "${project}/.swarm/X/survey.json"
echo "# X" > "${project}/docs/epics/X.md"; touch -t 202001010000 "${project}/docs/epics/X.md"
STUB_NEXT="plan-epic X" run "lead-stop plan-epic blocked"
check "plan-epic with only survey's answer (the plan not yet verified) blocks" blocked "plan-epic X"
echo '{}' > "${project}/.swarm/X/critic.json"
STUB_NEXT="plan-epic X" run "lead-stop plan-epic allowed"
check "plan-epic with its planners closed and the critic's answer in .swarm/X allows" [ -z "${out}" ]
STUB_NEXT="plan-epic X" STUB_CONFIG_FAIL=1 run "lead-stop plan-epic allowed"
check "plan-epic when config board_dir fails allows" [ -z "${out}" ]
touch -t 201901010000 "${project}/.swarm/X/critic.json"
STUB_NEXT="plan-epic X" run "lead-stop plan-epic blocked"
check "plan-epic with only an answer older than the epic (a previous plan) blocks" blocked "plan-epic X"
echo '{"cut' > "${project}/.swarm/X/critic.json" # vacuous-test: ok, a cut-off answer on purpose
STUB_NEXT="plan-epic X" run "lead-stop plan-epic blocked"
check "plan-epic with only an answer that is not JSON blocks" blocked "plan-epic X"
rm -rf "${project}/.swarm/X" "${project}/docs/epics/X.md"

STUB_NEXT="plan-hld H" run "lead-stop plan-hld blocked"
check "plan-hld with no agent blocks, naming the line" blocked "plan-hld H"
agents planner plan-H working
STUB_NEXT="plan-hld H" run "lead-stop plan-hld allowed"
check "plan-hld with an agent in plan-H allows" [ -z "${out}" ]
agents critic plan-H-2 working
STUB_NEXT="plan-hld H" run "lead-stop plan-hld allowed"
check "plan-hld with an agent in plan-H-2 allows" [ -z "${out}" ]
agents survey scope-H working
STUB_NEXT="plan-hld H" run "lead-stop plan-hld blocked"
check "plan-hld with an agent in scope-H only blocks" blocked "plan-hld H"
mkdir -p "${project}/.swarm/H" "${project}/docs/hld"
echo "# H" > "${project}/docs/hld/H.md"; touch -t 202001010000 "${project}/docs/hld/H.md"
echo '{}' > "${project}/.swarm/H/critic.json"
STUB_NEXT="plan-hld H" run "lead-stop plan-hld allowed"
check "plan-hld with the critic's answer newer than the HLD allows" [ -z "${out}" ]
touch -t 201901010000 "${project}/.swarm/H/critic.json"
STUB_NEXT="plan-hld H" run "lead-stop plan-hld blocked"
check "plan-hld with only an answer older than the HLD blocks" blocked "plan-hld H"
echo '{"cut' > "${project}/.swarm/H/critic.json" # vacuous-test: ok, a cut-off answer on purpose
STUB_NEXT="plan-hld H" run "lead-stop plan-hld blocked"
check "plan-hld with only an answer that is not JSON blocks" blocked "plan-hld H"
rm -rf "${project}/.swarm/H" "${project}/docs/hld"

STUB_NEXT="hld H" run "lead-stop hld blocked"
check "hld with no _board-finish-H blocks, naming the line" blocked "hld H"
mkdir -p "${root}/project-wt/_board-finish-H"
STUB_NEXT="hld H" run "lead-stop hld allowed"
check "hld with _board-finish-H allows" [ -z "${out}" ]
STUB_NEXT="hld G" run "lead-stop hld blocked"
check "hld G with only _board-finish-H blocks" blocked "hld G"
rm -rf "${root}/project-wt"

start=$(date +%s)
STUB_NEXT="plan-epic X" STUB_SLEEP=1.5 STUB_CONFIG_SLEEP=1.5 run "lead-stop plan-epic allowed"
check "next and config board_dir past the one deadline together allow" [ -z "${out}" ]
check "that deadline ends the hook within 5 seconds" [ $(($(date +%s) - start)) -lt 5 ]

g() { git -C "${project}" -c user.name=t -c user.email=t@t "$@"; }
g init -q && g add .claude && g commit -q -m init && g branch board/scope-X   # board-pr start: no stories yet
STUB_NEXT="plan-epic X" run "lead-stop plan-epic allowed"
check "plan-epic with board/scope-X and no origin/HEAD to compare (a lookup error) allows" [ -z "${out}" ]
g update-ref refs/remotes/origin/main HEAD && g symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
STUB_NEXT="plan-epic X" run "lead-stop plan-epic blocked"
check "plan-epic with board/scope-X at the base (started, no stories) blocks" blocked "plan-epic X"
g update-ref refs/heads/board/scope-X "$(g commit-tree -p HEAD -m stories "HEAD^{tree}")"
STUB_NEXT="plan-epic X" run "lead-stop plan-epic allowed"
check "plan-epic with stories committed on board/scope-X (planned alone, waiting on approval) allows" [ -z "${out}" ]
STUB_NEXT="plan-epic Y" run "lead-stop plan-epic blocked"
check "plan-epic Y with only board/scope-X blocks" blocked "plan-epic Y"
g branch board/plan-H   # board-pr start: at the base
STUB_NEXT="plan-hld H" run "lead-stop plan-hld blocked"
check "plan-hld with board/plan-H at the base blocks" blocked "plan-hld H"
g update-ref refs/heads/board/plan-H "$(g commit-tree -p HEAD -m epics "HEAD^{tree}")"
STUB_NEXT="plan-hld H" run "lead-stop plan-hld allowed"
check "plan-hld with commits on board/plan-H allows" [ -z "${out}" ]
g worktree add -q "${root}/wt" -b wt
CWD="${root}/wt" STUB_NEXT="plan-epic Y" run ""
check "from a worktree (not the lead) it allows" [ -z "${out}" ]
check "and runs nothing" [ -z "${ran}" ]
check "and logs nothing in the worktree" [ ! -e "${root}/wt/.swarm/events.tsv" ]
CWD="${root}/wt/.claude" STUB_NEXT="plan-epic Y" SWARM_PROJECT="${project}" run ""
check "from a worktree folder with SWARM_PROJECT set it runs nothing" [ -z "${out}${ran}" ]
g worktree remove --force "${root}/wt"
rm -rf "${project}/.git"

# A plan PR that closed unmerged: the real swarm.sh board-pr done, in a project of its own with a
# local bare origin and a gh stub listing ${root}/prs, clears its critic's answer, so the hook no
# longer counts that plan as drafted; a merged plan PR, a start with no PR, a name that is no plan and
# an answer newer than the branch's tip (a re-plan) keep it. The run() above checks the project it
# names. SWARM_SLEEP_SCALE=1 gives the hook a 45 s deadline, so a slow machine cannot turn a block
# into an allow.
lead_project="${project}" project="${root}/bp"
export SWARM_SLEEP_SCALE=1
mkdir -p "${project}/.claude/swarm" "${project}/docs/epics" "${project}/docs/hld" "${root}/bp-bin"
: > "${project}/.claude/swarm/config"
echo .swarm/ > "${project}/.gitignore"
echo "# x" > "${project}/docs/epics/x.md"; echo "# h" > "${project}/docs/hld/h.md"
touch -t 202001010000 "${project}/docs/epics/x.md" "${project}/docs/hld/h.md"
git init -q --bare "${root}/bp-origin.git"; git -C "${root}/bp-origin.git" symbolic-ref HEAD refs/heads/main
g init -q -b main && g add -A && g commit -q -m init && g remote add origin "${root}/bp-origin.git" && g push -q -u origin main
# shellcheck disable=SC2016 # $1 and $2 are the stub's
printf '#!/usr/bin/env bash\ncase "$1 $2" in "pr list") cat "%s" ;; *) exit 1 ;; esac\n' "${root}/prs" > "${root}/bp-bin/gh"
chmod +x "${root}/bp-bin/gh"
# bpr <args> — the real swarm.sh board-pr on this project; its exit status in bpr_rc, stdout in bpr_out.
bpr() {
  bpr_rc=0
  bpr_out="$(cd "${project}" && env -u HERDR_PANE_ID PATH="${root}/bp-bin:${PATH}" GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t \
    GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t bash "$(dirname "${HOOK}")/../bin/swarm.sh" board-pr "$@" 2>/dev/null)" || bpr_rc=$?
}
# plan_pr <name> <subject> <state> [<commit date>] — board-pr start <name>; unless <state> is NONE (a
# start abandoned with no PR), a plan committed on board/<name> (at <commit date>, else now) and its
# one PR in <state> on that tip; the critic's answer in .swarm/<subject>, dated 2022 (after the board's
# files, before a commit made now); then board-pr done <name>.
plan_pr() {
  local wt="${root}/bp-wt/_board-$1"
  bpr start "$1"
  echo '[]' > "${root}/prs"
  if [[ "$3" != NONE ]]; then
    echo plan > "${wt}/docs/plan.md"; git -C "${wt}" add -A
    ( [[ -z "${4:-}" ]] || export GIT_COMMITTER_DATE="$4"; git -C "${wt}" -c user.name=t -c user.email=t@t commit -q -m plan )
    printf '[{"state":"%s","headRefOid":"%s"}]\n' "$3" "$(g rev-parse "board/$1")" > "${root}/prs"
  fi
  mkdir -p "${project}/.swarm/$2"; echo '{}' > "${project}/.swarm/$2/critic.json"
  touch -t 202201010000 "${project}/.swarm/$2/critic.json"
  bpr "done" "$1"
}
export STUB_BOARD="${project}/docs"
mkdir -p "${project}/.swarm/x"; echo '{}' > "${project}/.swarm/x/critic.json"
STUB_NEXT="plan-epic x" run "lead-stop plan-epic allowed"
check "plan-epic with a reported plan and no board PR yet allows" [ -z "${out}" ]

plan_pr scope-x x CLOSED
check "board-pr done scope-x after its PR closed exits 0" [ "${bpr_rc}" -eq 0 ]
check "and names the critic's answer it removed" \
  [ "${bpr_out}" = "removed ${root}/bp-wt/_board-scope-x, board/scope-x and .swarm/x/critic.json" ]
STUB_NEXT="plan-epic x" run "lead-stop plan-epic blocked"
check "plan-epic after its plan PR closed and board-pr done blocks" blocked "plan-epic x"
plan_pr plan-h h CLOSED
check "board-pr done plan-h after its PR closed exits 0" [ "${bpr_rc}" -eq 0 ]
STUB_NEXT="plan-hld h" run "lead-stop plan-hld blocked"
check "plan-hld after its plan PR closed and board-pr done blocks" blocked "plan-hld h"

plan_pr scope-x x MERGED
check "board-pr done scope-x after its PR merged exits 0" [ "${bpr_rc}" -eq 0 ]
check "and names no critic's answer" [ "${bpr_out}" = "removed ${root}/bp-wt/_board-scope-x and board/scope-x" ]
STUB_NEXT="plan-epic x" run "lead-stop plan-epic allowed"
check "plan-epic after its plan PR merged and board-pr done still allows" [ -z "${out}" ]
plan_pr scope-x x NONE
check "board-pr done scope-x on a start with no PR exits 0" [ "${bpr_rc}" -eq 0 ]
STUB_NEXT="plan-epic x" run "lead-stop plan-epic allowed"
check "plan-epic after board-pr done on a start with no PR still allows" [ -z "${out}" ]
plan_pr scope-x x CLOSED 2021-01-01T00:00:00
check "board-pr done scope-x on a closed PR older than the answer exits 0" [ "${bpr_rc}" -eq 0 ]
STUB_NEXT="plan-epic x" run "lead-stop plan-epic allowed"
check "plan-epic with a re-plan's answer newer than the closed PR's tip still allows" [ -z "${out}" ]
plan_pr scope-creep creep CLOSED
check "board-pr done scope-creep (no epic creep: no plan) keeps .swarm/creep/critic.json" \
  [ "${bpr_rc}" -eq 0 -a -f "${project}/.swarm/creep/critic.json" ]

# An epic y on origin that the main checkout has not pulled: the PR's worktree, which board-pr start
# makes from origin, names it, so scope-y is a plan PR.
git clone -q "${root}/bp-origin.git" "${root}/bp-clone"
echo "# y" > "${root}/bp-clone/docs/epics/y.md"
git -C "${root}/bp-clone" add -A && git -C "${root}/bp-clone" -c user.name=t -c user.email=t@t commit -q -m y \
  && git -C "${root}/bp-clone" push -q origin main
plan_pr scope-y y CLOSED
check "board-pr done scope-y, an epic only on origin, removes .swarm/y/critic.json" \
  [ "${bpr_rc}" -eq 0 -a ! -e "${project}/.swarm/y/critic.json" -a ! -e "${project}/docs/epics/y.md" ]
project="${lead_project}"; export STUB_BOARD="${project}/docs" SWARM_SLEEP_SCALE=0.05

agents conduct-e safer working
STUB_NEXT="collect conduct-e" run "lead-stop collect blocked"
check "collect blocks while its conductor still works: the report waits on the lead" blocked "collect conduct-e"
STUB_NEXT="collect conduct-e" run "lead-stop collect blocked"
check "collect blocks with its conductor gone" blocked "collect conduct-e"

agents conduct-backlog-proj-abc123 conduct-backlog-proj-abc123 working
STUB_NEXT="story s1" run "lead-stop story allowed"
check "story with the backlog conductor working allows" [ -z "${out}" ]
agents conduct-backlog-proj-abc123-done2 conduct-backlog-proj-abc123 "done"
STUB_NEXT="story s1" run "lead-stop story blocked"
check "story with only a retired backlog conductor blocks" blocked "story s1"

report="${project}/.swarm/conduct-backlog.report.md"
echo "not started: s1 (waits on s2's merge)" > "${report}"
touch -t 202001010000 "${project}/docs/stories" "${project}/docs/epics"
touch -t 202101010000 "${report}"   # after the board, and well before anything written below
STUB_NEXT="story s1" run "lead-stop story allowed"
check "story with the backlog report newer than every board item allows" [ -z "${out}" ]
STUB_NEXT="story s1" STUB_CONFIG_FAIL=1 run "lead-stop story allowed"
check "story when config board_dir fails allows" [ -z "${out}" ]
echo x > "${project}/docs/stories/s3.md"
STUB_NEXT="story s1" run "lead-stop story blocked"
check "story with a board item newer than the report blocks" blocked "story s1"
STUB_NEXT="resume s1" run "lead-stop resume allowed"
check "resume of a slug the report lists as not started allows" [ -z "${out}" ]
STUB_NEXT="resume s" run "lead-stop resume blocked"
check "resume of a slug the report names only as a prefix blocks" blocked "resume s"
rm -f "${report}" "${project}/docs/stories/s3.md"

for step in "wait conduct-E" gate "done" "retro v1.3.0"; do
  STUB_NEXT="${step}" run "lead-stop ${step%% *} allowed"
  check "${step} allows" [ -z "${out}" ]
  check "${step} looks up nothing else" [ "${ran}" = "config lead_stop _step " ]
done

STUB_NEXT="plan-epic X" run "" true
check "stop_hook_active allows" [ -z "${out}" ]
check "stop_hook_active runs nothing" [ -z "${ran}" ]

STUB_NEXT="plan-epic X" SWARM_AGENT=builder run ""
check "SWARM_AGENT allows" [ -z "${out}" ]
check "SWARM_AGENT runs no next" [ -z "${ran}" ]
STUB_NEXT="plan-epic X" SWARM_GH_CALLER=builder run ""
check "SWARM_GH_CALLER (any agent's) allows and runs no next" [ -z "${out}${ran}" ]

start=$(date +%s)
STUB_NEXT="plan-epic X" STUB_SLEEP=30 run "lead-stop - allowed"
check "a next past the timeout allows with empty stdout" [ -z "${out}" ]
check "the timeout ends it within 10 seconds" [ $(($(date +%s) - start)) -lt 10 ]

start=$(date +%s)
STUB_NEXT="plan-epic X" STUB_SLEEP=30 SWARM_SLEEP_SCALE=0 run "lead-stop - allowed"
check "with SWARM_SLEEP_SCALE=0 the timeout is a second, not none" [ $(($(date +%s) - start)) -lt 10 ]
check "that timeout allows with empty stdout" [ -z "${out}" ]
STUB_NEXT="plan-epic X" SWARM_SLEEP_SCALE=0 run "lead-stop plan-epic blocked"
check "with SWARM_SLEEP_SCALE=0 next still gets its second" blocked "plan-epic X"

STUB_NEXT="plan-epic X" STUB_FAIL=1 run "lead-stop - allowed"
check "a next that exits 1 allows with empty stdout" [ -z "${out}" ]

mv "${project}/.claude" "${project}/.claude-off"
STUB_NEXT="plan-epic X" run ""
check "outside a swarm project it allows and runs nothing" [ -z "${out}${ran}" ]
STUB_NEXT="plan-epic X" SWARM_PROJECT="${root}/elsewhere" run ""
check "a SWARM_PROJECT that is not one changes nothing" [ -z "${out}${ran}" ]
mkdir -p "${root}/other/.claude/swarm"; : > "${root}/other/.claude/swarm/config"
STUB_NEXT="plan-epic X" SWARM_PROJECT="${root}/other" run ""
check "a SWARM_PROJECT that is one runs the hook there" blocked "plan-epic X"
check "it logs to that project" [ "$(read_events "${root}/other/.swarm/events.tsv" outcome)" = "lead-stop plan-epic blocked" ]
mv "${project}/.claude-off" "${project}/.claude"

# The name the hook looks for is swarm.sh's agent_name copied: a drift would let a builder run unseen,
# and the lead start it again. Each slug's builder runs under the name the real swarm.sh's _name gives
# it, alone, and the hook allows the story only when it looks for that name. A subject is the step
# line's second word, so it holds no space: the space slug is cut at it, as the hook reads the line.
SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
for slug in "${long}" Big_Slug 9lives "fix main/sha:1.2" "conduct-${long}" "a.b,c" "x"; do
  agents "$(SWARM_PROJECT="${project}" "${SWARM}" _name "${slug%% *}")" epic working
  STUB_NEXT="story ${slug}" run "lead-stop story allowed"
  check "the hook's name and swarm.sh's agent_name agree on '${slug}'" [ -z "${out}" ]
done

# --- lead_stop: on unless set. If its default goes, a project with no setting loses the hook; if its
# arm goes, a typo is an unknown key, not a bad value. Both go red.
config="${project}/.claude/swarm/config"
check "swarm.sh config lead_stop ships on" [ "$(SWARM_PROJECT="${project}" "${SWARM}" config lead_stop)" = on ]
echo "lead_stop = maybe" > "${config}"
err="$(SWARM_PROJECT="${project}" "${SWARM}" config lead_stop 2>&1)" && rc=0 || rc=$?
check "lead_stop = maybe fails config loading, naming the file, line, key and value" \
  [ "${rc}" -ne 0 -a "${err}" = "swarm: ${config}:1: lead_stop must be off or on, not 'maybe'" ]

# With lead_stop = off, read by the real swarm.sh, the hook allows at once: if the off arm goes, it
# reads the step and blocks. A 45 s deadline, so a slow swarm.sh start cannot turn this into an allow.
echo "lead_stop = off" > "${config}"
STUB_NEXT="plan-epic X" STUB_REAL_CONFIG="${SWARM}" SWARM_SLEEP_SCALE=1 run ""
check "lead_stop = off allows the stop" [ -z "${out}" ]
check "and runs no _step, only the config read" [ "${ran}" = "config lead_stop " ]
check "and keeps no step" [ ! -e "${project}/.swarm/lead/stop-step" ]
echo "lead_stop = on" > "${config}"
STUB_NEXT="plan-epic X" STUB_REAL_CONFIG="${SWARM}" SWARM_SLEEP_SCALE=1 run "lead-stop plan-epic blocked"
check "lead_stop = on still blocks" blocked "plan-epic X"
: > "${config}"

# The kept step: a second stop within LEAD_STOP_CACHE_SECONDS reuses it, so its _step is not run;
# a story or epic written after the read started, a kept step 61 seconds old, or a kept collect makes
# the next stop read again. If the reuse goes, the second stop runs _step; if a check goes, the stale
# step blocks. The board's files are dated 2020 first, so only the writes below are newer than a read.
steps() { grep -c '^_step' "${STUB_RAN}" || true; }
kept="${project}/.swarm/lead/stop-step"
find "${project}/docs" -exec touch -t 202001010000 {} +
STUB_NEXT="plan-epic X" run "lead-stop plan-epic blocked"
check "the first stop runs _step and keeps its line" [ "$(steps)" = 1 -a "$(cat "${kept}" 2>/dev/null)" = "plan-epic X" ]
KEEP_STEP=1 STUB_NEXT="story s9" run "lead-stop plan-epic blocked"
check "a second stop within 60 seconds runs no _step" [ "$(steps)" = 0 ]
check "and blocks on the kept step" blocked "plan-epic X"
echo x > "${project}/docs/stories/s9.md"
KEEP_STEP=1 STUB_NEXT="story s9" run "lead-stop story blocked"
check "a story written since the read makes the next stop run _step" [ "$(steps)" = 1 ]
check "and block on the new step" blocked "story s9"
rm -f "${project}/docs/stories/s9.md"; find "${project}/docs" -exec touch -t 202001010000 {} +

STUB_NEXT="plan-epic X" STUB_WRITE="${project}/docs/epics/new.md" run "lead-stop plan-epic blocked"
KEEP_STEP=1 STUB_NEXT="story s9" run "lead-stop story blocked"
check "an epic written while _step ran makes the next stop run it again" [ "$(steps)" = 1 ]
rm -f "${project}/docs/epics/new.md"; find "${project}/docs" -exec touch -t 202001010000 {} +

STUB_NEXT="plan-epic X" run "lead-stop plan-epic blocked"
perl -e 'my $t = time - 61; utime $t, $t, shift' "${kept}"
KEEP_STEP=1 STUB_NEXT="story s9" run "lead-stop story blocked"
check "a kept step read 61 seconds ago is read again" [ "$(steps)" = 1 ]

agents conduct-e safer working
STUB_NEXT="collect conduct-e" run "lead-stop collect blocked"
KEEP_STEP=1 STUB_NEXT="wait conduct-e" run "lead-stop wait allowed"
check "a kept collect is read again: the lead may have collected it" [ "$(steps)" = 1 -a -z "${out}" ]

STUB_NEXT="plan-epic X" SWARM_FORBID_PROJECT="${project}" run ""
check "the checkout the tests run from keeps no step" [ ! -e "${kept}" ]

# A lead file, in internal/leadfile's row format, in which sess-b took the lead over from sess-a: the
# hook allows sess-a's stop with the superseded line and reads no step, and blocks sess-b's as the
# lead's. If the check goes, or reads the session from anywhere but the hook's input, a case goes red.
mkdir -p "${project}/.swarm/lead"
printf 'claim\tsess-a\t0\t-\t2026-12-15T09:00:00Z\nclaim\tsess-b\t0\t-\t2026-12-15T10:00:00Z\n' > "${project}/.swarm/lead/leads.tsv"
SESSION=sess-a STUB_NEXT="plan-epic X" run "lead-stop superseded allowed"
check "a superseded session's stop is allowed" [ -z "${out}" ]
check "and runs no _step, only the config read" [ "${ran}" = "config lead_stop " ]
SESSION=sess-b STUB_NEXT="plan-epic X" run "lead-stop plan-epic blocked"
check "the lead's stop on a step that has not started still blocks" blocked "plan-epic X"
rm -f "${project}/.swarm/lead/leads.tsv"

# With no binary found (SWARMDEV_BIN unset, and no swarm in the plugin copy), the stop is allowed
# before anything runs. The copy is made a source tree (go.mod, cmd/swarm/) that can
# also fetch (scripts/build.sh), and a go and a gh that log their calls go first on PATH, so a wrapper
# that built or fetched a binary shows here.
mkdir -p "${root}/plugin/cmd/swarm" "${root}/plugin/scripts" "${root}/nobin-stubs"; : > "${root}/plugin/go.mod"
cp "$(dirname "${HOOK}")/../scripts/build.sh" "${root}/plugin/scripts/"
for s in gh go; do printf '#!/bin/sh\necho "%s $*" >> "%s"\nexit 1\n' "${s}" "${root}/nobin-calls" > "${root}/nobin-stubs/${s}"; done
chmod +x "${root}/nobin-stubs/gh" "${root}/nobin-stubs/go"
bin_saved="${SWARMDEV_BIN}"; unset SWARMDEV_BIN
PATH="${root}/nobin-stubs:${PATH}" STUB_NEXT="plan-epic X" run ""
export SWARMDEV_BIN="${bin_saved}"
check "with no binary found the stop is allowed, running no swarm.sh" [ -z "${out}" -a -z "${ran}" ]
check "and no binary is built or fetched for it" [ ! -e "${root}/nobin-calls" -a ! -e "${root}/plugin/swarm" ]

# A stale binary, older than _lead-stop: it prints the no-command line and exits 2, which Claude Code
# reads as a block. The hook drops its stderr and exits 0, so the stop is allowed. If the hook passes
# the binary's exit code or its stderr on, this goes red.
cat > "${root}/stale-swarm" <<'EOF'
#!/bin/sh
echo "$1" >> "${STUB_RAN}"
echo "swarm: the binary has no command '$1'" >&2
exit 2
EOF
chmod +x "${root}/stale-swarm"
rm -f "${STUB_RAN}"
rc=0; got="$(printf '{"hook_event_name":"Stop","cwd":"%s","stop_hook_active":false}' "${project}" \
  | SWARMDEV_BIN="${root}/stale-swarm" "${root}/plugin/hooks/lead-stop.sh" 2>&1)" || rc=$?
check "with a stale binary that exits 2 the hook exits 0, printing nothing" [ "${rc}" = 0 -a -z "${got}" ]
check "and the hook ran that binary on _lead-stop" [ "$(cat "${STUB_RAN}" 2>/dev/null)" = _lead-stop ]
rm -rf "${root}/plugin/cmd" "${root}/plugin/scripts" "${root}/plugin/go.mod"

[ "${fails}" -eq 0 ] || { echo "${fails} failed"; exit 1; }
