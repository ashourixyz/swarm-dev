# shellcheck shell=bash
# diff_fixtures_restart.sh — tests/diff_run.sh's fixtures for `swarm.sh restart <slug>`: restart_build
# (bin/lib/lifecycle.sh) starts a ready story's builder again once herdr no longer lists it. When the
# builder's recorded Claude session has a resume command and its log holds a user prompt (restart_took),
# it reopens that session; else it starts a fresh builder with a handover brief. A base whose
# restart_took runs its inline Python and a head that runs the binary's _restart-took entry must print
# the same lines, leave the same files and make the same herdr and gh calls. Each fixture runs restart
# s1 in a project with one story, s1, its worktree on story/s1 and its builder's agents.tsv line, with
# herdr, gh and claude stubs. The claude stub is written here, not copied from tests/claude_stub.sh,
# since diff_run_test.sh runs fixtures in trees that hold few other test files. A python3 on PATH
# before the real one answers a new session's uuid4 with a fixed id, which differs on each run, and
# runs the real python3 for every other call; SWARM_SESSION_PIN gives the binary's _agent-args that id. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The log lines the fixtures' session logs hold: the brief as a user prompt, and a sidechain's prompt.
RESTART_BRIEF='{"type":"user","message":{"role":"user","content":"Implement the story."}}'
RESTART_SIDECHAIN='{"type":"user","isSidechain":true,"message":{"role":"user","content":"Read the file."}}'
# RESTART_SUMMARY: a log line that is no prompt.
RESTART_SUMMARY='{"type":"summary","summary":"none"}'
# RESTART_GIT_DATE: the author and committer date of the project's two commits. diff_run.sh builds the
# two trees' projects side by side, and a commit made at the clock's time gets another hash when the two
# builds fall either side of a second: the fresh builder's brief names its base by that hash.
RESTART_GIT_DATE=2026-10-01T00:00:00Z

# restart_project <log line>... — the project and its origin, their commits dated RESTART_GIT_DATE,
# story s1 started in its worktree, its builder's agents.tsv line naming session sess-s1, the resume
# command resume_file writes for it, and sess-s1's log holding <log line>s. The stubs: herdr lists ${ROOT}/agents ("<name> <pane>" lines, none
# at first) and adds one on agent start; gh lists one open PR on story/s1; claude gives its version and
# an empty agent list, as tests/claude_stub.sh does; python3 as the header says.
# The command is `swarm.sh restart s1` from the project, in herdr workspace w. A head tree's binary is
# built here, in the fixture's build, so the run times restart and not the build.
restart_project() {
  local git=(env GIT_AUTHOR_DATE="${RESTART_GIT_DATE}" GIT_COMMITTER_DATE="${RESTART_GIT_DATE}"
    git -c user.name=t -c user.email=t@t -c init.defaultBranch=main -c commit.gpgsign=false)
  local resume="${ROOT}/claude-config/swarm-dev/resume" stubs="${ROOT}/stub-bin" l py
  P="${ROOT}/proj"
  "${git[@]}" init -q --bare "${ROOT}/origin.git"
  "${git[@]}" clone -q "${ROOT}/origin.git" "${P}" 2>/dev/null
  mkdir -p "${P}/docs/stories" "${P}/.claude/swarm" "${P}/.swarm" "${resume}" "${stubs}" \
    "${ROOT}/claude-config/projects/p"
  printf '%s\n' --- "status: ready" "kind: code" --- "" "# s1" "" "**Done when:**" "- it holds" > "${P}/docs/stories/s1.md"
  : > "${P}/.claude/swarm/config"
  "${git[@]}" -C "${P}" add -A && "${git[@]}" -C "${P}" commit -qm init && "${git[@]}" -C "${P}" push -q origin main
  "${git[@]}" -C "${P}" worktree add -q -b story/s1 "${ROOT}/proj-wt/s1" origin/main
  echo s1-WORK > "${ROOT}/proj-wt/s1/work.txt"
  "${git[@]}" -C "${ROOT}/proj-wt/s1" add work.txt && "${git[@]}" -C "${ROOT}/proj-wt/s1" commit -qm work
  printf '2026-10-01\tcode\ts1\tclaude\tsonnet\thigh\tsess-s1\n' > "${P}/.swarm/agents.tsv"
  printf '%s\n' python3 -I "${resume}/sess-s1.py" claude --resume sess-s1 --model sonnet --effort high \
    --permission-mode auto > "${resume}/sess-s1.argv"
  for l in "$@"; do printf '%s\n' "${l}"; done > "${ROOT}/claude-config/projects/p/sess-s1.jsonl"
  : > "${ROOT}/agents"
  cat > "${stubs}/claude" <<'STUB'
#!/bin/sh
case "$*" in
  --version) echo '2.1.296 (Claude Code)' ;;
  "agents --json") echo '[]' ;;
  *) echo "claude stub: unexpected call: $*" >&2; exit 1 ;;
esac
STUB
  py="$(command -v python3)"
  { printf '#!/bin/sh\n'
    printf 'case "$*" in\n'
    printf '  %q) echo 00000000-0000-4000-8000-000000000001 ;;\n' "-I -c import uuid; print(uuid.uuid4())"
    printf '  *) exec %q "$@" ;;\nesac\n' "${py}"
  } > "${stubs}/python3"
  { printf '#!/bin/sh\nH=%q\n' "${ROOT}"
    cat <<'STUB'
next() { n=$(($(cat "$H/n" 2>/dev/null || echo 10) + 1)); echo "$n" > "$H/n"; }
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab create")   next; echo "{\"result\":{\"root_pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "pane split")   next; echo "{\"result\":{\"pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "pane run"|"pane wait-output") [ -n "$3" ] || exit 1 ;;
  "agent start")  echo "$3 $(echo "$*" | sed 's/.*--pane \([^ ]*\).*/\1/')" >> "$H/agents" ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent get")    awk -v p="$3" '$2 == p { f = 1 } END { exit !f }' "$H/agents" || exit 1
                  echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent list")   awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                    { printf "%s{\"name\":\"%s\",\"agent_status\":\"idle\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
                    END { print "]}}" }' "$H/agents" ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  cat > "${ROOT}/gh-stub" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "pr list") echo '[{"state":"OPEN","url":"https://github.com/o/proj/pull/7","autoMergeRequest":null}]' ;;
  "pr checks") ;;
  *) exit 1 ;;
esac
STUB
  chmod +x "${stubs}/claude" "${stubs}/python3" "${ROOT}/herdr-stub" "${ROOT}/gh-stub"
  [[ ! -f "${TREE}/bin/ported/_restart-took" ]] || restart_bin > /dev/null 2>&1 || true
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"; FX_GH="${ROOT}/gh-stub"
  FX_ENV=("PATH=${stubs}:${PATH}" HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:lead TZ=UTC
    SWARM_SESSION_PIN=00000000-0000-4000-8000-000000000001)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" restart s1)
  FX_CALLS=("herdr agent list" "gh pr list" "herdr agent start")
}

# restart_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
restart_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}" )
}

# A log whose brief landed as a user prompt, past a line that is no prompt: the last session reopens.
fx_restart_took() { restart_project "${RESTART_SUMMARY}" "${RESTART_BRIEF}"; }

# A log that holds only a sidechain's prompt, which is no prompt of the builder's own: a fresh builder
# starts, with a handover brief.
fx_restart_took_none() { restart_project "${RESTART_SUMMARY}" "${RESTART_SIDECHAIN}"; }

# The body: swarm.sh _restart-took on fx_restart_took's log, which a head tree runs in the binary, with
# its stdout, stderr and exit status dropped, so tests/nopy_list.txt can bar python3 for it. A tree with
# no bin/ported/_restart-took runs nothing, so both trees match.
fx_restart_took_body() {
  restart_project "${RESTART_SUMMARY}" "${RESTART_BRIEF}"
  # No python3 pin on PATH: it runs the real python3 by its path, which nopy_test.sh's stub cannot see.
  FX_CALLS=(); FX_ENV=()
  if [[ -f "${TREE}/bin/ported/_restart-took" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands $@
    FX_CMD=(bash -c 'bash "$@" > /dev/null 2>&1; exit 0' _ "${TREE}/bin/swarm.sh" _restart-took \
      "${ROOT}/claude-config/projects" sess-s1)
  else
    FX_CMD=(true)
  fi
}
