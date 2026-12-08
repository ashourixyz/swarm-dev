# shellcheck shell=bash
# diff_fixtures_mtime.sh — tests/diff_run.sh's fixtures for swarm.sh _mtime <name>, the test hook that
# runs session_mtime (bin/lib/agents.sh): the epoch of an agent's newest own work across its session log
# and its Task subagents' logs (<session>/subagents/*.jsonl), found by its newest agents.tsv line's
# session under ${ROOT}/claude-config/projects (the CLAUDE_CONFIG_DIR diff_run.sh sets) or
# CLAUDE_PROJECTS_DIR, or an empty line. A base tree runs bin/lib/session_mtime.py, a head tree the
# binary's _session-mtime entry. Each runs on diff_fixtures_cmds.sh's empty project and makes no gh or
# herdr call, so FX_CALLS names none. Every entry has a timestamp, so no answer reads a file's mtime.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# MTIME_WORK: an assistant message, the agent's own work, with its time to fill in.
MTIME_WORK='{"type":"assistant","timestamp":"%s","message":{"model":"claude-opus-5-5","content":[]}}'
# MTIME_COMPACT: an entry marked as a compaction summary, which a session writes while idle and is no
# own work. It is an assistant message, which would count but for the mark, so the mark alone decides.
MTIME_COMPACT='{"type":"assistant","isCompactSummary":true,"timestamp":"%s","message":{"model":"claude-opus-5-5","content":[]}}'

# mtime_project <name> <session> — the empty project, an agents.tsv line for agent <name> with session
# <session>, and the command: the tree's swarm.sh _mtime <name>.
mtime_project() {
  diff_empty_project
  printf '2026-12-01\tcode\t%s\tclaude\topus\thigh\t%s\n' "$1" "$2" > "${ROOT}/proj/.swarm/agents.tsv"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" _mtime "$1")
}

# mtime_log <file> <format> <time> — add one entry, <format> filled with <time>, to the log <file>.
mtime_log() {
  mkdir -p "${1%/*}"
  # shellcheck disable=SC2059 # <format> is one of the MTIME_ entries
  printf "$2\n" "$3" >> "$1"
}

# A log with own work: its time.
fx_mtime() {
  mtime_project story-a s1
  mtime_log "${ROOT}/claude-config/projects/p/s1.jsonl" "${MTIME_WORK}" 2026-12-01T10:00:00Z
}
# A log whose newest entry is a compaction: the own work before it.
fx_mtime_compaction() {
  mtime_project story-a s1
  mtime_log "${ROOT}/claude-config/projects/p/s1.jsonl" "${MTIME_WORK}" 2026-12-01T10:00:00Z
  mtime_log "${ROOT}/claude-config/projects/p/s1.jsonl" "${MTIME_COMPACT}" 2026-12-01T11:00:00Z
}
# A subagents log newer than the main one: its time. An older one beside it changes nothing.
fx_mtime_subagents() {
  mtime_project story-a s1
  mtime_log "${ROOT}/claude-config/projects/p/s1.jsonl" "${MTIME_WORK}" 2026-12-01T10:00:00Z
  mtime_log "${ROOT}/claude-config/projects/p/s1/subagents/a1.jsonl" "${MTIME_WORK}" 2026-12-01T12:00:00Z
  mtime_log "${ROOT}/claude-config/projects/p/s1/subagents/a2.jsonl" "${MTIME_WORK}" 2026-12-01T09:00:00Z
}
# An agent with no session (codex): an empty line.
fx_mtime_no_session() {
  mtime_project story-a -
  mtime_log "${ROOT}/claude-config/projects/p/-.jsonl" "${MTIME_WORK}" 2026-12-01T10:00:00Z
}
# A projects folder named with [ and *, read as a path, not a pattern, its subagents folder too: the
# subagents log's time. A folder the name would match as a pattern holds a newer log of the session.
fx_mtime_odd_projects() {
  mtime_project story-a s1
  mtime_log "${ROOT}/pro[j]*s/p/s1.jsonl" "${MTIME_WORK}" 2026-12-01T10:00:00Z
  mtime_log "${ROOT}/pro[j]*s/p/s1/subagents/a1.jsonl" "${MTIME_WORK}" 2026-12-01T11:00:00Z
  mtime_log "${ROOT}/projs/p/s1.jsonl" "${MTIME_WORK}" 2026-12-02T10:00:00Z
  mtime_log "${ROOT}/projs/p/s1/subagents/a1.jsonl" "${MTIME_WORK}" 2026-12-02T11:00:00Z
  FX_ENV=("CLAUDE_PROJECTS_DIR=${ROOT}/pro[j]*s")
}
