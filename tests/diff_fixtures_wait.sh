# shellcheck shell=bash
# diff_fixtures_wait.sh — tests/speed_run.sh's fixtures for `swarm.sh wait [--stall] [--idle] <agent>
# <ms>` on a builder (wait_command to wait_agent, settle and herdr_wait, bin/lib/lifecycle.sh and
# bin/lib/agents.sh), each the same command on both trees. herdr's own path for an agent with no Claude
# session, on its event stream, is tests/diff_fixtures_herdr_events.sh's; here herdr has no socket, so a
# wait polls herdr agent wait. A base and a head that port the wait must print the same lines, exit the
# same way, write the same events.tsv lines and .swarm/panes/ files and make the same herdr and gh calls.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings
# shellcheck source=tests/diff_fixtures_stall_scene.sh
source "$(dirname "${BASH_SOURCE[0]}")/diff_fixtures_stall_scene.sh"

# wa_project <session> <screen line>... — the project ROOT/proj (P), a git repo with origin
# github.com/o/r and goal off, whose ready code story s is built by the Claude builder s (session sess-s)
# in pane w:7. Stubs keep their state in ROOT/h (H): Claude Code lists sess-s as <session> (H/claude.json),
# herdr shows s in w:7 as H/status (idle, so a stop on the screen ends its turn), its screen is the
# lines given (H/screen), and gh lists H/prs open PRs for story/s (1). herdr's calls:
#   agent wait          a timeout error, after the wrapper's herdr has slept out its --timeout
#   agent prompt        refused while H/prompt-fail exists; else `> <prompt>` and H/reply's lines
#                       (when there) added to the screen
#   pane send-keys      H/keys/'s files copied over H's (the screen and listing after the key)
# The command, from P, is ROOT/run.sh: `swarm.sh wait` with wa_wait's words, its herdr --timeout
# values made <ms> and the epoch in .swarm/panes/s <epoch>, polling every 200 ms.
wa_project() {
  P="${ROOT}/proj" H="${ROOT}/h"
  mkdir -p "${P}/.claude/swarm" "${P}/.swarm/state" "${P}/docs/stories" "${H}" "${ROOT}/bin" "${ROOT}/norm" "${ROOT}/projects/p"
  git -C "${P}" init -q
  git -C "${P}" remote add origin https://github.com/o/r
  echo "goal = off" > "${P}/.claude/swarm/config"
  : > "${P}/docs/stories/README.md"
  printf -- '---\nstatus: ready\nkind: code\n---\n\n# s\n' > "${P}/docs/stories/s.md"
  printf '2026-12-01\tcode\ts\tclaude\topus\thigh\tsess-s\n' > "${P}/.swarm/agents.tsv"
  echo "w:7 s" > "${P}/.swarm/state/s"
  printf '[{"sessionId":"sess-s","status":"%s"}]\n' "$1" > "${H}/claude.json"
  shift; printf '%s\n' "$@" > "${H}/screen"
  echo idle > "${H}/status"; echo 1 > "${H}/prs"
  # shellcheck disable=SC2016 # the stubs expand them when they run, not this shell
  printf '#!/bin/sh\n[ "$*" = "agents --json" ] || exit 1\ncat %q\n' "${H}/claude.json" > "${ROOT}/bin/claude"
  # shellcheck disable=SC2016
  printf '#!/bin/sh\ncase "$1 $2" in "pr list") cat %q ;; *) exit 1 ;; esac\n' "${H}/prs" > "${ROOT}/gh-stub"
  { printf '#!/bin/sh\nH=%q\n' "${H}"
    cat <<'STUB'
case "$1 $2" in
  "agent list") printf '{"result":{"agents":[{"name":"s","agent_status":"%s","pane_id":"w:7"}]}}\n' "$(cat "$H/status")" ;;
  "agent read") cat "$H/screen" ;;
  "agent wait") echo '{"error":{"code":"timeout","message":"no change before the timeout"}}' >&2; exit 1 ;;
  "agent prompt") [ ! -f "$H/prompt-fail" ] || exit 1
    echo "> $4" >> "$H/screen"; [ ! -f "$H/reply" ] || cat "$H/reply" >> "$H/screen"
    echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "pane send-keys") [ ! -d "$H/keys" ] || cp "$H"/keys/* "$H"/; echo '{"result":{}}' ;;
  "pane process-info") ;;
  *) exit 1 ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  # herdr agent wait's --timeout, what is left of a slice and so no two runs alike, becomes <ms>, slept
  # out first as herdr does when nothing changes; then the diff run's herdr shim (HERDR_BIN_PATH).
  cat > "${ROOT}/norm/herdr" <<'EOF'
#!/usr/bin/env bash
args=(); next=""
for a in "$@"; do
  if [[ -n "${next}" && "$1 $2" == "agent wait" && "${a}" =~ ^[0-9]+$ ]]; then
    sleep "$((a / 1000)).$(printf '%03d' $((a % 1000)))"; args+=("<ms>")
  else args+=("${a}"); fi
  next=""; [[ "${a}" != --timeout ]] || next=1
done
exec "${HERDR_BIN_PATH:?the diff run names its herdr shim}" "${args[@]}"
EOF
  cat > "${ROOT}/run.sh" <<'EOF'
#!/usr/bin/env bash
rc=0; PATH="$1:${PATH}" bash "$2" wait "${@:3}" || rc=$?
[[ ! -f .swarm/panes/s ]] || perl -pi -e 's/^([^\t]*)\t\d+\t/$1\t<epoch>\t/' .swarm/panes/s
exit "${rc}"
EOF
  chmod +x "${ROOT}/bin/claude" "${ROOT}/gh-stub" "${ROOT}/herdr-stub" "${ROOT}/norm/herdr" "${ROOT}/run.sh"
  # The tree's binary is built here, where a git checkout builds it, so the command does not spend its
  # time, or a line on stderr, on the build.
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  FX_CWD="${P}" FX_GH="${ROOT}/gh-stub" FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:lead "CLAUDE_PROJECTS_DIR=${ROOT}/projects"
    SWARM_STALL_POLL_MS=200)
  wa_wait s 60000
}

# wa_wait <word>... — the command: `swarm.sh wait <word>...`.
wa_wait() { FX_CMD=(bash "${ROOT}/run.sh" "${ROOT}/norm" "${TREE}/bin/swarm.sh" "$@"); }

# A builder that settles idle with its PR open: no nudge, idle, exit 0.
fx_wait_idle() { wa_project idle '⏺ Done.'; FX_CALLS=("gh pr list" "herdr agent read"); }

# WA_BODY_STARTED: the body's SWARM_WAIT_STARTED, a fixed epoch past any run (2100-01-01), so the
# pane record each wait writes holds it on both trees, and no pane reads as quiet.
WA_BODY_STARTED=4102444800

# WA_BODY_CMD: the body's runs: $1 the PATH to put first, $2 how wait runs (bin, else through a
# swarm.sh), $3 the claude stub's listing, then the words that run wait. fx_wait_idle's builder is waited
# on for 60 s, then, its session made busy in $3, for 1 s, inside one 5 s slice. Each run's stdout and
# exit=, builtins only between the runs. It exits 0.
# shellcheck disable=SC2016 # the inner bash expands its own variables
WA_BODY_CMD='PATH="$1:${PATH}"; how="$2"; list="$3"; shift 3; cmd=("$@")
w() { if [ "${how}" = bin ]; then (exec -a swarm.sh "${cmd[@]}" "$@"); else "${cmd[@]}" "$@"; fi; echo "exit=$?"; }
w s 60000
echo "[{\"sessionId\":\"sess-s\",\"status\":\"busy\"}]" > "${list}"
w s 1000
exit 0'
