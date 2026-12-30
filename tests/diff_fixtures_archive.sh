# shellcheck shell=bash
# diff_fixtures_archive.sh — tests/speed_run.sh's fixtures for swarm.sh _archive <name>: close's gzip copy
# of an agent's session log, under .swarm/sessions/, found by its newest agents.tsv line's session under
# ${ROOT}/claude-config/projects (the CLAUDE_CONFIG_DIR speed_run.sh sets) or CLAUDE_PROJECTS_DIR. Each
# runs on diff_fixtures_cmds.sh's empty project and makes no gh or herdr call, so FX_CALLS names none.
# The command compares each copy it wrote by its file name, its mode and its content decompressed, never
# its gzip bytes: Go's compress/gzip writes other bytes than gzip for the same content, and gzip keeps
# the log's name and mtime in its header. The log's mtime is still fixed, so a run is the same each time.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# ARCHIVE_MTIME: the log's fixed mtime, as touch -t takes it.
ARCHIVE_MTIME=202601020304.05

# ARCHIVE_COPIES: the bash, run in the project once the command has exited, that writes each copy
# under .swarm/sessions/ that gzip reads as its mode (as ls -l prints it) and then its content
# decompressed, and leaves any other file there as it was. So a copy compares by its name, mode and
# content, and not by the bytes of its gzip header. It runs gzip by the path the build finds, so
# tests/nopy_test.sh's stub on PATH sees only a gzip the command itself starts.
# shellcheck disable=SC2016 # the inner bash expands $f
ARCHIVE_COPIES='for f in .swarm/sessions/*.jsonl.gz; do
  [ -f "$f" ] && '"$(command -v gzip)"' -dc "$f" > "$f.plain" 2> /dev/null || { rm -f "$f.plain"; continue; }
  { echo "mode $(ls -l "$f" | cut -c1-10)"; cat "$f.plain"; } > "$f.text" && mv "$f.text" "$f"; rm -f "$f.plain"
done'

# The command as FX_CMD has it, run in the project, then ARCHIVE_COPIES, keeping its exit:
# for a fixture of another command that archives a session as it closes an agent.

# archive_project <name> <session> — the empty project, an agents.tsv line for agent <name> with
# session <session>, and the command: the tree's swarm.sh _archive <name>, then ARCHIVE_COPIES, keeping
# _archive's exit.
archive_project() {
  diff_empty_project
  printf '2026-09-29\tcode\t%s\tclaude\topus\thigh\t%s\n' "$1" "$2" > "${ROOT}/proj/.swarm/agents.tsv"
  # shellcheck disable=SC2016 # the inner bash expands $1 to $3
  FX_CMD=(bash -c 'rc=0; bash "$1" _archive "$2" || rc=$?; eval "$3"; exit "${rc}"' _ "${TREE}/bin/swarm.sh" "$1" "${ARCHIVE_COPIES}")
}

# archive_log <projects> <session> — a one-line session log <projects>/p/<session>.jsonl, its mtime fixed.
archive_log() {
  mkdir -p "$1/p"
  echo '{"message":{"id":"m1","model":"claude-opus-5-5","usage":{"input_tokens":1}}}' > "$1/p/$2.jsonl"
  touch -t "${ARCHIVE_MTIME}" "$1/p/$2.jsonl"
}

# A session under the projects folder: copied.
fx_archive_session() { archive_project story-a s1; archive_log "${ROOT}/claude-config/projects" s1; }

# ARCHIVE_BODY_LINE: what the binary's _archive prints, and nopy_test.sh's FX_EXPECT.
ARCHIVE_BODY_LINE="archive_body: the session copied"
