# shellcheck shell=bash
# diff_fixtures_archive.sh — tests/diff_run.sh's fixtures for swarm.sh _archive <name>: close's gzip copy
# of an agent's session log, under .swarm/sessions/, found by its newest agents.tsv line's session under
# ${ROOT}/claude-config/projects (the CLAUDE_CONFIG_DIR diff_run.sh sets) or CLAUDE_PROJECTS_DIR. Each
# runs on diff_fixtures_cmds.sh's empty project and makes no gh or herdr call, so FX_CALLS names none.
# The command compares each copy it wrote by its file name, its mode and its content decompressed, never
# its gzip bytes: Go's compress/gzip writes other bytes than gzip for the same content, and gzip keeps
# the log's name and mtime in its header. The log's mtime is still fixed, so a run is the same each time.
# fx_archive_body runs the binary's _archive alone, for tests/nopy_list.txt: archive_project's command
# runs the whole frame, whose own awk runs before dispatch (bin/swarm.sh), so no other fixture here can
# be listed for awk.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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

# archive_plain — the command as FX_CMD has it, run in the project, then ARCHIVE_COPIES, keeping its exit:
# for a fixture of another command that archives a session as it closes an agent.
archive_plain() {
  # shellcheck disable=SC2016 # the inner bash expands its own arguments
  FX_CMD=(bash -c 'copies="$1"; shift; rc=0; "$@" || rc=$?; eval "${copies}"; exit "${rc}"' _ "${ARCHIVE_COPIES}" "${FX_CMD[@]}")
}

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

# ARCHIVE_BODY_LINE: what fx_archive_body prints on both trees, and nopy_test.sh's FX_EXPECT.
ARCHIVE_BODY_LINE="archive_body: the session copied"

# fx_archive_body — fx_archive_session's session, with the binary's _archive run alone. On a tree with
# bin/ported/_archive, the tree's binary (nxf_bin) runs straight as `_archive story-a`, with the frame
# that tree's swarm.sh hands it (read in the build through a stand-in binary that writes its
# environment for _archive and passes every other call to the real one, as tlf_body reads tell's), its
# output and exit dropped; it prints ARCHIVE_BODY_LINE when the copy is there, then removes it, as its name
# holds today's date and its bytes are gzip's. A tree without the marker runs no _archive and prints the
# line, so the two trees match, as fx_pane_clear_body does. fx_archive_session compares the copy itself.
fx_archive_body() {
  local bin="" line
  archive_project story-a s1
  archive_log "${ROOT}/claude-config/projects" s1
  FX_CALLS=()
  FX_EXPECT="${ARCHIVE_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_archive" ]]; then FX_CMD=(echo "${ARCHIVE_BODY_LINE}"); return 0; fi
  bin="$(nxf_bin)"
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" = _archive ] || exec %q "$@"\nenv > %q\n' "${bin}" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  (cd "${ROOT}/proj" && env -u CLAUDE_PROJECTS_DIR CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
    SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${ROOT}/proj" bash "${TREE}/bin/swarm.sh" _archive story-a > /dev/null)
  while IFS= read -r line; do
    case "${line}" in SWARMDEV_BIN=*) ;; SWARMDEV_*) FX_ENV+=("${line}") ;; esac
  done < "${ROOT}/frame.env"
  rm -f "${ROOT}/frame.env" "${ROOT}/frame-dump"
  # shellcheck disable=SC2016 # the inner bash expands $1 and $2
  FX_CMD=(bash -c '(exec -a swarm.sh "$1" _archive story-a) > /dev/null 2>&1
for f in .swarm/sessions/*-story-a-s1.jsonl.gz; do [ ! -f "$f" ] || { echo "$2"; break; }; done; rm -rf .swarm/sessions; exit 0' _ "${bin}" "${ARCHIVE_BODY_LINE}")
}
