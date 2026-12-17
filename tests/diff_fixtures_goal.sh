# shellcheck shell=bash
# diff_fixtures_goal.sh — tests/diff_run.sh's fixtures for a builder start with goal on: `swarm.sh story
# <slug>` (build_story, bin/lib/build.sh) sends the builder its brief, then its /goal through send_goal,
# whose wait reads goal_entry. A base whose goal_entry runs bin/lib/goal_entry.py and a head that runs
# the binary's _goal-entry entry must print the same, exit the same way, write the same files and make
# the same herdr calls. Each fixture runs story in a project whose board names a repo beside it, with
# a herdr stub that starts each session's log and writes the goal entries the fixture picks when the
# /goal comes, and a claude stub that lists the session busy once its brief is in. diff_run.sh sources
# this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# GOAL_SESSION: the session id the fixtures' python3 wrapper mints in place of uuid4, and SWARM_SESSION_PIN
# gives the binary's _agent-args, so both trees start the same session.
GOAL_SESSION=00000000-0000-4000-8000-000000000001
# GOAL_GIT_DATE: every fixture commit's date, so both trees' commits have the same ids.
GOAL_GIT_DATE=2026-11-01T00:00:00Z
# GOAL_LATE and GOAL_EARLY: an entry's time long after any run's since, and one long before it.
GOAL_LATE=2099-01-01T00:00:00.000Z
GOAL_EARLY=2001-01-01T00:00:00.000Z

# goal_git <args> — git with a fixed name, email and date, and no config of the user's.
goal_git() {
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_DATE="${GOAL_GIT_DATE}" \
    GIT_COMMITTER_DATE="${GOAL_GIT_DATE}" git -c user.name=t -c user.email=t@t -c init.defaultBranch=main "$@"
}

# goal_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
goal_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}" )
}

# goal_project <entries> — the project, a repo svc beside it with main and dev, a story gl1 whose Done
# when the goal names, goal = 7, and the stubs. <entries> names the files under goal-lines/ whose lines
# the herdr stub appends to the session's log, in order, when the /goal comes; a name ending & is
# appended a second later instead, from the background, so send_goal's wait reads the log before it
# and after. The command is `swarm.sh story gl1` from the project, with a prompt timeout of 3 seconds.
# A head tree's binary is built here, in the fixture's build, so the run times story and not the build.
goal_project() {
  local p="${ROOT}/proj" real
  goal_git init -q --bare "${ROOT}/svc.git"
  goal_git clone -q "${ROOT}/svc.git" "${ROOT}/svc" 2>/dev/null
  goal_git -C "${ROOT}/svc" commit -q --allow-empty -m init
  goal_git -C "${ROOT}/svc" push -q origin main
  goal_git -C "${ROOT}/svc" checkout -q -b dev
  goal_git -C "${ROOT}/svc" commit -q --allow-empty -m dev
  goal_git -C "${ROOT}/svc" push -q origin dev
  goal_git -C "${ROOT}/svc" checkout -q main
  mkdir -p "${p}/.claude/swarm" "${p}/docs/stories" "${ROOT}/bin" "${ROOT}/goal-lines"
  echo "goal = 7" > "${p}/.claude/swarm/config"
  printf 'A PROJECT RULE every agent reads.\n' > "${p}/.claude/swarm/brief.md"
  printf '%s\n' --- "status: ready" "kind: code" "repo: svc" --- "" "# gl1" "" "Scope." "" \
    "**Done when:**" "- DW-ONE holds" "- DW-TWO holds" > "${p}/docs/stories/gl1.md"
  # The entry shapes Claude Code 2.1.299 wrote in the goal spike, and the paste it queued on 2026-10-16.
  # Each @RAW@ is the /goal's condition, which the herdr stub puts in as a JSON string's text.
  printf '%s\n' "{\"type\":\"attachment\",\"timestamp\":\"${GOAL_EARLY}\",\"attachment\":{\"type\":\"goal_status\",\"met\":false,\"sentinel\":true,\"condition\":\"@RAW@\"}}" \
    > "${ROOT}/goal-lines/early-set"
  printf '%s\n' "{\"type\":\"attachment\",\"timestamp\":\"${GOAL_LATE}\",\"attachment\":{\"type\":\"goal_status\",\"met\":false,\"sentinel\":true,\"condition\":\"@RAW@\"}}" \
    > "${ROOT}/goal-lines/set"
  printf '%s\n' "{\"type\":\"attachment\",\"timestamp\":\"${GOAL_LATE}\",\"attachment\":{\"type\":\"queued_command\",\"commandMode\":\"prompt\",\"prompt\":\"<pasted_content id=\\\"p1\\\">\\n/goal @RAW@\\n</pasted_content>\"}}" \
    > "${ROOT}/goal-lines/pasted"
  printf '%s\n' "{\"type\":\"system\",\"subtype\":\"local_command\",\"timestamp\":\"${GOAL_LATE}\",\"content\":\"<command-name>/goal</command-name>\\n<command-args>@RAW@</command-args>\"}" \
    "{\"type\":\"system\",\"subtype\":\"local_command\",\"timestamp\":\"${GOAL_LATE}\",\"content\":\"<local-command-stdout>/goal can't run while hooks are restricted (disableAllHooks or allowManagedHooksOnly is set in settings or by policy).</local-command-stdout>\"}" \
    > "${ROOT}/goal-lines/refused"
  printf '%s\n' "$@" > "${ROOT}/goal-entries"
  # The python3 wrapper: uuid4's call gives GOAL_SESSION, and every other call runs the real python3.
  real="$(command -v python3)"
  printf '#!/bin/sh\nif [ "$*" = "-I -c import uuid; print(uuid.uuid4())" ]; then echo %s; exit 0; fi\nexec %q "$@"\n' \
    "${GOAL_SESSION}" "${real}" > "${ROOT}/bin/python3"
  # The claude stub: its version, and the agents list started.json holds, as tests/claude_stub.sh
  # answers them; written here, as a tree diff_run_test.sh copies holds no other test file.
  cat > "${ROOT}/bin/claude" <<'STUB'
#!/bin/sh
case "$*" in
  --version) echo "2.1.296 (Claude Code)" ;;
  "agents --json") cat "${CLAUDE_STUB_AGENTS}" ;;
  *) echo "claude stub: unexpected call: $*" >&2; exit 1 ;;
esac
STUB
  goal_herdr_stub
  chmod +x "${ROOT}/bin/python3" "${ROOT}/bin/claude"
  goal_bin > /dev/null 2>&1 || true
  FX_CWD="${p}"; FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_WORKSPACE_ID=w SWARM_PROMPT_TIMEOUT_MS=3000
    "CLAUDE_STUB_AGENTS=${ROOT}/started.json" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
    "SWARM_SESSION_PIN=${GOAL_SESSION}")
  echo '[]' > "${ROOT}/started.json"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" story gl1)
  FX_CALLS=("herdr agent start" "herdr agent prompt")
}

# goal_herdr_stub — the herdr stub: each new pane is w:<n> and each new tab t<n>; agent start makes the
# session's .jsonl and records the agent, which agent list names; the brief's prompt lists the session busy for the claude stub; the /goal's prompt
# appends the goal-entries lines, each @RAW@ the condition as it sits inside a JSON string.
goal_herdr_stub() {
  { printf '#!/bin/sh\nH=%q\nS=%q\n' "${ROOT}" "${GOAL_SESSION}"
    cat <<'STUB'
next() { n=$(($(cat "$H/n" 2>/dev/null || echo 0) + 1)); echo "$n" > "$H/n"; }
# lines <file> <condition> — the file's lines with the condition put in.
lines() {
  c=$(printf '%s' "$2" | sed 's/\\/\\\\/g; s/"/\\"/g')
  sed "s|@RAW@|$(printf '%s' "$c" | sed 's/[\\|&]/\\&/g')|g" "$1"
}
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "workspace list")   echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t0"}}}' ;;
  "tab create")       next; echo "{\"result\":{\"root_pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "tab list")         echo '{"result":{"tabs":[]}}' ;;
  "pane list")        echo '{"result":{"panes":[]}}' ;;
  "pane split")       next; echo "{\"result\":{\"pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "agent start")      mkdir -p "$H/claude-config/projects/p"; : > "$H/claude-config/projects/p/$S.jsonl"
                      echo "$3 $(echo "$*" | sed 's/.*--pane \([^ ]*\).*/\1/')" >> "$H/agents" ;;
  "agent rename")     [ -e "$H/agents" ] && awk -v t="$3" -v n="$4" '$2 == t { $1 = n } { print }' "$H/agents" > "$H/agents.tmp" && mv "$H/agents.tmp" "$H/agents" ;;
  "agent prompt")     log="$H/claude-config/projects/p/$S.jsonl"
                      case "$4" in
                        "/goal "*) while read -r e; do
                                     case "$e" in
                                       *"&") ( sleep 1; lines "$H/goal-lines/${e%&}" "${4#/goal }" >> "$log" ) & ;;
                                       *) lines "$H/goal-lines/$e" "${4#/goal }" >> "$log" ;;
                                     esac
                                   done < "$H/goal-entries" ;;
                        *) echo "[{\"sessionId\":\"$S\",\"status\":\"busy\"}]" > "$H/started.json" ;;
                      esac
                      echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent list")       awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                           { printf "%s{\"name\":\"%s\",\"agent_status\":\"idle\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
                           END { print "]}}" }' "$H/agents" 2>/dev/null || echo '{"result":{"agents":[]}}' ;;
  *)                  echo '{"result":{}}' ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/herdr-stub"
}

# The goal sets: a goal_status for the condition after since. Exit 0.
fx_goal_entry() { goal_project set; }
# The /goal is queued as a pasted prompt, then a second later its goal_status follows: send_goal's wait
# reads pasted, waits on, and reads set. Exit 0.
fx_goal_entry_pasted_set() { goal_project pasted 'set&'; }
# Claude Code refuses the /goal: story fails naming its reason, the builder left open.
fx_goal_entry_refused() { goal_project refused; }
# No entry after since by the bound, only a goal_status for the condition from before it: story fails
# saying no goal set.
fx_goal_entry_none() { goal_project early-set; }

# The body: swarm.sh _goal-entry on a log whose /goal was queued as a pasted prompt, which a head tree
# runs in the binary, with its stdout, stderr and exit status dropped, so tests/nopy_list.txt can bar
# python3 for it. A tree with no bin/ported/_goal-entry runs nothing, so both trees match.
fx_goal_entry_body() {
  local p="${ROOT}/proj"
  mkdir -p "${p}/.claude/swarm" "${p}/.swarm" "${ROOT}/projects/p"
  git -C "${p}" init -q
  : > "${p}/.claude/swarm/config"
  printf 'd\tbuilder\tb1\tclaude\tm\te\t%s\n' "${GOAL_SESSION}" > "${p}/.swarm/agents.tsv"
  printf 'do the thing\n' > "${ROOT}/goal.md"
  printf '%s\n' "{\"type\":\"attachment\",\"timestamp\":\"${GOAL_LATE}\",\"attachment\":{\"type\":\"queued_command\",\"prompt\":\"<pasted_content id=\\\"p1\\\">\\n/goal do the thing\\n</pasted_content>\"}}" \
    > "${ROOT}/projects/p/${GOAL_SESSION}.jsonl"
  FX_CALLS=(); FX_CWD="${p}"
  if [[ -f "${TREE}/bin/ported/_goal-entry" ]]; then
    goal_bin > /dev/null 2>&1 || true
    # shellcheck disable=SC2016 # the inner bash expands $@
    FX_CMD=(bash -c 'bash "$@" > /dev/null 2>&1; exit 0' _ "${TREE}/bin/swarm.sh" _goal-entry \
      "${p}/.swarm/agents.tsv" b1 "${ROOT}/projects" 1 "${ROOT}/goal.md")
  else
    FX_CMD=(true)
  fi
}
