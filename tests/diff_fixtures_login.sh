# shellcheck shell=bash
# diff_fixtures_login.sh — tests/speed_run.sh's fixtures for login_expired (bin/lib/agents.sh), which
# tells an agent whose Claude session stopped on an expired login. A base whose login_expired runs its
# inline Python and a head that runs the binary's _login-expired entry must print the same lines, exit
# the same way, write the same files and make the same herdr calls. Two commands reach it:
# `swarm.sh wait <agent>` on an idle agent (wait_agent), and the agent start `swarm.sh review-agent
# <slug> <PR URL>` whose start was unclear while the agent sits idle with its brief in its session log
# (reviewagent's StartFailed). speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# LOGIN_SID: the session agents.tsv records for the agent, and its log's name: the fixtures' python3
# stub mints it in place of uuid4, and SWARM_SESSION_PIN gives the binary's start it.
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
# and not the build. A tree that is a git checkout builds its own, as speed_run.sh passes it no
# SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
login_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" ) \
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

# LOGIN_DATE: the commit date of the fixture repo's one commit, so its id is the same on every run.
LOGIN_DATE='2026-11-01T12:00:00Z'
