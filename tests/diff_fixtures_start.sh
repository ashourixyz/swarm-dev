# shellcheck shell=bash
# diff_fixtures_start.sh — the herdr and claude stubs a start runs on: board_pr_kinds_test.sh,
# record_lock_test.sh and pr_removes_story_test.sh source it.

# start_herdr_stub <stub> <dir> — write <stub>, a herdr that keeps its state in <dir> and appends each
# call, its arguments one a line and a blank line after, to <dir>/log. Panes are w:1, w:2, ... in the
# order they open, in workspace w (a tab create's --workspace, else w). What it does, by <dir>'s files
# (each count file is read and lowered by one on each call it covers, and absent means 0):
#   --version                 herdr 0.9.5
#   workspace list            <dir>/workspaces' "<id> <label...>" lines (none when it is absent)
#   workspace create          workspace L with tab L:t, its label added to <dir>/workspaces
#   tab create / pane split   a new pane, added to <dir>/panes as "<pane> <cwd> <workspace>"
#   tab rename / tab close    {"result":{}}
#   pane list                 <dir>/panes
#   pane rename               {"result":{}}
#   pane run                  refused (exit 1) while <dir>/run-fail counts; else the launch wrapper it
#                             runs (its last word) copied to <dir>/<its name>
#   pane wait-output          no match (exit 1, a timeout error) while <dir>/mark-fail counts
#   pane close                the pane gone from <dir>/panes and <dir>/agents
#   pane report-agent         refused (exit 1) while <dir>/report-fail counts; else {"result":{}}
#   agent start               refused while <dir>/start-fail has lines: the first line goes to stderr
#                             and is dropped; else "<name> <pane> idle" added to <dir>/agents
#   agent prompt              <dir>/prompt's reply, else working
#   agent get                 idle with no completion_seq
#   agent list                <dir>/agents' "<name> <pane> <status>" lines
#   agent rename              <pane>'s agent renamed in <dir>/agents
#   anything else             exit 1
start_herdr_stub() {
  { printf '#!/bin/sh\nH=%q\n' "$2"
    cat <<'STUB'
# The log, with a --seq value of 19 digits (the clock's nanoseconds) as <seq>.
{ prev=; for a in "$@"; do
    case "$prev:$a" in --seq:[0-9]*) [ ${#a} -ne 19 ] || a='<seq>' ;; esac
    printf '%s\n' "$a"; prev=$a
  done; echo; } >> "$H/log"
# take <file>: succeed, lowering its count, while <file> counts above 0.
take() { n=$(cat "$1" 2>/dev/null || echo 0); [ "$n" -gt 0 ] || return 1; echo $((n - 1)) > "$1"; }
# open <cwd> <workspace>: a new pane, its id printed.
open() { n=$(($(cat "$H/n" 2>/dev/null || echo 0) + 1)); echo "$n" > "$H/n"; echo "w:$n $1 $2" >> "$H/panes"; echo "w:$n"; }
# arg <name> <args...>: the value after --<name>.
arg() { want="--$1"; shift; while [ $# -gt 1 ]; do [ "$1" = "$want" ] && { echo "$2"; return; }; shift; done; }
# list <file>: <file>, or /dev/null when it is absent (an empty list).
list() { if [ -f "$1" ]; then echo "$1"; else echo /dev/null; fi; }
# drop <file> <pane>: <file>'s lines but those whose second word is <pane> (first for panes).
drop() { [ -f "$1" ] || return 0; awk -v p="$2" -v k="$3" '$k != p' "$1" > "$1.tmp"; mv "$1.tmp" "$1"; }
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "workspace list")
    awk 'BEGIN { printf "{\"result\":{\"workspaces\":[" } { l = $0; sub(/^[^ ]+ /, "", l)
      printf "%s{\"workspace_id\":\"%s\",\"label\":\"%s\"}", (NR > 1 ? "," : ""), $1, l } END { print "]}}" }' \
      < "$(list "$H/workspaces")" ;;
  "workspace create") echo "L $(arg label "$@")" >> "$H/workspaces"
    echo '{"result":{"workspace":{"workspace_id":"L"},"tab":{"tab_id":"L:t"}}}' ;;
  "tab create") ws=$(arg workspace "$@"); p=$(open "$(arg cwd "$@")" "${ws:-w}")
    echo "{\"result\":{\"root_pane\":{\"pane_id\":\"$p\"}}}" ;;
  "pane split") p=$(open "$(arg cwd "$@")" "${3%%:*}"); echo "{\"result\":{\"pane\":{\"pane_id\":\"$p\"}}}" ;;
  "pane list")
    awk 'BEGIN { printf "{\"result\":{\"panes\":[" } { printf "%s{\"pane_id\":\"%s\",\"cwd\":\"%s\",\"workspace_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2, $3 }
      END { print "]}}" }' < "$(list "$H/panes")" ;;
  "pane run") if take "$H/run-fail"; then echo '{"error":{"code":"pane_not_ready","message":"the pane is not ready"}}' >&2; exit 1; fi
    w="${4##* }"; cp "$w" "$H/${w##*/}" 2>/dev/null || true ;;
  "pane wait-output") if take "$H/mark-fail"; then echo '{"error":{"code":"timeout","message":"no match before the timeout"}}' >&2; exit 1; fi
    echo '{"result":{"matched":true}}' ;;
  "pane close") drop "$H/panes" "$3" 1; drop "$H/agents" "$3" 2; echo '{"result":{}}' ;;
  "agent start")
    if [ -s "$H/start-fail" ]; then head -1 "$H/start-fail" >&2; sed 1d "$H/start-fail" > "$H/sf.tmp"; mv "$H/sf.tmp" "$H/start-fail"; exit 1; fi
    echo "$3 $(arg pane "$@") idle" >> "$H/agents"; echo '{"result":{}}' ;;
  "agent prompt") cat "$H/prompt" 2>/dev/null || echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent get") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent list")
    awk 'BEGIN { printf "{\"result\":{\"agents\":[" } { printf "%s{\"name\":\"%s\",\"pane_id\":\"%s\",\"agent_status\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2, $3 }
      END { print "]}}" }' < "$(list "$H/agents")" ;;
  "agent rename") awk -v p="$3" -v n="$4" '$2 == p { $1 = n } { print }' "$H/agents" > "$H/agents.tmp"; mv "$H/agents.tmp" "$H/agents"
    echo '{"result":{}}' ;;
  "pane report-agent") if take "$H/report-fail"; then echo '{"error":{"code":"invalid_request","message":"no such pane"}}' >&2; exit 1; fi
    echo '{"result":{}}' ;;
  "tab rename"|"tab close"|"pane rename") echo '{"result":{}}' ;;
  *) exit 1 ;;
esac
STUB
  } > "$1"
  chmod +x "$1"
}

# start_claude_stub <bin> — write <bin>/claude: --version names 2.1.296, agents --json lists no session,
# and anything else exits 1.
start_claude_stub() {
  mkdir -p "$1"
  cat > "$1/claude" <<'STUB'
#!/bin/sh
case "$*" in
  --version) echo "2.1.296 (Claude Code)" ;;
  "agents --json") echo '[]' ;;
  *) exit 1 ;;
esac
STUB
  chmod +x "$1/claude"
}
