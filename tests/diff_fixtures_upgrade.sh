# shellcheck shell=bash
# diff_fixtures_upgrade.sh — tests/diff_run.sh's fixtures for swarm.sh upgrade, detached and with
# --foreground, and status's Upgrade lines. Each runs the tree's own swarm.sh on the scene
# tests/upgrade_fixture.sh builds under ${ROOT}/h (epic e's conductor and builders b1 and b2 on 0.21.0,
# in a project whose path holds a space, and its herdr, claude and gh stubs), sourced as it stands and
# never copied, with the sleeps scaled and the wait short, as tests/upgrade_test.sh runs it. The command
# is upg_cmd's wrapper, which prints what each run printed and what it wrote, masked. diff_run.sh
# sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a
# fixture sets.
# shellcheck disable=SC2016,SC2034,SC2154 # the wrapper's hook lines expand when it runs them; diff_run.sh reads the FX_ settings; upgrade_fixture.sh sets P, H, ENVV and the rest

UPG_FIXTURE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/upgrade_fixture.sh"

# upg_scene — upgrade_fixture.sh's scene for the tree under test, its stubs as herdr and gh and its
# claude stub first on PATH. The stubs count every call of the command as the case's own run (run 1).
# gh answers the tag reads: this version's release, and 0.21.0's, which the agents already have. No
# lead note is read: CLAUDE_CONFIG_DIR is the fixture's own, set here too for a build that does not set
# it (tests/speed_run.sh's). Its git reads no user config and its
# commits are dated, so each commit's sha is the same on every run. The command is upgrade e --foreground.
upg_scene() {
  REPO="${TREE}" SWARM="${TREE}/bin/swarm.sh" H="${ROOT}/h"
  mkdir -p "${H}"
  export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_DATE="2026-10-20T09:00:00Z" GIT_COMMITTER_DATE="2026-10-20T09:00:00Z"
  export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"; export CLAUDE_PROJECTS_DIR="${CLAUDE_CONFIG_DIR}/projects"
  # shellcheck source=tests/upgrade_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
  . "${UPG_FIXTURE}"
  echo 1 > "${H}/run"
  upg_tags "v${NEW} tnew" "v0.21.0 told"
  upg_release tnew 9 "upgrade prints what changed"
  upg_cmd
  upg_runs "upgrade e --foreground"
  FX_CWD="${P}"; FX_HERDR="${H}/bin/herdr"; FX_GH="${H}/bin/gh"
  FX_ENV=("${ENVV[@]}" CLAUDE_PROJECTS_DIR="${CLAUDE_PROJECTS_DIR}" UPGRADE_TEST_RUN=1
    SWARM_UPGRADE_GRACE_MS=200 SWARM_UPGRADE_WAIT_MS=60000 SWARM_UPGRADE_STOP_MS=600000)
  FX_CALLS=("herdr agent list")
}

# upg_tags "<tag> <sha>"... — gh's answer to the tag reads, newest first.
upg_tags() {
  local t l=""
  for t in "$@"; do l+="${l:+,}{\"name\":\"${t% *}\",\"commit\":{\"sha\":\"${t#* }\"}}"; done
  echo "[${l}]" > "${H}/gh/tags"
}
# upg_release <sha> <pr> <line> — the release PR merged as <sha>: its body's upgrade section holds <line>.
upg_release() {
  printf '[{"html_url":"https://github.com/o/r/pull/%s","merge_commit_sha":"%s","body":"Release.\\n\\n## What every project gets on upgrade\\n\\n- %s\\n\\n## Docs\\n\\nnone\\n"}]\n' \
    "$2" "$1" "$3" > "${H}/gh/pulls-$1"
}
# upg_env <NAME=value>... — more of the command's environment, after upg_scene's (a later one wins).
upg_env() { FX_ENV+=("$@"); }
# upg_runs "[NAME=value...] <swarm.sh args>"... — the command: each a swarm.sh run, in turn, with those
# variables set for it alone.
upg_runs() { FX_CMD=(bash "${H}/run.sh" "$@"); }
# upg_versions <version> <name>... — each agent's version record.
upg_versions() { local v="$1" n; shift; for n in "$@"; do echo "${v}" > "${P}/.swarm/versions/${n}"; done; }
# upg_before [-<n>] <script> and upg_after <script> — shell the wrapper sources before its <n>th run (the
# first by default) and after its last (stand-ins to start and stop), with P, H and NEW set.
upg_before() { local n=1; [[ "$1" != -* ]] || { n="${1#-}"; shift; }; printf '%s\n' "$1" >> "${H}/before-${n}.sh"; }
upg_after() { printf '%s\n' "$1" >> "${H}/after.sh"; }

# upg_cmd — ${H}/run.sh "[NAME=value...] <swarm.sh args>"...: for each argument in turn it sources
# ${H}/before-<n>.sh, runs the tree's swarm.sh with the argument's words (its NAME=value words set for
# that run), and prints the run's stdout, its stderr (to stderr) and, with more than one run, a line
# with its words and exit; then it sources ${H}/after.sh, and prints herdr's call log
# (the stubs' ${H}/herdr.log), each agent's .swarm/versions record, the handover files' names and each
# .swarm/inbox/*.upgrade. Dates, a time of day, the run's temp folder, the project path and ${H} are
# masked (diff_run.sh masks the tree's version), and so are --seq values and how long a state read went unanswered. The log and each run's
# output files are removed once printed, and it exits as the last run did.
# A line that ends `child setpgid (<pid> to <pid>): Operation not permitted` is dropped: bash says it, on
# macOS at times, of the child upgrade_group starts under set -m, when that child and its parent both set
# the child's process group at once. It is the shell's line and no line of upgrade's: one run in many
# holds it, and the binary says none.
upg_cmd() {
  { printf '#!/usr/bin/env bash\nP=%q H=%q SWARM=%q NEW=%q\n' "${P}" "${H}" "${SWARM}" "${NEW}"
    cat <<'RUN'
mask() { sed -E -e "s#${P}#<project>#g" -e "s#${H}#<h>#g" -e 's/[0-9]{4}-[0-9]{2}-[0-9]{2}( [0-9]{2}:[0-9]{2}:[0-9]{2})?/<date>/g' \
  -e 's/swarm-upgrade-run\.[A-Za-z0-9]+/swarm-upgrade-run.<tmp>/g' -e 's/--seq [0-9]+/--seq <seq>/g' \
  -e 's/(no answer [0-9]+ times in a row, over )[0-9]+s/\1<n>s/g' \
  -e '/child setpgid \([0-9]+ to [0-9]+\): Operation not permitted$/d'; }
rc=0 n=0 runs=$#
for run in "$@"; do
  rc=0 n=$((n + 1)) vars=()
  [ ! -f "${H}/before-${n}.sh" ] || . "${H}/before-${n}.sh"
  # shellcheck disable=SC2086 # each run's words split on spaces
  set -- ${run}
  while [[ "${1:-}" == *=* ]]; do vars+=("$1"); shift; done
  env ${vars[@]+"${vars[@]}"} bash "${SWARM}" "$@" > "${H}/upgrade.out" 2> "${H}/upgrade.err" || rc=$?
  mask < "${H}/upgrade.out"
  mask < "${H}/upgrade.err" >&2
  [ "${runs}" -eq 1 ] || echo "--- swarm.sh ${run}: exit ${rc}"
done
[ ! -f "${H}/after.sh" ] || . "${H}/after.sh"
echo "--- herdr log"
[ ! -f "${H}/herdr.log" ] || mask < "${H}/herdr.log"
echo "--- versions"
for f in "${P}"/.swarm/versions/*; do [ ! -f "${f}" ] || echo "${f##*/}: $(cat "${f}")"; done
echo "--- handovers"
for f in "${P}"/.swarm/handover-*.md; do [ ! -f "${f}" ] || echo "${f##*/}" | mask; done
echo "--- inbox"
for f in "${P}"/.swarm/inbox/*.upgrade; do [ ! -f "${f}" ] || echo "${f##*/}: $(mask < "${f}")"; done
rm -f "${H}/herdr.log" "${H}/upgrade.out" "${H}/upgrade.err"
exit "${rc}"
RUN
  } > "${H}/run.sh"
  chmod +x "${H}/run.sh"
}

# upg_stand_in <var> — a live process whose command line holds `swarm.sh upgrade`, as upgrade_holder
# reads a running upgrade's, its pid in <var>: before-1.sh's line that starts it.
upg_stand_in() { upg_before "bash -c 'exec -a \"swarm.sh upgrade\" sleep 60' & $1=\$!"; }
# upg_holds <scope> — a stand-in holds the project's upgrade for <scope> with this version's log, from
# before the first run until after the last.
upg_holds() {
  upg_stand_in fake
  upg_before "echo \"\${fake} $1 \${P}/.swarm/upgrade-\${NEW}.log\" > \"\${P}/.swarm/upgrade.pid\""
  upg_after 'kill "${fake}" 2>/dev/null || true; wait "${fake}" 2>/dev/null || true; rm -f "${P}/.swarm/upgrade.pid"'
}
# upg_detached — the last run is a detached one: after it, wait (60 s at most) for the worker the
# starter named to end, then print its log and remove it. The starter exits while its worker runs, and
# the worker sets SIGINT back to its default, so diff_run.sh reads each of its calls as a foreground
# call: one it can place only when the chain of parents above it reaches the command. So the command
# is made the subreaper of its descendants first (Linux's PR_SET_CHILD_SUBREAPER, kept across exec),
# and the orphaned worker is its child. Where there is no prctl (macOS), the worker's calls stay
# UNPLACED.
upg_detached() {
  FX_CMD=(python3 -I -c 'import ctypes, os, sys
prctl = getattr(ctypes.CDLL(None), "prctl", None)
if prctl is not None:
    prctl(36, 1, 0, 0, 0)
os.execvp(sys.argv[1], sys.argv[1:])' "${FX_CMD[@]}")
  upg_after 'w="$(sed -n "s/^swarm.sh upgrade runs detached until every agent is moved: pid \([0-9]*\), log .*/\1/p" "${H}/upgrade.out")"
i=0; while [ -n "${w}" ] && kill -0 "${w}" 2>/dev/null && [ "${i}" -lt 600 ]; do sleep 0.1; i=$((i + 1)); done
echo "--- the worker'"'"'s log"; mask < "${P}/.swarm/upgrade-${NEW}.log"; rm -f "${P}/.swarm/upgrade-${NEW}.log"'
}

# The fixtures. diff_run_test.sh builds and runs each file's first fixture, so this file's is the quickest.

# Two epics, then an unknown epic, each dying before it reads anything; then --backlog over an empty
# scope (no story without an epic), which upgrade takes as the backlog scope: nothing moved, exit 0.
fx_upgrade_args() {
  upg_scene
  upg_runs "upgrade e other --foreground" "upgrade nosuch --foreground" "upgrade --backlog --foreground"
  FX_CALLS=()
}

# A conductor and two idle builders of e: the conductor's handover, then each builder's ctrl+c, start
# and prompt, the conductor last, and the tally.
fx_upgrade_move() { upg_scene; }

# b1 busy at the limit, as Claude Code says though herdr has it idle, and the conductor already on this
# version: b1 is left on 0.21.0, b2 moved, the conductor told to carry on, and the run exits 1.
fx_upgrade_busy_left() {
  upg_scene
  upg_versions "${NEW}" conduct-e; claude_list idle busy idle
  upg_env SWARM_UPGRADE_WAIT_MS=200
}

# b1's Claude session is gone: it is skipped as closed, never sent a key, and its conductor is told.
fx_upgrade_closed() {
  upg_scene
  echo '[{"sessionId":"sc","status":"idle"},{"sessionId":"s2","status":"idle"}]' > "${H}/claude.json"
}

# A story of e names an env: name not set here: the conductor is left, asked for nothing, and no
# builder is touched. Its empty version record reads as unknown.
fx_upgrade_env_refused() {
  upg_scene
  : > "${P}/.swarm/versions/conduct-e"
  printf -- '---\nkind: code\nstatus: ready\nepic: e\nenv: [UPGRADE_TEST_UNSET]\n---\n\n# b3\n' > "${P}/docs/stories/b3.md"
  upg_env SWARM_UPGRADE_WAIT_MS=300
}

# A live stand-in holds the project's upgrade for e: upgrade e starts nothing and exits 0; upgrade
# backlog, another scope, names it and exits 1.
fx_upgrade_running() {
  upg_scene; upg_holds e
  upg_runs "upgrade e" "upgrade backlog"
  FX_CALLS=()
}

# Without --foreground: the starter's detached line and the worker's will move: line; once the worker
# has ended, its log, ending on the tally.
fx_upgrade_detached() { upg_scene; upg_runs "upgrade e"; upg_detached; }

# status while the stand-in holds the upgrade for e: its Upgrade lines, with e's agents still on 0.21.0.
fx_upgrade_status() {
  upg_scene; upg_holds e
  upg_runs status
}

# upgrade backlog over the backlog conductor and y1, a story with no epic, as upgrade_backlog_test.sh's
# scene: y1 is restarted, then the backlog conductor after its handover, and epic e is left alone.
fx_upgrade_backlog() {
  local cb
  upg_scene
  cb="$(cd "${P}" && env -u SWARM_STORY SWARM_PROJECT="${P}" bash "${SWARM}" _conductor backlog)"
  printf -- '---\nkind: code\nstatus: ready\n---\n\n# y1\n' > "${P}/docs/stories/y1.md"
  printf 'w:k conductor\n' > "${P}/.swarm/state/${cb}"; printf 'w:y1 y1\n' > "${P}/.swarm/state/backlog"
  printf '%s w:k sk\ny1 w:y1 sy\n' "${cb}" >> "${H}/agents"
  printf '2026-10-22\tconduct\t%s\tclaude\topus\thigh\tsk\n2026-10-22\tcode\ty1\tclaude\tsonnet\thigh\tsy\n' "${cb}" >> "${P}/.swarm/agents.tsv"
  upg_versions 0.21.0 "${cb}" y1
  CMD=(claude); argv "${cb}" opus --session-id sk > "${H}/argv-w:k"; argv y1 sonnet --session-id sy > "${H}/argv-w:y1"
  echo '[{"sessionId":"sk","status":"idle"},{"sessionId":"sy","status":"idle"},{"sessionId":"sc","status":"idle"},{"sessionId":"s1","status":"idle"},{"sessionId":"s2","status":"idle"}]' > "${H}/claude.json"
  upg_runs "upgrade backlog --foreground"
}

# b1 has no session in herdr or agents.tsv, and its one story is on the board: once its claude exits,
# its pane is closed and swarm.sh restart b1 starts it fresh in a new pane from a handover brief, never
# told a new swarm.sh path. upgrade_fixture.sh's fresh_stubs go first on PATH; origin is a bare repo.
fx_upgrade_fresh() {
  upg_scene
  fresh_stubs
  "${GIT[@]}" init -q --bare "${H}/origin.git"; git -C "${P}" remote add origin "${H}/origin.git"; git -C "${P}" push -q origin HEAD
  printf '2026-10-22\tcode\tb1\tclaude\tsonnet\thigh\t-\n' >> "${P}/.swarm/agents.tsv"
  sed 's/^b1 w:b1 s1$/b1 w:b1 -/' "${H}/agents" > "${H}/agents.new" && mv "${H}/agents.new" "${H}/agents"
  upg_versions "${NEW}" conduct-e b2
  FX_HERDR="${FB}/herdr"; FX_GH="${FB}/gh"
  upg_env HERDR_WORKSPACE_ID=w PATH="${FB}:${H}/bin:${H}/old/0.21.0/bin:${H}/shared:${PATH}"
}

# upg_whats_new — a release between the agents' 0.21.0 and this version, besides this version's own:
# the block names both, before the will move: line.
upg_whats_new() {
  upg_scene
  upg_tags "v${NEW} tnew" "v0.30.0 tmid" "v0.21.0 told"
  upg_release tmid 8 "status names the agents an upgrade moves"
}
fx_upgrade_whats_new() { upg_whats_new; }
fx_upgrade_whats_new_detached() { upg_whats_new; upg_runs "upgrade e"; upg_detached; }

# review-b3, a live Claude review agent whose story b3 left the board (it merged), in an unscoped run as
# merge --release --upgrade runs it: skipped (story gone) before will move:, sent no key, started
# nothing, and the rest of e moves. x1, of another epic, is on this version already.
fx_upgrade_story_gone() {
  upg_scene
  printf 'review-b3 w:r3 s3\n' >> "${H}/agents"
  printf '2026-12-10\treview\treview-b3\tclaude\tsonnet\thigh\ts3\n' >> "${P}/.swarm/agents.tsv"
  printf 'w:r3 review-b3\n' > "${P}/.swarm/state/gone"
  CMD=(claude); argv review-b3 sonnet --session-id s3 > "${H}/argv-w:r3"
  upg_versions 0.21.0 review-b3; upg_versions "${NEW}" x1
  echo '[{"sessionId":"sc","status":"idle"},{"sessionId":"s1","status":"idle"},{"sessionId":"s2","status":"idle"},{"sessionId":"sx","status":"idle"},{"sessionId":"s3","status":"idle"}]' > "${H}/claude.json"
  upg_runs "upgrade --foreground"
}

# b2's state read never answers (Claude Code lists its session with no state): after 5 reads it is
# logged `not moved: b2 (...)` and left, and conduct-e and b1 still move. The sleeps are scaled down
# to a round of 60 ms, and herdr's list takes 0.1 s, so each round outlasts a round's length and the
# bound's 5 reads, not the clock, decide when b2 is left; how long they took is masked.
fx_upgrade_unanswered() {
  upg_scene
  claude_list idle idle ""; echo 0.1 > "${H}/listslow"
  upg_env SWARM_SLEEP_SCALE=0.001
}

# upg_claim [-<run>] <pid-var> <n> — before-<run>.sh's line that claims PR o/r/<n> for the merge
# <pid-var> names, as the binary's _merge-waiter writes a claim.
upg_claim() {
  local r=-1; [[ "$1" != -* ]] || { r="$1"; shift; }
  upg_before "${r}" "mkdir -p \"\${P}/.swarm/merge-waiters/o/r\"; echo \"\${$1} 0 merge https://github.com/O/R/pull/$2\" > \"\${P}/.swarm/merge-waiters/o/r/$2\""
}

# Two runs. The first: review-b1, a Claude review agent again, idle, while a stand-in merge holds a claim
# on its story's PR; two rounds hold it, the stand-in then ends, and the next round restarts it: the
# wrapper prints whether a round held it and whether that merge still ran when its start came. The hold
# is read from outside the run, as upgrade_merge_hold_test.sh's round_held reads it: herdr's log holds a
# fourth agent list read before review-b1's pane gets its first key, so a round after the first held it
# (the first reads the list, rereads it and reads the pane's session). The run's own folder, where bash
# kept its mheld- file, is the Go's memory. The stand-in ends inside a herdr call, never on a clock: the
# claude stub's sixth call, the second held round's state read, arms the herdr stub, whose next agent
# list (the round after's) runs ${H}/onlist once it has printed, and that ends the stand-in and returns
# only once its pid is gone. So that round's merge check finds no merge, and each tree holds review-b1
# for the same two rounds however fast its rounds are: a stand-in ended by a watcher of herdr's log raced
# the round's own check, and one that lived a set time longer was held for as many rounds as the tree
# fitted in it. The second: the conductor, idle, while a stand-in merge claims another PR from the
# conductor's own pane (herdr gives that stand-in as the pane's shell_pid, and an idle shell for the rest);
# it is told to carry on and left at the end of the wait for that merge. The rest of e is on this
# version. The sleeps are scaled up from upg_scene's, as they were when the first stand-in ended on a clock.
fx_upgrade_merge_hold() {
  upg_scene
  printf -- '---\nkind: code\nstatus: ready\nepic: e\nprs: [https://github.com/O/R/pull/7]\n---\n\n# b1\n' > "${P}/docs/stories/b1.md"
  printf '2026-10-22\treview\treview-b1\tclaude\tsonnet\thigh\tsr\n' >> "${P}/.swarm/agents.tsv"
  sed 's/^review-b1 w:r -$/review-b1 w:r sr/' "${H}/agents" > "${H}/agents.new" && mv "${H}/agents.new" "${H}/agents"
  CMD=(claude); argv review-b1 sonnet --session-id sr > "${H}/argv-w:r"
  upg_versions "${NEW}" conduct-e b1 b2; upg_versions 0.21.0 review-b1
  echo '[{"sessionId":"sc","status":"idle"},{"sessionId":"s1","status":"idle"},{"sessionId":"s2","status":"idle"},{"sessionId":"sr","status":"idle"}]' > "${H}/claude.json"
  upg_before 'sleep 60 & idle=$!; echo "${idle}" > "${H}/shell-idle"'
  # The stand-in ends once ${H}/merge-end is there, or a minute on, as the second run's does; onlist
  # makes that file and waits, 10 s at most, until the wrapper has reaped the stand-in.
  upg_before '{ i=0; until [ -e "${H}/merge-end" ] || [ "${i}" -ge 3000 ]; do sleep 0.02; i=$((i + 1)); done; } & m1=$!
printf "#!/bin/sh\nif kill -0 %s 2>/dev/null; then echo running; else echo ended; fi > \"%s\"\n" "${m1}" "${H}/merge-at-start" > "${H}/onstart-review-b1"
printf "#!/bin/sh\n: > \"%s\"\ni=0; while kill -0 %s 2>/dev/null && [ \"\$i\" -lt 500 ]; do sleep 0.02; i=\$((i + 1)); done\n" "${H}/merge-end" "${m1}" > "${H}/onlist"
chmod +x "${H}/onstart-review-b1" "${H}/onlist"'
  echo 6 > "${H}/arm"
  upg_claim m1 7
  # The second run's merge, from the conductor's pane, claimed once the first run has ended. Its wait
  # ends with the first round, so the conductor is held for one round and left at the end.
  upg_before -2 'rm -f "${P}/.swarm/merge-waiters/o/r/7"; echo 0.21.0 > "${P}/.swarm/versions/conduct-e"
sleep 60 & m2=$!; echo "${m2}" > "${H}/shell-w:c"'
  upg_claim -2 m2 8
  upg_after 'kill "${m2}" "${idle}" 2>/dev/null || true; wait "${m1}" "${m2}" "${idle}" 2>/dev/null || true
rm -rf "${P}/.swarm/merge-waiters"; rm -f "${H}/shell-idle" "${H}/shell-w:c" "${H}/onstart-review-b1" "${H}/onlist" "${H}/merge-end"
lists="$(awk "index(\$0, \"pane send-keys w:r \") == 1 { exit } /^agent list / { n++ } END { print n + 0 }" "${H}/herdr.log" 2>/dev/null || echo 0)"
echo "--- a round held review-b1 for its merge: $([ "${lists}" -ge 4 ] && echo yes || echo no)"
echo "--- its merge at its start: $(cat "${H}/merge-at-start" 2>/dev/null || echo "not started")"
rm -f "${H}/merge-at-start"'
  upg_runs "upgrade e --foreground" "SWARM_UPGRADE_WAIT_MS=1 upgrade e --foreground"
  upg_env SWARM_SLEEP_SCALE=0.05
}

# herdr's agent list hangs past SWARM_UPGRADE_READ_MS at the first read: the cut is named on its own
# line, will move: says the agents are not known, and the next round's read moves them.
fx_upgrade_read_cut() {
  upg_scene
  touch "${H}/listhang"
  upg_env SWARM_UPGRADE_READ_MS=2000
}
