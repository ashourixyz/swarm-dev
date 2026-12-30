# shellcheck shell=bash
# diff_fixtures_stall_scene.sh — stall_scene, the scene in which `swarm.sh wait --stall <name>` finds a
# builder stalled. It defines no fixture (no fx_ function), so tests/speed_run.sh loads it and runs nothing
# from it. tests/incidents_test.sh and tests/wait_locks_mixed_test.sh source it, and a fixture may call it.
#
# stall_scene <dir> <name> <minutes> — under <dir>, the code builder <name> of story <name>, with no sign
# of life for <minutes> minutes:
#   <dir>/proj                   the project (a git repo): the ready code story docs/stories/<name>.md,
#                                the agent's .swarm/agents.tsv line (a Claude builder, session
#                                sess-<name>), its pane record .swarm/state/<name> (pane w:7), and its
#                                pane changed just now (.swarm/panes/<name>), so no wait ends as a quiet pane
#   <dir>/proj-wt/<name>         its worktree, where worktree_for looks: one commit and an untracked
#                                file, work.txt, both <minutes> old; the commit is made with gpgsign off
#                                and no hooks, whatever git's global config says
#   <dir>/projects/p/sess-<name>.jsonl  its session log, its last own work a tool call <minutes> ago
#   <dir>/bin/herdr              a herdr stub: agent list and pane list show <name> working in w:7, agent
#                                read prints one line, agent wait returns at once, and pane process-info
#                                prints nothing, so no test run is seen and no command is named
#   <dir>/bin/claude             a claude stub whose agents --json lists the session busy; any other call fails
# It sets SCENE_PROJ, SCENE_WT, SCENE_LOG (the session log), SCENE_BIN (put it first on PATH, or name its
# herdr as FX_HERDR) and SCENE_ENV, the NAME=value words a wait on the scene takes: the project, herdr's
# pane, CLAUDE_PROJECTS_DIR, the claude stub's list, a 1 s stall poll and a wait begun <minutes> ago.
stall_scene() {
  local dir="$1" name="$2" at iso
  at=$(($(date +%s) - $3 * 60))
  SCENE_PROJ="${dir}/proj" SCENE_WT="${dir}/proj-wt/${name}" SCENE_BIN="${dir}/bin" SCENE_LOG="${dir}/projects/p/sess-${name}.jsonl"
  mkdir -p "${SCENE_PROJ}/.swarm/state" "${SCENE_PROJ}/.swarm/panes" "${SCENE_PROJ}/docs/stories" "${SCENE_BIN}" "${dir}/projects/p" || return 1
  git init -q "${SCENE_PROJ}" && git init -q "${SCENE_WT}" || return 1
  touch "${SCENE_PROJ}/docs/stories/README.md"
  printf -- '---\nstatus: ready\nkind: code\n---\n\n# %s\n' "${name}" > "${SCENE_PROJ}/docs/stories/${name}.md"
  printf '2026-10-22\tcode\t%s\tclaude\topus\thigh\tsess-%s\n' "${name}" "${name}" > "${SCENE_PROJ}/.swarm/agents.tsv"
  printf 'w:7 %s\n' "${name}" > "${SCENE_PROJ}/.swarm/state/${name}"
  printf 'other\t%s\n' "$(date +%s)" > "${SCENE_PROJ}/.swarm/panes/${name}"
  echo "${name}" > "${SCENE_WT}/done.txt"
  git -C "${SCENE_WT}" add done.txt || return 1
  GIT_COMMITTER_DATE="@${at} +0000" GIT_AUTHOR_DATE="@${at} +0000" git -C "${SCENE_WT}" -c commit.gpgsign=false \
    -c core.hooksPath=/dev/null -c user.name=Builder -c user.email=builder@example.test commit -qm start || return 1
  echo edit > "${SCENE_WT}/work.txt"
  # The edit's mtime set to <minutes> ago, and that time in the session log's form.
  iso="$(python3 -I -c 'import datetime, os, sys
a = int(sys.argv[2]); os.utime(sys.argv[1], (a, a))
print(datetime.datetime.fromtimestamp(a, datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.000Z"))' "${SCENE_WT}/work.txt" "${at}")" || return 1
  printf '{"type":"assistant","timestamp":"%s","message":{"model":"claude-opus-5-5","content":[{"type":"tool_use","id":"t1","name":"Bash"}]}}\n' \
    "${iso}" > "${SCENE_LOG}"
  printf '[{"sessionId":"sess-%s","status":"busy"}]' "${name}" > "${dir}/agents.json"
  # Its own claude stub, as tests/speed_run_test.sh runs the fixtures on a copy without tests/claude_stub.sh:
  # `agents --json` prints the list CLAUDE_STUB_AGENTS names, and any other call fails.
  # shellcheck disable=SC2016 # the stub expands them when it runs, not this shell
  printf '#!/bin/sh\n[ "$*" = "agents --json" ] || exit 1\ncat "${CLAUDE_STUB_AGENTS}"\n' > "${SCENE_BIN}/claude"
  cat > "${SCENE_BIN}/herdr" <<STUB
#!/bin/sh
case "\$1 \$2" in
  "agent list") echo '{"result":{"agents":[{"name":"${name}","agent_status":"working","pane_id":"w:7"}]}}' ;;
  "pane list") echo '{"result":{"panes":[{"pane_id":"w:7"}]}}' ;;
  "pane process-info") ;;
  "agent read") echo '⏺ Running the tests.' ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"done"}}}' ;;
  *) exit 1 ;;
esac
STUB
  chmod +x "${SCENE_BIN}/herdr" "${SCENE_BIN}/claude"
  # shellcheck disable=SC2034 # the caller reads it
  SCENE_ENV=("SWARM_PROJECT=${SCENE_PROJ}" HERDR_ENV=1 HERDR_PANE_ID=w:me "CLAUDE_PROJECTS_DIR=${dir}/projects"
    "CLAUDE_STUB_AGENTS=${dir}/agents.json" SWARM_STALL_POLL_MS=1000 "SWARM_WAIT_STARTED=${at}")
}
