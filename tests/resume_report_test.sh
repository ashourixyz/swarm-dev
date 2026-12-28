#!/usr/bin/env bash
# resume_report_test.sh — herdr resumes a Claude pane after a restart with `claude --resume <id>`
# alone, in the pane's whole environment, so `swarm.sh agent` reports the agent's own resume command:
# as soon as herdr has started a Claude agent, before its brief (so a brief never taken up leaves it in
# place), `herdr pane report-agent <pane> --source swarm --agent claude --state idle --seq <now>
# --agent-session-id <session> -- <starter> claude --resume <session>` carries every flag of its launch
# line, --session-id as --resume, with --settings JSON a real encoder wrote (a json.py where swarm.sh
# runs changes nothing). <starter> is `env <the swarm binary> _restore <session>.restore`, with no python3 and
# no .py written: one check reads it, and the rest run the stored command, whatever it names, and read
# what the run does. The file the starter reads and the
# .argv are the session's own, outside the project, so a project path with ", \ or ' starts as any other
# and a start refused for a busy name changes no agent's files. Run as herdr would after a restart,
# that command starts claude with those flags in the allowlisted environment (the story's names kept,
# anything else dropped, an exported function and a BASH_ENV in that environment never run) and exits
# with claude's code, and no value is on it or in the files it reads; a ZDOTDIR that is no folder of the
# user's stops it with 1. A codex agent reports nothing.
# Before a pane opens, a herdr older than 0.9.2 stops the start, and so does a resume command herdr would refuse (an apostrophe or a control character in an argument), naming why,
# and so does a check of it that fails;
# swarm.sh upgrade refuses one of more than 64 arguments or 8 KiB joined before it sends a key. A report
# herdr refuses closes the pane and fails the start, the agent having done nothing yet. The restored
# agent's ZDOTDIR is the session's own, so restoring one session of a name never empties another's,
# and restores of one session at once all finish. Then the plugin's hooks
# (hooks/hooks.json, run as Claude Code would for each event) report working on UserPromptSubmit and
# PostToolUse, idle on Stop, StopFailure and a cleared or resumed SessionStart, blocked on a
# permission Notification, and release on a quit, each with a --seq taken before it forks, the
# session's id and its resume command, from the pane's own session only (its input's top-level
# session_id, the one after --resume, which only the pane's own clear moves), never a nested
# session's, decided by the swarm binary's _agent-idle, printing nothing, with herdr in the background
# so one that hangs holds no prompt. With no binary, one SWARMDEV_BIN names that is not there, or a
# stale one, they report nothing, print nothing and build or fetch none. Every start and upgrade runs
# bin/swarm.sh from outside, with herdr and claude stubs first on PATH; the herdr stub logs each call's
# argv, %q-quoted.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"   # resolved, as swarm.sh resolves the project it runs in
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
LOG="${ROOT}/herdr.log"; echo brief > "${ROOT}/brief.md"
RDIR="${CLAUDE_CONFIG_DIR}/swarm-dev/resume"
STUB_BIN="${ROOT}/stub-bin"; mkdir -p "${STUB_BIN}" "${ROOT}/home"
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${STUB_BIN}/claude"
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo "no, got: $2"; fi; }
now_ms() { python3 -c 'import time; print(int(time.time() * 1000))'; }

# The herdr stub, its state in ROOT. --version says herdr $HERDR_VERSION (0.9.5). Every other call's
# argv goes to herdr.log, %q-quoted. A tab create opens pane w:<n>, n counting from 1 in ROOT/n; pane
# run runs the typed line as herdr's pane would, under the server's environment (FAKE_SECRET
# server-secret), and types `env > ROOT/env-<pane>` into the shell it leaves, so the agent's
# environment is kept; agent prompt writes the time it ran (ns) to brief-at and fails as agent_blocked
# while briefnottaken exists; pane report-agent fails while reportfail exists; agent list reads
# ROOT/agents ("<name> <pane> <status> [session]" lines); pane process-info gives ROOT/argv-<pane> as
# its claude's argv until a send-keys has sent ctrl+c twice, then a shell.
cat > "${STUB_BIN}/herdr" <<EOF
#!/usr/bin/env bash
R="${ROOT}"
EOF
cat >> "${STUB_BIN}/herdr" <<'EOF'
[[ "$1" != --version ]] || { echo "herdr ${HERDR_VERSION:-0.9.5}"; exit 0; }
{ printf '%q ' "$@"; echo; } >> "$R/herdr.log"
case "$1 $2" in
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
  "tab create")     n=$(($(cat "$R/n" 2>/dev/null || echo 0) + 1)); echo "$n" > "$R/n"; echo "{\"result\":{\"root_pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "pane run")       printf 'env > "%s"\n' "$R/env-$3" | env -i PATH=/usr/bin:/bin HOME="$R/server-home" TERM=dumb \
                      FAKE_SECRET=server-secret HERDR_ENV=1 HERDR_PANE_ID="$3" HERDR_WORKSPACE_ID=w /bin/sh -c "$4" > /dev/null 2>&1
                    echo '{"result":{}}' ;;
  "pane wait-output") echo '{"result":{"matched":true}}' ;;
  "agent start")    rm -f "$R/exited-${*: -1}"; echo '{"result":{}}' ;;
  "agent prompt")   python3 -I -c 'import time; print(time.time_ns())' > "$R/brief-at"
                    [[ ! -e "$R/briefnottaken" ]] || { echo '{"error":{"code":"agent_blocked","message":"blocked"}}' >&2; exit 1; }
                    echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent get"|"agent wait") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent list")     awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                         { printf "%s{\"name\":\"%s\",\"pane_id\":\"%s\",\"agent_status\":\"%s\"%s}", (NR > 1 ? "," : ""), $1, $2, $3, ($4 == "" ? "" : ",\"agent_session\":{\"value\":\"" $4 "\"}") }
                         END { print "]}}" }' "$R/agents" 2>/dev/null || echo '{"result":{"agents":[]}}' ;;
  "pane report-agent") while [[ $# -gt 0 && "$1" != -- ]]; do shift; done   # herdr takes no path as the command's first word
                    [[ ! -e "$R/reportfail" && "${2:-}" != */* ]] || { echo '{"error":{"code":"invalid_resume_argv"}}'; exit 1; }
                    echo '{"result":{}}' ;;
  "pane process-info") p="$4"
                    if [[ -e "$R/exited-$p" ]]; then echo '{"result":{"process_info":{"foreground_processes":[{"argv":["zsh"]}]}}}'
                    else python3 -I -c 'import json, sys; print(json.dumps({"result": {"process_info": {"foreground_processes": [{"argv": open(sys.argv[1]).read().splitlines(), "cwd": sys.argv[2]}]}}}))' "$R/argv-$p" "$R/u"; fi ;;
  "pane send-keys") [[ "$*" != *"ctrl+c ctrl+c"* ]] || touch "$R/exited-$3" ;;
  *)                echo '{"result":{}}' ;;
esac
EOF
# gh fails as gh off the network does, so no upgrade below reads the real GitHub.
printf '#!/bin/sh\nexit 1\n' > "${STUB_BIN}/gh"
chmod +x "${STUB_BIN}/herdr" "${STUB_BIN}/gh"

# project <dir> — a git project at <dir>, its config empty, story a1 (env: [FAKE_SECRET]) on its board.
project() {
  mkdir -p "$1/.claude/swarm" "$1/docs/stories" "$1/docs/epics"
  git -C "$1" init -q
  : > "$1/.claude/swarm/config"
  printf '%s\n' --- "status: ready" "kind: code" "epic: e" "env: [FAKE_SECRET]" --- "" "# a1" > "$1/docs/stories/a1.md"
}
PROJ="${ROOT}/p"; project "${PROJ}"
# sw <cwd> <arg>... — swarm.sh <arg>... from <cwd>, as the lead in herdr pane w:lead runs it, with the
# stubs first on PATH, FAKE_SECRET lead-secret (the value the story's env: passes on), naps cut short,
# and /bin/sh as the agents' shell (it reads the env line the pane run types); XENV's NAME=value words
# join that environment.
sw() {
  local d="$1"; shift
  (cd "${d}" && env -u SWARM_PROJECT PATH="${STUB_BIN}:${PATH}" HOME="${ROOT}/home" HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:lead \
    FAKE_SECRET=lead-secret SWARM_AGENT_SHELL=/bin/sh SWARM_SLEEP_SCALE=0.01 ${XENV[@]+"${XENV[@]}"} bash "${SWARM}" "$@")
}
XENV=()
# start <role> — `swarm.sh agent t<n> a1 $PROJ <role> ROOT/brief.md`, in a tab of its own (so its pane
# is w:1), from PROJ, or from START_CWD with SWARM_PROJECT naming PROJ; $PROJ's config sets
# builder_subagent_model to $SUBAGENT when set. Sets start_out (stdout and stderr) and start_rc.
TABS=0
start() {
  : > "${LOG}"; rm -f "${ROOT}/n" "${ROOT}/brief-at" "${ROOT}/env-w:1"; TABS=$((TABS + 1))
  if [[ -n "${SUBAGENT:-}" ]]; then echo "builder_subagent_model = ${SUBAGENT}" > "${PROJ}/.claude/swarm/config"; else : > "${PROJ}/.claude/swarm/config"; fi
  start_rc=0
  start_out="$([[ -z "${START_CWD:-}" ]] || XENV+=(SWARM_PROJECT="${PROJ}")
    sw "${START_CWD:-${PROJ}}" agent "t${TABS}" a1 "${PROJ}" "$1" "${ROOT}/brief.md" 2>&1)" || start_rc=$?
}
# line <first words> — herdr's logged call, its --seq shown as N; seq_of — the report's --seq.
line() { grep "^$1 " "${LOG}" | sed -E 's/ $//; s/--seq [0-9]+/--seq N/' || true; }
seq_of() { sed -nE 's/^pane report-agent .*--seq ([0-9]+) .*/\1/p' "${LOG}"; }
# order — the calls that open a pane, start the agent, report it, send its brief and close a pane, in order.
order() {
  awk '/^tab create / { print "pane opened" } /^agent start / { print "agent start" } /^pane report-agent / { print "pane report-agent" }
       /^agent prompt / { print "brief" } /^pane close / { print "pane close" }' "${LOG}" | paste -sd'|' -
}
sid() { line 'agent start' | sed -E 's/.* -- --session-id ([^ ]+).*/\1/'; }   # the session the start minted
launched() { sed -n "s/^$1=//p" "${ROOT}/env-w:1" 2>/dev/null; }   # <name> — its value in the started agent's environment

# quoted <argv file> — its arguments on one line, quoted as the herdr stub quotes them; nothing with no file.
quoted() { [[ ! -e "$1" ]] || while IFS= read -r a; do printf '%q ' "${a}"; done < "$1" | sed 's/ $//'; }
# want_report — what the agent start line calls for: a report that is idle, with its session id, then
# the words that start the restore (shown as <starter>) and claude with its launch flags, --session-id
# as --resume; and, run as herdr would, claude with those flags, from that session's .argv.
want_report() {
  local l id; l="$(line 'agent start')"; l="${l#* -- --session-id }"; id="${l%% *}"
  echo "pane report-agent w:1 --source swarm --agent claude --state idle --seq N --agent-session-id ${id} -- <starter> claude --resume ${l}|runs claude --resume ${l} from ${RDIR}/${id}.argv"
}
# got_report — herdr's logged report in want_report's form, and what restoring from it ran.
got_report() {
  restore
  echo "$(line 'pane report-agent' | sed -E 's/ -- .* claude --resume / -- <starter> claude --resume /')|runs claude $(quoted "${ROOT}/claude.argv") from $(var SWARM_RESUME)"
}
# settings_env <argv file> — the env --settings sets, as sorted NAME=value words, from its JSON.
settings_env() {
  python3 -c '
import json, sys
a = open(sys.argv[1]).read().split("\n")
print(" ".join("%s=%s" % kv for kv in sorted(json.loads(a[a.index("--settings") + 1])["env"].items())))' "$1"
}
# restore — run the reported resume command as herdr does after a restart: from the agent's folder, in
# the user's whole environment (FAKE_SECRET, the story's name, as restored-value; LEAK_TOKEN and
# AWS_SECRET_ACCESS_KEY too), with herdr's variables for pane w:5 (HERDR_TAB_ID left empty), and a
# claude stub on PATH that writes its argv to claude.argv and its environment to claude.env and exits 5.
# Any arguments go before the command: NAME=value ones join that environment, and `env -u NAME` takes one
# out. REPORT, when set, is the logged report to restore from.
# Sets restore_rc, the command's exit code. A restore that fails leaves claude.argv and claude.env
# missing, for the checks to find, and its stderr in restore.err.
mkdir -p "${ROOT}/restore-bin"
cat > "${ROOT}/restore-bin/claude" <<EOF
#!/bin/sh
printf '%s\n' "\$@" > "${ROOT}/claude.argv"; /usr/bin/env > "${ROOT}/claude.env"; echo run >> "${ROOT}/claude.runs"; exit 5
EOF
chmod +x "${ROOT}/restore-bin/claude"
restore() {
  local cmd; cmd="${REPORT:-$(grep '^pane report-agent ' "${LOG}")}"; cmd="${cmd#* -- }"
  local args; eval "args=(${cmd})"   # the stub's own %q quoting
  rm -f "${ROOT}/claude.argv" "${ROOT}/claude.env"; restore_rc=0
  (cd "${ROOT}" && env -i PATH="${ROOT}/restore-bin:/usr/bin:/bin" HOME="${ROOT}/home" TERM=dumb FAKE_SECRET=restored-value \
    LEAK_TOKEN=leak AWS_SECRET_ACCESS_KEY=aws-leak SWARM_X=1 HERDR_ENV=1 HERDR_PANE_ID=w:5 HERDR_TAB_ID= "$@" "${args[@]}") 2> "${ROOT}/restore.err" || restore_rc=$?
}
var() { sed -n "s/^$1=//p" "${ROOT}/claude.env"; }   # <name> — its value in the restored claude's environment

# --- A builder of story a1 (env: [FAKE_SECRET]) with builder_subagent_model set: the report carries
# every launch flag, once the brief is taken up.
SUBAGENT=haiku start code
S1="$(sid)"
check "a builder starts" "0" "${start_rc}"
check "its report-agent call is idle, its session id and its launch line in resume form, and runs that line" "$(want_report)" "$(got_report)"
check "the report carries the model, effort, permission mode, merge guard and SWARM_AGENT, and the subagent model" \
  "yes|CLAUDE_CODE_SUBAGENT_MODEL=haiku CLAUDE_CODE_SUBAGENT_MODEL_FORCE=1 SWARM_AGENT=a1" \
  "$(has '--model opus --effort high --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings' "$(line 'pane report-agent')")|$(
  settings_env "${RDIR}/${S1}.argv")"
check "the .argv file under the resume folder is the reported command, one argument a line" \
  "$(line 'pane report-agent' | sed 's/.* -- //')" "$(quoted "${RDIR}/${S1}.argv")"
# binary_form <session> — yes when <session>'s stored command starts with env, the absolute path of the binary
# that runs swarm.sh here (SWARMDEV_BIN, which make test sets), _restore and <session>.restore, then
# claude --resume <session>, names no python3, and left no .py; else that command.
binary_form() {
  local w=(); while IFS= read -r a; do w+=("${a}"); done < "${RDIR}/$1.argv"
  if [[ "${w[0]}" == env && "${w[1]}" == /* && "${w[1]}" -ef "${SWARMDEV_BIN}" && "${w[*]:2:5}" == "_restore ${RDIR}/$1.restore claude --resume $1" \
    && "${w[*]}" != *python3* && ! -e "${RDIR}/$1.py" ]]; then echo yes; else echo "no: ${w[*]} | $(ls "${RDIR}")"; fi
}
check "the stored command is env and the running binary's _restore over the session's .restore, with no python3 and no .py" "yes" "$(binary_form "${S1}")"
check "the resume command is reported as soon as herdr has started the agent, before the brief" "pane opened|agent start|pane report-agent|brief" "$(order)"
check "the report's --seq is from before the brief was sent, so the hooks' later reports win" "yes" \
  "$( (($(seq_of) > 0 && $(seq_of) <= $(cat "${ROOT}/brief-at"))) && echo yes || echo "no: $(seq_of) vs $(cat "${ROOT}/brief-at")")"
check "SWARM_RESUME reaches the agent through its launch environment, never on a command line" "${RDIR}/${S1}.argv|0" \
  "$(launched SWARM_RESUME)|$(grep -c SWARM_RESUME "${LOG}" || true)"
cp "${RDIR}/${S1}.argv" "${ROOT}/a1.argv"   # the builder's resume command, for the hooks below
R1="$(grep '^pane report-agent ' "${LOG}")"   # its report, to restore it again below
BRIEF1="$(cat "${ROOT}/brief-at")"   # when its brief went, for the hooks' --seq below

# --- The builder restored: claude with its flags, in the allowlist alone, and no value written down.
# A .zshrc planted in its ZDOTDIR since an earlier restore is gone: the restore makes it afresh.
ZD="${RDIR}/${S1}.zdotdir"; mkdir -p "${ZD}"; echo "touch '${ROOT}/zshrc-ran'" > "${ZD}/.zshrc"; chmod 755 "${ZD}"
restore SWARM_GH_VIA="swarm.sh conduct"   # a via the restored pane holds, which the agent must not keep
check "restored, claude starts with --resume and every launch flag" "$(sed '1,/^claude$/d' "${ROOT}/a1.argv")" "$(cat "${ROOT}/claude.argv")"
check "restored, the command exits with claude's own code" "5" "${restore_rc}"
check "restored, the agent keeps the allowlist and its story's name, with the restored pane's values" \
  "${ROOT}/home|restored-value|1|w:5|${PROJ}|${RDIR}/${S1}.argv|/bin/sh|${RDIR}/${S1}.zdotdir" \
  "$(var HOME)|$(var FAKE_SECRET)|$(var SWARM_X)|$(var HERDR_PANE_ID)|$(var SWARM_PROJECT)|$(var SWARM_RESUME)|$(var SHELL)|$(var ZDOTDIR)"
check "restored, gh-shim is first on its PATH and logs its gh calls under its name, with no via" "${REPO}/bin/gh-shim:${ROOT}/restore-bin|a1|" \
  "$(var PATH | cut -d: -f1,2)|$(var SWARM_GH_CALLER)|$(var SWARM_GH_VIA)"
check "restored, its ZDOTDIR is made afresh at 0700 with its two files, the planted .zshrc gone" \
  "${S1}.zdotdir|.zprofile .zshenv|__swarm_path=\"\${PATH}\"|[[ -z \"\${__swarm_path}\" ]] || export PATH=\"\${__swarm_path}\"" \
  "$(find "${RDIR}" -name "${S1}.zdotdir" -type d -perm 700 -exec basename {} \;)|$(cd "${ZD}" && find . -type f | sed 's|^\./||' | sort | paste -sd' ' -)|$(
  cat "${ZD}/.zshenv")|$(cat "${ZD}/.zprofile")"
check "restored, the agent gets no other variable, and herdr's empty ones are unset" "" \
  "$(grep -E '^(LEAK_TOKEN|AWS_SECRET_ACCESS_KEY|HERDR_TAB_ID)=' "${ROOT}/claude.env" || true)"
check "no value is on the resume command or in the files it reads" "no|no" \
  "$(if grep -q lead-secret "${LOG}"; then echo yes; else echo no; fi)|$(if grep -rq lead-secret "${RDIR}"; then echo yes; else echo no; fi)"
# The file the stored command reads is its last word before claude.
check "the file the command reads and its .argv are the session's own, and the owner's alone (0600)" \
  "${S1}.argv $(basename "$(sed '/^claude$/,$d' "${ROOT}/a1.argv" | tail -1)")" \
  "$(find "${RDIR}" -name "${S1}.*" -perm 600 -exec basename {} \; | sort | paste -sd' ' -)"

# --- The restoring pane's shell exports a function named unset and sets a BASH_ENV that would mark
# that it ran and define one: neither runs, neither reaches the agent, and the scrub still holds.
printf '%s\n' "touch '${ROOT}/bash-env-ran'" 'unset() { :; }' > "${ROOT}/bash-env"
restore 'BASH_FUNC_unset%%=() { :; }' BASH_ENV="${ROOT}/bash-env"
check "restored, an exported function and a BASH_ENV in the pane never run and never reach the agent" "ran||no" \
  "$([[ -s "${ROOT}/claude.argv" ]] && echo ran)|$(grep -E '^(BASH_FUNC_|BASH_ENV=|LEAK_TOKEN=)' "${ROOT}/claude.env" || true)|$(
  [[ -e "${ROOT}/bash-env-ran" ]] && echo yes || echo no)"

# --- A ZDOTDIR that is no folder of this user's stops the restore before claude starts: a link to a
# folder in its place. A folder another user owns, which a test cannot make without root, is
# cmd/swarm/restore_run_test.go's TestRestoreRunOtherUser.
mkdir -p "${ROOT}/elsewhere"; rm -rf "${ZD}"; ln -s "${ROOT}/elsewhere" "${ZD}"
restore
check "a link in the ZDOTDIR's place stops the restore, saying so, and claude never starts" "no|yes" \
  "$([[ -e "${ROOT}/claude.argv" ]] && echo yes || echo no)|$(has "${ZD} is not a folder of this user's, so the agent is not restored" "$(cat "${ROOT}/restore.err")")"
check "and the command exits 1" "1" "${restore_rc}"
rm -f "${ZD}"
restore
check "the same restore with the link gone starts claude" "yes" "$([[ -s "${ROOT}/claude.argv" ]] && echo yes || echo no)"

# --- A start refused because the name's holder still works (a1 in pane w:9, which a tab record of
# this project names, its session S1 busy): no resume file written or changed.
before="$(cd "${RDIR}" && find . -type f | sort | xargs cat)"; n="$(find "${RDIR}" -type f | wc -l)"
echo "w:9 a1" > "${PROJ}/.swarm/state/busy"; echo "a1 w:9 working" > "${ROOT}/agents"
echo "[{\"sessionId\":\"${S1}\",\"status\":\"busy\"}]" > "${ROOT}/busy.json"
XENV=(CLAUDE_STUB_AGENTS="${ROOT}/busy.json"); start code; XENV=(); rm -f "${ROOT}/agents" "${PROJ}/.swarm/state/busy"
check "a start refused for a busy name writes no resume file and leaves the live agent's as they were" "1|yes|${n}|same|" \
  "${start_rc}|$(has "swarm: a1: an agent with this name is still working" "${start_out}")|$(find "${RDIR}" -type f | wc -l)|$(
  [[ "$(cd "${RDIR}" && find . -type f | sort | xargs cat)" == "${before}" ]] && echo same || echo changed)|$(order)"

# --- A project path with ", \ and ': the start goes ahead, --settings is still JSON, and the path is
# in no resume argument, only in the file the command reads.
P1="${PROJ}"; PROJ="${ROOT}/p\"q\\r's"; project "${PROJ}"
start code
S2="$(sid)"
check "a project path with \", \\ and ' starts as any other" "0" "${start_rc}"
check "its --settings is JSON a real encoder wrote" "SWARM_AGENT=a1" "$(settings_env "${RDIR}/${S2}.argv")"
check "its resume command holds no project path" "0" "$(grep -cF "${ROOT}/p\"q" "${RDIR}/${S2}.argv" || true)"
restore
check "restored, it is in its project, with that path" "${PROJ}|${RDIR}/${S2}.zdotdir" "$(var SWARM_PROJECT)|$(var ZDOTDIR)"
PROJ="${P1}"

# --- A pane with no PATH at all: the agent's is the shim's folder alone, with no empty entry (which would
# mean the cwd). Only a claude in that folder can start then, so this start's plugin is a copy, and the
# stub goes beside its gh once the start, which finds claude there too, is over.
mkdir -p "${ROOT}/shimmed/internal/agentenv"; cp -R "${REPO}/bin" "${REPO}/.claude-plugin" "${ROOT}/shimmed/"
cp "${REPO}/internal/agentenv/lists.txt" "${ROOT}/shimmed/internal/agentenv/"   # the names an agent keeps, which swarm.sh reads
SWARM="${ROOT}/shimmed/bin/swarm.sh" start code
[[ "${start_rc}" -eq 0 ]] || { echo "the plugin copy's start failed: ${start_out}"; exit 1; }
cp "${ROOT}/restore-bin/claude" "${ROOT}/shimmed/bin/gh-shim/claude"
restore env -u PATH
check "restored from a pane with no PATH, its PATH is the shim's folder, with no empty entry" "${ROOT}/shimmed/bin/gh-shim" "$(var PATH)"

# --- Two sessions of one name (an older a1 and the live a1): restoring the old one leaves the
# live one's ZDOTDIR alone. And four restores of one session at once all start claude.
start code; R3="$(grep '^pane report-agent ' "${LOG}")"; S3="$(sid)"
REPORT="${R3}" restore; Z3="$(var ZDOTDIR)"; if [[ -d "${Z3}" ]]; then echo "live" > "${Z3}/.zcompdump"; fi
REPORT="${R1}" restore
check "restoring an older session of the same name leaves the live session's ZDOTDIR as it was" "live|${RDIR}/${S3}.zdotdir|${RDIR}/${S1}.zdotdir" \
  "$(cat "${Z3}/.zcompdump" 2>/dev/null)|${Z3}|$(var ZDOTDIR)"
: > "${ROOT}/claude.runs"
for i in 1 2 3 4; do REPORT="${R1}" restore & done; wait
check "four restores of one session at once all start claude, and leave its ZDOTDIR its two files" "4|.zprofile .zshenv" \
  "$(grep -c run "${ROOT}/claude.runs")|$(cd "${RDIR}/${S1}.zdotdir" && find . -type f | sed 's|^\./||' | sort | paste -sd' ' -)"

# --- A json.py in the folder swarm.sh runs from stands in for nothing: --settings is still written by
# the stdlib's json, and the planted one never runs.
mkdir -p "${ROOT}/evil-start"; printf '%s\n' "open('${ROOT}/start-json-ran', 'w').close()" "raise ImportError('planted')" > "${ROOT}/evil-start/json.py"
START_CWD="${ROOT}/evil-start" start code
check "a json.py where swarm.sh runs never stands in for the stdlib's: the start writes --settings, the file never runs" \
  "0|SWARM_AGENT=a1|no" "${start_rc}|$(settings_env "${RDIR}/$(sid).argv")|$([[ -e "${ROOT}/start-json-ran" ]] && echo yes || echo no)"

# --- A start whose brief is not taken up: it fails, but its pane already has the guarded command.
touch "${ROOT}/briefnottaken"; start code; rm -f "${ROOT}/briefnottaken"
check "a start whose brief is not taken up fails, and its pane still has its guarded resume command" \
  "1|pane opened|agent start|pane report-agent|brief|$(want_report)" "${start_rc}|$(order)|$(got_report)"

# --- The fallback reviewer: its extra denied tools are in the report too.
start review-fallback
check "the fallback reviewer's report-agent call is its launch line in resume form" "0|$(want_report)" "${start_rc}|$(got_report)"
check "its report runs it on sonnet, and denies the file tools, commit and push" "yes" \
  "$(has '--model sonnet --effort high --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) Edit Write NotebookEdit Bash\(git\ commit:\*\) Bash\(git\ push:\*\) --settings' "$(line 'pane report-agent')")"

# --- A codex agent: herdr resumes nothing of it, so nothing is reported, and it has no SWARM_RESUME.
XENV=(CODEX_HOME="${ROOT}/codex"); start codex; XENV=()
check "a codex agent starts, with no report-agent call and no SWARM_RESUME" "0|pane opened|agent start|brief|" \
  "${start_rc}|$(order)|$(launched SWARM_RESUME)"

# --- herdr too old to keep a resume command, or naming no version: refused before any pane opens.
XENV=(HERDR_VERSION=0.9.1); start code; XENV=()
check "a herdr older than 0.9.2 fails the start, saying so, before a pane opens" "1|yes|" \
  "${start_rc}|$(has "swarm: swarm.sh needs herdr 0.9.2 or later, or a restart brings agents back without their guards, and herdr --version says 'herdr 0.9.1'." "${start_out}")|$(order)"
XENV=(HERDR_VERSION=unknown); start code; XENV=()
check "a herdr that names no version fails the start too" "1|yes|" "${start_rc}|$(has "herdr --version says 'herdr unknown'" "${start_out}")|$(order)"

# --- A policy read that fails: refused before any pane opens, never a start with no model.
start no-such-role
check "a policy read that fails fails the start, saying so, before a pane opens" "1|yes|" \
  "${start_rc}|$(has "a1: swarm.sh policy no-such-role gave no model and effort (see above); nothing was started" "${start_out}")|$(order)"

# --- claude's version must lead its --version output: a warning that names a newer version first is
# no version. The oldest version swarm.sh takes is itself taken.
XENV=(CLAUDE_STUB_VERSION=$'(node:42) DeprecationWarning: x 9.9.9 is deprecated\n2.1.300 (Claude Code)'); start code; XENV=()
check "a --version whose first line is a warning naming a newer version does not pass for the version" "1|yes|" \
  "${start_rc}|$(has "claude --version says '(node:42) DeprecationWarning: x 9.9.9 is deprecated'" "${start_out}")|$(order)"
XENV=(CLAUDE_STUB_VERSION='2.1.145 (Claude Code)'); start code; XENV=()
check "a --version that leads with the oldest version swarm.sh takes (2.1.145) passes" "0" "${start_rc}"

# --- A resume command herdr would refuse: refused before any pane opens, naming why. The Claude config
# folder, which holds the file the command reads, is the part of it a start takes from outside. The
# refusal names the command by its first word, STARTS.
STARTS="$(head -1 "${ROOT}/a1.argv")"
REFUSE="swarm: a1: herdr would refuse the command that resumes the agent after a restart:"
XENV=(CLAUDE_CONFIG_DIR="${ROOT}/it's"); start code; XENV=()
check "an argument with an apostrophe fails the start, naming it, before a pane opens" "1|yes|yes|" \
  "${start_rc}|$(has "${REFUSE} ${STARTS} ${ROOT}/it's/swarm-dev/resume/" "${start_out}")|$(has " has an apostrophe" "${start_out}")|$(order)"
XENV=(CLAUDE_CONFIG_DIR="${ROOT}/cr"$'\r'"dir"); start code; XENV=()
check "an argument with a control character fails the start, naming it, before a pane opens" "1|yes|" \
  "${start_rc}|$(has "${REFUSE} ${STARTS} has a control character" "${start_out}")|$(order)"

# --- swarm.sh upgrade gives a running Claude agent the same resume command, with the flags its claude
# runs with (herdr pane process-info), so its own count and size limits are reached from outside: in
# project U, builder u1 (story u1, on 0.21.0) is idle in pane w:u, session su. A resume command herdr
# would refuse leaves u1 on its version before any key is sent.
U="${ROOT}/u"; project "${U}"; mkdir -p "${U}/.swarm/state" "${U}/.swarm/versions"
printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\n' 2026-10-20 code u1 claude sonnet high su > "${U}/.swarm/agents.tsv"
echo "w:u u1" > "${U}/.swarm/state/t"
printf '%s\n' --- "status: building" "kind: code" --- "" "# u1" > "${U}/docs/stories/u1.md"
echo '[{"sessionId":"su","status":"idle"}]' > "${ROOT}/claude-agents.json"
# upgrade_with <flag>... — swarm.sh upgrade --foreground in U, u1's claude running with --session-id su
# and <flag>...; sets up_rc, up_out and keys (yes when a key was sent to u1's pane).
upgrade_with() {
  printf '%s\n' claude --session-id su "$@" > "${ROOT}/argv-w:u"; rm -f "${ROOT}/exited-w:u"
  echo 0.21.0 > "${U}/.swarm/versions/u1"; echo "u1 w:u idle su" > "${ROOT}/agents"; : > "${LOG}"
  up_rc=0; up_out="$(XENV=(CLAUDE_STUB_AGENTS="${ROOT}/claude-agents.json" SWARM_UPGRADE_GRACE_MS=200 SWARM_UPGRADE_WAIT_MS=20000)
    sw "${U}" upgrade --foreground 2>&1)" || up_rc=$?
  rm -f "${ROOT}/agents"; if grep -q '^pane send-keys w:u ' "${LOG}"; then keys=yes; else keys=no; fi
}
UREFUSE="u1: left on 0.21.0: herdr would refuse its resume command"
# shellcheck disable=SC2046 # one flag per number
upgrade_with $(seq 58)
check "a resume command of 65 arguments is refused before any key is sent" "1|yes|no" "${up_rc}|$(has "${UREFUSE} (65 arguments, more than 64)" "${up_out}")|${keys}"
# shellcheck disable=SC2046 # one flag per number
upgrade_with $(seq 57)
check "one of 64 arguments is taken: the agent is moved" "0|yes|yes" "${up_rc}|$(has "u1: 0.21.0 -> " "${up_out}")|${keys}"
# 8 KiB counts the command joined, a separator between arguments: two flags that bring it to 8193 bytes
# are refused, and one byte less is taken. base is the bytes before its flags, a separator after each
# argument, from the .argv the move above wrote.
base="$(sed '/^--resume$/{n;q;}' "${RDIR}/su.argv" | LC_ALL=C wc -c | tr -d ' ')"
A="$(printf 'a%.0s' $(seq 4000))"; B="$(printf 'b%.0s' $(seq $((8193 - base - 4000 - 1))))"
upgrade_with "${A}" "${B}"
check "a resume command of 8193 bytes joined is refused before any key is sent" "1|yes|no" "${up_rc}|$(has "${UREFUSE} (8193 bytes, more than 8 KiB)" "${up_out}")|${keys}"
upgrade_with "${A}" "${B%b}"
check "one of 8192 bytes is taken: the agent is moved" "0|yes|yes" "${up_rc}|$(has "u1: 0.21.0 -> " "${up_out}")|${keys}"
# The check runs inside the binary's upgrade (internal/upgradeone, over internal/agentenv's ResumeRefusal),
# as a start's runs inside the binary's start (internal/start), so it has no failure of its own: bash's
# resume_refusal ran it as the _resume-refusal entry, which could fail as a process.

# --- herdr refuses the report, before the brief: the agent has done nothing, so its pane is closed
# and the start fails.
touch "${ROOT}/reportfail"; start code; rm -f "${ROOT}/reportfail"
check "a refused report, before the brief, closes the pane and fails the start" "1|yes|pane opened|agent start|pane report-agent|pane close" \
  "${start_rc}|$(has 'swarm: a1: herdr did not take the command that resumes the agent, so a restart would drop its guards: {"error":{"code":"invalid_resume_argv"}}' "${start_out}")|$(order)"

# --- The hooks. hook <event> <subject> <input> [unset] — run each command hooks.json gives <event>
# whose matcher finds <subject> (or that has none), as Claude Code would: through sh, with <input> on
# stdin (@S1@ in it the builder's session), CLAUDE_PLUGIN_ROOT this repo, in agent a1's session
# (SWARM_AGENT, and SWARM_RESUME a copy of the builder's resume command, fresh unless KEEP is set) in
# herdr pane w:9 (HERDR_PANE_ID), from HOOK_CWD (ROOT), less the variable <unset> names. SWARMDEV_BIN is
# the binary make test hands every test; with SLOWBIN set, the hook's first run of it takes a second,
# and with HOOK_BIN set it is that path. With PLUGIN set, CLAUDE_PLUGIN_ROOT is that copy of the plugin.
# run_hooks does the same without clearing hook.log or waiting. The herdr stub
# logs its argv to hook.log, prints a result, fails while hookfail exists and sleeps 5 s while
# hookslow does. A hook's herdr runs in the background, so its line is waited for, up to a second.
# Sets got: what was logged (--seq shown as N), then what the hooks printed and their exit code; raw,
# what was logged; and took, their milliseconds.
HOOK_LOG="${ROOT}/hook.log"; REAL_BIN="${SWARMDEV_BIN:?make test hands every test the swarm binary in SWARMDEV_BIN}"
cat > "${ROOT}/herdr-bin" <<EOF
#!/bin/sh
echo "\$*" >> "${HOOK_LOG}"; echo '{"result":{}}'
[ ! -e "${ROOT}/hookslow" ] || sleep 5
[ ! -e "${ROOT}/hookfail" ] || exit 2
EOF
cat > "${ROOT}/slowbin" <<EOF
#!/bin/sh
if [ -e "${ROOT}/slowbin-once" ]; then rm -f "${ROOT}/slowbin-once"; sleep 1; fi
exec "${REAL_BIN}" "\$@"
EOF
chmod +x "${ROOT}/herdr-bin" "${ROOT}/slowbin"
cp "${ROOT}/a1.argv" "${ROOT}/a1.argv.orig"
run_hooks() {
  local cmd v vars=() bin="${HOOK_BIN:-${REAL_BIN}}"
  [[ -z "${SLOWBIN:-}" ]] || { bin="${ROOT}/slowbin"; touch "${ROOT}/slowbin-once"; }
  for v in CLAUDE_PLUGIN_ROOT="${PLUGIN:-${REPO}}" HERDR_BIN_PATH="${ROOT}/herdr-bin" HERDR_PANE_ID=w:9 SWARM_AGENT=a1 SWARM_RESUME="${ROOT}/a1.argv" SWARMDEV_BIN="${bin}"; do
    [[ "${v%%=*}" == "${4:-}" ]] || vars+=("${v}")
  done
  while IFS= read -r cmd; do
    printed+="$(cd "${HOOK_CWD:-${ROOT}}" && printf '%s' "${3//@S1@/${S1}}" | env -u SWARM_AGENT -u HERDR_PANE_ID -u SWARM_RESUME -u SWARMDEV_BIN "${vars[@]}" sh -c "${cmd}")" || rc=$?
  done < <(python3 -c '
import json, re, sys
for entry in json.load(open(sys.argv[1]))["hooks"].get(sys.argv[2], []):
    if re.search(entry.get("matcher") or "", sys.argv[3]):
        for h in entry["hooks"]:
            print(h["command"])' "${REPO}/hooks/hooks.json" "$1" "$2")
}
hook() {
  local t0 i
  printed="" rc=0
  [[ -n "${KEEP:-}" ]] || cp "${ROOT}/a1.argv.orig" "${ROOT}/a1.argv"
  : > "${HOOK_LOG}"; t0="$(now_ms)"
  run_hooks "$@"
  took=$(($(now_ms) - t0))
  for ((i = 0; i < 10; i++)); do [[ ! -s "${HOOK_LOG}" ]] || break; sleep 0.1; done
  raw="$(cat "${HOOK_LOG}")"
  got="$(sed -E 's/--seq [0-9]+/--seq N/' <<< "${raw}")|${printed}|${rc}"
}
# as <state> <session> — what a hook reports for <state> in session <session>, with the resume command as it now stands.
as() { echo "pane report-agent --source swarm --agent claude --state $1 --seq N --agent-session-id $2 w:9 -- $(paste -sd' ' "${ROOT}/a1.argv")"; }
resumes() { sed -n '/^--resume$/{n;p;q;}' "${ROOT}/a1.argv"; }   # the session the resume command resumes
hook UserPromptSubmit "" '{"hook_event_name":"UserPromptSubmit","session_id":"@S1@","prompt":"go"}'
check "UserPromptSubmit reports working, with the resume command, printing nothing" "$(as working "${S1}")||0" "${got}"
seq1="$(sed -nE 's/.*--seq ([0-9]+).*/\1/p' <<< "${raw}")"
hook PostToolUse Bash '{"hook_event_name":"PostToolUse","session_id":"@S1@","tool_name":"Bash"}'
check "PostToolUse reports working, so an answered permission prompt no longer reads as blocked" "$(as working "${S1}")||0" "${got}"
seq2="$(sed -nE 's/.*--seq ([0-9]+).*/\1/p' <<< "${raw}")"
check "each report's --seq is later than start_agent's and than the one before" "yes" \
  "$( ((seq1 > BRIEF1 && seq2 > seq1)) && echo yes || echo "no: ${BRIEF1} ${seq1} ${seq2}")"
hook PostToolUse mcp__x__run '{"hook_event_name":"PostToolUse","session_id":"@S1@","tool_name":"mcp__x__run","tool_input":{"session_id":"t-in"},"tool_response":{"session_id":"t-out"}}'
check "the session is the input's own, never a session_id in a tool's input or response" "$(as working "${S1}")||0" "${got}"
hook Stop "" '{"hook_event_name":"Stop","session_id":"@S1@"}'
check "Stop reports idle" "$(as idle "${S1}")||0" "${got}"
hook StopFailure "" '{"hook_event_name":"StopFailure","session_id":"@S1@"}'
check "StopFailure (a turn that ended on an API error) reports idle" "$(as idle "${S1}")||0" "${got}"
hook Notification permission_prompt '{"hook_event_name":"Notification","session_id":"@S1@","notification_type":"permission_prompt"}'
check "a permission Notification reports blocked" "$(as blocked "${S1}")||0" "${got}"
hook Notification idle_prompt '{"hook_event_name":"Notification","session_id":"@S1@","notification_type":"idle_prompt"}'
check "an idle Notification reports nothing: the agent is idle, not blocked" "||0" "${got}"
# A working report whose seq is slow to come, then a blocked one: the blocked one still has the higher seq.
: > "${HOOK_LOG}"; printed="" rc=0; cp "${ROOT}/a1.argv.orig" "${ROOT}/a1.argv"
SLOWBIN=1 run_hooks PostToolUse Bash '{"hook_event_name":"PostToolUse","session_id":"@S1@","tool_name":"Bash"}'
run_hooks Notification permission_prompt '{"hook_event_name":"Notification","session_id":"@S1@","notification_type":"permission_prompt"}'
for ((i = 0; i < 30; i++)); do [[ $(grep -c . "${HOOK_LOG}") -lt 2 ]] || break; sleep 0.1; done
sw="$(sed -nE 's/.*--state working --seq ([0-9]+).*/\1/p' "${HOOK_LOG}")"; sb="$(sed -nE 's/.*--state blocked --seq ([0-9]+).*/\1/p' "${HOOK_LOG}")"
check "a working report then a blocked one keep that order: the binary takes the seq before the call forks" "yes" \
  "$([[ -n "${sw}" && -n "${sb}" && ! -e "${ROOT}/slowbin-once" ]] && ((sb > sw)) && echo yes \
    || echo "no: working ${sw:-none}, blocked ${sb:-none}, slowed binary $([[ -e "${ROOT}/slowbin-once" ]] && echo 'never ran' || echo ran)")"
hook SessionEnd clear '{"hook_event_name":"SessionEnd","session_id":"child-1","reason":"clear"}'
KEEP=1 hook SessionStart clear '{"hook_event_name":"SessionStart","source":"clear","session_id":"child-2"}'
check "a nested session's /clear (its SessionEnd, then SessionStart) moves nothing and reports nothing" "${S1}|||0" "$(resumes)|${got}"
hook SessionEnd clear '{"hook_event_name":"SessionEnd","session_id":"@S1@","reason":"clear"}'
check "the pane's own SessionEnd on a clear reports nothing and leaves a marker" "||0|${S1}" "${got}|$(cat "${ROOT}/a1.clearing")"
KEEP=1 hook SessionStart clear '{"hook_event_name":"SessionStart","source":"clear","session_id":"s-new"}'
check "SessionStart on a cleared session moves the resume command to the new id and reports idle" "s-new|$(as idle s-new)||0|gone" \
  "$(resumes)|${got}|$([[ -e "${ROOT}/a1.clearing" ]] && echo left || echo gone)"
KEEP=1 hook Stop "" '{"hook_event_name":"Stop","session_id":"@S1@"}'
check "after a clear, the old session reports nothing: it is no longer the pane's" "||0" "${got}"
KEEP=1 hook Stop "" '{"hook_event_name":"Stop","session_id":"s-new"}'
check "and the new one reports, under its own id" "$(as idle s-new)||0" "${got}"
hook SessionStart resume '{"hook_event_name":"SessionStart","source":"resume","session_id":"@S1@"}'
check "SessionStart on the pane's session resumed (after a restart) reports idle" "$(as idle "${S1}")||0" "${got}"
hook SessionStart startup '{"hook_event_name":"SessionStart","source":"startup","session_id":"@S1@"}'
check "SessionStart on startup reports nothing: start_agent reports once the brief is taken up" "||0" "${got}"
# A nested `claude -p` the agent runs from Bash: the same SWARM_AGENT, HERDR_PANE_ID and SWARM_RESUME,
# its own session.
for ev in 'UserPromptSubmit||{"hook_event_name":"UserPromptSubmit","session_id":"child-1","prompt":"x"}' \
  'Stop||{"hook_event_name":"Stop","session_id":"child-1"}' \
  'SessionStart|startup|{"hook_event_name":"SessionStart","source":"startup","session_id":"child-1"}' \
  'SessionStart|resume|{"hook_event_name":"SessionStart","source":"resume","session_id":"child-1"}' \
  'SessionEnd|prompt_input_exit|{"hook_event_name":"SessionEnd","session_id":"child-1","reason":"prompt_input_exit"}'; do
  IFS='|' read -r e sub in <<< "${ev}"
  hook "${e}" "${sub}" "${in}"
  check "a nested session's ${e}${sub:+ (${sub})} reports nothing and leaves the resume command at the agent's session" "||0|${S1}" "${got}|$(resumes)"
done
hook SessionEnd prompt_input_exit '{"hook_event_name":"SessionEnd","session_id":"@S1@","reason":"prompt_input_exit"}'
check "SessionEnd on a quit releases the pane" "pane release-agent --source swarm --agent claude --seq N w:9||0" "${got}"
hook SessionEnd other '{"hook_event_name":"SessionEnd","session_id":"@S1@","reason":"other"}'
check "SessionEnd as the pane dies (a herdr restart) releases nothing, keeping the resume command" "||0" "${got}"
# No binary, or one SWARMDEV_BIN names that is not there: the hook reports nothing, prints nothing on
# either stream and exits 0. A copy of the plugin with no swarm at its root, SWARMDEV_BIN unset, never
# builds or fetches one: gh, go and curl stubs first on PATH log any call. Then the copy gets a swarm,
# which a SWARMDEV_BIN naming no file must not fall back to.
mkdir -p "${ROOT}/plugin" "${ROOT}/fetch-stubs"
cp -R "${REPO}/hooks" "${REPO}/bin" "${ROOT}/plugin/"
for t in gh go curl; do printf '#!/bin/sh\necho "%s $*" >> "%s"\nexit 1\n' "${t}" "${ROOT}/fetch-calls" > "${ROOT}/fetch-stubs/${t}"; done
chmod +x "${ROOT}/fetch-stubs/"*
PATH="${ROOT}/fetch-stubs:${PATH}" PLUGIN="${ROOT}/plugin" hook Stop "" '{"hook_event_name":"Stop","session_id":"@S1@"}' SWARMDEV_BIN 2> "${ROOT}/hook.err"
check "a plugin copy with no binary: the hook reports nothing, prints nothing and builds or fetches none" "||0||" \
  "${got}|$(cat "${ROOT}/hook.err")|$(cat "${ROOT}/fetch-calls" 2>/dev/null)"
# A link to the binary that has run already: a new copy can take seconds to start on macOS, past the wait.
ln -s "${REAL_BIN}" "${ROOT}/plugin/swarm"
HOOK_BIN="${ROOT}/no-such-swarm" PLUGIN="${ROOT}/plugin" hook Stop "" '{"hook_event_name":"Stop","session_id":"@S1@"}' 2> "${ROOT}/hook.err"
check "a SWARMDEV_BIN that names no file is no binary, though the plugin has one: the hook reports nothing" "||0|" \
  "${got}|$(cat "${ROOT}/hook.err")"
# A binary from before _agent-idle exits without reading its stdin, saying so on stderr. The hook drops
# that stderr and reports nothing. With SIGPIPE ignored, a write into the closed pipe gets an error,
# which the hook must not print: an input past the pipe's 64 KB buffer makes the write fail every run,
# not only when the binary happens to exit first (the race that made diff_run_test.sh's hook_idle_stale
# fixture flaky). That write is this test's printf, whose own error is dropped, so the hook's exit is
# read from PIPESTATUS.
printf '#!/bin/sh\necho "swarm: the binary has no command %s" >&2\nexit 2\n' "'\$1'" > "${ROOT}/stale-bin"; chmod +x "${ROOT}/stale-bin"
: > "${HOOK_LOG}"; cp "${ROOT}/a1.argv.orig" "${ROOT}/a1.argv"
pad="$(head -c 70000 /dev/zero | tr '\0' x)"
stale_out="$( (trap '' PIPE; set +e; printf '{"hook_event_name":"Stop","session_id":"%s","pad":"%s"}' "${S1}" "${pad}" 2> /dev/null \
  | env CLAUDE_PLUGIN_ROOT="${REPO}" HERDR_BIN_PATH="${ROOT}/herdr-bin" HERDR_PANE_ID=w:9 SWARM_AGENT=a1 \
    SWARM_RESUME="${ROOT}/a1.argv" SWARMDEV_BIN="${ROOT}/stale-bin" sh "${REPO}/hooks/agent-state.sh" idle 2>&1 > /dev/null
  echo "exit ${PIPESTATUS[1]}") )"
for ((i = 0; i < 10; i++)); do [[ ! -s "${HOOK_LOG}" ]] || break; sleep 0.1; done
check "a stale binary that reads no stdin, with SIGPIPE ignored: the hook reports nothing, prints nothing on stderr and exits 0" \
  "|exit 0" "$(cat "${HOOK_LOG}")|${stale_out}"
# An _agent-idle from before the hook lost its sh path prints sh, and exits 0, for a release or a
# /clear. That is no report: the hook starts no herdr and leaves the resume command as it was.
printf '#!/bin/sh\necho sh\n' > "${ROOT}/old-bin"; chmod +x "${ROOT}/old-bin"
HOOK_BIN="${ROOT}/old-bin" hook SessionEnd prompt_input_exit '{"hook_event_name":"SessionEnd","session_id":"@S1@","reason":"prompt_input_exit"}' 2> "${ROOT}/hook.err"
check "an older _agent-idle that prints sh for a release: the hook reports nothing, prints nothing and keeps the resume command" \
  "||0||${S1}" "${got}|$(cat "${ROOT}/hook.err")|$(resumes)"
hook Stop "" '{"hook_event_name":"Stop"}'
check "a report with no session id reports nothing: it cannot be told from a nested session's" "||0" "${got}"
hook Stop "" '{"hook_event_name":"Stop","session_id":"@S1@"}' SWARM_RESUME
check "with no resume command recorded, nothing reports: the pane's session is not known" "||0" "${got}"
hook UserPromptSubmit "" '{"hook_event_name":"UserPromptSubmit","session_id":"@S1@","prompt":"go"}' SWARM_AGENT
check "outside a swarm agent's session (no SWARM_AGENT), the hooks report nothing" "||0" "${got}"
hook Stop "" '{"hook_event_name":"Stop","session_id":"@S1@"}' HERDR_PANE_ID
check "outside a herdr pane, the hooks report nothing" "||0" "${got}"
touch "${ROOT}/hookfail"; hook UserPromptSubmit "" '{"hook_event_name":"UserPromptSubmit","session_id":"@S1@","prompt":"go"}'; rm -f "${ROOT}/hookfail"
check "a herdr that fails never fails the hook, which would block the prompt" "$(as working "${S1}")||0" "${got}"
touch "${ROOT}/hookslow"; hook UserPromptSubmit "" '{"hook_event_name":"UserPromptSubmit","session_id":"@S1@","prompt":"go"}'; rm -f "${ROOT}/hookslow"
check "a herdr that hangs holds no prompt: the hook returns at once, its call made" \
  "$(as working "${S1}")||0|fast" "${got}|$( ((took < 2000)) && echo fast || echo "${took} ms")"
check "every state hook has a timeout of at most 30 seconds" "" "$(python3 -c '
import json, sys
for event, entries in json.load(open(sys.argv[1]))["hooks"].items():
    for e in entries:
        for h in e["hooks"]:
            if "agent-state.sh" in h["command"] and not 0 < h.get("timeout", 0) <= 30:
                print(event)' "${REPO}/hooks/hooks.json")"

[[ "${fails}" -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
