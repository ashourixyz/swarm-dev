# shellcheck shell=bash
# diff_fixtures_ladder.sh — tests/diff_run.sh's fixtures for the ladder's bash forms in
# bin/lib/lifecycle.sh that the port moves to Go: `swarm.sh _top-rung-hold`'s refusals (top_rung_hold),
# `swarm.sh _ladder-step` with nothing due (ladder_step, step_due) and the two ladder reads `_top-rung` and
# `_top-rung-since` (top_rung, top_rung_since), and five body fixtures for tests/nopy_test.sh. A base and a
# head that port them must print the same lines, exit the same way, write the same files and make the same
# gh calls. tests/diff_fixtures_tell_ladder.sh covers the top-rung hold and the step-up through tell. Each
# fixture runs in lf_project's project; a body fixture runs its entry straight as the tree's binary when
# the tree has its marker (bin/ported/<entry>), and nothing without, so the two trees match until the
# port. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header
# says what a fixture sets.
# shellcheck disable=SC2034,SC2016 # diff_run.sh reads the FX_ settings; each command (a bash -c) expands its own names

# LF_START: each story's build start, the ok story line the reads go from.
LF_START=2026-12-17T10:00:00Z
# LF_LATER: a time after LF_START, for a reset, an escalate line or a build started since; LF_HELD, a
# later one, for a reset:held. diff_run.sh masks each time in what it compares, so a command that prints
# one names it.
LF_LATER=2026-12-17T11:00:00Z
LF_HELD=2026-12-17T11:30:00Z

# lf_project — project P (ROOT/proj), a git repo with origin https://github.com/o/r and its board in docs/,
# under escalate_ladder = sonnet,opus, with no story yet; the command runs from P.
lf_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.swarm"
  P="$(cd "${P}" && pwd -P)"
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git init -q "${P}"
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git -C "${P}" remote add origin https://github.com/o/r
  echo "escalate_ladder = sonnet,opus" > "${P}/.claude/swarm/config"
  : > "${P}/.swarm/events.tsv"
  FX_CWD="${P}"
  FX_ENV=(GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1)
  FX_CALLS=()
}

# lf_story <slug> <model> [line...] — a ready code story of epic e, its front matter's [line]s after its
# kind, whose builder runs on <model> since LF_START (an agents.tsv line and an ok story line), with its
# worktree's folder ROOT/proj-wt/<slug>.
lf_story() {
  local s="$1" m="$2"; shift 2
  printf '%s\n' --- "status: ready" "kind: code" "$@" "epic: e" --- "" "# ${s}" > "${P}/docs/stories/${s}.md"
  mkdir -p "${ROOT}/proj-wt/${s}"
  printf '2026-12-17\tcode\t%s\tclaude\t%s\thigh\tsid-%s\n' "${s}" "${m}" "${s}" >> "${P}/.swarm/agents.tsv"
  printf '%s\tstory\t%s\tw:lead\tok\n' "${LF_START}" "${s}" >> "${P}/.swarm/events.tsv"
}

# lf_event <command> <slug> <outcome> [time] — one more events.tsv line, at [time] (LF_LATER by default).
lf_event() { printf '%s\t%s\t%s\tw:lead\t%s\n' "${4:-${LF_LATER}}" "$1" "$2" "$3" >> "${P}/.swarm/events.tsv"; }

# LF_ONE: the start of each fixture's command, whose $1 is swarm.sh and $2 the arm the fixture runs, so
# that a tag run from a tag whose swarm.sh lacks the arm skips the compare (diff_run.sh's missing-command
# skip reads a word after <tree>/bin/swarm.sh, never one inside a bash -c string); the rest of its words
# then start at $1. one <case> <args...> runs `swarm.sh <args>` and prints `<case>: exit=<status>` after what it printed, its stderr in its stdout, so each line
# shows under the case that printed it; lock <slug> holds <slug>'s step lock with
# the command's own pid, which is live, and unlock frees it.
LF_ONE='S="$1"; shift 2
one() { local c="$1" rc=0; shift; bash "${S}" "$@" 2>&1 || rc=$?; echo "${c}: exit=${rc}"; }
lock() { mkdir -p ".swarm/locks/step-up-$1"; echo "$$" > ".swarm/locks/step-up-$1/pid"; }
unlock() { rm -rf ".swarm/locks/step-up-$1"; }
'

# --- _top-rung-hold's refusals: each story's builder on opus, the ladder's top, at findings round 2.

# Three refusals, none held: b1 held for the lead already (kind: lead, escalated_from: code), refused
# before step_up_story is asked; b2 with its step lock held by a live pid; b3, whose PR on story/b3 has
# merged, which step_up_story refuses after its one gh call. ROOT/gh-stub lists that merged PR for b3,
# none for any other head, and fails any other call.
fx_top_rung_hold_refused() {
  lf_project
  lf_story b1 opus "escalated_from: code"
  sed -i.bak 's/^kind: code$/kind: lead/' "${P}/docs/stories/b1.md" && rm -f "${P}/docs/stories/b1.md.bak"
  lf_story b2 opus
  lf_story b3 opus
  echo "add the missing guard" > "${ROOT}/msg"
  printf '#!/bin/sh\ncase "$1 $2" in "pr list") ;; *) exit 1 ;; esac\ncase "$*" in *story/b3*) echo %s ;; *) echo "[]" ;; esac\n' \
    "'[{\"autoMergeRequest\":null,\"state\":\"MERGED\",\"url\":\"https://github.com/o/r/pull/3\"}]'" > "${ROOT}/gh-stub"
  chmod +x "${ROOT}/gh-stub"
  FX_GH="${ROOT}/gh-stub"
  FX_CALLS=("gh pr list -R https://github.com/o/r --head story/b3")
  FX_CMD=(bash -c "${LF_ONE}"'one held-already _top-rung-hold b1 "$1" 2
lock b2; one locked _top-rung-hold b2 "$1" 2; unlock b2
one merged _top-rung-hold b3 "$1" 2' _ "${TREE}/bin/swarm.sh" _top-rung-hold "${ROOT}/msg")
}

# --- _ladder-step with nothing due: each a refusal, none of which takes the lock or runs a step-up.

# b1's builder on opus, the ladder's top; b2's on sonnet, with opus above it. In turn: the ladder empty
# (off), with b2's lock held, which returns 1, not STEP_UP_BUSY, since no lock is taken; b2 with a
# .step-up marker (a step-up that waits on --resume); b2 with its lock held (STEP_UP_BUSY, 5); b1 at the
# top rung; and b2 with a build started since ladder_step read its start. For that last, events.tsv is a
# FIFO whose one read gives the lines as they are (b2 started at LF_START); the writer puts the file back
# with b2 started again at LF_LATER before that read ends, so step_due's read finds a newer build. A
# writer no read reached is killed, and the file put back as it was, saying so.
fx_ladder_step() {
  lf_project
  lf_story b1 opus
  lf_story b2 sonnet
  FX_CMD=(bash -c "${LF_ONE}"'cfg=.claude/swarm/config ev=.swarm/events.tsv
cp "${cfg}" "${cfg}.on"; : > "${cfg}"
lock b2; one ladder-empty _ladder-step b2 no-pr; unlock b2
cp "${cfg}.on" "${cfg}"; rm -f "${cfg}.on"
mkdir -p .swarm/briefs; printf "no-pr sonnet opus code\npid 1\nclosed\n" > .swarm/briefs/b2.step-up
one marker _ladder-step b2 no-pr; rm -f .swarm/briefs/b2.step-up
lock b2; one locked _ladder-step b2 no-pr; unlock b2
one top-rung _ladder-step b1 no-pr
cp "${ev}" "${ev}.b"; printf "%s\tstory\tb2\tw:lead\tok\n" "$1" >> "${ev}.b"; mv "${ev}" "${ev}.a"; mkfifo "${ev}"
( exec 3> "${ev}"; mv "${ev}.b" "${ev}"; cat "${ev}.a" >&3; rm -f "${ev}.a" ) & w=$!
one started-since _ladder-step b2 no-pr
kill "${w}" 2> /dev/null; wait "${w}" 2> /dev/null
if [ -p "${ev}" ]; then rm -f "${ev}" "${ev}.b"; mv "${ev}.a" "${ev}"; echo "started-since: events.tsv was never read"; fi' \
    _ "${TREE}/bin/swarm.sh" _ladder-step "${LF_LATER}")
}

# --- _top-rung and _top-rung-since.

# Under sonnet,opus: lo's builder on sonnet (below the top rung), at's on opus (at it), hi's on fable
# (above it), un's on a model the ladder does not rank; then at with the ladder empty, and lo with
# min_model = fable, which skips opus, the one rung above it. _top-rung-since: at reset after its build
# started (the reset's time), lo reset before it (the build's start), hi given a reset:held after it (its
# time), and un a reset that failed (the build's start), each time printed by its name.
fx_ladder_reads() {
  lf_project
  lf_story lo sonnet; lf_story at opus; lf_story hi fable; lf_story un gpt-9
  lf_event reset at ok
  lf_event reset lo ok 2026-12-17T09:00:00Z
  lf_event reset:held hi "ok (top-rung)" "${LF_HELD}"
  lf_event reset un "die: no such story"
  FX_CMD=(bash -c "${LF_ONE}"'cfg=.claude/swarm/config
since() { local t rc=0; t="$(bash "${S}" _top-rung-since "$1")" || rc=$?
  case "${t}" in "$2") t="the build start" ;; "$3") t="the reset" ;; "$4") t="the held reset" ;; esac
  echo "top-rung-since $1: ${t} exit=${rc}"; }
for s in lo at hi un; do one "top-rung ${s}" _top-rung "${s}"; done
for s in lo at hi un; do since "${s}" "$@"; done
cp "${cfg}" "${cfg}.on"; : > "${cfg}"; one "top-rung at, ladder empty" _top-rung at
echo "min_model = fable" >> "${cfg}.on"; cp "${cfg}.on" "${cfg}"; rm -f "${cfg}.on"
one "top-rung lo, min_model fable" _top-rung lo' _ "${TREE}/bin/swarm.sh" _top-rung "${LF_START}" "${LF_LATER}" "${LF_HELD}")
}

# --- Body fixtures, for tests/nopy_test.sh to bar the programs the port removes from.

# LF_BODY: a body's run: $1 the output it wants ("" for none), then the binary, <entry> and its args.
# It runs the entry and prints `<entry> <first arg>: <output> exit=<status>`, with `as wanted` for an
# output that is $1 (diff_run.sh masks a time in it), and builtins only around the run.
LF_BODY='want="$1"; shift; out="$("$@")"; rc=$?
[ -z "${want}" ] || [ "${out}" != "${want}" ] || out="as wanted"
echo "$2 $3: ${out:+${out} }exit=${rc}"'

# lf_body <want> <entry> <args...> — a body fixture's command, after lf_project: on a tree with <entry>'s
# marker (bin/ported/<entry>), the tree's binary (moved_bin) run straight as `<entry> <args>` through
# LF_BODY, with the frame that tree's swarm.sh hands it (read in the build through a stand-in binary that
# writes its environment for <entry> and passes every other call to the real one, as tlf_body reads
# tell's). On a tree without the marker it runs nothing, so the two trees match until the port.
lf_body() {
  local want="$1" entry="$2" bin line; shift 2
  FX_CALLS=()
  if [[ ! -f "${TREE}/bin/ported/${entry}" ]]; then FX_CMD=(true); return 0; fi
  bin="$(moved_bin)"
  printf '#!/bin/sh\n[ "$1" = %s ] || exec %q "$@"\nenv > %q\n' "${entry}" "${bin}" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  (cd "${P}" && env -u CLAUDE_PROJECTS_DIR -u SWARM_GH_CACHE CLAUDE_CONFIG_DIR="${ROOT}/claude-config" "${FX_ENV[@]}" \
    SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${P}" bash "${TREE}/bin/swarm.sh" "${entry}" "$@" > /dev/null 2>&1) || true
  while IFS= read -r line; do
    case "${line}" in SWARMDEV_BIN=*) ;; SWARMDEV_*|SWARM_GH_LOG=*|SWARM_GH_VIA=*) FX_ENV+=("${line}") ;; esac
  done < "${ROOT}/frame.env"
  FX_CMD=(bash -c "${LF_BODY}" _ "${want}" "${bin}" "${entry}" "$@")
}

# `_ladder-step` with nothing due: b1's builder on opus, the ladder's top rung (1, as fx_ladder_step's top-rung).
fx_ladder_step_body() {
  lf_project; lf_story b1 opus
  FX_EXPECT="_ladder-step b1: exit=1"
  lf_body "" _ladder-step b1 no-pr
}
# A refused hold: b1 held for the lead already (escalated_from:), as fx_top_rung_hold_refused's held-already.
fx_top_rung_hold_body() {
  lf_project; lf_story b1 opus "escalated_from: code"
  echo "add the missing guard" > "${ROOT}/msg"
  FX_EXPECT="_top-rung-hold b1: exit=1"
  lf_body "" _top-rung-hold b1 "${ROOT}/msg" 2
}
# b1's builder on opus, at the top rung (0).
fx_top_rung_body() {
  lf_project; lf_story b1 opus
  FX_EXPECT="_top-rung b1: exit=0"
  lf_body "" _top-rung b1
}
# b1 reset after its build started: the reset's time.
fx_top_rung_since_body() {
  lf_project; lf_story b1 opus; lf_event reset b1 ok
  FX_EXPECT="_top-rung-since b1: as wanted exit=0"
  lf_body "${LF_LATER}" _top-rung-since b1
}
# b1 stepped up (an ok escalate line) after its build started: 0.
fx_stepped_up_since_body() {
  lf_project; lf_story b1 opus; lf_event escalate b1 "ok (stalled: sonnet -> opus)"
  FX_EXPECT="_stepped-up-since b1: exit=0"
  lf_body "" _stepped-up-since b1 "${LF_START}"
}
