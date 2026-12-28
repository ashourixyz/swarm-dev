#!/usr/bin/env bash
# upgrade_test.sh — swarm.sh upgrade <epic> moves a running epic's agents to this version: it asks the
# idle conductor for a handover first, then restarts each idle builder and last the conductor in its own
# pane: ctrl+c twice at once, a clean environment whose PATH starts at this version's bin (older
# versions' roots gone, one under the plugin cache's swarm-dev-pre too, a shared folder kept), and
# herdr agent start --resume <herdr's session> with the flags its claude ran with (--session-id or an older --resume dropped; an npm install's node
# .../claude-code/cli.js too), in a project whose path holds a space. It tells each the new swarm.sh
# path, and the conductor to carry on. A dirty worktree is left as it was. A busy builder is never sent
# a key: idle ones after it go first, it is restarted once idle, and one still busy at the end of the
# wait is named as left on its old version. One whose session is gone, or whose pane herdr no longer
# lists, is skipped as closed: named once on a skipped (closed) line, never touched, and counted neither
# moved nor left; a closed pane is found through its tab record, a conductor's reading `conductor`; a
# new agent under a skipped one's name, in another pane, is moved after all. An agent whose newest
# record is codex is left alone. One that cannot be told the new path stays on its old version; a
# restart that fails once claude has exited says how to resume it; a second run skips the agents already
# on this version. A busy conductor gets the request in its inbox. A conductor already on this version
# is paused while its builders restart, then told to carry on; builders it starts before the handover
# are restarted too. A conductor whose env: names are refused is asked for nothing; one with no handover
# by the end of the wait, or still busy after writing it, gets a note (a prompt when idle) to carry on
# as before, and is named; either way its builders are held. Round 3: idle is read from the pane's
# current session; each restarted agent's resume command goes to herdr and it hears its background
# commands were stopped; unreadable process-info leaves an agent alone; a claude that ignores ctrl+c
# gets the resume hint; a conductor whose restart fails before its claude exits is told to carry on; one
# whose session goes after the request is named at once; the conductor hears which builders were
# restarted, which left and which were skipped as closed. Rounds: a busy conductor asked in its inbox is
# asked again by prompt once idle, and its late handover still moves it and its builders. An empty
# version record reads as unknown, and no message file is left behind. upgrade_detached_test.sh and
# upgrade_backlog_test.sh hold the rest of its cases. claude and herdr are stubs on PATH
# (upgrade_fixture.sh).
# shellcheck disable=SC2034,SC2153,SC2154 # upgrade_fixture.sh runs SWARM, and sets rc, P and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
H="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${H}"' EXIT
export CLAUDE_CONFIG_DIR="${H}/claude-config" CLAUDE_PROJECTS_DIR="${H}/claude-config/projects"
# shellcheck source=upgrade_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/upgrade_fixture.sh"
# The release this version came in, and one the agents' 0.21.0 already had: only the first is printed.
printf '[{"name":"v%s","commit":{"sha":"tnew"}},{"name":"v0.21.0","commit":{"sha":"told"}}]\n' "${NEW}" > "${H}/gh/tags"
python3 -c 'import json, sys; print(json.dumps([{"html_url": "https://github.com/o/r/pull/9", "merge_commit_sha": "tnew",
  "body": "Release.\n\n## What every project gets on upgrade\n\n- upgrade prints what changed\n\n## Docs\n\nnone\n"}]))' > "${H}/gh/pulls-tnew"
# restored <session> — run <session>.argv, its stored resume command, as herdr would after a restart, with
# PROVIDER_KEY (agent_env's name) set to restored-key in its pane and a claude stub on PATH that keeps its
# arguments and environment and exits 5. Prints claude's arguments, SWARM_RESUME, PROVIDER_KEY and the
# command's exit code. Whatever program the command names, claude must start.
mkdir -p "${H}/restore-bin"
printf '#!/bin/sh\necho "$*" > "%s"; env > "%s"; exit 5\n' "${H}/restored.argv" "${H}/restored.env" > "${H}/restore-bin/claude"
chmod +x "${H}/restore-bin/claude"
restored() {
  local a args=() code=0; rm -f "${H}/restored.argv" "${H}/restored.env"
  while IFS= read -r a; do args+=("${a}"); done < "${CLAUDE_CONFIG_DIR}/swarm-dev/resume/$1.argv"
  (cd "${H}" && env -i PATH="${H}/restore-bin:/usr/bin:/bin" HOME="${H}" PROVIDER_KEY=restored-key ${args[@]+"${args[@]}"}) || code=$?
  echo "claude $(cat "${H}/restored.argv")|$(grep '^SWARM_RESUME=' "${H}/restored.env")|$(grep '^PROVIDER_KEY=' "${H}/restored.env")|${code}"
}
# reported <pane> — its report to herdr, the words before claude that start the restore shown as <starter>.
reported() { calls "pane report-agent $1" | sed -E 's/ -- .* claude --resume / -- <starter> claude --resume /'; }
upgrade e
check "upgrade e succeeds" "0" "${rc}"
# If upgrade stops printing what changed since its agents' version, or prints it after it moved one,
# a lead keeps working around gaps the release closed: this goes red.
check "before it moves any agent, it prints what changed since 0.21.0: this version's section, under its version" \
  "What changed from 0.21.0 to ${NEW}:||## v${NEW}||  - upgrade prints what changed||Release pages: https://github.com/ashourixyz/swarm-dev/releases/tag/v${NEW} https://github.com/ashourixyz/swarm-dev/releases|will move: conduct-e b1 b2" \
  "$(sed -n '/^What changed from /,/^will move:/p' "${H}/out" | paste -sd'|' -)"
n="$(grep -c '^agent list' "${LOG}")"   # 19 when each agent's pane was its own herdr read
check "herdr's agent list is read once a round, not once an agent" "yes" "$( ((n <= 8)) && echo yes || echo "no, ${n} reads")"
HANDOVER="$(ls "${P}"/.swarm/handover-e-*.md 2>/dev/null || true)"
check "the conductor wrote its handover, as asked, to .swarm/handover-e-<date>.md" "${P}/.swarm/handover-e-$(date +%F).md|PRs and rounds" \
  "${HANDOVER}|$(cat "${HANDOVER}" 2>/dev/null)"
check "handover first, then each builder and last the conductor, each told the new path once restarted" \
  "prompt w:c|keys w:b1|start b1|prompt w:b1|keys w:b2|start b2|prompt w:b2|keys w:c|start conduct-e|prompt w:c" "$(order)"
check "each restarted agent is told this version's swarm.sh path, the conductor its handover too" "3|yes" \
  "$(calls 'agent prompt' | grep -c "Its swarm.sh is ${REPO}/bin/swarm.sh: use that path")|$(has "Your handover is ${HANDOVER}. Builders restarted on swarm-dev ${NEW}: b1 b2. Left on their old version: none. Carry on" "$(calls 'agent prompt w:c')")"
check "b1 restarts with --resume of herdr's session and its launch flags, no --session-id" \
  "agent start b1 --kind claude --pane w:b1 --timeout 60000 -- --resume s1 --model sonnet --effort high --permission-mode auto --disallowedTools Bash(gh pr merge:*) --settings {\"env\":{\"SWARM_AGENT\":\"b1\"}} " \
  "$(calls 'agent start b1')"
check "b2, an npm install brought back once already, restarts with one --resume and its flags" \
  "yes|1" "$(has '-- --resume s2 --model sonnet --effort high --permission-mode' "$(calls 'agent start b2')")|$(calls 'agent start b2' | grep -o -- '--resume' | grep -c .)"
check "the conductor restarts with --resume too" "yes" "$(has '-- --resume sc --model opus' "$(calls 'agent start conduct-e')")"
check "another epic's builder, and an agent whose newest record is codex, are left alone" "" "$(grep -E 'w:x1|x1 |w:r|review-b1' "${LOG}" | grep -v '^agent list' || true)"
check "each restart's PATH starts at this version's bin, both older versions' roots gone, swarm-dev-pre's too, a shared folder kept" "yes|0|0|1" \
  "$(has "export PATH=$(printf %q "${REPO}/bin"):" "$(cat "${H}/launch-w:b1")")|$(grep -c 'old/0.21.0' "${H}/launch-w:b1" || true)|$(grep -cF "${PRE}" "${H}/launch-w:b1" || true)|$(grep -c "${H}/shared" "${H}/launch-w:b1" || true)"
check "the resume command is this version's, with --resume" "yes" \
  "$(has $'claude\n--resume\ns1\n--model' "$(cat "${CLAUDE_CONFIG_DIR}/swarm-dev/resume/s1.argv")")"
RS="${CLAUDE_CONFIG_DIR}/swarm-dev/resume"
check "that command starts the running binary's _restore over s1.restore, a 0600 file, with no .py beside it" "env|yes|_restore ${RS}/s1.restore claude|s1.restore|no" \
  "$(head -1 "${RS}/s1.argv")|$([[ "$(sed -n 2p "${RS}/s1.argv")" -ef "${SWARMDEV_BIN}" ]] && echo yes || echo no)|$(sed -n '3,5p' "${RS}/s1.argv" | paste -sd' ' -)|$(
  find "${RS}" -name 's1.restore' -perm 600 -exec basename {} \;)|$([[ -e "${RS}/s1.py" ]] && echo yes || echo no)"
check "herdr gets each restarted agent's resume command, as at its start" "yes" \
  "$(has "pane report-agent w:b1 --source swarm --agent claude --state idle --seq" "$(calls 'pane report-agent w:b1')")"
check "and that command resumes its session with its flags" "yes" \
  "$(has "--agent-session-id s1 -- <starter> claude --resume s1 --model sonnet" "$(reported w:b1)")"
ran="$(restored s1)"
check "run as herdr would, s1.argv starts claude with --resume and b1's launch flags, names itself, and exits with claude's code" \
  "claude --resume s1 --model sonnet --effort high --permission-mode auto --disallowedTools Bash(gh pr merge:*) --settings {\"env\":{\"SWARM_AGENT\":\"b1\"}}|SWARM_RESUME=${CLAUDE_CONFIG_DIR}/swarm-dev/resume/s1.argv|PROVIDER_KEY=restored-key|5" \
  "${ran}"
check "each restarted agent is told its background commands, subagents and monitors were stopped" "3" "$(calls 'agent prompt' | grep -c 'stopped any background command, subagent or monitor')"
# Why agent_env exists: agents on Azure Foundry (or another provider) need its endpoint, key and
# model names (ANTHROPIC_FOUNDRY_RESOURCE, ANTHROPIC_FOUNDRY_API_KEY, ANTHROPIC_DEFAULT_*_MODEL) in
# every pane, not only builders'; without them every agent stops at its start. Boards outside
# swarm-dev and infrafactory set it, so finding it unset in those two configs is no reason to remove it.
# An upgrade restart must keep them, or a Foundry agent stops when swarm.sh upgrade restarts it.
check "agent_env's names reach the restarted agent, and its stored resume command keeps them" "yes|yes" \
  "$(has "export PROVIDER_KEY=provider-key" "$(cat "${H}/launch-w:b1")")|$(has "|PROVIDER_KEY=restored-key|" "${ran}")"
check "SWARM_RESUME reaches the restarted agent" "yes" "$(has "export SWARM_RESUME=$(printf %q "${CLAUDE_CONFIG_DIR}/swarm-dev/resume/s1.argv")" "$(cat "${H}/launch-w:b1")")"
check "it prints each agent's old and new version" "b1: 0.21.0 -> ${NEW}|b2: 0.21.0 -> ${NEW}|conduct-e: 0.21.0 -> ${NEW}" \
  "$(grep -- ' -> ' "${H}/out" | paste -sd'|' -)"
check "the dirty worktree is as it was" "${BEFORE}" "$(tree_state)"

# --- Both builders back on their old version, b1 busy past the wait, as Claude Code says though herdr
# has it idle: b1 is named, left on it and never sent a key; idle b2 after it is still restarted.
echo 0.21.0 > "${P}/.swarm/versions/b1"; echo 0.21.0 > "${P}/.swarm/versions/b2"; claude_list idle busy idle
WAIT_MS=200 upgrade e
check "a run with an agent left fails" "1" "${rc}"
check "the busy builder is never interrupted or restarted; the idle builder after it is" "pane send-keys w:b2 ctrl+c ctrl+c |b2" \
  "$(calls 'pane send-keys' | paste -sd'|' -)|$(calls 'agent start' | cut -d' ' -f3)"
check "it is named as left on its old version" "yes" "$(has 'b1: left on 0.21.0: still busy at the end of the wait' "$(cat "${H}/out")")"
check "the conductor already on this version is paused for the restarts, then told to carry on, never restarted" "1|1|yes|" \
  "$(calls 'agent prompt w:c' | grep -c 'Write a handover')|$(calls 'agent prompt w:c' | grep -c "Builders restarted on swarm-dev ${NEW}: b2. Left on their old version: b1.")|$(has "conduct-e: already on ${NEW}, told to carry on" "$(cat "${H}/out")")|$(calls 'pane send-keys w:c')"
check "b1's version is still the old one" "0.21.0" "$(cat "${P}/.swarm/versions/b1")"
check "the tally counts b2 as moved, not the conductor only told to carry on, and says the time limit ended the run" "upgrade stopped (time limit): 1 moved, 1 left (exit 1); not moved: b1" "$(tail -1 "${H}/out")"

# --- b1 reads busy (background shells), but its log says its turn is over: restarted, and told to
# start its background commands again. A log ending in a tool call with no result, and a session
# waiting on a prompt, stay busy and are left alone.
LOGDIR="${CLAUDE_PROJECTS_DIR}/p"; mkdir -p "${LOGDIR}"
entry() { printf '{"type":"assistant","message":{"model":"m","stop_reason":"%s","content":[{"type":"%s"}]}}\n' "$1" "$2"; }
entry end_turn text > "${LOGDIR}/s1.jsonl"; printf '{"type":"system","subtype":"turn_duration"}\n' >> "${LOGDIR}/s1.jsonl"
echo 0.21.0 > "${P}/.swarm/versions/b1"; echo 0.21.0 > "${P}/.swarm/versions/b2"; claude_list idle busy idle
upgrade e
check "a busy session whose turn ended is restarted and told its background commands stopped" "0|keys w:b1|start b1|prompt w:b1" \
  "${rc}|$(order | tr '|' '\n' | grep -E '(keys|start|prompt) w?:?b1|w:b1' | paste -sd'|' -)"
check "it is told its background commands were stopped" "1" "$(calls 'agent prompt w:b1' | grep -c 'stopped any background command, subagent or monitor')"
entry tool_use tool_use > "${LOGDIR}/s1.jsonl"
echo 0.21.0 > "${P}/.swarm/versions/b1"; echo 0.21.0 > "${P}/.swarm/versions/b2"
WAIT_MS=200 upgrade e
check "a log ending in a tool call with no result is busy, and b1 is left alone" "pane send-keys w:b2 ctrl+c ctrl+c " "$(calls 'pane send-keys')"
entry end_turn text > "${LOGDIR}/s1.jsonl"; claude_list idle waiting idle
echo 0.21.0 > "${P}/.swarm/versions/b1"; echo 0.21.0 > "${P}/.swarm/versions/b2"
WAIT_MS=200 upgrade e
check "a session waiting on a prompt is left alone, its log aside" "pane send-keys w:b2 ctrl+c ctrl+c " "$(calls 'pane send-keys')"
entry end_turn text > "${LOGDIR}/s1.jsonl"; printf '{"type":"user","isMeta":true,"message":{"role":"user","content":"A scheduled prompt."}}\n' >> "${LOGDIR}/s1.jsonl"; claude_list idle busy idle
echo 0.21.0 > "${P}/.swarm/versions/b1"; echo 0.21.0 > "${P}/.swarm/versions/b2"
WAIT_MS=200 upgrade e
check "a scheduled prompt after the ended turn starts a new one: b1 is busy and left alone" "pane send-keys w:b2 ctrl+c ctrl+c " "$(calls 'pane send-keys')"
entry tool_use tool_use > "${LOGDIR}/s1.jsonl"; entry end_turn text | sed 's/^{/{"isSidechain":true,/' >> "${LOGDIR}/s1.jsonl"; claude_list idle busy idle
echo 0.21.0 > "${P}/.swarm/versions/b1"; echo 0.21.0 > "${P}/.swarm/versions/b2"
WAIT_MS=200 upgrade e
check "a subagent's ended turn after the parent's tool call is not the session's: b1 is busy and left alone" "pane send-keys w:b2 ctrl+c ctrl+c " "$(calls 'pane send-keys')"
rm -rf "${LOGDIR}"

# --- Both back on their old version, b1 busy for Claude Code's first reads: idle b2 goes first, and
# b1 is waited for and restarted once idle.
echo 0.21.0 > "${P}/.swarm/versions/b1"; echo 0.21.0 > "${P}/.swarm/versions/b2"; claude_list idle busy idle
printf '#!/bin/sh\nsed -i.bak "s/busy/idle/" "%s"\n' "${H}/claude.json" > "${H}/onstart-b2"; chmod +x "${H}/onstart-b2"   # b1 goes idle once b2 is back
upgrade e
check "the busy builder is waited for, the idle one restarted first, and both are restarted" "0|prompt w:c|keys w:b2|start b2|prompt w:b2|keys w:b1|start b1|prompt w:b1|prompt w:c" \
  "${rc}|$(order)"
rm -f "${H}/onstart-b2"

# --- A restarted builder that cannot be told the new path stays on its old version, for a second run.
echo 0.21.0 > "${P}/.swarm/versions/b2"; claude_list idle idle idle; touch "${H}/promptfail"
echo "${NEW}" > "${P}/.swarm/versions/b1"
WAIT_MS=200 upgrade e
check "the run fails, and b2 is still on its old version" "1|0.21.0" "${rc}|$(cat "${P}/.swarm/versions/b2")"
check "the message file of the failed tell is gone" "" "$(find "${H}/tmp" -name 'swarm-upgrade.*')"
rm -f "${H}/promptfail"

# --- A restart that fails once claude has exited (the clean shell never comes) says how to resume it.
touch "${H}/envfail"
upgrade e
check "the failed restart keeps the pane and names the session and folder to resume it in" "1|yes|" \
  "${rc}|$(has "b2: not started again; if pane w:b2 shows a shell, claude --resume s2, run in ${H}/wt w:b2, brings the session back" "$(cat "${H}/out")")|$(calls 'pane close')"
check "and its summary line carries that resume hint" "1" \
  "$(grep -c "^b2: left on 0.21.0: .*; not started again; if pane w:b2 shows a shell, claude --resume s2, run in ${H}/wt w:b2, brings the session back$" "${H}/out")"
rm -f "${H}/envfail" "${H}/exited-w:b2"   # b2 resumed by hand, as the hint says

# --- process-info that cannot be read leaves the agent alone; a claude that ignores ctrl+c gets the resume hint.
echo 0.21.0 > "${P}/.swarm/versions/b2"; claude_list idle idle idle; touch "${H}/pifail"
upgrade e
check "with process-info unreadable b2 is named and sent no key" "1|yes|" \
  "${rc}|$(has 'b2: herdr pane process-info could not be read, so it is left as it is' "$(cat "${H}/out")")|$(calls 'pane send-keys w:b2')"
rm -f "${H}/pifail"; touch "${H}/noexit"
upgrade e
check "a claude that does not exit is named, with the resume hint" "1|yes|yes" \
  "${rc}|$(has 'b2: claude did not exit on ctrl+c, left on 0.21.0' "$(cat "${H}/out")")|$(has 'b2: not started again; if pane w:b2 shows a shell, claude --resume s2' "$(cat "${H}/out")")"
rm -f "${H}/noexit"

# --- Of three agents, b1's Claude session is gone: it is skipped as closed before the first round,
# named once, never waited on, sent a key or restarted, and counted neither moved nor left; the
# other two are restarted and the run succeeds.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
echo '[{"sessionId":"sc","status":"idle"},{"sessionId":"s2","status":"idle"}]' > "${H}/claude.json"
upgrade e
check "a gone session is skipped as closed, named once, and the other two restart" "0|1|1|start b2|start conduct-e" \
  "${rc}|$(grep -cx 'skipped (closed): b1' "${H}/out")|$(grep -c 'skipped (closed)' "${H}/out")|$(order | tr '|' '\n' | grep '^start' | paste -sd'|' -)"
check "b1 is sent no key and no wait, has no line of its own, and counts neither moved nor left" "|0|upgrade done: 2 moved, 0 left (exit 0)" \
  "$(calls 'pane send-keys w:b1'; calls 'agent wait w:b1')|$(grep -c '^b1: ' "${H}/out")|$(tail -1 "${H}/out")"
check "its conductor is told b1 was skipped as closed" "1" "$(calls 'agent prompt w:c' | grep -c 'Skipped as closed: b1\. Carry on')"
# The run names the agents it will move, once, from herdr's list before the closed check, whose read of
# Claude Code's list may be slow: so the closed b1 is named there, and then on its skipped (closed) line.
# If the line were printed after the closed check, it would leave b1 out.
check "its will move: line comes before the closed check, so it names the closed b1 too" "will move: conduct-e b1 b2" "$(grep '^will move:' "${H}/out")"
# One whose session goes after the check, before its round reaches it, is skipped too, not left.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle idle idle; echo '1 s/{"sessionId":"s1","status":"idle"},//' > "${H}/flip"
upgrade e
check "a session gone by its round is skipped as closed, not left" "0|1|0|upgrade done: 2 moved, 0 left (exit 0)" \
  "${rc}|$(grep -cx 'skipped (closed): b1' "${H}/out")|$(calls 'agent start b1' | grep -c .)|$(tail -1 "${H}/out")"

# Same-name restart: b1 and b2 are skipped as closed at the check (their sessions gone). Before the
# round reaches its builders, the conductor starts a new b1 in pane w:b9 (session s9), as it writes
# its handover. That new b1 is moved, named once, and counted as moved; b2, with no replacement,
# stays skipped. If the closed markers keyed on the name alone, b1 would stay skipped.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
echo '[{"sessionId":"sc","status":"idle"},{"sessionId":"s9","status":"idle"}]' > "${H}/claude.json"; rm -f "${H}/flip" "${H}/flip2"
cp "${H}/agents" "${H}/agents.same"; cp "${P}/.swarm/state/e" "${H}/state-e.same"; cp "${P}/.swarm/agents.tsv" "${H}/agents.tsv.same"
CMD=(claude); argv b1 sonnet --session-id s9 > "${H}/argv-w:b9"
cat > "${H}/onhandover" <<EOF
#!/bin/sh
sed -i.bak 's/^b1 w:b1 s1\$/b1 w:b9 s9/' "${H}/agents"
echo 'w:b9 b1' >> "${P}/.swarm/state/e"
printf '2026-10-22\tcode\tb1\tclaude\tsonnet\thigh\ts9\n' >> "${P}/.swarm/agents.tsv"
EOF
chmod +x "${H}/onhandover"
upgrade e
rm -f "${H}/onhandover" "${H}/argv-w:b9"
cp "${H}/agents.same" "${H}/agents"; cp "${H}/state-e.same" "${P}/.swarm/state/e"; cp "${H}/agents.tsv.same" "${P}/.swarm/agents.tsv"
check "a new agent under a closed agent's name is moved, not skipped; one with no replacement stays skipped" \
  "0|1|yes|b1: 0.21.0 -> ${NEW}|1|upgrade done: 2 moved, 0 left (exit 0)" \
  "${rc}|$(grep -cx 'skipped (closed): b2' "${H}/out")|$(has 'agent start b1 --kind claude --pane w:b9' "$(calls 'agent start b1')")|$(grep -- '^b1: .* -> ' "${H}/out")|$(grep -cx 'b1: a new agent in pane w:b9 took its name after it was skipped as closed, so it is moved' "${H}/out")|$(tail -1 "${H}/out")"
check "its conductor hears b1 was restarted and only b2 skipped" "yes" \
  "$(has "Builders restarted on swarm-dev ${NEW}: b1. Left on their old version: none. Skipped as closed: b2. Carry on" "$(calls 'agent prompt w:c')")"

# A conductor writes its handover, then its session goes when b2's start runs, while b1 is still busy:
# it is skipped as closed. A new conductor then takes conduct-e's name, in pane w:c9 (session sc9),
# which herdr's list holds from the round after. It is asked for its own handover, not handed the old
# one's, and moved with b1 last; b1 goes idle once it writes it. If reopening kept the old
# conductor's handover records, the new one would never be asked.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
echo '[{"sessionId":"sc","status":"idle"},{"sessionId":"s1","status":"busy"},{"sessionId":"s2","status":"idle"}]' > "${H}/claude.json"; rm -f "${H}/flip" "${H}/flip2"
cp "${H}/agents" "${H}/agents.cond"; cp "${P}/.swarm/state/e" "${H}/state-e.cond"; cp "${P}/.swarm/agents.tsv" "${H}/agents.tsv.cond"
CMD=(claude); argv conduct-e opus --session-id sc9 > "${H}/argv-w:c9"
cat > "${H}/onstart-b2" <<EOF
#!/bin/sh
sed -i.bak 's/{"sessionId":"sc","status":"idle"},//' "${H}/claude.json"
touch "${H}/armed"
EOF
cat > "${H}/onlist" <<EOF
#!/bin/sh
sed -i.bak 's/^conduct-e w:c sc\$/conduct-e w:c9 sc9/' "${H}/agents"
echo 'w:c9 conductor' >> "${P}/.swarm/state/e"
printf '2026-10-22\tconduct\tconduct-e\tclaude\topus\thigh\tsc9\n' >> "${P}/.swarm/agents.tsv"
sed -i.bak 's/^\[/[{"sessionId":"sc9","status":"idle"},/' "${H}/claude.json"
touch "${H}/newcond"
EOF
cat > "${H}/onhandover" <<EOF
#!/bin/sh
[ -e "${H}/newcond" ] || exit 0   # the new conductor's handover, not the old one's
sed -i.bak 's/"s1","status":"busy"/"s1","status":"idle"/' "${H}/claude.json"
EOF
chmod +x "${H}/onstart-b2" "${H}/onlist" "${H}/onhandover"
upgrade e
rm -f "${H}/onstart-b2" "${H}/onlist" "${H}/onhandover" "${H}/newcond" "${H}/armed" "${H}/argv-w:c9"
cp "${H}/agents.cond" "${H}/agents"; cp "${H}/state-e.cond" "${P}/.swarm/state/e"; cp "${H}/agents.tsv.cond" "${P}/.swarm/agents.tsv"
check "a new conductor under a closed one's name is asked for its own handover, then moved with its builder" \
  "0|1|1|yes|yes|0|upgrade done: 3 moved, 0 left (exit 0)" \
  "${rc}|$(grep -cx 'conduct-e: a new agent in pane w:c9 took its name after it was skipped as closed, so it is moved' "${H}/out")|$(calls 'agent prompt w:c9' | grep -c 'Write a handover')|$(has 'agent start conduct-e --kind claude --pane w:c9' "$(calls 'agent start conduct-e')")|$(has 'agent start b1' "$(calls 'agent start b1')")|$(grep -c 'skipped (closed)' "${H}/out")|$(tail -1 "${H}/out")"

# A conductor reopened by the round's second read of herdr's list, the one after another conductor's
# handover, is asked in the next round. Every agent is in scope: conduct-e's session is gone at the
# check and its builders are on this version already; conduct-other is idle on the old one. As
# conduct-other writes its handover, a new conduct-e appears in pane w:c9 (session sc9), so the
# round's second read reopens it after the round asked for handovers. If that round did not wait,
# the run would end with the new conduct-e still on its old version.
for n in conduct-e conduct-other; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
for n in b1 b2 x1; do echo "${NEW}" > "${P}/.swarm/versions/${n}"; done
echo '[{"sessionId":"sco","status":"idle"},{"sessionId":"s1","status":"idle"},{"sessionId":"s2","status":"idle"},{"sessionId":"sx","status":"idle"}]' > "${H}/claude.json"; rm -f "${H}/flip" "${H}/flip2"
cp "${H}/agents" "${H}/agents.second"; cp "${P}/.swarm/agents.tsv" "${H}/agents.tsv.second"
echo 'conduct-other w:co sco' >> "${H}/agents"; echo 'w:co conductor' > "${P}/.swarm/state/other"
printf '2026-10-22\tconduct\tconduct-other\tclaude\topus\thigh\tsco\n' >> "${P}/.swarm/agents.tsv"
CMD=(claude); argv conduct-other opus --session-id sco > "${H}/argv-w:co"; argv conduct-e opus --session-id sc9 > "${H}/argv-w:c9"
cat > "${H}/onhandover" <<EOF
#!/bin/sh
[ ! -e "${H}/swapped" ] || exit 0   # once: at conduct-other's handover
touch "${H}/swapped"
sed -i.bak 's/^conduct-e w:c sc\$/conduct-e w:c9 sc9/' "${H}/agents"
echo 'w:c9 conductor' >> "${P}/.swarm/state/e"
printf '2026-10-22\tconduct\tconduct-e\tclaude\topus\thigh\tsc9\n' >> "${P}/.swarm/agents.tsv"
sed -i.bak 's/^\[/[{"sessionId":"sc9","status":"idle"},/' "${H}/claude.json"
EOF
chmod +x "${H}/onhandover"
cp "${P}/.swarm/state/e" "${H}/state-e.second"
upgrade
rm -f "${H}/onhandover" "${H}/swapped" "${H}/argv-w:co" "${H}/argv-w:c9" "${P}/.swarm/state/other" "${P}/.swarm/versions/conduct-other"
echo 0.21.0 > "${P}/.swarm/versions/x1"   # as it was: later cases keep x1 on the old version
cp "${H}/agents.second" "${H}/agents"; cp "${H}/state-e.second" "${P}/.swarm/state/e"; cp "${H}/agents.tsv.second" "${P}/.swarm/agents.tsv"
check "a conductor reopened by a round's second read is asked in the next round and moved" \
  "0|1|1|conduct-e: 0.21.0 -> ${NEW}|conduct-other: 0.21.0 -> ${NEW}|0|upgrade done: 2 moved, 0 left (exit 0)" \
  "${rc}|$(grep -cx 'conduct-e: a new agent in pane w:c9 took its name after it was skipped as closed, so it is moved' "${H}/out")|$(calls 'agent prompt w:c9' | grep -c 'Write a handover')|$(grep -- '^conduct-e: .* -> ' "${H}/out")|$(grep -- '^conduct-other: .* -> ' "${H}/out")|$(grep -c 'skipped (closed)' "${H}/out")|$(tail -1 "${H}/out")"

# A conductor whose session is gone at the check is skipped before it is asked: no prompt, no note,
# and its builders, with no conductor to pause, are restarted.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
echo '[{"sessionId":"s1","status":"idle"},{"sessionId":"s2","status":"idle"}]' > "${H}/claude.json"; rm -f "${H}/flip" "${H}/flip2"
upgrade e
check "a gone conductor is skipped as closed, never asked, and its builders move" "0|1||no|start b1|start b2|upgrade done: 2 moved, 0 left (exit 0)" \
  "${rc}|$(grep -cx 'skipped (closed): conduct-e' "${H}/out")|$(calls 'agent prompt w:c')|$(grep -qs 'Write a handover' "${P}/.swarm/inbox/conduct-e.md" && echo yes || echo no)|$(order | tr '|' '\n' | grep '^start' | paste -sd'|' -)|$(tail -1 "${H}/out")"

# One idle at its round's read whose session is gone by the restart's own idle check (Claude Code's
# 6th read, after the check's, two for the conductor's request, its handover's and b1's round read)
# is skipped too, not left.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle idle idle; echo '5 s/{"sessionId":"s1","status":"idle"},//' > "${H}/flip"
upgrade e
check "a session gone by its restart is skipped as closed, not left" "0|1|0|upgrade done: 2 moved, 0 left (exit 0)" \
  "${rc}|$(grep -cx 'skipped (closed): b1' "${H}/out")|$(calls 'pane send-keys w:b1' | grep -c .)|$(tail -1 "${H}/out")"

# --- review-b3 is a live Claude review agent in herdr whose story b3 is not on the board (it merged),
# and conduct-gone's epic has no file and no story. Unscoped, as merge --release --upgrade runs it,
# upgrade logs each as skipped (story gone) once, before will move:, starts nothing for it, sends it
# no key, counts it as neither moved nor left, and exits 0 once the rest move. If the skip were
# missing, each would be listed under will move:, sent keys and started again, and the first check
# and the key and start check would go red. If it skipped an agent whose story is on the board, b1
# would not move, and the last check would go red. x1 stays on the new version.
cp "${H}/agents" "${H}/agents.gone"; cp "${P}/.swarm/agents.tsv" "${H}/agents.tsv.gone"
printf 'review-b3 w:r3 s3\nconduct-gone w:cg sg\n' >> "${H}/agents"
printf '2026-12-10\treview\treview-b3\tclaude\tsonnet\thigh\ts3\n2026-12-10\tconduct\tconduct-gone\tclaude\topus\thigh\tsg\n' >> "${P}/.swarm/agents.tsv"
printf 'w:r3 review-b3\nw:cg conductor\n' > "${P}/.swarm/state/gone"
# Both have a claude in their pane, as a live agent does: with no skip, upgrade would send them keys and start them again.
CMD=(claude); argv review-b3 sonnet --session-id s3 > "${H}/argv-w:r3"; argv conduct-gone opus --session-id sg > "${H}/argv-w:cg"
for n in conduct-e b1 b2 review-b3 conduct-gone; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done; echo "${NEW}" > "${P}/.swarm/versions/x1"
echo '[{"sessionId":"sc","status":"idle"},{"sessionId":"s1","status":"idle"},{"sessionId":"s2","status":"idle"},{"sessionId":"sx","status":"idle"},{"sessionId":"s3","status":"idle"},{"sessionId":"sg","status":"idle"}]' > "${H}/claude.json"; rm -f "${H}/flip" "${H}/flip2"
upgrade
cp "${H}/agents.gone" "${H}/agents"; cp "${H}/agents.tsv.gone" "${P}/.swarm/agents.tsv"; rm -f "${P}/.swarm/state/gone" "${H}/argv-w:r3" "${H}/argv-w:cg" "${P}/.swarm/versions/review-b3" "${P}/.swarm/versions/conduct-gone"
echo 0.21.0 > "${P}/.swarm/versions/x1"; claude_list idle idle idle
check "an agent whose story or epic left the board is logged as skipped, and the run exits 0" "0|1|1|1|upgrade done: 3 moved, 0 left (exit 0)" \
  "${rc}|$(grep -cx 'skipped (story gone): review-b3' "${H}/out")|$(grep -cx 'skipped (story gone): conduct-gone' "${H}/out")|$(grep -c '^will move: conduct-e b1 b2$' "${H}/out")|$(tail -1 "${H}/out")"
check "it starts nothing for them and sends them no key" "||" "$(calls 'agent start review-b3')|$(calls 'pane send-keys w:r3')|$(calls 'agent start conduct-gone')$(calls 'pane send-keys w:cg')"
check "b1, whose story is on the board, is still moved" "1" "$(grep -c -- "^b1: 0.21.0 -> ${NEW}" "${H}/out")"

# --- conduct-e is paused for its handover when its epic and stories leave the board (the last story
# merged): it is not skipped as story gone, which would leave it paused with nobody to wake it, but
# moved as any paused conductor is. If upgrade_skip_gone skipped it, it would never be moved here.
cp -R "${P}/docs" "${H}/docs.keep"
cat > "${H}/onhandover" <<EOF
#!/bin/sh
rm -f "${P}/docs/epics/e.md" "${P}/docs/stories/b1.md" "${P}/docs/stories/b2.md"
EOF
chmod +x "${H}/onhandover"
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done; claude_list idle idle idle
upgrade e
rm -f "${H}/onhandover"; rm -rf "${P}/docs"; cp -R "${H}/docs.keep" "${P}/docs"; rm -rf "${H}/docs.keep"
check "a conductor paused for its handover is moved, not skipped, when its epic leaves the board" "0|1|0" \
  "${rc}|$(grep -c -- "^conduct-e: 0.21.0 -> ${NEW}" "${H}/out")|$(grep -c 'skipped (story gone): conduct-e' "${H}/out")"

# --- b2's pane is closed (herdr lists no agent b2, though its tab record and agents.tsv name it): it
# is named in skipped (closed), never waited on, sent a key or restarted, and not counted as left.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle idle idle; cp "${H}/agents" "${H}/agents.keep"; sed -i.bak '/^b2 /d' "${H}/agents"
upgrade e
check "a closed pane is named, never touched, and the run succeeds" "0|1|||upgrade done: 2 moved, 0 left (exit 0)" \
  "${rc}|$(grep -cx 'skipped (closed): b2' "${H}/out")|$(calls 'pane send-keys w:b2'; calls 'agent wait w:b2'; calls 'agent start b2')|$(grep '^b2: ' "${H}/out" || true)|$(tail -1 "${H}/out")"
check "its conductor is told b2 was skipped as closed" "1" "$(calls 'agent prompt w:c' | grep -c 'Skipped as closed: b2\. Carry on')"
# The conductor's pane is closed: its tab record reads `conductor`, which maps to conduct-e; it is
# named, never asked, and its builders, with no conductor to pause, are restarted.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list idle idle idle; cp "${H}/agents.keep" "${H}/agents"; sed -i.bak '/^conduct-e /d' "${H}/agents"
upgrade e
cp "${H}/agents.keep" "${H}/agents"
check "a conductor whose pane is closed is named from its conductor record, never asked, and its builders move" "0|1||start b1|start b2|upgrade done: 2 moved, 0 left (exit 0)" \
  "${rc}|$(grep -cx 'skipped (closed): conduct-e' "${H}/out")|$(calls 'agent prompt w:c')|$(order | tr '|' '\n' | grep '^start' | paste -sd'|' -)|$(tail -1 "${H}/out")"
# A herdr list that cannot be read before the first round names nobody as closed, and says so.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
touch "${H}/listfail1"
upgrade e
rm -f "${H}/listfail1"; cp "${H}/agents.keep" "${H}/agents"
check "an unread list skips nobody and says it was not read" "0|0|1|yes" \
  "${rc}|$(grep -c 'skipped (closed)' "${H}/out")|$(grep -cx "herdr's agent list could not be read before the first round, so the closed check did not run" "${H}/out")|$(has "b1: 0.21.0 -> ${NEW}" "$(cat "${H}/out")")"
# Its will move: line says the agents are not known: a later read comes after no closed check, so a
# list printed then could name a closed agent.
check "its will move: line says the agents are not known, once" "will move: not known, as herdr's agent list could not be read before the first round" "$(grep '^will move:' "${H}/out")"
# If what changed were printed only with the first will move: line, a run whose first read failed
# would never print it: this goes red. It comes once, from the first round that read the list, before
# any agent of it moved.
check "it still prints what changed, once, before it moves an agent" "1|What changed from 0.21.0 to ${NEW}:" \
  "$(grep -c '^What changed from ' "${H}/out")|$(grep -E '^What changed from |^[a-z0-9-]+: 0\.21\.0 -> ' "${H}/out" | head -1)"

# --- A builder the conductor starts before it writes its handover is restarted too.
printf -- '---\nkind: code\nstatus: ready\nepic: e\n---\n\n# b4\n' > "${P}/docs/stories/b4.md"
echo 0.21.0 > "${P}/.swarm/versions/conduct-e"; claude_list idle idle idle; echo "${NEW}" > "${P}/.swarm/versions/b1"
CMD=(claude); argv b4 sonnet --session-id s4 > "${H}/argv-w:b4"
cat > "${H}/onhandover" <<EOF
#!/bin/sh
echo "b4 w:b4 s4" >> "${H}/agents"; echo "w:b4 b4" >> "${P}/.swarm/state/e"; echo 0.21.0 > "${P}/.swarm/versions/b4"
printf '2026-10-22\tcode\tb4\tclaude\tsonnet\thigh\ts4\n' >> "${P}/.swarm/agents.tsv"
sed -i.bak 's/]\$/,{"sessionId":"s4","status":"idle"}]/' "${H}/claude.json"
EOF
chmod +x "${H}/onhandover"
upgrade e
check "the new builder is restarted with the rest" "0|yes|yes" \
  "${rc}|$(has 'agent start b4 --kind claude --pane w:b4' "$(calls 'agent start b4')")|$(has "b4: 0.21.0 -> ${NEW}" "$(cat "${H}/out")")"
rm -f "${H}/onhandover"

# --- herdr lists no session for b1 (herdr 0.9.5 lists none). agents.tsv recorded s0, the session before
# b1's /clear; hooks/agent-state.sh moved s0.argv's --resume to s7, the session it is in now. Claude Code
# lists s0 as idle but s7 as busy: b1 is waited for, never sent a key. Once s7 is idle b1 resumes s7 with
# its launch flags, the output says where the id came from, and the files keep agents.tsv's name, s0.
RD="${CLAUDE_CONFIG_DIR}/swarm-dev/resume"; mkdir -p "${RD}"
with_session() { sed -i.bak "s/]\$/,{\"sessionId\":\"$1\",\"status\":\"$2\"}]/" "${H}/claude.json"; }   # <id> <status>
# An old-form command, as text the upgrade reads: nothing runs it.
printf '%s\n' python3 -I "${RD}/s0.py" claude --resume s7 --model sonnet > "${RD}/s0.argv"
for n in conduct-e b2 b4; do echo "${NEW}" > "${P}/.swarm/versions/${n}"; done
echo 0.21.0 > "${P}/.swarm/versions/b1"; claude_list idle idle idle; with_session s7 busy
sed -i.bak 's/^b1 w:b1 s1$/b1 w:b1 -/' "${H}/agents"
WAIT_MS=200 upgrade e
check "agents.tsv's s0 reads idle but s7, where b1 is now, is busy: b1 is sent no key and is named as busy" "1|yes|" \
  "${rc}|$(has 'b1: left on 0.21.0: still busy at the end of the wait' "$(cat "${H}/out")")|$(calls 'pane send-keys w:b1')"
claude_list idle idle idle; with_session s7 idle
upgrade e
check "with no session from herdr, b1 restarts with --resume of the session a /clear moved agents.tsv's id to, and its launch flags" "0|yes" \
  "${rc}|$(has 'agent start b1 --kind claude --pane w:b1 --timeout 60000 -- --resume s7 --model sonnet --effort high --permission-mode auto' "$(calls 'agent start b1')")"
check "it says where the session came from, and b1 moved" "yes|yes" \
  "$(has 'b1: herdr lists no session for it; resuming s7, which a /clear moved agents.tsv'"'"'s s0 to' "$(cat "${H}/out")")|$(has "b1: 0.21.0 -> ${NEW}" "$(cat "${H}/out")")"
check "the report to herdr carries s7, s0.argv (the file the hooks move) says s7, and no s7.argv is made" "yes|yes|no" \
  "$(has "--agent-session-id s7 -- <starter> claude --resume s7 --model sonnet" "$(reported w:b1)")|$(has $'claude\n--resume\ns7\n--model' "$(cat "${RD}/s0.argv")")|$([[ -e "${RD}/s7.argv" ]] && echo yes || echo no)"
check "s0.argv, an old python3 command until now, is rewritten in the binary's form" "_restore ${RD}/s0.restore claude --resume s7" \
  "$(sed -n '3,7p' "${RD}/s0.argv" | paste -sd' ' -)"
ran="$(restored s0)"
check "run as herdr would, s0.argv's command resumes s7 and still names s0.argv as its own" "yes|yes" \
  "$(has 'claude --resume s7 --model sonnet' "${ran}")|$(has "|SWARM_RESUME=${RD}/s0.argv|" "${ran}")"
check "SWARM_RESUME names s0.argv, the file a later /clear moves" "yes" \
  "$(has "export SWARM_RESUME=$(printf %q "${RD}/s0.argv")" "$(cat "${H}/launch-w:b1")")"

# --- A second /clear moves s0.argv on to s8 (the hook's rewrite); the next upgrade resumes s8.
sed -i.bak 's/^s7$/s8/' "${RD}/s0.argv"; claude_list idle idle idle; with_session s8 idle; echo 0.21.0 > "${P}/.swarm/versions/b1"
upgrade e
check "after a second /clear, b1 resumes s8, the session s0.argv names now" "0|yes" \
  "${rc}|$(has 'agent start b1 --kind claude --pane w:b1 --timeout 60000 -- --resume s8 --model sonnet' "$(calls 'agent start b1')")"

# --- With no resume command for agents.tsv's id, b1 resumes that id as it stands.
rm -f "${RD}/s0.argv" "${RD}/s7.argv"; claude_list idle idle idle; echo 0.21.0 > "${P}/.swarm/versions/b1"
upgrade e
check "with no resume command for it, b1 restarts with --resume of agents.tsv's id itself, and says so" "0|yes|yes" \
  "${rc}|$(has 'agent start b1 --kind claude --pane w:b1 --timeout 60000 -- --resume s0 --model sonnet' "$(calls 'agent start b1')")|$(has 'b1: herdr lists no session for it; resuming s0, the one agents.tsv recorded' "$(cat "${H}/out")")"
rm -f "${RD}/s0.argv"
sed -i.bak 's/^b1 w:b1 -$/b1 w:b1 s1/' "${H}/agents"

# --- A conductor whose restart fails before its claude exits (neither herdr nor agents.tsv gives a
# session) is told to carry on.
echo 0.21.0 > "${P}/.swarm/versions/conduct-e"; claude_list idle idle idle
sed -i.bak 's/^conduct-e w:c sc$/conduct-e w:c -/' "${H}/agents"
cp "${P}/.swarm/agents.tsv" "${H}/agents.tsv.keep"
printf '2026-10-22\tconduct\tconduct-e\tclaude\topus\thigh\t-\n' >> "${P}/.swarm/agents.tsv"   # its newest record has no session
upgrade e
check "it is named with both sources, never sent a key or restarted, and told to carry on on the version it runs" "1|yes||0|1" \
  "${rc}|$(has 'conduct-e: neither herdr nor agents.tsv gives a session for it' "$(cat "${H}/out")")|$(calls 'pane send-keys w:c')|$(calls 'agent start conduct-e' | grep -c .)|$(calls 'agent prompt w:c' | grep -c 'could not restart you, so you stay on the version you run')"
echo 0.21.0 > "${P}/.swarm/versions/conduct-e"; touch "${H}/sayfail"
upgrade e
check "one that cannot even be told that is named in the summary, to be told by hand" "1|1" \
  "${rc}|$(sed -n '/: left on /,$p' "${H}/out" | grep -cx 'conduct-e: could not be told to carry on; tell it by hand')"
rm -f "${H}/sayfail"
sed -i.bak 's/^conduct-e w:c -$/conduct-e w:c sc/' "${H}/agents"; cp "${H}/agents.tsv.keep" "${P}/.swarm/agents.tsv"

# --- A conductor whose session goes right after the request is named at once; its builders are held.
echo 0.21.0 > "${P}/.swarm/versions/conduct-e"; claude_list idle idle idle; touch "${H}/nohandover"
echo '2 s/{"sessionId":"sc","status":"idle"},//' > "${H}/flip"
SECONDS=0; upgrade e; took="${SECONDS}"
check "it is named as gone well inside the wait, and nothing is restarted" "1|yes||yes" \
  "${rc}|$(has 'conduct-e: left on 0.21.0: its Claude session is gone, so it wrote no handover' "$(cat "${H}/out")")|$(calls 'pane send-keys')|$( ((took < 30)) && echo yes || echo "no, ${took}s")"
rm -f "${H}/nohandover"

# --- A conductor idle with its handover in whose session goes in a later round (b2's start takes it,
# while b1 is still busy) is skipped as closed, not left for a handover it wrote; b1, idle by then,
# is no longer held by it from the round after and restarts.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
echo '[{"sessionId":"sc","status":"idle"},{"sessionId":"s1","status":"busy"},{"sessionId":"s2","status":"idle"},{"sessionId":"s4","status":"idle"}]' > "${H}/claude.json"; rm -f "${H}/flip" "${H}/flip2"
cat > "${H}/onstart-b2" <<EOF
#!/bin/sh
sed -i.bak -e 's/{"sessionId":"sc","status":"idle"},//' -e 's/"s1","status":"busy"/"s1","status":"idle"/' "${H}/claude.json"
EOF
chmod +x "${H}/onstart-b2"
upgrade e
rm -f "${H}/onstart-b2"
check "a conductor gone after its handover is skipped as closed, not left, and no longer holds its builder" "0|1|0|1|upgrade done: 2 moved, 0 left (exit 0)" \
  "${rc}|$(grep -cx 'skipped (closed): conduct-e' "${H}/out")|$(grep -c '^conduct-e: ' "${H}/out")|$(calls 'agent start b1' | grep -c .)|$(tail -1 "${H}/out")"

# --- A conductor with its handover in whose session goes just before the end of the wait is skipped
# as closed there too: never told to give up, not left. onlist takes sc away at the first read of
# herdr's list that follows another with no Claude Code read between: the end's own state read (a
# round reads herdr's list once, and every state read in it uses that copy).
cat > "${H}/onlist" <<EOF
#!/bin/sh
if [ "\$(tail -2 "${LOG}" | grep -c '^agent list')" = 2 ]; then sed -i.bak 's/{"sessionId":"sc","status":"[a-z]*"},//' "${H}/claude.json"; touch "${H}/took-sc"
else touch "${H}/armed"; fi
EOF
chmod +x "${H}/onlist"
# Still marked ready at the end (b1, busy, holds it): its ready marker goes and it is skipped, so it
# holds b1 no more and b1 is left only for being busy.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
echo '[{"sessionId":"sc","status":"idle"},{"sessionId":"s1","status":"busy"},{"sessionId":"s2","status":"idle"},{"sessionId":"s4","status":"idle"}]' > "${H}/claude.json"; rm -f "${H}/flip" "${H}/flip2" "${H}/took-sc"
echo 1 > "${H}/arm"
WAIT_MS=300 upgrade e
check "a ready conductor gone at the end is skipped as closed, never told to give up, not left" "yes|1|0|0|yes|upgrade stopped (time limit): 1 moved, 1 left (exit 1); not moved: b1" \
  "$([[ -e "${H}/took-sc" ]] && echo yes || echo no)|$(grep -cx 'skipped (closed): conduct-e' "${H}/out")|$(grep -c '^conduct-e: ' "${H}/out")|$(calls 'agent prompt w:c' | grep -c 'gave up waiting')|$(has 'b1: left on 0.21.0: still busy at the end of the wait' "$(cat "${H}/out")")|$(tail -1 "${H}/out")"
# Busy after its handover (b2's start makes it so, and it stays busy), then gone at the end: the run
# moves both builders and succeeds.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
echo '[{"sessionId":"sc","status":"idle"},{"sessionId":"s1","status":"idle"},{"sessionId":"s2","status":"idle"},{"sessionId":"s4","status":"idle"}]' > "${H}/claude.json"; rm -f "${H}/took-sc"
cat > "${H}/onstart-b2" <<EOF
#!/bin/sh
sed -i.bak 's/"sc","status":"idle"/"sc","status":"busy"/' "${H}/claude.json"
EOF
chmod +x "${H}/onstart-b2"
echo 1 > "${H}/arm"
WAIT_MS=2000 upgrade e
rm -f "${H}/onstart-b2" "${H}/onlist" "${H}/arm" "${H}/armed"
check "a busy conductor gone at the end after its handover is skipped as closed, and the run succeeds" "yes|0|1|0|0|no|upgrade stopped (time limit): 2 moved, 0 left (exit 0); not moved: none" \
  "$([[ -e "${H}/took-sc" ]] && echo yes || echo no)|${rc}|$(grep -cx 'skipped (closed): conduct-e' "${H}/out")|$(grep -c '^conduct-e: ' "${H}/out")|$(calls 'agent prompt w:c' | grep -c 'gave up waiting')|$(grep -qs 'gave up waiting' "${P}/.swarm/inbox/conduct-e.md" && echo yes || echo no)|$(tail -1 "${H}/out")"
rm -f "${H}/took-sc"

# --- An idle conductor that writes no handover by the end of the wait is told to carry on by prompt.
echo 0.21.0 > "${P}/.swarm/versions/conduct-e"; echo 0.21.0 > "${P}/.swarm/versions/b2"; claude_list idle idle idle; touch "${H}/nohandover"
WAIT_MS=300 upgrade e
check "the withdrawal goes as a prompt, and nothing is restarted" "1|1|" \
  "${rc}|$(calls 'agent prompt w:c' | grep -c 'gave up waiting for your handover')|$(calls 'pane send-keys')"
rm -f "${H}/nohandover"

# --- A busy conductor gets the request as a note in its inbox; one that writes no handover by the
# end of the wait is told to carry on as before, named and left as it is.
echo 0.21.0 > "${P}/.swarm/versions/conduct-e"; claude_list busy idle idle
WAIT_MS=200 upgrade e
check "the busy conductor is sent no prompt, and finds the request in its inbox" "|yes" \
  "$(calls 'agent prompt')|$(grep -q "Write a handover to ${P}/.swarm/handover-e-" "${P}/.swarm/inbox/conduct-e.md" 2>/dev/null && echo yes || echo no)"
check "with no handover it is named and left on its old version" "yes|0.21.0" \
  "$(has 'conduct-e: left on 0.21.0: no handover by the end of the wait, told to carry on as before' "$(cat "${H}/out")")|$(cat "${P}/.swarm/versions/conduct-e")"
check "and its inbox withdraws the request" "yes" "$(grep -q 'gave up waiting for your handover' "${P}/.swarm/inbox/conduct-e.md" 2>/dev/null && echo yes || echo no)"
check "and its idle builder is held: named, never sent a key or restarted" "yes|" \
  "$(has 'b2: left on 0.21.0: its conductor wrote no handover' "$(cat "${H}/out")")|$(calls 'pane send-keys'; calls 'agent start')"

# --- A conductor that writes its handover but stays busy is told to carry on as before; its builders are held.
claude_list idle idle idle; echo '2 s/"sc","status":"idle"/"sc","status":"busy"/' > "${H}/flip"
WAIT_MS=300 upgrade e
check "it was asked by prompt and wrote a handover, but is not restarted while busy" "1|1|yes|" \
  "${rc}|$(calls 'agent prompt' | grep -c 'Write a handover')|$(grep -q 'gave up waiting for your handover' "${P}/.swarm/inbox/conduct-e.md" 2>/dev/null && echo yes || echo no)|$(calls 'pane send-keys')"

# --- One busy past the wait but idle within the grace gets the withdrawal by prompt, not in its inbox.
claude_list idle idle idle; touch "${H}/nohandover"
echo '2 s/"sc","status":"idle"/"sc","status":"busy"/' > "${H}/flip"; echo '41 s/"sc","status":"busy"/"sc","status":"idle"/' > "${H}/flip2"
GRACE_MS=120000 WAIT_MS=300 upgrade e; echo "${rc}" > "${H}/rc"
check "the withdrawal waits for it to go idle, then goes as a prompt" "1|1|no" \
  "$(cat "${H}/rc")|$(calls 'agent prompt w:c' | grep -c 'gave up waiting for your handover')|$(grep -q 'gave up waiting' "${P}/.swarm/inbox/conduct-e.md" 2>/dev/null && echo yes || echo no)"
rm -f "${H}/nohandover"

# --- A conductor whose epic has an env: name not set here is asked for no handover, and holds its builders.
claude_list idle idle idle; : > "${P}/.swarm/versions/conduct-e"   # an empty record reads as unknown
printf -- '---\nkind: code\nstatus: ready\nepic: e\nenv: [UPGRADE_TEST_UNSET]\n---\n\n# b3\n' > "${P}/docs/stories/b3.md"
(unset UPGRADE_TEST_UNSET; WAIT_MS=300 upgrade e; echo "${rc}" > "${H}/rc")
check "the conductor gets no request, is named, and no builder is touched" "1||yes|yes|" \
  "$(cat "${H}/rc")|$(calls 'agent prompt')|$(has 'env: UPGRADE_TEST_UNSET is not set here' "$(cat "${H}/out")")|$(has 'conduct-e: left on unknown: asked for no handover' "$(cat "${H}/out")")|$(calls 'pane send-keys')"
rm -f "${P}/docs/stories/b3.md"

# --- A busy conductor finds the request in its inbox and writes nothing there; once idle with no
# handover it is asked again by prompt, and that handover, in after the first round, still moves it
# and its builders.
for n in conduct-e b1 b2; do echo 0.21.0 > "${P}/.swarm/versions/${n}"; done
claude_list busy idle idle; echo '3 s/"sc","status":"busy"/"sc","status":"idle"/' > "${H}/flip"
sleep 120 & other=$!; echo "${other} - /gone.log" > "${P}/.swarm/upgrade.pid"   # a dead run's lock, its pid now another process's
upgrade e
kill "${other}" 2>/dev/null || true
check "a dead run's lock is taken over, though its pid runs something else now, and let go at the end" "0|no" \
  "$(grep -c 'already runs here' "${H}/out")|$([[ -e "${P}/.swarm/upgrade.pid" ]] && echo yes || echo no)"
check "the conductor is asked in its inbox, then by prompt, and moved after its builders" \
  "0|yes|1|prompt w:c|keys w:b1|start b1|prompt w:b1|keys w:b2|start b2|prompt w:b2|keys w:c|start conduct-e|prompt w:c" \
  "${rc}|$(grep -q 'Write a handover' "${P}/.swarm/inbox/conduct-e.md" 2>/dev/null && echo yes || echo no)|$(calls 'agent prompt w:c' | grep -c 'Write a handover')|$(order)"
check "it prints one line per agent" "b1: 0.21.0 -> ${NEW}|b2: 0.21.0 -> ${NEW}|conduct-e: 0.21.0 -> ${NEW}" "$(grep -- ' -> ' "${H}/out" | paste -sd'|' -)"

# --- Neither herdr nor agents.tsv gives b1's builder a session (its newest record has none). Once its
# claude exits, its pane is closed and swarm.sh restart b1 starts a fresh builder from a handover
# brief, in a new pane of epic e's tab; it is not resumed, and is named as started fresh. If upgrade
# left a builder with no session, as it did before, b1 would stay on 0.21.0.
# restart reads the PRs on story/b1 (gh), origin's default branch, Claude Code's version and opens a
# pane: stubs for those (upgrade_fixture.sh's fresh_stubs), in front of the fixture's, which take every other call.
fresh_stubs
"${GIT[@]}" init -q --bare "${H}/origin.git"; git -C "${P}" remote add origin "${H}/origin.git"; git -C "${P}" push -q origin HEAD
cp "${P}/.swarm/agents.tsv" "${H}/agents.tsv.fresh"; cp "${H}/agents" "${H}/agents.fresh"
printf '2026-10-22\tcode\tb1\tclaude\tsonnet\thigh\t-\n' >> "${P}/.swarm/agents.tsv"
sed -i.bak 's/^b1 w:b1 s1$/b1 w:b1 -/' "${H}/agents"
for n in conduct-e b2; do echo "${NEW}" > "${P}/.swarm/versions/${n}"; done
echo 0.21.0 > "${P}/.swarm/versions/b1"; claude_list idle idle idle
ENVK=("${ENVV[@]}"); ENVV+=(HERDR_WORKSPACE_ID=w PATH="${FB}:${H}/bin:${H}/old/0.21.0/bin:${H}/shared:${PATH}")
# restart's refusals are read before the first key: a story held for the lead keeps its builder in
# its pane, never sent a key, and it is named as left with restart's reason. If upgrade stopped it
# first, the builder would be gone with nothing started in its place.
# In the same run, LN, a no-session builder whose name two stories' slugs cut to (agent_name keeps 32
# characters), is neither resumed nor started fresh: which story it builds is not known. If upgrade
# took the first story that matched, it could start the other story's builder in its place.
LN=fresh-start-builder-name-shared-; printf -- '---\nkind: code\nstatus: ready\nepic: e\n---\n\n# l\n' | tee "${P}/docs/stories/${LN}a.md" > "${P}/docs/stories/${LN}b.md"
printf '2026-10-22\tcode\t%s\tclaude\tsonnet\thigh\t-\n' "${LN}" >> "${P}/.swarm/agents.tsv"; echo "${LN} w:ln -" >> "${H}/agents"; echo "w:ln ${LN}" >> "${P}/.swarm/state/e"; echo 0.21.0 > "${P}/.swarm/versions/${LN}"
cp "${P}/docs/stories/b1.md" "${H}/b1.md.keep"; perl -pi -e 's/^status: ready$/status: ready\nheld_for: a lead check/' "${P}/docs/stories/b1.md"
upgrade e
cp "${H}/b1.md.keep" "${P}/docs/stories/b1.md"
check "a builder restart would refuse is never sent a key, keeps its pane, and is left with restart's reason" "1|||yes" \
  "${rc}|$(calls 'pane send-keys w:b1')|$(calls 'pane close')|$(has "b1: left on 0.21.0: no session to resume, and swarm.sh restart b1 refuses a fresh start (restart: b1 is held for the lead (held_for: a lead check)" "$(cat "${H}/out")")"
check "a builder two stories' slugs share a name with is never sent a key, and is left as building no one story" "|yes" \
  "$(calls 'pane send-keys w:ln')|$(has "${LN}: left on 0.21.0: neither herdr nor agents.tsv gives a session for it, so it cannot be resumed, and it builds no one story on the board, so it cannot be started fresh" "$(cat "${H}/out")")"
rm -f "${P}/docs/stories/${LN}a.md" "${P}/docs/stories/${LN}b.md"; grep -v "${LN}" "${H}/agents" > "${H}/agents.new"; mv "${H}/agents.new" "${H}/agents"
grep -v "${LN}" "${P}/.swarm/state/e" > "${H}/state.new"; mv "${H}/state.new" "${P}/.swarm/state/e"
# restart_fresh's own refusals are read first too: a builder last run as verify, a role nothing
# starts now, keeps its pane. If the check stopped at restart's story refusals, it would be stopped.
printf '2026-10-22\tverify\tb1\tclaude\tsonnet\thigh\t-\n' >> "${P}/.swarm/agents.tsv"
echo 0.21.0 > "${P}/.swarm/versions/b1"; claude_list idle idle idle
upgrade e
check "a builder whose role nothing starts now is never sent a key, keeps its pane, and is left with restart's reason" "1|||yes" \
  "${rc}|$(calls 'pane send-keys w:b1')|$(calls 'pane close')|$(has "refuses a fresh start (restart: b1's last build ran as verify, a role nothing starts now" "$(cat "${H}/out")")"
# A fresh builder that starts but never takes its brief fails restart after it recorded the new
# version: b1 is still counted as left, on its own line, and the run fails. If upgrade_left read that
# record, b1 would count as already on the new version and the run would pass. A stop in that window
# goes through upgrade_left too, so the same marker holds for it.
# start_agent's fixed refusals are read first too: with a Claude Code config that trusts no folder,
# b1 keeps its pane. If the check left out the trust check, b1 would be stopped and never started.
printf '2026-10-22\tcode\tb1\tclaude\tsonnet\thigh\t-\n' >> "${P}/.swarm/agents.tsv"
echo 0.21.0 > "${P}/.swarm/versions/b1"; claude_list idle idle idle; echo '{"projects":{}}' > "${CLAUDE_CONFIG_DIR}/.claude.json"
upgrade e
rm -f "${CLAUDE_CONFIG_DIR}/.claude.json"
check "a builder whose worktree Claude Code does not trust is never sent a key, keeps its pane, and is left with the reason" "1|||yes" \
  "${rc}|$(calls 'pane send-keys w:b1')|$(calls 'pane close')|$(has "refuses a fresh start (Claude Code does not trust" "$(cat "${H}/out")")"
echo 0.21.0 > "${P}/.swarm/versions/b1"; claude_list idle idle idle; touch "${H}/freshpromptfail"
upgrade e
rm -f "${H}/freshpromptfail"
check "a fresh start that fails after it starts counts b1 as left, on its own line, and the run fails" "1|1|upgrade done: 0 moved, 1 left (exit 1)" \
  "${rc}|$(grep -c '^b1: not moved, its fresh start did not finish: swarm.sh restart b1 did not start it fresh' "${H}/out")|$(tail -1 "${H}/out")"
grep -v '^b1 ' "${H}/agents" > "${H}/agents.new"; echo 'b1 w:b1 -' >> "${H}/agents.new"; mv "${H}/agents.new" "${H}/agents"; rm -f "${H}/exited-w:b1"
printf '2026-10-22\tcode\tb1\tclaude\tsonnet\thigh\t-\n' >> "${P}/.swarm/agents.tsv"
echo 0.21.0 > "${P}/.swarm/versions/b1"; claude_list idle idle idle
upgrade e
ENVV=("${ENVK[@]}")
check "with no session anywhere, b1's pane is closed after its ctrl+c, and a fresh b1 starts in a new pane with a new session" "0|keys w:b1|start b1|yes|0" \
  "${rc}|$(order | tr '|' '\n' | grep 'w:b1\|b1$' | paste -sd'|' -)|$(has 'pane close w:b1' "$(calls 'pane close')")|$(calls 'agent start b1' | grep -c -- '--resume')"
check "the fresh builder starts with --session-id in pane w:f1, from a handover brief, and is named as started fresh" "yes|yes|yes|${NEW}" \
  "$(has 'agent start b1 --kind claude --pane w:f1' "$(calls 'agent start b1')")|$([[ -s "${P}/.swarm/briefs/b1.md" ]] && echo yes || echo no)|$(has "b1: 0.21.0 -> ${NEW}, started fresh from a handover brief: no session to resume" "$(cat "${H}/out")")|$(cat "${P}/.swarm/versions/b1")"
check "it is told no new swarm.sh path (its brief names it), and the run ends with b1 moved" "0|upgrade done: 1 moved, 0 left (exit 0)" \
  "$(calls 'agent prompt w:b1' | grep -c 'restarted you on')|$(tail -1 "${H}/out")"
cp "${H}/agents.tsv.fresh" "${P}/.swarm/agents.tsv"; cp "${H}/agents.fresh" "${H}/agents"; git -C "${P}" remote remove origin

# --- The binary runs upgrade (bin/ported/upgrade): with SWARMDEV_BIN naming no file, upgrade exits 1 with
# binary_find's line before it reads or touches an agent (swarm.sh's load_settings needs the binary for
# every command, so this holds whatever runs upgrade). Through a SWARMDEV_BIN that logs and refuses the
# upgrade entry, and runs the real binary for every other call, upgrade e --foreground reaches the binary
# as `upgrade e --foreground`, exits with the refusal's 7 and sends no key. If upgrade had no marker,
# swarm.sh would print its usage and exit 2, never calling the entry: this goes red.
: > "${LOG}"; rc=0
(cd "${P}" && env "${ENVV[@]}" SWARMDEV_BIN="${H}/no-such-swarm" bash "${SWARM}" upgrade e --foreground > "${H}/out" 2>&1) || rc=$?
check "with no binary, upgrade e --foreground exits 1 with binary_find's line, and sends no pane a key" "1|1|" \
  "${rc}|$(grep -cF "binary: SWARMDEV_BIN names '${H}/no-such-swarm', which is not a file" "${H}/out" || true)|$(calls 'pane send-keys')"
# shellcheck disable=SC2016 # the stub expands $1, $* and $@
printf '#!/bin/sh\n[ "$1" != upgrade ] || { echo "$*" >> "%s/entry.log"; exit 7; }\nexec "%s" "$@"\n' "${H}" "${SWARMDEV_BIN}" > "${H}/refusing-swarm"
chmod +x "${H}/refusing-swarm"; : > "${LOG}"; : > "${H}/entry.log"; rc=0
(cd "${P}" && env "${ENVV[@]}" SWARMDEV_BIN="${H}/refusing-swarm" bash "${SWARM}" upgrade e --foreground > "${H}/out" 2>&1) || rc=$?
check "upgrade e --foreground runs the binary's upgrade entry, and sends no pane a key when it refuses" "7|upgrade e --foreground|" \
  "${rc}|$(cat "${H}/entry.log")|$(calls 'pane send-keys')"

[[ ${fails} -eq 0 ]] || { cat "${H}/out"; exit 1; }
echo "all upgrade tests passed"
