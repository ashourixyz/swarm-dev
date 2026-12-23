#!/usr/bin/env bash
# wait_bounds_test.sh — each herdr, gh and git call on wait's path stops at its bound (within):
# WAIT_HERDR_SECONDS (10) for a herdr read or send, and on top of a herdr agent wait's own --timeout;
# WAIT_GH_SECONDS (30) for a gh call; WAIT_GIT_SECONDS (10) for a git read. Each case runs a wait twice:
# once with one call failing, once with that call hanging (its stub sleeps 600 s). The hung run fires the
# call, prints and exits as the failing run did, and ends within the bound plus 5 s. The calls are
# `swarm.sh wait`'s pane read (pane_text, through usage_state), herdr agent wait (settle, and herdr_step
# for an agent herdr answers for), send-keys on a usage-limit dialog and the nudge's gh pr list
# (nudge_reason); `wait --stall`'s process-info (the stall reads' test run, then longest_child), and its
# PR's updatedAt and its worktree's git log and git status (the stall reads', cmd/swarm/stall_reads.go); and `wait --past`'s two
# git status reads (past_pushed). Every run has the test's own alarm (ALARM, 60 s), which KILLs its
# process group, so a call with no bound fails its case there and never hangs the test.
# git, gh and herdr are stubs on PATH; the git stub runs the real git for every call it is not told to
# fail or hang. claude is tests/claude_stub.sh, listing ${ROOT}/claude.json.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects" CLAUDE_STUB_AGENTS="${ROOT}/claude.json"
export SWARM_STALL_POLL_MS=1000
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main)
fails=0
ALARM=60       # seconds any one run may take before the test KILLs it
WAIT_MS=3000   # each wait's own timeout
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$2") <(echo "$3") || true; fails=$((fails + 1)); fi
}

# The stubs. Each logs its arguments to ${H}/calls-<program>. ${H}/act holds "<mode> <n> <program> <words>"
# lines: the <n>th call of <program> whose arguments hold <words> fails (mode fail) or sleeps 600 s first
# (mode hang), and logs a line to ${H}/fired.
H="${ROOT}/h"; BIN="${ROOT}/bin"; mkdir -p "${H}" "${BIN}"
REAL_GIT="$(command -v git)"
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${BIN}/claude"
# stub <program> — the act check, then the rest of the stub from stdin.
stub() {
  { printf '#!/bin/sh\nH="%s"; PROG=%s; REAL_GIT="%s"\n' "${H}" "$1" "${REAL_GIT}"
    cat <<'STUB'
echo "$*" >> "$H/calls-${PROG}"
i=0
if [ -f "$H/act" ]; then
  while read -r mode n prog words; do
    i=$((i + 1))
    [ "${prog}" = "${PROG}" ] || continue
    case " $* " in *" ${words} "*) ;; *) continue ;; esac
    c=$(($(cat "$H/count.$i" 2>/dev/null || echo 0) + 1)); echo "$c" > "$H/count.$i"
    [ "$c" = "$n" ] || continue
    echo "${mode} ${PROG} ${words}" >> "$H/fired"
    [ "${mode}" != hang ] || sleep 600
    exit 1
  done < "$H/act"
fi
STUB
    cat
  } > "${BIN}/$1"
  chmod +x "${BIN}/$1"
}
stub git <<'STUB'
exec "${REAL_GIT}" "$@"
STUB
# gh: pr list prints ${H}/prcount (the open or merged PRs the nudge counts), else 1; pr view prints the
# PR's head (${H}/head) for --past, else an old updatedAt.
stub gh <<'STUB'
case "$1 $2" in
  "pr list") cat "$H/prcount" 2>/dev/null || echo 1 ;;
  "pr view") case "$*" in *headRefOid*) cat "$H/head" ;; *) echo 2026-01-01T00:00:00Z ;; esac ;;
  *) exit 1 ;;
esac
STUB
# herdr: b1 and h1 working in this project's panes; agent wait answers done at once; agent read prints
# ${H}/screen; every other call (send-keys, prompt, process-info) answers nothing and succeeds.
stub herdr <<'STUB'
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"b1","agent_status":"working","pane_id":"w:1"},{"name":"h1","agent_status":"working","pane_id":"w:2"}]}}' ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"done"}}}' ;;
  "agent read") cat "$H/screen" 2>/dev/null; true ;;
esac
STUB

# A repo svc with a bare origin, its one commit two hours old, and b1's story worktree at that commit.
# b1 is a Claude builder of a ready code story with a PR; h1 has no recorded session, so herdr answers for it.
OLD_AT=$(($(date +%s) - 7200))
"${GIT[@]}" init -q --bare "${ROOT}/svc.git"
"${GIT[@]}" clone -q "${ROOT}/svc.git" "${ROOT}/svc" 2>/dev/null
GIT_COMMITTER_DATE="@${OLD_AT}" GIT_AUTHOR_DATE="@${OLD_AT}" "${GIT[@]}" -C "${ROOT}/svc" commit -q --allow-empty -m init
"${GIT[@]}" -C "${ROOT}/svc" push -q origin main
OLD="$("${REAL_GIT}" -C "${ROOT}/svc" rev-parse HEAD)"
"${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b story/b1 "${ROOT}/svc-wt/b1" origin/main
p="${ROOT}/proj"
mkdir -p "${p}/.claude/swarm" "${p}/docs/stories" "${p}/.swarm/state"; : > "${p}/.claude/swarm/config"
printf '%s\n' --- "status: ready" "kind: code" "repo: svc" "prs: [https://github.com/o/svc/pull/1]" --- "" "# b1" > "${p}/docs/stories/b1.md"
printf 'w:1 b1\nw:2 h1\n' > "${p}/.swarm/state/wait-bounds"   # this project's panes
printf '2026-11-01\tcode\tb1\tclaude\topus\thigh\tsess-b1\n2026-11-01\tcode\th1\tclaude\topus\thigh\t-\n' > "${p}/.swarm/agents.tsv"

# session <state> — b1's session as Claude Code lists it. screen <lines>... — b1's pane.
session() { printf '[{"sessionId":"sess-b1","status":"%s"}]\n' "$1" > "${ROOT}/claude.json"; }
screen() { printf '%s\n' "$@" > "${H}/screen"; }
# The resets, run before each run of a case: the pane, the session, the PR count, the worktree, and no
# record of an earlier run (pane checks, events).
base() { rm -rf "${p}/.swarm/panes"; : > "${p}/.swarm/events.tsv"; echo 1 > "${H}/prcount"; screen '⏺ Working on the story.'; }
idle() { base; session idle; }
busy() { base; session busy; }
dialog() { idle; screen '⏺ Working on it.' '' "You've hit your usage limit · resets 3pm" '' '❯ 1. Stop and wait for limit to reset' '  2. Wait here, then continue automatically'; }
no_pr() { idle; echo 0 > "${H}/prcount"; }
# pushed — b1's worktree one commit past OLD and clean, and the PR's head names that commit: the same
# commit each time, its dates fixed.
pushed() {
  busy
  "${REAL_GIT}" -C "${ROOT}/svc-wt/b1" reset -q --hard "${OLD}"
  GIT_COMMITTER_DATE="@${OLD_AT}" GIT_AUTHOR_DATE="@${OLD_AT}" "${GIT[@]}" -C "${ROOT}/svc-wt/b1" commit -q --allow-empty -m fix
  "${REAL_GIT}" -C "${ROOT}/svc-wt/b1" rev-parse HEAD > "${H}/head"
}
pushed; PUSHED="$(cat "${H}/head")"

# act <mode> <spec> — set the stubs to <mode> the calls <spec> names, one "<n> <program> <words>" a line.
act() { local l; rm -f "${H}/fired" "${H}"/count.* "${H}"/calls-*; while IFS= read -r l; do echo "$1 ${l}"; done <<< "$2" > "${H}/act"; }
# sw <args>... — swarm.sh wait <args> from the project, in a process group of its own that is KILLed
# after ALARM seconds, or at once when the test gets a HUP, INT or TERM (stop_test_group reaches only the
# test's own group); its output (both streams, a stall's minutes masked) in ${ROOT}/out, its exit in rc
# and its seconds in took.
sw() {
  local t0="${SECONDS}"; rc=0
  # shellcheck disable=SC2016 # a perl program: its $t, $c and $? are perl's
  (cd "${p}" && env -u SWARM_PROJECT -u SWARM_AGENT -u HERDR_PANE_ID HERDR_ENV=1 PATH="${BIN}:${PATH}" \
    perl -e 'my $t = shift; defined(my $c = fork) or exit 127;
      if (!$c) { setpgrp; exec @ARGV or exit 127 }
      setpgrp $c, $c; $SIG{ALRM} = sub { kill "KILL", -$c, $c; exit 142 };
      my %n = (HUP => 1, INT => 2, TERM => 15);
      for my $s (keys %n) { $SIG{$s} = sub { kill "KILL", -$c, $c; waitpid $c, 0; exit 128 + $n{$s} } }
      alarm $t; waitpid $c, 0; exit($? & 127 ? 128 + ($? & 127) : $? >> 8)' -- "${ALARM}" bash "${SWARM}" wait "$@" \
    < /dev/null > "${ROOT}/raw" 2>&1) || rc=$?
  took=$((SECONDS - t0))
  sed -E 's/working [0-9]+ min/working <n> min/' "${ROOT}/raw" > "${ROOT}/out"
}
# both <name> <reset> <bound> <spec> <ends> <wait args>... — <reset>, then the wait with <spec>'s one
# call failing: it exits and its last line starts as <ends> says ("<exit> <line>"). <reset> again, then
# with that call hanging. The hung run fires the call, prints and exits as the failing run did, and ends
# within <bound> plus 5 seconds.
both() {
  local name="$1" reset="$2" limit=$(($3 + 5)) spec="$4" ends="$5" want; shift 5
  "${reset}"; act fail "${spec}"; sw "$@"
  want="${rc}|$(grep -c . "${H}/fired" 2>/dev/null || echo 0)|$(cat "${ROOT}/out")"
  check "${name}: the call fails in the failing run" "fail" "$(cut -d' ' -f1 "${H}/fired" 2>/dev/null)"
  check "${name}: the failing run ends on ${ends}" yes \
    "$(if [[ "${rc} $(tail -n 1 "${ROOT}/out")" == "${ends}"* ]]; then echo yes; else echo "no: ${want}"; fi)"
  "${reset}"; act hang "${spec}"; sw "$@"
  check "${name}: the hung run prints and exits as the failing run" "${want}" \
    "${rc}|$(grep -c . "${H}/fired" 2>/dev/null || echo 0)|$(cat "${ROOT}/out")"
  check "${name}: the hung run ends within ${limit} s" yes "$(if ((took <= limit)); then echo yes; else echo "no, ${took} s"; fi)"
  rm -f "${H}/act" "${H}/fired" "${H}"/count.*
}

STALL=(--stall b1 "${WAIT_MS}")
STALLED="3 stalled: working <n> min with no commit, edit, own work in the session log or PR update"
export SWARM_WAIT_STARTED="${OLD_AT}"   # a wait --stall began two hours ago: b1 has stalled

# --- wait b1: an idle builder (usage_state's pane read, then the nudge's gh), one on a usage-limit dialog
# (send-keys), and a busy one (settle's herdr agent wait); wait h1, an agent herdr answers for (herdr_step's).
both "wait: pane_text's herdr agent read" idle 10 "1 herdr agent read" "0 idle" b1 "${WAIT_MS}"
both "wait: nudge_reason's gh pr list" no_pr 30 "1 gh pr list" "0 idle" b1 "${WAIT_MS}"
both "wait: the usage-limit dialog's herdr pane send-keys" dialog 10 "1 herdr pane send-keys" "1 usage-limit" b1 "${WAIT_MS}"
both "wait: settle's herdr agent wait" busy 11 "1 herdr agent wait" "1 busy" b1 "${WAIT_MS}"
both "wait: herdr_step's herdr agent wait" busy 11 "1 herdr agent wait" "0 done" h1 "${WAIT_MS}"

# --- wait --stall b1: busy and stalled since the wait began two hours ago.
both "wait --stall: the work time's git log" busy 10 "1 git log -1 --format=%ct" "${STALLED}" "${STALL[@]}"
both "wait --stall: the work time's git status" busy 10 "1 git status --porcelain -z" "${STALLED}" "${STALL[@]}"
both "wait --stall: the test run's herdr pane process-info" busy 10 "1 herdr pane process-info" "${STALLED}" "${STALL[@]}"
both "wait --stall: the PR update's gh pr view (updatedAt)" busy 30 "1 gh pr view" "${STALLED}" "${STALL[@]}"
both "wait --stall: longest_child's herdr pane process-info" busy 10 "2 herdr pane process-info" "${STALLED}; longest-running: none named" "${STALL[@]}"

# --- wait --past <OLD> b1: the builder pushed past OLD, so the wait ends on pushed <sha>.
both "wait --past: past_pushed's first git status" pushed 10 "1 git status --porcelain" "0 pushed ${PUSHED}" --past "${OLD}" b1 "${WAIT_MS}"
both "wait --past: past_pushed's second git status" pushed 10 "2 git status --porcelain" "0 pushed ${PUSHED}" --past "${OLD}" b1 "${WAIT_MS}"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
