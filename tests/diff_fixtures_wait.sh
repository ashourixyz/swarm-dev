# shellcheck shell=bash
# diff_fixtures_wait.sh — tests/diff_run.sh's fixtures for `swarm.sh wait [--stall] [--idle] <agent>
# <ms>` on a builder (wait_command to wait_agent, settle and herdr_wait, bin/lib/lifecycle.sh and
# bin/lib/agents.sh), each the same command on both trees. herdr's own path for an agent with no Claude
# session, on its event stream, is tests/diff_fixtures_herdr_events.sh's; here herdr has no socket, so a
# wait polls herdr agent wait. A base and a head that port the wait must print the same lines, exit the
# same way, write the same events.tsv lines and .swarm/panes/ files and make the same herdr and gh calls.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings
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

# An idle builder whose story has no PR: nudged IDLE_NUDGES times, a slice apart, each a nudge event and
# a line on stderr, then idle, exit 0.
fx_wait_nudged() { wa_project idle '⏺ Done.'; echo 0 > "${H}/prs"; FX_CALLS=("herdr agent prompt w:7"); }

# A nudge herdr could not deliver: not counted or logged, and the wait returns idle at once.
fx_wait_nudge_unsent() {
  wa_project idle '⏺ Done.'; echo 0 > "${H}/prs"; : > "${H}/prompt-fail"
  FX_CALLS=("herdr agent prompt w:7")
}

# A busy builder whose turn stopped on an API error, which comes back after each resume: resumed
# API_RESUMES times (each a resume event and an api-error incident), then stuck: api error, exit 4.
fx_wait_api_stuck() {
  wa_project busy '⏺ API Error: 529 Overloaded'
  echo '⏺ API Error: 529 Overloaded' > "${H}/reply"
  FX_CALLS=("herdr agent prompt w:7")
}

# fx_wait_api_stuck with goal on, and s's older agents.tsv line a critic's: is_builder reads the newest,
# a builder's, so the API error is never resumed (the conductor reads the stop): stuck: api error, exit 4.
fx_wait_api_goal() {
  wa_project busy '⏺ API Error: 529 Overloaded'
  echo '⏺ API Error: 529 Overloaded' > "${H}/reply"
  echo "goal = 7" > "${P}/.claude/swarm/config"
  printf '2026-11-30\tcritic\ts\tclaude\topus\thigh\tsess-s\n2026-12-01\tcode\ts\tclaude\topus\thigh\tsess-s\n' > "${P}/.swarm/agents.tsv"
  FX_CALLS=("herdr agent read")
}

# A model error (a 400 naming the model, over 100 characters): never resumed, stuck: model error with
# the line cut at MODEL_ERROR_CHARS, exit 4, and a model-error incident.
fx_wait_model_error() {
  wa_project busy '⏺ API Error: 400 {"type":"error","error":{"type":"invalid_request_error","message":"The provided model identifier is invalid for this account and region: claude-opus-9"}}'
  FX_CALLS=("herdr agent read" "herdr agent list")
}

# An idle builder whose session log ends on an expired login: never nudged, auth with a line on stderr,
# exit 0, and a login incident.
fx_wait_auth() {
  wa_project idle '⏺ Login expired · Please run /login'
  echo 0 > "${H}/prs"
  printf '%s\n' '{"type":"assistant","timestamp":"2026-12-01T10:00:00.000Z","error":"authentication_failed","message":{"content":[{"type":"text","text":"Login expired · Please run /login"}]}}' \
    > "${ROOT}/projects/p/sess-s.jsonl"
  FX_CALLS=("herdr agent read")
}

# A busy builder on Claude Code's usage-limit dialog: wait sends option 2 once and logs a usage-limit
# event; the key clears the dialog and the session goes idle, so the wait ends idle, exit 0.
fx_wait_usage_dialog() {
  wa_project busy '⏺ Working on it.' '' "You've hit your usage limit · resets 3pm" '' \
    '❯ 1. Stop and wait for limit to reset' '  2. Wait here, then continue automatically'
  mkdir -p "${H}/keys"; echo '⏺ Working on it.' > "${H}/keys/screen"
  echo '[{"sessionId":"sess-s","status":"idle"}]' > "${H}/keys/claude.json"
  FX_CALLS=("herdr pane send-keys w:7 2")
}

# A builder busy to the timeout (1 s, inside one slice): busy, exit 1, and no incident, as working is no fault.
fx_wait_busy_timeout() {
  wa_project busy '⏺ Working on it.'
  FX_ENV+=(SWARM_STALL_POLL_MS=5000); wa_wait s 1000
  FX_CALLS=("herdr agent wait w:7")
}

# A builder with no Claude session (codex), which herdr reads blocked, to the timeout: herdr agent
# wait's timeout on stderr, exit 1, and a wait-timeout incident naming herdr:blocked, with activity=none.
fx_wait_blocked_timeout() {
  wa_project busy '⏺ Which file?'
  printf '2026-12-01\tcode\ts\tcodex\tdefault\thigh\t-\n' > "${P}/.swarm/agents.tsv"
  echo blocked > "${H}/status"
  FX_ENV+=(SWARM_STALL_POLL_MS=5000); wa_wait s 1000
  FX_CALLS=("herdr agent wait w:7" "herdr agent list")
}

# A busy builder whose screen has not changed for 46 minutes, past stall_minutes, running no test or
# background task: stuck: no output for 46m, exit 4.
fx_wait_quiet() {
  wa_project busy '⏺ Running the tests.'
  mkdir -p "${P}/.swarm/panes"
  printf '%s\t%s\t\n' "$(printf '%s' "$(cat "${H}/screen")" | cksum)" "$(($(date +%s) - 46 * 60))" > "${P}/.swarm/panes/s"
  FX_CALLS=("herdr pane process-info --pane w:7")
}

# `wait --idle` on a builder waiting on a prompt: the wait prints waiting and exits WAIT_NOT_IDLE.
fx_wait_idle_waiting() {
  wa_project idle '⏺ May I run it?'
  echo '[{"sessionId":"sess-s","status":"waiting","waitingFor":"permission"}]' > "${H}/claude.json"
  wa_wait --idle s 60000
  FX_CALLS=("herdr agent read")
}

# wa_stall — stall_scene's builder s, 46 minutes quiet, and `wait --stall s 60000` on it, its pane
# record's epoch made <epoch>. git reads no global or system config, so the signer probe says clear.
# With a lock dir given, a step-up of s holds it (the wrapper's pid) while the wait runs.
wa_stall() {
  stall_scene "${ROOT}/s" s 46
  : > "${ROOT}/gitconfig"
  FX_HERDR="${SCENE_BIN}/herdr" FX_CWD="${SCENE_PROJ}"
  FX_ENV=("${SCENE_ENV[@]}" "PATH=${SCENE_BIN}:${PATH}" "GIT_CONFIG_GLOBAL=${ROOT}/gitconfig" GIT_CONFIG_NOSYSTEM=1)
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  cat > "${ROOT}/wait.sh" <<'WAIT'
#!/usr/bin/env bash
[[ -z "$2" ]] || { mkdir -p "$2"; echo "$$" > "$2/pid"; }
rc=0; bash "$1" wait --stall s 60000 || rc=$?
[[ -z "$2" ]] || rm -rf "$2"
perl -pi -e 's/^([^\t]*)\t\d+\t/$1\t<epoch>\t/' .swarm/panes/s
exit "${rc}"
WAIT
  FX_CMD=(bash "${ROOT}/wait.sh" "${TREE}/bin/swarm.sh" "${1:-}")
  FX_CALLS=("herdr pane process-info --pane w:7")
}

# `wait --stall` on a builder stalled 46 minutes: the stalled: line with longest-running:, exit 3, and
# a stalled incident with slug=s bg=0 test=0 sign=0.
fx_wait_stall() { wa_stall; }

# The same with escalate_ladder set, while another step-up of s holds its lock: stepping up: and the
# longest-running: line, exit 0, with the stalled incident logged first.
fx_wait_stall_ladder() {
  wa_stall "${ROOT}/s/proj/.swarm/locks/step-up-s"
  mkdir -p "${SCENE_PROJ}/.claude/swarm"; echo "escalate_ladder = sonnet,opus" > "${SCENE_PROJ}/.claude/swarm/config"
}

# WA_BODY_STARTED: fx_wait_body's SWARM_WAIT_STARTED, a fixed epoch past any run (2100-01-01), so the
# pane record each wait writes holds it on both trees, and no pane reads as quiet.
WA_BODY_STARTED=4102444800

# WA_BODY_CMD: fx_wait_body's runs: $1 the PATH to put first, $2 how wait runs (bin, else through a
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

# The body, for tests/nopy_list.txt: an idle builder with its PR open (idle, exit 0), then the same
# builder busy to the timeout (busy, exit 1). On a tree with bin/ported/wait the tree's binary runs
# straight, as `wait s <ms>`, with the frame that tree's swarm.sh hands it (oc_frame,
# tests/diff_fixtures_outcomes_cmd.sh) and swarm.sh's gh shim first on its PATH, never through
# swarm.sh, whose own start runs awk; an older tree runs `swarm.sh wait`, the bash. So stdout, stderr,
# exit, the pane record and the herdr, claude and gh calls are compared. Its FX_EXPECT is the busy
# wait's line, which only a wait that ran to its timeout prints.
fx_wait_body() {
  local line
  wa_project idle '⏺ Done.'
  FX_EXPECT=busy
  FX_ENV+=(SWARM_STALL_POLL_MS=5000 "SWARM_WAIT_STARTED=${WA_BODY_STARTED}")
  FX_CALLS=("gh pr list" "herdr agent read" "herdr agent wait w:7")
  if ! tree_runs "${TREE}" wait; then
    FX_CMD=(bash -c "${WA_BODY_CMD}" _ "${ROOT}/norm" sh "${H}/claude.json" bash "${TREE}/bin/swarm.sh" wait)
    return 0
  fi
  oc_frame "${ROOT}/wa-frame.env" wait
  while IFS= read -r line; do FX_ENV+=("${line}"); done < "${ROOT}/wa-frame.env"
  rm -f "${ROOT}/wa-frame.env"
  FX_CMD=(bash -c "${WA_BODY_CMD}" _ "${TREE}/bin/gh-shim:${ROOT}/norm" bin "${H}/claude.json" "$(moved_bin)" wait)
}
