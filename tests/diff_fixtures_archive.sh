# shellcheck shell=bash
# diff_fixtures_archive.sh — tests/diff_run.sh's fixtures for swarm.sh _archive <name>: close's gzip copy
# of an agent's session log, under .swarm/sessions/, found by its newest agents.tsv line's session under
# ${ROOT}/claude-config/projects (the CLAUDE_CONFIG_DIR diff_run.sh sets) or CLAUDE_PROJECTS_DIR. Each
# runs on diff_fixtures_cmds.sh's empty project and makes no gh or herdr call, so FX_CALLS names none.
# The log's mtime is fixed, since gzip keeps it in the copy's header, so the two trees' copies compare.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# ARCHIVE_MTIME: the log's fixed mtime, as touch -t takes it.
ARCHIVE_MTIME=202601020304.05

# archive_project <name> <session> — the empty project, an agents.tsv line for agent <name> with
# session <session>, and the command the tree's swarm.sh _archive <name>.
archive_project() {
  diff_empty_project
  printf '2026-09-29\tcode\t%s\tclaude\topus\thigh\t%s\n' "$1" "$2" > "${ROOT}/proj/.swarm/agents.tsv"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" _archive "$1")
}

# archive_log <projects> <session> — a one-line session log <projects>/p/<session>.jsonl, its mtime fixed.
archive_log() {
  mkdir -p "$1/p"
  echo '{"message":{"id":"m1","model":"claude-opus-5-5","usage":{"input_tokens":1}}}' > "$1/p/$2.jsonl"
  touch -t "${ARCHIVE_MTIME}" "$1/p/$2.jsonl"
}

# A session under the projects folder: copied.
fx_archive_session() { archive_project story-a s1; archive_log "${ROOT}/claude-config/projects" s1; }
# A session whose copy is already in the archive, and whose log is gone: nothing copied.
fx_archive_only_archived() {
  archive_project story-a s1
  mkdir -p "${ROOT}/proj/.swarm/sessions"
  printf 'old copy\n' > "${ROOT}/proj/.swarm/sessions/2026-09-29-story-a-s1.jsonl.gz"
}
# A projects folder named with [ and *, read as a path, not a pattern: copied.
fx_archive_odd_projects() {
  archive_project story-a s1
  archive_log "${ROOT}/pro[j]*s" s1
  # A folder the name would match as a pattern, holding another log of the session.
  archive_log "${ROOT}/projs" s1
  echo other >> "${ROOT}/projs/p/s1.jsonl"
  FX_ENV=("CLAUDE_PROJECTS_DIR=${ROOT}/pro[j]*s")
}
# An agent with no session (codex): nothing copied.
fx_archive_no_session() { archive_project story-a -; archive_log "${ROOT}/claude-config/projects" -; }
