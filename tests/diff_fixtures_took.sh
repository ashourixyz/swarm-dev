# shellcheck shell=bash
# diff_fixtures_took.sh — tests/diff_run.sh's fixtures for session_mark and session_took
# (bin/lib/agents.sh): how deliver_prompt reads an agent's Claude session for a sign it took a prompt
# herdr sent without showing the turn start. Each runs `swarm.sh tell took-a nudge <file>` on one idle
# agent with a recorded Claude session, a herdr stub and a claude stub. herdr lists the agent idle,
# reads it idle with no turn finished (no completion_seq) every time, and answers each prompt with a
# timeout, so the tell reaches prompt_settle, where session_took alone decides: taken (told took-a),
# or not (the warning that herdr did not show the turn start, or the brief sent again). The claude stub
# lists the session as TOOK_BEFORE until herdr has had a prompt, then as TOOK_AFTER. The two trees
# differ in what reads the session: a base whose session_mark and session_took run inline Python, and
# a head that runs the binary's _session-mark and _session-took entries.
# The _body fixtures run `swarm.sh <entry>` alone for tests/nopy_list.txt, and run nothing on a tree
# with no marker for it.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# TOOK_SESSION: the session agents.tsv records for took-a.
TOOK_SESSION=aaaaaaaa-1111-2222-3333-444444444444
# TOOK_LINE: the tell file's first line, the one session_took looks for in the log.
TOOK_LINE='Rerun the flaky test'
# TOOK_IDLE and TOOK_BUSY: claude agents --json listing the session idle or busy.
TOOK_IDLE="[{\"sessionId\":\"${TOOK_SESSION}\",\"status\":\"idle\"}]"
TOOK_BUSY="[{\"sessionId\":\"${TOOK_SESSION}\",\"status\":\"busy\"}]"

# took_entry <content> — a log line: a user entry whose message content is <content>, a JSON value.
took_entry() { printf '{"type":"user","message":{"content":%s}}\n' "$1"; }

# took_project <before> <after> [<baseline>] — the project: took-a in pane w:p1 with session
# TOOK_SESSION, its log empty, the tell file, the herdr and claude stubs, and the command. The claude
# stub lists <before> until herdr has had a prompt and <after> from then on, except that the second
# listing, deliver_baseline's read after tell's own, is <baseline> when given. A fixture writes
# the log's first lines to ${LOG} and the lines a prompt adds to ${ROOT}/on-prompt.
took_project() {
  P="${ROOT}/proj"
  diff_empty_project
  mkdir -p "${P}/.swarm/state" "${ROOT}/claude-config/projects/proj" "${ROOT}/bin"
  printf 'w:p1 took-a\n' > "${P}/.swarm/state/tab"
  printf '2026-12-07\tcode\ttook-a\tclaude\topus\thigh\t%s\n' "${TOOK_SESSION}" > "${P}/.swarm/agents.tsv"
  LOG="${ROOT}/claude-config/projects/proj/${TOOK_SESSION}.jsonl"
  : > "${LOG}"
  : > "${ROOT}/on-prompt"
  printf '%s\n\nThe second run failed.\n' "${TOOK_LINE}" > "${ROOT}/tell.md"
  { printf '#!/bin/sh\nLOG=%q; ADD=%q; MARK=%q\n' "${LOG}" "${ROOT}/on-prompt" "${ROOT}/prompted"
    cat <<'STUB'
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"took-a","pane_id":"w:p1","agent_status":"idle"}]}}' ;;
  "agent get") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent prompt") : > "${MARK}"; [ ! -s "${ADD}" ] || cat "${ADD}" >> "${LOG}"; echo '{"error":{"code":"timeout"}}' >&2; exit 1 ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  { printf '#!/bin/sh\nMARK=%q; N=%q; BEFORE=%q; AFTER=%q; BASE=%q\n' "${ROOT}/prompted" "${ROOT}/listings" "$1" "$2" "${3:-$1}"
    cat <<'STUB'
echo x >> "${N}"
w="${BEFORE}"
if [ -e "${MARK}" ]; then w="${AFTER}"; elif [ "$(wc -l < "${N}")" -eq 2 ]; then w="${BASE}"; fi
printf '%s\n' "${w}"
STUB
  } > "${ROOT}/bin/claude"
  chmod +x "${ROOT}/herdr-stub" "${ROOT}/bin/claude"
  FX_HERDR="${ROOT}/herdr-stub"
  # One settle read a try (SETTLE_READS), so a tell that is never taken ends after its few tries.
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" HERDR_ENV=1 SWARM_PROMPT_TIMEOUT_MS=5000 SWARM_SLEEP_SCALE=0.01)
  # The tell's .sent file holds the time it was sent, in nanoseconds: took.sh writes it as <ns>.
  cat > "${ROOT}/took.sh" <<'TOOK'
#!/usr/bin/env bash
rc=0
bash "$1" tell took-a nudge "$2" || rc=$?
for f in .swarm/tells/*.sent; do [[ ! -f "${f}" ]] || echo '<ns>' > "${f}"; done
exit "${rc}"
TOOK
  FX_CMD=(bash "${ROOT}/took.sh" "${TREE}/bin/swarm.sh" "${ROOT}/tell.md")
  FX_CALLS=("herdr agent list" "herdr agent prompt w:p1")
}

# Claude Code lists the session busy once the prompt is sent, with nothing in its log: taken.
fx_session_took_busy() { took_project "${TOOK_IDLE}" "${TOOK_BUSY}"; }

# Listed idle throughout, and the prompt lands in the log past the mark: taken.
fx_session_took_log() {
  took_project "${TOOK_IDLE}" "${TOOK_IDLE}"
  took_entry '"an older prompt"' > "${LOG}"
  took_entry "\"From the conductor:\\n\\n${TOOK_LINE}\\n\\nThe second run failed.\"" > "${ROOT}/on-prompt"
}

# The prompt is in the log only before the mark (an earlier tell of the same text): not taken, so the
# brief goes again.
fx_session_took_before_mark() {
  took_project "${TOOK_IDLE}" "${TOOK_IDLE}"
  took_entry "\"From the conductor:\\n\\n${TOOK_LINE}\"" > "${LOG}"
}

# Past the mark, the line is only in a tool result: not taken.
fx_session_took_tool_result() {
  took_project "${TOOK_IDLE}" "${TOOK_IDLE}"
  took_entry "[{\"type\":\"tool_result\",\"tool_use_id\":\"t1\",\"content\":\"${TOOK_LINE}\"}]" > "${ROOT}/on-prompt"
}

# Past the mark, the line is only in an automated prompt Claude Code wrote itself: not taken.
fx_session_took_automated() {
  took_project "${TOOK_IDLE}" "${TOOK_IDLE}"
  took_entry "\"<task-notification>${TOOK_LINE}</task-notification>\"" > "${ROOT}/on-prompt"
}

# Past the mark, the line is only in a Task subagent's prompt (isSidechain): not taken.
fx_session_took_sidechain() {
  took_project "${TOOK_IDLE}" "${TOOK_IDLE}"
  printf '{"type":"user","isSidechain":true,"message":{"content":"%s"}}\n' "${TOOK_LINE}" > "${ROOT}/on-prompt"
}

# Claude Code lists the session busy just before the prompt, so only the log may say (logonly); it
# then lists it busy still, which logonly does not read, and the log has nothing: not taken, and the
# brief is not sent again.
fx_session_took_logonly() { took_project "${TOOK_IDLE}" "${TOOK_BUSY}" "${TOOK_BUSY}"; }

# The session has no log at all: its mark is 0, and only the listing can say; listed idle, not taken.
fx_session_took_no_log() {
  took_project "${TOOK_IDLE}" "${TOOK_IDLE}"
  rm -f "${LOG}"
}

# took_body <entry> <args...> — run `swarm.sh <entry> <args>` on took_project's project, its stdout,
# stderr and exit status dropped, as tests/nopy_list.txt's lines want: so the two trees match, and a
# tree with no marker for <entry> runs nothing. swarm.sh's dispatch runs the entry through the
# binary, so the stubs reach every program the frame and the entry start.
took_body() {
  local entry="$1"
  shift
  took_project "${TOOK_IDLE}" "${TOOK_IDLE}"
  took_entry "\"${TOOK_LINE}\"" > "${LOG}"
  FX_CALLS=()
  printf '%s\n' "${TOOK_IDLE}" > "${ROOT}/listing"
  FX_STDIN="${ROOT}/listing"
  if ! tree_runs "${TREE}" "${entry}"; then FX_CMD=(true); return; fi
  # Built here, where the real programs are, so the command's own run finds it built.
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  # shellcheck disable=SC2016 # the inner sh expands "$@"
  FX_CMD=(sh -c '"$@" > /dev/null 2>&1; exit 0' _ bash "${TREE}/bin/swarm.sh" "${entry}" "$@")
}

# _session-took on an idle listing and a log holding the prompt past mark 0.
fx_session_took_body() {
  took_body _session-took "${ROOT}/proj/.swarm/agents.tsv" took-a "${ROOT}/claude-config/projects" 0 "${TOOK_LINE}" ""
}

# _session-mark on a session with a log.
fx_session_mark_body() {
  took_body _session-mark "${ROOT}/proj/.swarm/agents.tsv" took-a "${ROOT}/claude-config/projects"
}
