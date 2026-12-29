# shellcheck shell=bash
# diff_fixtures_hooks.sh — tests/diff_run.sh's fixtures for the four hooks hooks/hooks.json runs, each
# run as hooks.json's command runs it ("${CLAUDE_PLUGIN_ROOT}/hooks/<hook>", which diff_run.sh sets to
# the tree) and fed its hook JSON on stdin: merge-guard.sh refusing a raw PR merge and passing `ls`,
# lead-stop.sh on a Stop with next naming a step and with none, agent-state.sh working and idle, and
# user-caught-reminder.sh in the lead's session and in an agent's. diff_run.sh sources this file by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# hook_project — a swarm project at ${ROOT}/proj: a git repo with an empty .claude/swarm/config, a
# board (docs/stories, docs/epics) and a .swarm/, the command's cwd there.
hook_project() {
  mkdir -p "${ROOT}/proj/.claude/swarm" "${ROOT}/proj/.swarm" "${ROOT}/proj/docs/stories" "${ROOT}/proj/docs/epics"
  git -C "${ROOT}/proj" init -q
  : > "${ROOT}/proj/.claude/swarm/config"
  FX_CWD="${ROOT}/proj"
}

# hook_run <hook> <json> [arg] — run hooks/<hook> as hooks.json does, <json> its stdin, within
# hooks.json's timeout for it as FX_TIMEOUT: 60 s for lead-stop.sh, 30 s for agent-state.sh and
# user-caught-reminder.sh, and none for merge-guard.sh, which hooks.json gives none.
hook_run() {
  printf '%s\n' "$2" > "${ROOT}/hook.json"
  FX_STDIN="${ROOT}/hook.json"
  case "$1" in lead-stop.sh) FX_TIMEOUT=60 ;; agent-state.sh | user-caught-reminder.sh) FX_TIMEOUT=30 ;; esac
  FX_CMD=(sh -c "\"\${CLAUDE_PLUGIN_ROOT}/hooks/$1\"${3:+ $3}")
}

# hook_bash <command> — a PreToolUse hook's JSON for a Bash call of <command> from the project.
hook_bash() {
  python3 -I -c 'import json, sys; print(json.dumps({"hook_event_name": "PreToolUse", "tool_name": "Bash",
    "session_id": "sess-1", "cwd": sys.argv[1], "tool_input": {"command": sys.argv[2]}}))' "${ROOT}/proj" "$1"
}

# hook_event <event> — a hook's JSON for <event> in session sess-1 from the project.
hook_event() {
  python3 -I -c 'import json, sys; print(json.dumps({"hook_event_name": sys.argv[1], "session_id": "sess-1",
    "cwd": sys.argv[2], "stop_hook_active": False, "prompt": "go on"}))' "$1" "${ROOT}/proj"
}

# merge-guard.sh refuses a raw merge (exit 2, and an incident line in .swarm/events.tsv) and passes `ls`,
# each through the binary's _guard, which the hook runs on every call. Neither calls gh or herdr. Each first runs guard_built (tests/diff_fixtures_guard.sh), so
# each tree runs its own binary.
fx_hook_guard_merge() { hook_project; guard_built; hook_run merge-guard.sh "$(hook_bash 'gh pr merge 7 --squash')"; }
fx_hook_guard_ls() { hook_project; guard_built; hook_run merge-guard.sh "$(hook_bash ls)"; }

# hook_lead — the lead's pane in herdr, whose agent list (swarm.sh _step's, and lead-stop.sh's own
# when the step may have started) has no agent. SWARM_SLEEP_SCALE=1 gives lead-stop its own 45 s
# deadline: make test's 0.01 cuts it to 1 s, which a slow machine's _step outruns, and the hook then
# allows with no step and no herdr call. In a tree with _lead-stop's marker it first runs binary_path:
# lead-stop.sh runs the binary it finds, a git checkout's <tree>/swarm, which this builds, or in a tree
# with no .git the SWARMDEV_BIN diff_run.sh passes on, which this checks. A build that fails fails the
# fixture. An older tree builds nothing: its hook has no Go path.
hook_lead() {
  hook_project
  if tree_runs "${TREE}" _lead-stop; then
    ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" ) > /dev/null
  fi
  printf '#!/bin/sh\necho %s\n' "'{\"result\": {\"agents\": []}}'" > "${ROOT}/herdr-stub"; chmod +x "${ROOT}/herdr-stub"
  FX_HERDR="${ROOT}/herdr-stub"; FX_ENV=(HERDR_ENV=1 SWARM_SLEEP_SCALE=1); FX_CALLS=("herdr agent list")
}

# hook_reported <state> — the fixture's agent-state.sh tells herdr <state>. The herdr stub keeps the --state
# it is given in ${ROOT}/reported; the command, once the hook has exited, waits for that file (10 s at most),
# as the hook makes the call in the background, and prints `reported <state>`, which FX_EXPECT names. With
# no such call it prints nothing more. Only the state is printed: the call itself is in the call streams.
hook_reported() {
  cat > "${FX_HERDR}" <<STUB
#!/bin/sh
prev=""
for a in "\$@"; do
  if [ "\${prev}" = --state ]; then echo "\${a}" > "${ROOT}/reported.new"; mv "${ROOT}/reported.new" "${ROOT}/reported"; fi
  prev="\${a}"
done
STUB
  FX_ENV+=("HOOK_REPORTED=${ROOT}/reported")
  # shellcheck disable=SC2016 # the command's sh expands them
  FX_CMD[2]+='
n=0; while [ ! -e "${HOOK_REPORTED}" ] && [ "${n}" -lt 500 ]; do n=$((n + 1)); sleep 0.02; done
[ ! -e "${HOOK_REPORTED}" ] || { IFS= read -r state < "${HOOK_REPORTED}"; echo "reported ${state}"; }'
  FX_EXPECT="reported $1"
}

# lead-stop.sh on a Stop. With a ready story and no agent running it, next's step has not started, so
# it blocks; on an empty board next names no step (done), so it allows.
fx_hook_stop_step() {
  hook_lead
  printf -- '---\nkind: code\nstatus: ready\n---\n\n# A story\n' > "${ROOT}/proj/docs/stories/a-story.md"
  hook_run lead-stop.sh "$(hook_event Stop)"
  stop_block "story a-story"
}
fx_hook_stop_none() { hook_lead; hook_run lead-stop.sh "$(hook_event Stop)"; }

# agent-state.sh in a builder's pane: the pane's own session (its SWARM_RESUME argv's --resume names
# the hook's session_id) reports its state to herdr, in the background.
hook_agent() {
  hook_project
  printf 'claude\n--resume\nsess-1\n' > "${ROOT}/resume.argv"
  printf '#!/bin/sh\nexit 0\n' > "${ROOT}/herdr-stub"; chmod +x "${ROOT}/herdr-stub"
  FX_HERDR="${ROOT}/herdr-stub"; FX_CALLS=("herdr pane report-agent")
  FX_ENV=(SWARM_AGENT=builder-a-story HERDR_PANE_ID=w1:p1 "SWARM_RESUME=${ROOT}/resume.argv")
}
fx_hook_state_working() {
  hook_agent; hook_run agent-state.sh "$(hook_event UserPromptSubmit)" working
  hook_reported working
}
fx_hook_state_idle() { hook_agent; hook_run agent-state.sh "$(hook_event Stop)" idle; hook_reported idle; }

# user-caught-reminder.sh prints its line in the lead's session and nothing in an agent's. In a tree with
# _lead-project's marker the lead's fixture first runs binary_path, as hook_lead does: the hook
# asks the binary, a git checkout's <tree>/swarm or the SWARMDEV_BIN diff_run.sh passes on.
fx_hook_caught_lead() {
  hook_project
  if tree_runs "${TREE}" _lead-project; then
    ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" ) > /dev/null
  fi
  hook_run user-caught-reminder.sh "$(hook_event UserPromptSubmit)"
  FX_EXPECT='If this message points out a problem the swarm or the lead missed, log it first: swarm.sh intervene user-caught <cause> "<what they found>". The cause is one word from the list in /swarm-dev:swarm; an unknown one fails and lists them.'
}
fx_hook_caught_agent() { hook_project; FX_ENV=(SWARM_AGENT=builder-a-story); hook_run user-caught-reminder.sh "$(hook_event UserPromptSubmit)"; }
