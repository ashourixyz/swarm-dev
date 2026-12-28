#!/usr/bin/env bash
# review_handoff_gaps_test.sh — every way a review agent stops reaches an owner, and a new head is never
# left unreviewed (bin/lib/build.sh's review_rule, the binary's _story-conductor, reviewagent's Start and AtHead;
# the review brief, internal/brief's ReviewBrief and its pass step Handoff; cmd/swarm/lead_plans.go's _stop-lines):
# 1. a stop on a moved head sends the conductor a stop note, and the conductor starts a new review on it;
#    merge's held: refusal sends none, but a passed on note the conductor acts on as a held: stop note;
# 2. review-agent's worktree refusal names a base-merged head, and the conductor has the builder pull
#    the PR's head on a second refusal with no such line;
# 3. review-agent refuses a head its findings file passes;
# 4. a held: stop note (review held a stacked story) waits for the parent's merge;
# 5. a fix-main story's stop note goes to the conductor that started its build;
# 6. wait --lead prints a stopped: line for a stop note, once, whether or not a conductor was told it;
# 7. review-agent starts again, up to 3 starts, when a start ran nothing;
# 8. a round whose dropped-lines finding went to the builder wakes no no-review: line;
# 9. review_verify: round 1 may run tests only under full, and later rounds (review-agent --next) trust CI;
# 10. a decline the builder gave a reason for is logged with --because;
# 11. the round cap: from round 2 (CAP_ROUND) the brief and review-agent --next send only regressions and
#     false lines and defer the rest, and finding_rule logs a deferred finding proved real as escaped.
# 12. the pass step closes the story's red runs (the binary's _red-runs), then marks the draft PR ready
#     (the binary's _pr-ready) before review hands it on, its checks in section 1.
# 13. undecided input: a PR that says an input it needs is undecided, with no story it depends on to
#     supply it, does not pass, and the agent stops with a stopped: line naming the input.
# The review agent's brief, its hand-off and its round line are read from swarm.sh _review-brief, and its
# start, its refusals and --next from swarm.sh review-agent, each run from outside (sw) with gh, herdr,
# claude and sleep stubs on PATH, s1's repo svc and its worktree real ones, and so is the held review
# of section 4; the conductor's brief is the one `swarm.sh conduct e` writes, and a
# stop note's conductor by swarm.sh _story-conductor. review_rule and finding_rule are still called through the lib harness.
# shellcheck disable=SC2016 # the backticks in the briefs' text are literal
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main)
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo no; fi; }
flat() { tr -s '[:space:]' ' ' <<< "$1"; }

# A project whose board holds the epic e, its story s1 (repo: svc), and fix-main-abc1234 with no epic;
# and a repo svc beside it, with two commits, A and B, pushed to its origin's main, whose clone
# svc-wt/s1 (s1's worktree, where swarm.sh's worktree_for puts it) is at A.
P="${ROOT}/proj"; B="${P}/docs"
mkdir -p "${P}/.claude/swarm" "${B}/stories" "${B}/epics" "${P}/.swarm/state" "${ROOT}/bin" "${CLAUDE_CONFIG_DIR}"
printf -- '---\nstatus: active\n---\n\n# e\n' > "${B}/epics/e.md"
printf -- '---\nstatus: ready\nkind: code\nepic: e\nrepo: svc\ntouches: [x.sh]\n---\n\n# s1\n\n**Done when:**\n- it holds\n' > "${B}/stories/s1.md"
printf -- '---\nstatus: ready\nkind: code\ntouches: [x.sh]\n---\n\n# fix-main-abc1234\n\n**Done when:**\n- main is green\n' > "${B}/stories/fix-main-abc1234.md"
"${GIT[@]}" -C "${P}" init -q
SRC="${ROOT}/svc"; WT="${ROOT}/svc-wt/s1"
"${GIT[@]}" init -q "${SRC}"
"${GIT[@]}" -C "${SRC}" commit -q --allow-empty -m a; A="$(git -C "${SRC}" rev-parse HEAD)"
"${GIT[@]}" -C "${SRC}" commit -q --allow-empty -m b; HB="$(git -C "${SRC}" rev-parse HEAD)"
"${GIT[@]}" init -q --bare "${ROOT}/svc-origin.git"
git -C "${SRC}" remote add origin "${ROOT}/svc-origin.git"; git -C "${SRC}" push -q origin HEAD:main
git clone -q "${SRC}" "${WT}"; git -C "${WT}" checkout -q "${A}"
URL=https://github.com/o/svc/pull/7
mkdir -p "${P}/.swarm/reviews"
F="${P}/.swarm/reviews/s1.md"

# The stubs swarm.sh runs from outside, in ${SB}: gh answers every call with HB (the PR's head, as the
# lib harness's gh did); sleep logs each 3-second nap of review-agent's start (0.150 s at SWARM_SLEEP_SCALE
# 0.05) in ${H}/naps; claude answers --version, and lists review-s1's session (its agents.tsv line's)
# with the status ${H}/session holds, or none. herdr opens each pane as ${H}/pane (w:p7 by default),
# lists the panes in ${H}/live and the agents its agent start recorded in ${H}/agents, each but those in
# ${H}/closed, and logs a pane close there. With N in ${H}/fails, the first N calls of the step in
# ${H}/step fail: open (tab create and pane split: pane_not_found), env (pane wait-output: the shell
# did not take the agent's environment), start (agent start, with "pane" and "not found" on two lines,
# which none of herdr's texts is) or prompt (agent prompt: agent_not_found with ${H}/how nf, else no
# reply to read, an unclear start). Its agent get always fails, so herdr gives no status after a send.
# Knobs, files in ${H}: hidden (agent start records no agent: herdr lists none), unlisted (agent list
# fails once a brief went out), vanish (agent list lists review-s1 once after a brief, then none),
# nosession (the brief takes review-s1's session off agents.tsv) and log (the brief goes in its session
# log, as Claude Code writes it).
SB="${ROOT}/start-bin"; H="${ROOT}/hs"; mkdir -p "${SB}"
printf '#!/bin/sh\necho %s\n' "${HB}" > "${SB}/gh"
printf '#!/bin/sh\n[ "$1" != 0.150 ] || echo nap >> "%s/naps"\nexec %s "$@"\n' "${H}" "$(command -v sleep)" > "${SB}/sleep"
printf '#!/bin/sh\nH="%s"; P="%s"\n' "${H}" "${P}" > "${SB}/claude"
cat >> "${SB}/claude" <<'EOF'
case "$*" in
  --version) echo "2.1.296 (Claude Code)" ;;
  "agents --json") sid=$(awk -F'\t' '$3 == "review-s1" { s = $7 } END { print s }' "$P/.swarm/agents.tsv" 2>/dev/null)
                   if [ -e "$H/session" ] && [ -n "$sid" ]; then printf '[{"sessionId":"%s","status":"%s"}]\n' "$sid" "$(cat "$H/session")"; else echo '[]'; fi ;;
  *) echo "claude stub: unexpected call: $*" >&2; exit 1 ;;
esac
EOF
printf '#!/bin/sh\nH="%s"; P="%s"\n' "${H}" "${P}" > "${SB}/herdr"
# shellcheck disable=SC2016 # the stub's own shell expands its $s
cat >> "${SB}/herdr" <<'EOF'
knob() { [ -e "$H/$1" ]; }
fail() { [ "$(cat "$H/step" 2>/dev/null)" = "$1" ] || return 1; k=$(cat "$H/fails" 2>/dev/null || echo 0); [ "$k" -gt 0 ] || return 1; echo $((k - 1)) > "$H/fails"; }
pane() { cat "$H/pane" 2>/dev/null || echo w:p7; }
closed=" $(tr '\n' ' ' < "$H/closed" 2>/dev/null) "
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "workspace list")   echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t0"}}}' ;;
  "tab create")       if fail open; then echo '{"error":{"code":"pane_not_found","message":"pane w:p9 not found"}}' >&2; exit 1; fi
                      echo "{\"result\":{\"root_pane\":{\"pane_id\":\"$(pane)\"}}}" ;;
  "pane split")       if fail open; then echo '{"error":{"code":"pane_not_found","message":"pane w:p9 not found"}}' >&2; exit 1; fi
                      echo "{\"result\":{\"pane\":{\"pane_id\":\"$(pane)\"}}}" ;;
  "pane wait-output") if fail env; then echo '{"error":{"code":"timeout","message":"timed out waiting for output match"}}' >&2; exit 1; fi ;;
  "agent start")      if fail start; then printf 'pane %s is busy\nclaude: command not found\n' "$7" >&2; exit 1; fi
                      knob hidden || echo "$3 $7" >> "$H/agents" ;;
  "agent prompt")     : > "$H/began"
                      sid=$(awk -F'\t' '$3 == "review-s1" { s = $7 } END { print s }' "$P/.swarm/agents.tsv")
                      if knob nosession; then
                        awk -F'\t' -v OFS='\t' '$3 == "review-s1" { $7 = "-" } 1' "$P/.swarm/agents.tsv" > "$H/a.tsv" && mv "$H/a.tsv" "$P/.swarm/agents.tsv"
                      fi
                      if knob log; then
                        line=$(awk 'NF { print; exit }' "$P/.swarm/briefs/review-s1.md"); mkdir -p "$CLAUDE_PROJECTS_DIR/p"
                        printf '{"type":"user","message":{"content":"%s"}}\n' "$line" > "$CLAUDE_PROJECTS_DIR/p/$sid.jsonl"
                      fi
                      if fail prompt; then
                        [ "$(cat "$H/how" 2>/dev/null)" != nf ] || echo '{"error":{"code":"agent_not_found","message":"agent not found"}}' >&2
                        exit 1
                      fi
                      echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent get")        exit 1 ;;
  "pane close")       echo "$3" >> "$H/closed" ;;
  "pane list")        l=$(awk -v c="$closed" 'index(c, " " $1 " ") == 0 { printf "%s{\"pane_id\":\"%s\"}", (n++ ? "," : ""), $1 }' "$H/live" 2>/dev/null)
                      printf '{"result":{"panes":[%s]}}\n' "$l" ;;
  "tab list")         echo '{"result":{"tabs":[]}}' ;;
  "agent list")       if [ -e "$H/began" ] && knob unlisted; then exit 1; fi
                      if [ -e "$H/began" ] && knob vanish; then
                        if [ -e "$H/listed" ]; then echo '{"result":{"agents":[]}}'; exit 0; fi
                        : > "$H/listed"
                      fi
                      l=$(awk -v c="$closed" 'index(c, " " $2 " ") == 0 { printf "%s{\"name\":\"%s\",\"pane_id\":\"%s\",\"agent_status\":\"working\"}", (n++ ? "," : ""), $1, $2 }' "$H/agents" 2>/dev/null)
                      printf '{"result":{"agents":[%s]}}\n' "$l" ;;
esac
EOF
chmod +x "${SB}/gh" "${SB}/sleep" "${SB}/claude" "${SB}/herdr"
export CLAUDE_PROJECTS_DIR="${ROOT}/projects"

# stubs [<knob>|<knob>=<value>...] — the stubs afresh, with each knob set (a <knob>=<value> writes
# <value> to ${H}/<knob>).
stubs() {
  local k
  rm -rf "${H}"; mkdir -p "${H}"; : > "${H}/closed"; : > "${H}/agents"; : > "${H}/naps"
  for k in "$@"; do
    case "${k}" in *=*) echo "${k#*=}" > "${H}/${k%%=*}" ;; *) : > "${H}/${k}" ;; esac
  done
}
stubs

# sw <config> <swarm.sh args...> — swarm.sh run from outside in the project, from herdr pane ${PANE}
# (w:lead unless set), with the stubs first on PATH. The config holds merge = agent, goal = off and
# codex_minutes = 10 (the lib harness's settings), then <config>'s lines; it is removed after. Claude
# Code's .claude.json is ${TRUST}, or one that trusts s1's worktree: wait --lead's polls run the real
# claude, which writes one that trusts nothing. Prints what swarm.sh printed on stdout and stderr, and
# exits as it did.
TRUSTED="$(printf '{"projects":{"%s":{"hasTrustDialogAccepted":true}}}' "${WT}")"
sw() {
  local rc=0
  printf '%s\n' "${TRUST-${TRUSTED}}" > "${CLAUDE_CONFIG_DIR}/.claude.json"
  printf 'merge = agent\ngoal = off\ncodex_minutes = 10\n%s\n' "$1" > "${P}/.claude/swarm/config"; shift
  (cd "${P}" && env -u SWARM_PROJECT -u HERDR_TAB_ID PATH="${SB}:${PATH}" HERDR_ENV=1 HERDR_WORKSPACE_ID=w \
    HERDR_PANE_ID="${PANE:-w:lead}" SWARM_SLEEP_SCALE=0.05 bash "${SWARM}" "$@" 2>&1) || rc=$?
  rm -f "${P}/.claude/swarm/config"
  return "${rc}"
}

# rbrief <config> <slug> <findings file> <round> — swarm.sh _review-brief: <slug>'s review brief for the
# PR at HB on base main, round <round>, under <config>.
rbrief() { sw "$1" _review-brief "$2" "${URL}" main "$3" "${HB}" "$4"; }

# rline <brief> — the round line the brief holds (RoundLine's lines), as it is.
rline() { awk '/^This is review round / { on = 1 } on && !NF { exit } on' <<< "$1"; }

# SWQ: the brief's swarm.sh, with SWARM_PROJECT, as every call in it names it.
SWQ="$(printf 'SWARM_PROJECT=%q %q' "${P}" "${SWARM}")"

# lib <code> — <code> run with swarm.sh's libraries loaded for the project; die as swarm.sh's, and the
# PR's head, the story's repo and its worktree stubbed: gh answers HB, the repo is svc, the worktree wt.
# It runs with binary_run's frame (die, DIE_FILE, DIE_LEVEL, CONFIG_KEYS, BOARD and
# PROJECT_BRIEF) as swarm.sh sets it, since the rules print through the binary.
lib() {
  # shellcheck disable=SC1090,SC1091 # the libraries, from the repo under test
  PROJECT_DIR="${P}" BOARD="${B}" SWARM_HOME="${REPO}" STATE_DIR="${P}/.swarm/state" HB="${HB}" SRC="${SRC}" WT="${WT}" bash -c '
    CFG_merge=agent; CFG_goal=off; CFG_codex_minutes=10
    DIE_FILE=""; DIE_LEVEL=-1; CONFIG_KEYS=""; PROJECT_BRIEF="${PROJECT_DIR}/.claude/swarm/brief.md"
    AGENT_NAME_MAX=32   # bin/swarm.sh'"'"'s, which the binary'"'"'s _close-pane needs in its frame
    die() { echo "swarm: $*" >&2; exit 1; }
    event_fields() { :; }   # bin/swarm.sh'"'"'s, which this harness does not source
    agent_name() { printf "%s" "$1"; }
    board_rel() { echo docs/; }   # bin/swarm.sh'"'"'s too: binary_run hands it to the binary, which item_file runs
    story_items() { sed -n "/^\*\*$2:\*\*/,/^\$/p" "$1"; }
    for f in agents reports build board merge lifecycle binary; do . "${SWARM_HOME}/bin/lib/${f}.sh"; done
    name_clash() { :; }   # build.sh'"'"'s, whose binary reads herdr: no other agent holds a name here
    gh() { echo "${HB}"; }
    repo_dir() { echo "${SRC}"; }
    worktree_for() { echo "${WT}"; }
    eval "$1"' _ "$1" 2>&1
}

# --- 1. A stop on a moved head sends the conductor a stop note, which starts a new review.
brief="$(flat "$(rbrief "" s1 "${F}" 1)")"
check "1 the brief sends the stop note on every moved-head stop it still has" yes \
  "$(has 'A stop on a moved head, wherever this brief has you write '"${F}"' with a `head moved:` line, sends the conductor the same stop note' "${brief}")"
lbrief="$(flat "$(rbrief "escalate_ladder = sonnet,opus" s1 "${F}" 1)")"
check "1 with the ladder on, a stepped up: stop, whose head did not move, sends no stop note" yes \
  "$(has 'line, unless that line names a `stepped up:` build, whose head has not moved' "${lbrief}")"
check "1 with the ladder off, the brief names no step-up" no "$(has 'stepped up' "${brief}")"
# merge's refusal comes once review put the story in review, so it is no head to follow in the session.
check "1 merge's moved-head refusal in the pass step writes head moved: and sends the stop note before it stops" yes \
  "$(has 'holding two lines, `head: '"${HB}"'` and `head moved: <the head merge named>`, then send the conductor the stop note, as below, naming that `head moved:` line, and stop' "${brief}")"
# review's refusal has the agent move its pass aside before it follows the new head. If the two paths
# went into that command bare, a project path with a space would split the mv, the pass would stay where
# it is, and a wait on the agent or a review-agent start would read it as a finished review meanwhile.
# The hand-off is the brief's, with its swarm.sh named as the hand-off's text is matched below.
# perl names it, as macOS's bash 3.2 takes minutes for ${sbrief//"${SWQ}"/swarm.sh} on a brief this long.
# shellcheck disable=SC2016 # perl's own variable
sbrief="$(flat "$(rbrief "" s1 "${ROOT}/a b/s1.md" 1)" | SWQ="${SWQ}" perl -pe 's/\Q$ENV{SWQ}\E/swarm.sh/g')"
check "1 the move of a refused pass quotes both paths for the shell, so a path with a space does not split it" yes \
  "$(has "with \`mv ${ROOT}/a\\ b/s1.md ${ROOT}/a\\ b/s1.md.prev\`, so no review file is there while you follow" "${sbrief}")"
# A pass closes the story's red runs before review, which can tell the conductor its last story is done.
# If the brief stops naming the command, runs it on another story or PR, or runs it after review (a
# failed close recorded after the conductor's report never reaches it), this goes red.
check "1 the pass step closes s1's red runs, then hands the PR on" yes \
  "$(has 'Next, before you hand the PR on, run `swarm.sh _red-runs s1 '"${URL}"'`.' "${sbrief}")"
after_red="${sbrief#*_red-runs s1 "${URL}"\`}"
# The builder opens its PR as a draft, and the pass marks it ready before review hands it on. If the
# brief drops that step, runs it on another story or PR, or runs it after review (the user is handed a
# draft), or the wording recheck's pass, which starts at "Then hand the PR on", skips it, this goes red.
check "1 the red runs close before the PR is marked ready, then the pass hands it on" yes \
  "$(has 'Then hand the PR on. The builder opened it as a draft, which nobody can merge, so first run `swarm.sh _pr-ready s1 '"${URL}"'`.' "${after_red}")"
# A refusal with no pass on disk (exit 1) hands nothing on: going on would let review and merge's own
# draft step put an unreviewed PR in your hands. A moved head (exit 5) goes on to review's refusal. If
# the brief goes on past exit 1, or stops on exit 5, this goes red.
check "1 _pr-ready's exit 1 stops the hand-off with a stop note, and its exit 5 goes on to review, then marks a head review took" yes \
  "$(has 'When it exits 5 (`not marked ready:`, as the PR'"'"'s head is not '"${HB}"'), go on: review below refuses that head as moved, or takes it as adding only merges of the base to '"${HB}"'. When review takes it, run `swarm.sh _pr-ready s1 '"${URL}"'` once more at once, as review has recorded that head, and act on it as here. When it exits 1 (`not marked ready:`, as '"${ROOT}"'/a b/s1.md is missing or no pass, the PR is not open, or a review bot'"'"'s thread on it is unresolved or its threads cannot be read), hand nothing on: send the conductor the stop note, as for any other refusal below, naming that line, and stop.' "${sbrief}")"
after_ready="${after_red#*_pr-ready s1 "${URL}"\`}"
check "1 the PR is marked ready before review, not after" yes \
  "$(has 'Then run `swarm.sh review s1 --head '"${HB}"' '"${URL}"'`, which puts the story in review.' "${after_ready}")"
# A workflow that runs on ready_for_review starts again on the passed head, so the agent waits for it
# before it merges, and merge refuses a pending head or a draft it marked itself. If the brief stops
# having the agent wait before the merge (it could merge while that run is going, where the base has
# no rule that holds it) or after such a refusal, and merge once more, this goes red.
check "1 the agent waits on CI on the head it marked ready, before it merges" yes \
  "$(has 'Then merge the PR: when `_pr-ready` printed `marked ready for review: '"${URL}"' at <head>` above, first run `swarm.sh wait-pr --head <that head> '"${URL}"'` in the background and wait for it to exit: a workflow that runs when a PR is marked ready may have started again on it, and only exit 0 goes on to the merge' "${sbrief}")"
check "1 a merge refused as not green after the PR went ready waits on wait-pr on the head it marked and runs once more" yes \
  "$(has 'When merge refuses with `the head <sha> is not green` after `_pr-ready` marked the PR ready, a workflow that runs when a PR is marked ready may have started again on the head `_pr-ready` named: run `swarm.sh wait-pr --head <that head> '"${URL}"'` in the background, and when it exits 0, run the merge once more.' "${sbrief}")"
# A draft merge marks itself may be at a head merge took as only merges of the base, past the reviewed
# one, and wait-pr on the reviewed head would refuse it. If the brief stops waiting on the head the
# refusal names, this goes red.
check "1 a merge refused after merge marked the draft waits on the head the refusal names" yes \
  "$(has 'When it refuses with `marked ready for review:` (the PR was still a draft, and merge marked it), run the wait-pr command that line names, on the head it names (a head merge took as adding only merges of the base), the same way, then the merge once more.' "${sbrief}")"
# A base merge merge cannot check is GitHub's new head on the PR, which the worktree lacks; review-agent
# --next fast-forwards a clean worktree to it, so it runs first and needs no builder open. If the brief
# stops naming that refusal, nudges the builder before --next, nudges it when --next takes the head, or
# stops on a tell no builder can take in place of a stop note, this goes red.
check "1 merge's base merge unchecked: refusal runs review-agent --next first, and nudges the builder to pull only when --next refuses" yes \
  "$(has 'When merge refuses with `base merge unchecked:`, GitHub merged the base into the PR'"'"'s branch, but merge could not check that new head, so it merged nothing. Move your pass of '"${HB}"' aside with `mv '"${ROOT}"'/a\ b/s1.md '"${ROOT}"'/a\ b/s1.md.prev`, then run `swarm.sh review-agent --next s1 '"${URL}"'` at once, with no nudge first: it fast-forwards a clean worktree that is behind a head adding only merges, so it needs no builder open. When it prints a round, run the green step above on the new head, waiting with `swarm.sh wait-pr --head <that head, from git rev-parse HEAD> '"${URL}"'`, and do that round in this session, as following a moved head says above. Nudge the builder only when it refuses because the worktree has uncommitted changes or is not at the PR'"'"'s head: nudge it ('"${ROOT}"'/a b/s1.nudge.md, then `swarm.sh tell s1 nudge '"${ROOT}"'/a b/s1.nudge.md`) to pull its branch (`git pull --ff-only origin story/s1`) and change nothing else, then review the new head in this session: run the green step above on the new head, waiting with `swarm.sh wait-pr --head <that head, from git rev-parse HEAD> '"${URL}"'`, then run `swarm.sh review-agent --next s1 '"${URL}"'` and do the round it prints in this session, as following a moved head says above. When that tell refuses with `could not reach`, no builder is open to pull: send the conductor the stop note, as for any other refusal below, naming both refusals, and stop. When --next refuses any other way, stop with what it printed, as above.' "${sbrief}")"
check "1 the stop note goes to s1's epic conductor" yes "$(has 'tell conduct-e note '"${F%.md}"'.stop.md`' "${brief}")"
rule="$(flat "$(lib review_rule)")"
# merge's held: refusal (a required review among them) comes after a pass: a stop note there reads as a
# review that stopped before one, so the agent writes none and sends the conductor a passed on note,
# which it acts on as a held: stop note's line, closing the builder. If the brief sends the stop note
# again, or the conductor's rule loses the passed on note, this goes red.
check "1 merge's held: refusal writes no stop note, and tells the conductor of the pass merge held" yes \
  "$(has 'When merge refuses with `held:`, the user merges the PR: the review is the handoff, and your round ends as passed, so write no stop note (one reads as a review that stopped before a pass). Tell the conductor, so it closes the builder: write '"${ROOT}"'/a b/s1.held.md with the Write tool holding one line, `review-s1 passed on '"${HB}"': <that held: line>`, and run `swarm.sh tell conduct-e note '"${ROOT}"'/a b/s1.held.md`.' "${sbrief}")"
check "1 merge's held: refusal names no stop note" no \
  "$(has 'When merge refuses with `held:`, the user merges the PR: the review is the handoff. Send the conductor the stop note' "${sbrief}")"
check "1 the conductor acts on a passed on note's held: line as on a stop note's" yes \
  "$(has 'A note that says `review-<slug> passed on <sha>: held: ...` is a pass `swarm.sh merge` held for the user: act on that `held:` line as on a stop note'"'"'s (below).' "${rule}")"
check "1 the conductor starts a new review on a head moved: note" yes \
  "$(has 'A why that starts `head moved:` names a head that review agent never reviewed: start the review agent again on the PR at once' "${rule}")"
check "1 a story in review with several PRs is the lead's, kept or not" yes \
  "$(has 'A story in review with more than one PR is the lead'"'"'s, kept or not: list it in your report.' "${rule}")"
check "1 a still-working refusal on that note waits on the review agent once" yes \
  "$(has 'start it again once `swarm.sh wait review-<slug>` returns, in the background, the one wait on a review agent you run' "${rule}")"

# --- 2. The worktree refusal names a base-merged head; with none, a second refusal has the builder pull.
: > "${P}/.swarm/events.tsv"
out="$(sw "" review-agent s1 "${URL}" || true)"
check "2 a worktree behind a head with no base-merged line: wait for the builder" yes \
  "$(has "review-agent: s1's worktree is at ${A}, not the PR's head ${HB}; nothing was started: wait for its builder, then start the review again" "${out}")"
# Uncommitted work in the worktree is the builder's at work: a fast-forward would lose it, and a review
# of the head would read work the PR has not got. If either refusal goes, this goes red.
echo wip > "${WT}/wip"
out="$(sw "" review-agent s1 "${URL}" || true)"
check "2 a worktree behind the head with uncommitted changes: the refusal names them" yes \
  "$(has "review-agent: s1's worktree is at ${A}, not the PR's head ${HB}, and has uncommitted changes, so it was not fast-forwarded; nothing was started: wait for its builder to commit and push, then start the review again" "${out}")"
git -C "${WT}" checkout -q "${HB}"
out="$(sw "" review-agent s1 "${URL}" || true)"
check "2 a worktree at the head with uncommitted changes: review-agent refuses it" yes \
  "$(has "review-agent: s1's worktree has uncommitted changes, so it is not the PR's head ${HB}; nothing was started: wait for its builder to commit and push, then start the review again" "${out}")"
rm -f "${WT}/wip"; git -C "${WT}" checkout -q "${A}"
printf '2026-10-28T10:00:00Z\tmerge\ts1\tw:1\tbase-merged %s from %s\n' "${HB}" "${A}" > "${P}/.swarm/events.tsv"
out="$(sw "" review-agent s1 "${URL}" || true)"
check "2 a worktree behind a base-merged head: the refusal says start no review" yes \
  "$(has "which is GitHub's merge of the base into the PR (events.tsv's base-merged ${HB}); nothing was started: the swarm.sh merge that made it waits on it and merges it, so start no review for it" "${out}")"
# --next, from review-s1's own pane on round 2 (rounds2), reaches the same worktree check.
rounds2() { # review-s1 in pane w:rv by herdr's list and e's tab record; events.tsv gains s1's build start, its ok review-agent start and one findings tell
  stubs "agents=review-s1 w:rv"; echo "w:rv review-s1" > "${P}/.swarm/state/e"
  printf '2026-10-28T10:0%s:00Z\t%s\ts1\tw:1\tok\n' 1 story 2 review-agent 3 tell:findings >> "${P}/.swarm/events.tsv"
}
rounds2
out="$(PANE=w:rv sw "" review-agent --next s1 "${URL}" || true)"
check "2 review-agent --next's refusal is its own, base-merged or not" yes \
  "$(has "review-agent --next: s1's worktree is at ${A}, not the PR's head ${HB}; no round was started: wait for its builder" "${out}")"
stubs; rm -f "${P}/.swarm/state/e"
: > "${P}/.swarm/events.tsv"
check "2 the conductor starts nothing for a head the refusal calls a base merge" yes \
  "$(has 'When the refusal says the PR'"'"'s head is GitHub'"'"'s merge of the base (events.tsv'"'"'s `base-merged <sha>`), start nothing for that head' "${rule}")"
check "2 a second refusal with no base-merged line has the builder pull for a worktree behind the PR, and commit, push or set aside uncommitted changes" yes \
  "$(has 'builder idle and no such line, nudge the builder once, with a file telling it, when the refusal says its worktree is at another commit (behind the PR), to pull the PR'"'"'s head (`git pull --ff-only origin story/<slug>`), or, when it says the worktree has uncommitted changes, to commit and push them, or discard each by copying its file aside, as `swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background' "${rule}")"

# --- 3. review-agent refuses a head its findings file passes; the start goes on otherwise.
# start_on — review-agent s1, with s1's worktree at the PR's head and Claude Code trusting no folder:
# "start went on" when the start stopped at the trust check, the last before any file is touched, so
# every refusal before it let the start go on; else what review-agent printed.
git -C "${WT}" checkout -q "${HB}"
start_on() {
  local out
  out="$(TRUST='{"projects":{}}' sw "" review-agent s1 "${URL}" || true)"
  if [[ "${out}" == *"Claude Code does not trust ${WT} yet"* ]]; then echo "start went on"; else echo "${out}"; fi
}
printf 'head: %s\n## Findings\nnone\n## Handled by the review agent\nnone\n' "${HB}" > "${F}"
check "3 a pass of the PR's head on a story still ready (its hand-off failed): the start goes on" "start went on" "$(start_on)"
sed -i.bak 's/^status: ready/status: review/' "${B}/stories/s1.md"
out="$(start_on)"
check "3 a pass of the PR's head, the story in review: review-agent refuses" yes \
  "$(has "review-agent: ${F} is a pass of ${HB}, the PR's head, and s1 is no longer ready, so its hand-off (review, then merge or the user's merge) has the PR; nothing was started" "${out}")"
check "3 the refused start touched no file" "head: ${HB}" "$(head -1 "${F}")"
printf 'head: %s\n## Findings\nnone\n' "${A}" > "${F}"
check "3 a pass of an older head: the start goes on" "start went on" "$(start_on)"
printf 'head: %s\nhead moved: %s\n' "${HB}" "${A}" > "${F}"
check "3 a head moved: file on the head: the start goes on" "start went on" "$(start_on)"
printf 'head: %s\nstopped: no fix pushed\n' "${HB}" > "${F}"
check "3 a stopped: file on the head: the start goes on" "start went on" "$(start_on)"
rm -f "${F}"; mv "${B}/stories/s1.md.bak" "${B}/stories/s1.md"
check "3 the conductor starts nothing on a pass refusal" yes \
  "$(has 'When review-agent refuses because its findings file is a pass of that head and the story is no longer ready, the review passed and its hand-off has the PR: start nothing for that head' "${rule}")"

# --- 4. A held: stop note waits for the parent's merge. The note is the one an agent writes from what
# swarm.sh review prints when it holds a stacked story (its die, so after `swarm: `), as the brief's pass
# step (internal/brief's Handoff) says, matched against the pattern the rule gives, with its placeholders filled.
# swarm.sh review runs from outside on s1, which depends on p, still ready, so it holds s1; s1's file
# and state are put back.
cp "${B}/stories/s1.md" "${ROOT}/s1.md"
printf -- '---\nstatus: ready\nkind: code\nepic: e\n---\n\n# p\n' > "${B}/stories/p.md"
awk '{ print } $0 == "epic: e" { print "depends_on: [p]" }' "${ROOT}/s1.md" > "${B}/stories/s1.md"
held="$(sw "" review s1 "${URL}" || true)"
mv "${ROOT}/s1.md" "${B}/stories/s1.md"; rm -rf "${B}/stories/p.md" "${P}/.swarm/board-state/stories/s1"
check "4 swarm.sh review's hold is printed after swarm: " yes "$(has 'swarm: held: s1 waits for p to merge' "${held}")"
note="review-s1 stopped on ${HB}: ${held%%$'\n'*}"
pat="$(sed -n 's/.*A why that holds `\(held: <slug> waits for <p> to merge\)` (swarm\.sh review.s refusal, which it prints after `swarm: `) is a stacked story `swarm\.sh review` held until its parents merge: nudge no builder and start no review agent.*/\1/p' <<< "${rule}")"
pat="${pat//<slug>/s1}"; pat="${pat//<p>/p}"
check "4 the rule's held: pattern matches the note an agent writes, and nudges no builder and starts no review" yes \
  "$([[ -n "${pat}" && "${note}" == *"${pat}"* ]] && echo yes || echo "no: pattern '${pat}', note '${note}'")"
check "4 the new head after the parent's merge gets its review" yes \
  "$(has 'once <p> merges, the Stacked rule above has its builder merge it in, and that new head gets its review agent then' "${rule}")"

# --- 5. A fix-main story's stop note goes to the conductor that started its build.
: > "${P}/.swarm/events.tsv"
check "5 with no start on record, a story with no epic goes to the backlog conductor" yes \
  "$(lib 'c="$(binary_run _story-conductor fix-main-abc1234)"; [[ "${c}" == "$(conductor_name backlog)" ]] && echo yes || echo "no: ${c}"')"
# The epic's conductor, in pane w:p3 by its tab record, ran swarm.sh story for it.
echo "w:p3 conduct-e" > "${P}/.swarm/state/conduct-tab"
printf '2026-10-28T10:00:00Z\tstory\tfix-main-abc1234\tw:p3\tok\n' > "${P}/.swarm/events.tsv"
check "5 _story-conductor names the conductor that started the build" conduct-e "$(sw "" _story-conductor fix-main-abc1234)"
fbrief="$(flat "$(rbrief "" fix-main-abc1234 "${P}/.swarm/reviews/fix-main-abc1234.md" 1)")"
check "5 the review brief tells that conductor its stop note" yes \
  "$(has 'tell conduct-e note '"${P}"'/.swarm/reviews/fix-main-abc1234.stop.md`' "${fbrief}")"
check "5 an epic story's stop note still goes to its epic's conductor" conduct-e "$(sw "" _story-conductor s1)"
rm -f "${P}/.swarm/state/conduct-tab"; : > "${P}/.swarm/events.tsv"

# --- 6. wait --lead: a stopped: line for a stop note, told to a running conductor or not.
# herdr lists the agents in ${ROOT}/agents; each poll is one `swarm.sh wait --lead 0`, which reads the queue once.
printf '#!/bin/sh\ncase "$1 $2" in\n  "agent list") printf '"'"'{"result":{"agents":[%%s]}}\\n'"'"' "$(cat "%s/agents" 2>/dev/null)" ;;\n  *) echo '"'"'{"result":{}}'"'"' ;;\nesac\n' "${ROOT}" > "${ROOT}/bin/herdr"
# ps: the real one, except that a process list (-A) holds only this run's processes, which start no
# swarm.sh of their own. The poll reads the machine's whole list for a process that answers for s1 (a
# `swarm.sh tell s1`, `step-up s1` or `wait-pr` on its PR), and another test running one at the same
# time (step_up_slow_start_test.sh's `swarm.sh step-up s1 stalled`, in the same CI shard) would make s1
# busy here and the no-review: case below quiet.
# shellcheck disable=SC2016 # the stub's own shell expands $*
printf '#!/bin/sh\ncase " $* " in *" -A "*) %s "$@" | grep -F "%s"; exit 0 ;; esac\nexec %s "$@"\n' \
  "$(command -v ps)" "${ROOT}" "$(command -v ps)" > "${ROOT}/bin/ps"
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/ps"
: > "${ROOT}/agents"; : > "${P}/.swarm/state/tab"
# poll [grace] — with no grace given, a stop note is reported at any age (SWARM_STOP_GRACE=0).
poll() {
  (cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:lead SWARM_STOP_GRACE="${1:-0}" \
    bash "${SWARM}" wait --lead 0 2>/dev/null) || true
}
NOTE="review-s1 stopped on ${HB}: no fix pushed: the builder declined nothing"
STOP="${P}/.swarm/reviews/s1.stop.md"
LINE="stopped: s1 (${NOTE}), exit: act on its why as conduct-e's review rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor> note ${STOP}"
fresh_lead() { rm -rf "${P}/.swarm/lead"; mkdir -p "${P}/.swarm/lead"; : > "${P}/.swarm/lead/seen"; }
echo "${NOTE}" > "${STOP}"
fresh_lead
# A note just written may be a model turn from its tell: it waits out the grace period first.
check "6 a stop note younger than the grace period waits for its tell: no line" "" "$(poll 120)"
touch -t 202610010900 "${STOP}"
fresh_lead
check "6 a stop note older than the grace period with no conductor running wakes the lead" "${LINE}" "$(poll 120)"
fresh_lead
check "6 a stop note with no conductor running wakes the lead" "${LINE}" "$(poll)"
check "6 it wakes the lead once" "" "$(poll)"
rm -rf "${P}/.swarm/lead"
check "6 it is an alert: a run's first read prints it" "${LINE}" "$(poll)"
# A tell's .told marker hides nothing: the lead hears of the note even while the conductor it reached runs.
running() { printf '{"name":"conduct-e","agent_status":"working","pane_id":"w:p1"}' > "${ROOT}/agents"; echo "w:p1 conduct-e" > "${P}/.swarm/state/tab"; }
fresh_lead; running
check "6 a conductor started after a failed tell never got the note: the line comes" "${LINE}" "$(poll)"
mkdir -p "${P}/.swarm/briefs"; echo brief > "${P}/.swarm/briefs/conduct-e.md"; touch -t 202610010900 "${P}/.swarm/briefs/conduct-e.md"
told() { echo conduct-e > "${STOP%.md}.told"; touch -t "$1" "${STOP%.md}.told"; }
touch -t 202610011000 "${STOP}"; told 202610011000
check "6 a tell after the line wakes the lead no second time" "" "$(poll)"
fresh_lead
check "6 a running conductor the tell reached has the note: the line still comes" "${LINE}" "$(poll)"
touch -t 202610011100 "${P}/.swarm/briefs/conduct-e.md"
fresh_lead
check "6 that conductor started again since (its inbox cleared): the line comes" "${LINE}" "$(poll)"
touch -t 202610010900 "${P}/.swarm/briefs/conduct-e.md"
touch -t 202610011200 "${STOP}"
fresh_lead
check "6 a newer note than the tell's marker: the line comes" "${LINE}" "$(poll)"
touch -t 202610011000 "${STOP}"
echo report > "${P}/.swarm/conduct-e.report.md"
fresh_lead
# s1 is still an agent's, so the report gives a reported: line after it (wait_lead_agents_test.sh).
check "6 a conductor that wrote its report has stopped: the line comes" \
  "${LINE}"$'\n'"reported: e (1 stories still an agent's), exit: swarm.sh conduct e" "$(poll)"
rm -f "${P}/.swarm/conduct-e.report.md" "${STOP%.md}.told" "${P}/.swarm/briefs/conduct-e.md"; : > "${ROOT}/agents"; : > "${P}/.swarm/state/tab"
# The tell itself leaves the marker: swarm.sh tell <conductor> note <stop note>, to conduct-e in its pane.
running
(cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:p9 \
  bash "${SWARM}" tell conduct-e note "${STOP}" > /dev/null 2>&1) || true
check "6 a stop note told to a conductor leaves a marker naming it" conduct-e "$(cat "${STOP%.md}.told" 2>/dev/null)"
rm -f "${STOP%.md}.told" "${P}/.swarm/inbox/conduct-e.md"; : > "${ROOT}/agents"; : > "${P}/.swarm/state/tab"

# A story in review is shown only while a review agent still acts on it: not once merge held it for the user.
sed -i.bak 's/^status: ready/status: review/' "${B}/stories/s1.md"; rm -f "${B}/stories/s1.md.bak"
echo "merge = agent" > "${P}/.claude/swarm/config"
fresh_lead
check "6 a story in review its review agent still merges (merge = agent): the line comes" "${LINE}" "$(poll)"
printf '2026-10-28T11:00:00Z\tmerge\ts1\tw:1\tunconfirmed: the merge of %s was not confirmed\n' "${URL}" > "${P}/.swarm/events.tsv"
fresh_lead
check "6 a story in review whose merge went unconfirmed goes to the lead: the line comes" "${LINE}" "$(poll)"
printf '2026-10-28T11:00:00Z\tmerge\ts1\tw:1\theld: s1 costs money; the user merges it\n' > "${P}/.swarm/events.tsv"
fresh_lead
check "6 a story in review that merge held for the user's merge: no line" "" "$(poll)"
: > "${P}/.swarm/events.tsv"; rm -f "${P}/.claude/swarm/config"
fresh_lead
check "6 a story in review under merge = human, the user's: no line" "" "$(poll)"
sed -i.bak 's/^status: review/status: ready/' "${B}/stories/s1.md"; rm -f "${B}/stories/s1.md.bak"

# review-agent's start removes the earlier agent's note, so the line goes; a refused start, or a failed one
# with no agent running, keeps it; an unclear start whose agent runs drops it.
# review-s1 still open with no findings file: review-agent refuses before it touches a file.
stubs "agents=review-s1 w:p7"; echo "w:p7 review-s1" > "${P}/.swarm/state/e"
sw "" review-agent s1 "${URL}" > /dev/null || true
rm -f "${P}/.swarm/state/e"
check "6 a refused review-agent start keeps the note" "${NOTE}" "$(cat "${STOP}" 2>/dev/null)"
# herdr surely sent nothing and no pane is listed (agent start failed, twice): reviewagent's StartFailed dies.
stubs step=start fails=2
sw "" review-agent s1 "${URL}" > "${ROOT}/failed" 2>&1 || true
check "6 a review-agent start that fails with no agent running puts the note back" "yes|${NOTE}" \
  "$(has 'review-agent: review-s1 did not start' "$(cat "${ROOT}/failed")")|$(cat "${STOP}" 2>/dev/null)"
# The brief may have gone out (herdr's reply to it could not be read), and the agent the start left
# runs (its session busy): reviewagent's StartFailed returns.
stubs step=prompt fails=1 session=busy
sw "" review-agent s1 "${URL}" > "${ROOT}/failed" 2>&1 || true
check "6 an unclear start whose agent runs drops the earlier agent's note" "yes|no|no" \
  "$(has 'but the agent is running' "$(cat "${ROOT}/failed")")|$( [[ -f "${STOP}" ]] && echo yes || echo no)|$( [[ -f "${STOP}.prev" ]] && echo yes || echo no)"
echo "${NOTE}" > "${STOP}"
stubs
sw "" review-agent s1 "${URL}" > /dev/null
# The polls below read events.tsv and agents.tsv, which these starts wrote to and the lib harness's
# calls they replace never did: each goes back to what the polls had then.
stubs; rm -f "${P}/.swarm/state/e" "${P}/.swarm/agents.tsv"; : > "${P}/.swarm/events.tsv"
check "6 a review-agent start removes the earlier agent's note" "no|no" "$( [[ -f "${STOP}" ]] && echo yes || echo no)|$( [[ -f "${STOP}.prev" ]] && echo yes || echo no)"
fresh_lead
check "6 a review agent started since the note: no line" "" "$(poll)"
echo "${NOTE}" > "${STOP}"
sed -i.bak 's/^status: ready/status: done/' "${B}/stories/s1.md"
fresh_lead
check "6 a story that is done: no line" "" "$(poll)"
sed -i.bak 's/^status: done/status: ready/' "${B}/stories/s1.md"; rm -f "${B}/stories/s1.md.bak"
rm -f "${STOP}"
fresh_lead
check "6 no stop note: no line" "" "$(poll)"

# --- 1 (wait --lead). A pass refusal changes nothing for no-review: under merge = agent, after a pass of
# HB, review --head and a merge held for the user, the conductor's restart on that head is refused; the
# story's no-review: line stays quiet, since its exit would be refused the same way. A failed start in
# its place does fire, so the setup can. gh fails here, offline; s1's builder is listed (no no-agent:).
printf '#!/bin/sh\nexit 1\n' > "${ROOT}/bin/gh"; chmod +x "${ROOT}/bin/gh"
echo "merge = agent" > "${P}/.claude/swarm/config"
sed -i.bak 's/^status: ready/status: review/' "${B}/stories/s1.md"; rm -f "${B}/stories/s1.md.bak"
printf 'prs: [%s]\n' "${URL}" > "${ROOT}/prs"; sed -i.bak "/^status: review/r ${ROOT}/prs" "${B}/stories/s1.md"; rm -f "${B}/stories/s1.md.bak"
mkdir -p "${ROOT}/proj-wt/s1"
printf 'head: %s\n## Findings\nnone\n## Handled by the review agent\nnone\n' "${HB}" > "${F}"; echo "${HB}" > "${F%.md}.head"
printf '{"name":"s1","agent_status":"idle","pane_id":"w:p2"}' > "${ROOT}/agents"; echo "w:p2 s1" > "${P}/.swarm/state/tab"
pass_refused="review-agent: ${F} is a pass of ${HB}, the PR's head, and s1 is no longer ready, so its hand-off (review, then merge or the user's merge) has the PR; nothing was started: a conductor starts nothing for this head, and the lead moves ${F} aside first to review it again"
ev() { printf '2026-10-28T1%s:00:00Z\t%s\ts1\tw:1\t%s\n' "$1" "$2" "$3" >> "${P}/.swarm/events.tsv"; }
: > "${P}/.swarm/events.tsv"; ev 0 story ok; ev 1 review-agent ok; ev 2 review "ok (${URL})"; ev 3 merge "held: s1 costs money; the user merges it"
ev 4 review-agent "review-agent: review-s1 did not start (its pane w:p9 is closed)"
fresh_lead
check "1 a failed review-agent start after the pass fires no-review: (the setup can fire it)" yes "$(has 'no-review: s1' "$(poll)")"
: > "${P}/.swarm/events.tsv"; ev 0 story ok; ev 1 review-agent ok; ev 2 review "ok (${URL})"; ev 3 merge "held: s1 costs money; the user merges it"
ev 4 review-agent "${pass_refused}"
fresh_lead
check "1 a review-agent refused on a passed head fires no no-review:" no "$(has 'no-review:' "$(poll)")"
printf '2026-10-28T15:00:00Z\tclose\treview-s1\tw:1\tok\n' >> "${P}/.swarm/events.tsv"
fresh_lead
check "1 nor once review-s1 is closed" no "$(has 'no-review:' "$(poll)")"
rm -f "${F}" "${F%.md}.head" "${P}/.claude/swarm/config" "${ROOT}/bin/gh"; rm -rf "${ROOT}/proj-wt"; : > "${P}/.swarm/events.tsv"; : > "${ROOT}/agents"; : > "${P}/.swarm/state/tab"
sed -i.bak -e 's/^status: review/status: ready/' -e '/^prs: /d' "${B}/stories/s1.md"; rm -f "${B}/stories/s1.md.bak"

# --- 7. review-agent starts again, up to 3 starts, when a start ran nothing: herdr's texts
# (docs/lead-by-hand.md, #688) and StartFailed's yes:none, yes:gone and yes:herdr:. An unclear
# start whose agent runs or cannot be listed makes one start, as before.
# retry <fails> <step> [knob...] — swarm.sh review-agent s1 under the stubs, with the given knobs, where
# the first <fails> calls of herdr's <step> fail (an agent_not_found prompt is sent three times a try,
# the start's own resends, and an agent start that fails another way is tried twice). Prints
# "<starts>|<naps>|<exit>": its tries (events.tsv's review-agent:try lines), its 3-second naps and its
# exit; then each review-agent outcome in events.tsv, one a line, without its " ~~ " fields.
retry() {
  local n="$1" step="$2" rc=0; shift 2
  stubs "fails=${n}" "step=${step}" "$@"
  rm -f "${F}.prev" "${F%.md}.head" "${STOP}.prev" "${P}/.swarm/state/e"
  echo "head: OLD" > "${F}"; echo "${NOTE}" > "${STOP}"; : > "${P}/.swarm/events.tsv"
  sw "" review-agent s1 "${URL}" > "${ROOT}/err" || rc=$?
  echo "$(grep -c $'\treview-agent:try\ts1\t' "${P}/.swarm/events.tsv")|$(wc -l < "${H}/naps" | tr -d ' ')|${rc}"
  awk -F'\t' '$2 == "review-agent" && $3 == "s1" { sub(/ ~~ .*/, "", $5); print $5 }' "${P}/.swarm/events.tsv"
}
put_back="; ${F} is put back"
check "7 pane ... not found on the first start: a second start, one event ending (try 1 of 3), then ok" \
  "2|1|0
review-agent: review-s1 did not start${put_back}; it ran nothing: pane not found (try 1 of 3)
ok" "$(retry 1 open)"
check "7 the pane's shell did not take the agent's environment: started on the second try" \
  "2|1|0
review-agent: review-s1 did not start${put_back}; it ran nothing: the pane's shell did not take the agent's environment (try 1 of 3)
ok" "$(retry 1 env)"
check "7 agent_not_found with nothing sent: started on the second try" \
  "2|1|0
review-agent: review-s1 did not start${put_back}; it ran nothing: agent_not_found with nothing sent (try 1 of 3)
ok" "$(retry 3 prompt how=nf hidden)"
# agent_not_found: herdr lists no agent, but the pane the start opened (w:p8) is in the tab's record,
# and still open, so it is closed before the next try.
check "7 agent_not_found with the start's pane still open: the pane its tab records is closed, then a second start" \
  "2|1|0
review-agent: review-s1 did not start (its pane w:p8 is closed)${put_back}; it ran nothing: agent_not_found with nothing sent (try 1 of 3)
ok|w:p8" "$(retry 3 prompt how=nf hidden pane=w:p8 live=w:p8)|$(cat "${H}/closed" 2>/dev/null)"
check "7 an unclear start with no pane (yes:none): started on the second try" \
  "2|1|0
review-agent: review-s1 did not start${put_back}; it ran nothing: an unclear start with no agent running (none) (try 1 of 3)
ok" "$(retry 1 prompt hidden)"
# Unclear: herdr's reply to the brief could not be read. With no knob, herdr lists the agent the start
# left and Claude Code lists no session for it (gone); with vanish and nosession, no session is on record
# and herdr lists the agent once, then has no status for it (herdr:).
check "7 an unclear start whose session is gone (yes:gone): started on the second try" \
  "2|1|0
review-agent: review-s1 did not start (its pane w:p7 is closed)${put_back}; it ran nothing: an unclear start with no agent running (gone) (try 1 of 3)
ok" "$(retry 1 prompt)"
check "7 an unclear start herdr has no status for (yes:herdr:): started on the second try" \
  "2|1|0
review-agent: review-s1 did not start (its pane w:p7 is closed)${put_back}; it ran nothing: an unclear start with no agent running (herdr:) (try 1 of 3)
ok" "$(retry 1 prompt vanish nosession)"
check "7 three failures in a row: three starts, two naps, the last try's die is the command's event (try 3 of 3)" \
  "3|2|1
review-agent: review-s1 did not start${put_back}; it ran nothing: pane not found (try 1 of 3)
review-agent: review-s1 did not start${put_back}; it ran nothing: pane not found (try 2 of 3)
review-agent: review-s1 did not start${put_back}; it ran nothing: pane not found (try 3 of 3)" "$(retry 3 open)"
check "7 and after them the findings file and the stop note are back in place, with nothing left aside" \
  "head: OLD|${NOTE}|no|no|no" \
  "$(cat "${F}")|$(cat "${STOP}")|$([[ -e "${F}.prev" ]] && echo yes || echo no)|$([[ -e "${STOP}.prev" ]] && echo yes || echo no)|$([[ -e "${F%.md}.head" ]] && echo yes || echo no)"
# A pane line, then a failure on another line: the words "pane" and "not found" sit on two lines, which
# is none of herdr's texts.
check "7 not retried: a pane warning, then a failure on another line, makes one start and logs as today with no (try suffix" \
  "1|0|1
review-agent: review-s1 did not start${put_back}" "$(retry 2 start)"
check "7 not retried: an unclear start whose agent reads idle with the brief makes one start and logs ok" \
  "1|0|0
ok" "$(retry 1 prompt session=idle log)"
check "7 not retried: an unclear start herdr cannot list makes one start and logs its die with no (try suffix" \
  "1|0|1
review-agent: review-s1's start was unclear and herdr could not list its agents, so its state is unknown; the last review is kept aside in ${F}.prev; no head is on record. A conductor starts nothing; once herdr answers, the lead looks at it (herdr agent read review-s1) and, to review again, closes it and runs swarm.sh review-agent s1 <PR URL>" \
  "$(retry 1 prompt unlisted)"
rm -f "${F}" "${F}.prev" "${F%.md}.head" "${STOP}" "${STOP}.prev" "${ROOT}/err" "${P}/.swarm/state/e"; : > "${P}/.swarm/events.tsv"; stubs

# --- 8 (wait --lead). A round whose dropped-lines finding went to the builder is a review under way: an
# ok review-agent start on HB (its .head on record, no pass), its log-finding dropped-lines row and an ok
# findings tell wake no no-review:. A guard, not a mutation proof. The control fails that start instead,
# as the newest line: a failed start before the tell would read as a round under way too.
printf '#!/bin/sh\nexit 1\n' > "${ROOT}/bin/gh"; chmod +x "${ROOT}/bin/gh"
printf '{"name":"s1","agent_status":"idle","pane_id":"w:p2"}' > "${ROOT}/agents"; echo "w:p2 s1" > "${P}/.swarm/state/tab"
mkdir -p "${ROOT}/proj-wt/s1"; rm -f "${F}"; echo "${HB}" > "${F%.md}.head"
dropped_round() { # <the review-agent start's outcome> — an ok one starts the round, a failed one ends the log
  : > "${P}/.swarm/events.tsv"; ev 0 story ok
  [[ "$1" != ok ]] || ev 1 review-agent ok
  printf '2026-10-28T12:00:00Z\tlog-finding\tdropped-lines %s\tw:1\tok\n' "${URL}" >> "${P}/.swarm/events.tsv"
  ev 3 tell:findings ok
  [[ "$1" == ok ]] || ev 4 review-agent "$1"
}
dropped_round ok
fresh_lead
check "8 an ok start, a log-finding dropped-lines row and an ok findings tell: no no-review: for s1" no "$(has 'no-review: s1' "$(poll)")"
dropped_round "review-agent: review-s1 did not start (its pane w:p9 is closed)"
fresh_lead
check "8 the same rows with the start failed: a no-review: line for s1 (the control)" yes "$(has 'no-review: s1' "$(poll)")"
rm -f "${ROOT}/bin/gh" "${F%.md}.head"; rm -rf "${ROOT}/proj-wt"; : > "${P}/.swarm/events.tsv"; : > "${ROOT}/agents"; : > "${P}/.swarm/state/tab"

# --- 9. review_verify: only round 1 under full may run tests; every other round trusts CI.
TRUST='trust CI for the tests; run no local test suite and no mutation run.'
CI_LINE="Tests (review_verify = ci): ${TRUST}"
LATER_LINE="Tests (review_verify = full, round 2): from round 2 on, ${TRUST}"
FULL_LINE='Tests (review_verify = full): on this round, round 1, you may run the project'"'"'s tests for the files the PR changes'
LATER_CI='Rounds 2 and later run no tests of their own.'
CLEAN='Leave this worktree as you found it: delete any file the tests wrote, so `git status --porcelain` prints nothing at the end-of-review check.'
vbrief() { flat "$(rbrief "${1:+review_verify = $1}" s1 "${F}" "$2")"; }
b="$(vbrief "" 1)"
check "9 round 1's brief with no review_verify set carries the ci line, not the full one" "yes|no" "$(has "${CI_LINE}" "${b}")|$(has "${FULL_LINE}" "${b}")"
b="$(vbrief ci 1)"
check "9 round 1's brief with review_verify = ci carries the ci line, not the full one" "yes|no" "$(has "${CI_LINE}" "${b}")|$(has "${FULL_LINE}" "${b}")"
b="$(vbrief full 1)"
check "9 round 1's brief with review_verify = full carries the full line, says later rounds run no tests, and has no ci line" "yes|yes|no" \
  "$(has "${FULL_LINE}" "${b}")|$(has "${LATER_CI}" "${b}")|$(has "${CI_LINE}" "${b}")"
check "9 round 1's full line has the agent leave the worktree clean for the end-of-review check" yes "$(has "${CLEAN}" "${b}")"
b="$(vbrief full 2)"
check "9 a brief started on round 2 under review_verify = full trusts CI under its own label, with no ci-labelled or full line" "yes|no|no" \
  "$(has "${LATER_LINE}" "${b}")|$(has "${CI_LINE}" "${b}")|$(has "${FULL_LINE}" "${b}")"
# nextr <config> — review-agent --next's output on round 2 under <config>, from review-s1's own pane
# (rounds2), with the worktree at the PR's head.
nextr() {
  local o
  : > "${P}/.swarm/events.tsv"; rounds2
  o="$(PANE=w:rv sw "$1" review-agent --next s1 "${URL}" || true)"
  stubs; rm -f "${P}/.swarm/state/e"; : > "${P}/.swarm/events.tsv"
  flat "${o}"
}
# review-agent --next's round 2 under full.
o="$(nextr "review_verify = full")"
check "9 review-agent --next's round 2 under review_verify = full trusts CI under its own label, with no ci-labelled or full line" "yes|yes|no|no" \
  "$(has "Review round 2 of story s1" "${o}")|$(has "${LATER_LINE}" "${o}")|$(has "${CI_LINE}" "${o}")|$(has "${FULL_LINE}" "${o}")"
rm -f "${F}" "${F}.prev" "${F%.md}.head"

# --- 10. Each line that logs a finding the builder declined passes the builder's reason with --because.
b="$(vbrief "" 1)"
check "10 both builder-decline logging lines carry --because with the builder's reason" "yes|yes" \
  "$(has 'log each as declined, with `--because "<the builder'"'"'s reason, one line>"`' "${b}")|$(has 'as declined, with the reason that fits and `--because "<the builder'"'"'s reason, one line>"`, when the builder declined it' "${b}")"

# --- 11. The round cap: from round 2 the round line, and so the brief and review-agent --next, sends the
# builder only a regression or a false line and defers the rest; round 1 carries none of it.
CAP='Round cap (from round 2): of the findings that are real and inside the story, send the builder only a regression this PR introduces or a line now false about the code; this replaces the rule that each of them is to fix. Decline the rest as deferred: rebut them in the PR with the other declined ones, and log each with `--declined deferred` and no `--because`, since holding it back is your call, not the builder'"'"'s.'
FIX_ALL='One that is real and inside the story is to fix: the builder fixes it, never you.'
FIX_CAP='Under the round cap above, only a regression this PR introduces or a line now false about the code is to fix: the builder fixes it, never you.'
DEFER='deferred for a real one inside the story that the round cap holds back (from round 2),'
b="$(vbrief "" 1)"
check "11 round 1's brief has no cap line, no regression rule and no --declined deferred, fixes every real finding in the story, and names deferred among the reasons" \
  "no|no|no|yes|yes" "$(has "${CAP}" "${b}")|$(has 'a regression this PR introduces' "${b}")|$(has '--declined deferred' "${b}")|$(has "${FIX_ALL}" "${b}")|$(has "${DEFER}" "${b}")"
for r in 2 3; do
  b="$(vbrief "" "${r}")"
  check "11 round ${r}'s brief carries the cap line and the capped fix rule, not the fix-every-finding line" "yes|yes|no" \
    "$(has "${CAP}" "${b}")|$(has "${FIX_CAP}" "${b}")|$(has "${FIX_ALL}" "${b}")"
done
check "11 finding_rule has a deferred finding proved real logged as escaped against its PR, its line copied exactly from the deferred row" yes \
  "$(has 'A finding declined as deferred that a later round or a fix finds real, and fixes, is logged as escaped too, against the PR it was deferred on, never as declined (an escaped row is always fixed), and its one line copied exactly from the deferred row'"'"'s text, so the two rows match:' "$(vbrief "" 1)")"
o="$(nextr "")"
check "11 review-agent --next's round 2 carries the cap line, exactly as review_round_line sets it" "yes|yes|yes" \
  "$(has 'Review round 2 of story s1' "${o}")|$(has "${CAP}" "${o}")|$(has "$(flat "$(rline "$(rbrief "" s1 "${F}" 2)")")" "${o}")"

# --- 12. demote_kinds: unset, rounds 1 and 2 print exactly today's round line; set, round 1 adds one
# line that defers the listed kinds unless a regression or a now-false line, and the brief's fix rule and
# deferred reason follow it; round 2 has the cap line alone.
TESTS_CI='Tests (review_verify = ci): trust CI for the tests; run no local test suite and no mutation run.'
GATES="its gates are the green step, the dropped-lines check and the PR body's codex loop, and you run no codex: the builder ran it."
R1="This is review round 1 of the story: ${GATES} ${TESTS_CI} "
R2="This is review round 2 of the story: ${GATES} ${TESTS_CI} "
# rl <config> <round> — round <round>'s line, from its brief under <config>, flattened.
rl() { flat "$(rline "$(rbrief "$1" s1 "${F}" "$2")")"; }
check "12 unset, round 1's line is exactly today's" "${R1}" "$(rl "review_verify = ci" 1)"
check "12 unset, round 2's line is exactly today's: round 1's form and the cap line" \
  "${R2}${CAP} " "$(rl "review_verify = ci" 2)"
DEMOTE='Demoted kinds (demote_kinds = duplicate-code,efficiency): of the findings that are real and inside the story, send the builder one of kinds duplicate-code, efficiency only when it is a regression this PR introduces or a line now false about the code; this replaces the rule that each of them is to fix. Decline the rest of those kinds as deferred: rebut them in the PR with the other declined ones, and log each with `--declined deferred` and no `--because`, since holding it back is your call, not the builder'"'"'s.'
DK=$'demote_kinds = duplicate-code,efficiency\nreview_verify = ci'
check "12 set, round 1's line is today's and the demote line" "${R1}${DEMOTE} " "$(rl "${DK}" 1)"
o="$(rl "${DK}" 2)"
check "12 set, round 2 has the cap line and no demote line" "yes|no" "$(has "${CAP}" "${o}")|$(has 'Demoted kinds' "${o}")"
FIX_DEMOTE='One that is real and inside the story is to fix, except one of the demoted kinds above, which is to fix only as a regression this PR introduces or a line now false about the code: the builder fixes it, never you.'
DEFER_BOTH='deferred for a real one inside the story that the round cap holds back (from round 2) or, before that round, demote_kinds holds back (kinds duplicate-code, efficiency),'
b="$(flat "$(rbrief "${DK}" s1 "${F}" 1)")"
check "12 set, round 1's brief has the demote line and the demoted fix rule, not the fix-every-finding line, and names both deferral causes" \
  "yes|yes|no|yes" "$(has "${DEMOTE}" "${b}")|$(has "${FIX_DEMOTE}" "${b}")|$(has "${FIX_ALL}" "${b}")|$(has "${DEFER_BOTH}" "${b}")"
b="$(flat "$(rbrief "${DK}" s1 "${F}" 2)")"
check "12 set, round 2's brief keeps the capped fix rule and no demote line" "yes|no|no" \
  "$(has "${FIX_CAP}" "${b}")|$(has "${FIX_DEMOTE}" "${b}")|$(has 'Demoted kinds' "${b}")"
check "12 finding_rule names deferred for both the round cap and demote_kinds" yes \
  "$(has 'deferred when the round cap held it back (from review round 2) or demote_kinds did (a kind it lists, before that round).' "$(flat "$(lib finding_rule)")")"
# The brief `conduct e` writes, from outside, with the stubs on PATH but a herdr that answers nothing:
# conduct writes the brief, then dies at its workspace.
NH="${ROOT}/no-herdr"; mkdir -p "${NH}"; printf '#!/bin/sh\nexit 1\n' > "${NH}/herdr"; chmod +x "${NH}/herdr"
printf 'goal = off\ncodex_minutes = 10\n' > "${P}/.claude/swarm/config"
(cd "${P}" && env -u SWARM_PROJECT -u HERDR_TAB_ID PATH="${NH}:${SB}:${PATH}" HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:lead \
  bash "${SWARM}" conduct e > /dev/null 2>&1) || true
rm -f "${P}/.claude/swarm/config"
check "12 the conductor names both deferral causes" yes \
  "$(has 'declined as `deferred` (held back by the round cap, from review round 2, or by demote_kinds before it) that a later fix proves real' "$(flat "$(cat "${P}/.swarm/briefs/conduct-e.md" 2>/dev/null)")")"
rm -f "${P}/.swarm/briefs/conduct-e.md"
rm -f "${F}" "${F}.prev" "${F%.md}.head"

# --- 13. Undecided input: a PR whose body, or a file it names, says an input it needs is undecided
# passes only when a story s1 depends on supplies it. If the brief drops the rule, stops reading the
# body and the files it names, stops checking depends_on, or loses its stopped: line, this goes red.
b="$(flat "$(rbrief "" s1 "${F}" 1)")"
check "13 the brief names the undecided-input rule: the body and the files it names, a supplying story s1 depends on" yes \
  "$(has 'Read the PR body (`gh pr view '"${URL}"' --json body --jq .body`) and each file its description names. This check reads that text, never the diff. When it says a value or resource the change needs is undecided, left for the lead, or made by nothing yet, find the story under '"${B}"'/stories/ that supplies it, and check that the `depends_on:` of '"${B}"'/stories/s1.md names that story.' "${b}")"
check "13 the brief stops a PR with an unsupplied input on its stopped: line" yes \
  "$(has 'When no story supplies it, or s1 does not depend on the one that does, the PR does not pass, whatever else holds: stop with `stopped: <the input> is not supplied by any story s1 depends on`, as below.' "${b}")"

[[ "${fails}" -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
