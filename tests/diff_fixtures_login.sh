# shellcheck shell=bash
# diff_fixtures_login.sh — tests/diff_run.sh's fixtures for login_expired (bin/lib/agents.sh), which
# tells an agent whose Claude session stopped on an expired login. A base whose login_expired runs its
# inline Python and a head that runs the binary's _login-expired entry must print the same lines, exit
# the same way, write the same files and make the same herdr calls. Two commands reach it:
# `swarm.sh wait <agent>` on an idle agent (wait_agent), and the agent start `swarm.sh review-agent
# <slug> <PR URL>` whose start was unclear while the agent sits idle with its brief in its session log
# (review_start_failed). diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# LOGIN_SID: the session agents.tsv records for the agent, and its log's name: the fixtures' python3
# stub mints it in place of uuid4, and SWARM_SESSION_PIN gives the binary's _agent-args it.
LOGIN_SID=00000000-0000-4000-8000-0000000000a1

# LOGIN_STARTED: when each wait began (SWARM_WAIT_STARTED, epoch seconds), so the time pane_check writes
# in the pane file is the same on every run.
LOGIN_STARTED=1796600000

# login_entry <type> <extra JSON fields> <content> — one session log line: an entry of <type>, with
# <extra> (each field followed by a comma, or empty) and <content> as its message's content (JSON).
login_entry() { printf '{"type":"%s",%s"message":{"role":"%s","content":%s}}\n' "$1" "$2" "$1" "$3"; }   # vacuous-test: ok, a printf format, filled in to JSON

# login_turn — a session log whose last turn is a prompt answered by Claude Code's expired-login
# reply: an assistant entry whose error is authentication_failed.
login_turn() {
  login_entry user '"isSidechain":false,' '"From the conductor: a fixture prompt."'
  login_entry assistant '"isSidechain":false,"error":"authentication_failed",' \
    '[{"type":"text","text":"Login expired · Please run /login"}]'
}

# login_bin — build the tree's binary as binary_path finds or builds it, so a run times its command
# and not the build. A tree that is a git checkout builds its own, as diff_run.sh passes it no
# SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
login_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}" ) \
    > /dev/null 2>&1 || true
}

# login_project <projects> — the project, with agent a in pane w:1 of tab t and its session
# LOGIN_SID in agents.tsv; ROOT/log, which the fixture wrote first, is its session log, moved to
# <projects>/p/LOGIN_SID.jsonl. herdr
# lists a idle in w:1, reads its pane as one plain line and answers anything else with an empty
# result; claude lists its session idle. The command is `swarm.sh wait a`, from the project, with
# CLAUDE_PROJECTS_DIR <projects> and the wait's start LOGIN_STARTED.
login_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/.swarm/state" "$1/p" "${ROOT}/bin"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"
  printf 'w:1 a\n' > "${P}/.swarm/state/t"
  printf '2026-11-01\tcode\ta\tclaude\topus\thigh\t%s\n' "${LOGIN_SID}" > "${P}/.swarm/agents.tsv"
  mv "${ROOT}/log" "$1/p/${LOGIN_SID}.jsonl"
  cat > "${ROOT}/herdr-stub" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"a","agent_status":"idle","pane_id":"w:1"}]}}' ;;
  "agent read") echo 'Waiting on CI.' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  printf '#!/bin/sh\necho %q\n' "[{\"sessionId\":\"${LOGIN_SID}\",\"status\":\"idle\"}]" > "${ROOT}/bin/claude"
  chmod +x "${ROOT}/herdr-stub" "${ROOT}/bin/claude"
  login_bin
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" "CLAUDE_PROJECTS_DIR=$1" HERDR_ENV=1 HERDR_PANE_ID=w:lead "SWARM_WAIT_STARTED=${LOGIN_STARTED}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" wait a)
  FX_CALLS=("herdr agent list" "herdr agent read")
}

# The session's last turn stopped on an expired login: wait prints auth, says so on stderr and logs
# a login incident. tests/speed_list.txt times it.
fx_login_expired() { login_turn > "${ROOT}/log"; login_project "${ROOT}/projects"; }

# A task notification Claude Code wrote after the expired login is no prompt, so it is still auth.
fx_login_wait_automated() {
  { login_turn
    login_entry user '"isSidechain":false,' '"<task-notification>\n<status>completed</status>\n</task-notification>"'
  } > "${ROOT}/log"; login_project "${ROOT}/projects"
}

# A sidechain prompt after the expired login is a subagent's, left out, so it is still auth.
fx_login_wait_sidechain() {
  { login_turn
    login_entry user '"isSidechain":true,' '"A subagent fixture prompt."'
  } > "${ROOT}/log"; login_project "${ROOT}/projects"
}

# A prompt after the expired login (a resume) clears it: wait prints idle.
fx_login_wait_resumed() {
  { login_turn
    login_entry user '"isSidechain":false,' '"Your login is renewed: resume where you stopped."'
  } > "${ROOT}/log"; login_project "${ROOT}/projects"
}

# A projects folder named with [: it is read as a glob pattern, so pro[j]s/*/<sid>.jsonl matches
# only a folder projs, and the expired login under pro[j]s is not found: wait prints idle.
fx_login_wait_bracket() { login_turn > "${ROOT}/log"; login_project "${ROOT}/pro[j]s"; }

# The body: swarm.sh _login-expired on fx_login_expired's log, which a head tree runs in the
# binary, with its stdout, stderr and exit status dropped, so tests/nopy_list.txt can bar python3 for
# it. A tree with no bin/ported/_login-expired runs nothing, so both trees match.
fx_login_expired_body() {
  login_turn > "${ROOT}/log"; login_project "${ROOT}/projects"
  FX_CALLS=()
  if [[ -f "${TREE}/bin/ported/_login-expired" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands $@
    FX_CMD=(bash -c 'bash "$@" > /dev/null 2>&1; exit 0' _ "${TREE}/bin/swarm.sh" _login-expired \
      "${P}/.swarm/agents.tsv" a "${ROOT}/projects")
  else
    FX_CMD=(true)
  fi
}

# LOGIN_DATE: the commit date of the fixture repo's one commit, so its id is the same on every run.
LOGIN_DATE='2026-11-01T12:00:00Z'

# login_review <flavour> — the agent start `swarm.sh review-agent s <PR URL>` from the project, on story
# s of epic e (repo svc), whose worktree ROOT/svc-wt/s is at the PR's head. The brief's send to the
# agent is unclear (herdr's prompt call fails with no reply), and the agent sits idle: herdr and
# claude list it idle. herdr's next agent list after the send writes the brief into its session log as
# a user prompt, so only review_start_failed's own read finds it; with <flavour> auth, the turn the
# brief started stops on an expired login. gh answers every call with the PR's head. claude and a
# python3 that mints the one session id LOGIN_SID, so every run's files and calls hold the same id, go
# first on PATH. A prompt timeout of 5 s has prompt_settle read the agent once a send, not 12 times.
login_review() {
  local h="${ROOT}/h" g=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main -c commit.gpgsign=false)
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${h}" "${ROOT}/bin" "${ROOT}/projects/p"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"
  printf '%s\n' --- "status: review" "kind: code" "epic: e" "repo: svc" "touches: [bin/s.sh:fn_s]" --- "" "# s" "" \
    "**Done when:**" "- s holds" > "${P}/docs/stories/s.md"
  "${g[@]}" init -q --bare "${ROOT}/svc.git"
  "${g[@]}" clone -q "${ROOT}/svc.git" "${ROOT}/svc" 2>/dev/null
  GIT_AUTHOR_DATE="${LOGIN_DATE}" GIT_COMMITTER_DATE="${LOGIN_DATE}" "${g[@]}" -C "${ROOT}/svc" commit -q --allow-empty -m init
  "${g[@]}" -C "${ROOT}/svc" push -q origin main 2>/dev/null
  "${g[@]}" -C "${ROOT}/svc" worktree add -q -b story/s "${ROOT}/svc-wt/s" origin/main 2>/dev/null
  git -C "${ROOT}/svc" rev-parse HEAD > "${h}/head"
  [[ "$1" != auth ]] || touch "${h}/authfail"
  { printf '#!/bin/sh\nH=%q\n' "${h}"
    cat <<'STUB'
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab create") echo '{"result":{"root_pane":{"pane_id":"w:1"}}}' ;;
  "pane split") echo '{"result":{"pane":{"pane_id":"w:2"}}}' ;;
  "agent start") echo "$3 w:1" > "$H/agents" ;;
  "agent prompt") printf '%s' "$4" > "$H/brief"; exit 1 ;;
  "agent wait"|"agent get") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "pane close") : > "$H/agents" ;;
  "agent list")
    if [ -f "$H/brief" ] && [ ! -f "$H/logged" ]; then
      touch "$H/logged"
      python3 -c 'import json, sys; print(json.dumps({"type": "user", "message": {"content": sys.argv[1]}}))' "$(cat "$H/brief")" >> "$H/log"
      [ ! -f "$H/authfail" ] || echo '{"type":"assistant","error":"authentication_failed","message":{"content":[{"type":"text","text":"Login expired · Please run /login"}]}}' >> "$H/log"
    fi
    awk 'BEGIN { printf "{\"result\":{\"agents\":[" } { printf "%s{\"name\":\"%s\",\"agent_status\":\"idle\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
      END { print "]}}" }' "$H/agents" 2>/dev/null || echo '{"result":{"agents":[]}}' ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  printf '#!/bin/sh\ncat %q\n' "${h}/head" > "${ROOT}/gh-stub"
  { printf '#!/bin/sh\nH=%q\n' "${h}"
    printf 'L=%q\n' "[{\"sessionId\":\"${LOGIN_SID}\",\"status\":\"idle\"}]"
    cat <<'STUB'
case "$*" in
  --version) echo "2.1.296 (Claude Code)" ;;
  "agents --json") if [ -s "$H/agents" ]; then echo "$L"; else echo '[]'; fi ;;
  *) exit 1 ;;
esac
STUB
  } > "${ROOT}/bin/claude"
  { printf '#!/bin/sh\n'
    printf 'case "$*" in *"import uuid"*) echo %q; exit 0 ;; esac\n' "${LOGIN_SID}"
    printf 'exec %q "$@"\n' "$(command -v python3)"
  } > "${ROOT}/bin/python3"
  chmod +x "${ROOT}/herdr-stub" "${ROOT}/gh-stub" "${ROOT}/bin/claude" "${ROOT}/bin/python3"
  : > "${h}/log"; ln -s "${h}/log" "${ROOT}/projects/p/${LOGIN_SID}.jsonl"
  login_bin
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"; FX_GH="${ROOT}/gh-stub"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" "CLAUDE_PROJECTS_DIR=${ROOT}/projects" HERDR_ENV=1 HERDR_WORKSPACE_ID=w
    HERDR_PANE_ID=w:lead SWARM_SLEEP_SCALE=0.01 SWARM_STALL_POLL_MS=200 SWARM_PROMPT_TIMEOUT_MS=5000
    "SWARM_SESSION_PIN=${LOGIN_SID}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" review-agent s https://github.com/o/svc/pull/1)
  FX_CALLS=("herdr agent start review-s" "herdr agent prompt" "herdr agent list")
}

# The brief started a turn that stopped on an expired login: review-agent fails, saying review-s took
# its brief and stopped on an expired login, and records no head.
fx_login_review_auth() { login_review auth; }

# The brief started a turn that did not stop on a login: the agent runs, so review-agent says so and
# records the PR's head.
fx_login_review_running() { login_review running; }
