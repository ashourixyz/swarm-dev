#!/usr/bin/env bash
# nudge_idle_test.sh — nobody sends a nudge to an agent that is still working. Every nudge instruction
# gives one form, run in the background: the conductor brief's
# `swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>`, and commands/swarm.md's the
# same without --stall. wait --idle exits 0 only when the wait prints idle or done. The test renders the
# conductor briefs (an epic's and the backlog's), counts the sentences there and in swarm.md that say
# to nudge (with a `tell <x> nudge` span, or in prose like "nudge it"), and checks each gives its
# file's form. Then it runs each distinct form, its placeholders filled and its wait cut to a few seconds from the default hour, against stub builders. One busy past the
# wait's timeout, one whose session is gone (wait exits 0 on gone) and, for the brief's form, one whose
# wait --stall ends stalled and one whose stall finds another step-up running (stepping up:, exit 0)
# get no tell attempt: no tell:nudge row in events.tsv, no herdr prompt. An idle one is told. So is one
# at its prompt with a background shell running, as tell itself reads it: Claude Code lists it busy, its
# session log ends on the reply that ended its turn, and wait --idle prints idle at once. One mid tool
# call (its log ends on the call) stays busy to the timeout, and a tell sent to it straight is queued:
# wait and tell agree on both. A form that drops the wait, its && or --idle tries a tell on a builder
# that is not idle (tell queues it or refuses it, and logs the row either way), so the test goes red.
# herdr, claude and gh are stubs on PATH, and so is swarm.sh, which runs this checkout's.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SWARM="${HERE}/../bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
p="${ROOT}/proj"; Q="${p}/.swarm/tells"
# A tell the form should never have sent leaves a check behind it: empty its queue, so the check ends at
# its next look, and wait (20 s at most) for its .later to go before removing the tree.
cleanup() {
  local i
  rm -f "${Q:?}"/*.nudge
  for ((i = 0; i < 100; i++)); do compgen -G "${Q}/*.later" >/dev/null || break; sleep 0.2; done
  rm -rf "${ROOT:?}"
}
trap cleanup EXIT
export HOME="${ROOT}/home" CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects"
export CLAUDE_STUB_AGENTS="${ROOT}/claude.json"
mkdir -p "${HOME}" "${ROOT}/bin" "${CLAUDE_PROJECTS_DIR}"
cp "${HERE}/claude_stub.sh" "${ROOT}/bin/claude"
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# herdr: logs every call. A conductor start gets panes and tabs; agent list prints ${ROOT}/agents
# (`<name> <pane> <status>`); agent wait wakes at once, so wait reads the session's state each slice;
# agent prompt is logged to ${ROOT}/keys.log.
printf '#!/bin/sh\nH="%s"\n' "${ROOT}" > "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'EOF'
echo "$*" >> "$H/herdr.log"
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "workspace list")   echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t0"}}}' ;;
  "tab create")       echo '{"result":{"root_pane":{"pane_id":"w:90"}}}' ;;
  "tab list")         echo '{"result":{"tabs":[]}}' ;;
  "pane list")        echo '{"result":{"panes":[]}}' ;;
  "agent list")       awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                           { printf "%s{\"name\":\"%s\",\"pane_id\":\"%s\",\"agent_status\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2, $3 }
                           END { print "]}}" }' "$H/agents" 2>/dev/null || echo '{"result":{"agents":[]}}' ;;
  "agent get")        printf '{"result":{"agent":{"agent_status":"%s"}}}\n' "$(awk -v p="$3" '$2 == p { print $3 }' "$H/agents")" ;;
  "agent wait")       echo '{"result":{"agent":{"agent_status":"done"}}}' ;;
  "agent read")       echo '⏺ Working on the story.' ;;
  "agent prompt")     echo "$*" >> "$H/keys.log"; echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
esac
EOF
printf '#!/bin/sh\necho "[]"\n' > "${ROOT}/bin/gh"
printf '#!/bin/sh\nexec bash "%s" "$@"\n' "${SWARM}" > "${ROOT}/bin/swarm.sh"
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/claude" "${ROOT}/bin/gh" "${ROOT}/bin/swarm.sh"

GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main)
item() { # <path> <front-matter line>...
  local path="$1" title; shift
  title="$(basename "${path}" .md)"
  mkdir -p "$(dirname "${path}")"
  { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${title}"; } > "${path}"
}
mkdir -p "${p}/.claude/swarm" "${p}/.swarm/state"
printf 'repos_dir = %s\n' "${ROOT}" > "${p}/.claude/swarm/config"
"${GIT[@]}" init -q "${p}"
mkdir -p "${p}/docs/stories"; : > "${p}/docs/stories/README.md"   # the mark of a board
item "${p}/docs/epics/e.md" "status: active"
run() { (cd "${p}" && env -u SWARM_PROJECT -u HERDR_PANE_ID HERDR_ENV=1 HERDR_WORKSPACE_ID=w PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" "$@" 2>&1); }

# --- The conductor briefs, written before the conductor starts, whatever the stub makes of the start.
run conduct e >/dev/null || true
run conduct --backlog >/dev/null || true
: > "${ROOT}/agents"
BRIEF_E="${p}/.swarm/briefs/conduct-e.md"; BRIEF_B="${p}/.swarm/briefs/conduct-backlog.md"
check "both conductor briefs are written" "yes|yes" "$([[ -s "${BRIEF_E}" ]] && echo yes)|$([[ -s "${BRIEF_B}" ]] && echo yes)"

# forms <file> <wait> — "<good> of <instructions>" over <file>, its lines joined and split into
# sentences (with each backtick span kept whole). A sentence is a nudge instruction when it holds a span
# with `tell <x> nudge`, or tells the reader to nudge in prose ("nudge it", "nudge the builder"). It is
# good when it holds the span `swarm.sh <wait> <x> && swarm.sh tell <x> nudge <file>` followed by " in
# the background".
forms() {
  python3 - "$1" "$2" <<'PY'
import re, sys
text = " ".join(open(sys.argv[1]).read().split())
spans = []
def keep(m):
    spans.append(m.group(0))
    return "\x00%d\x00" % (len(spans) - 1)
masked = re.sub(r"`[^`]*`", keep, text)
restore = lambda s: re.sub(r"\x00(\d+)\x00", lambda m: spans[int(m.group(1))], s)
sentences = [restore(s) for s in re.split(r"(?<=[.!?])\s+(?=[A-Z(\x00])", masked)]
prose = re.compile(r"\bnudge (it|them|the builder|its builder|the child|the child's builder)\b", re.I)
form = re.compile(r"`swarm\.sh %s (<[a-z]+>) && swarm\.sh tell \1 nudge <[^>]+>` in the background" % re.escape(sys.argv[2]))
told = [s for s in sentences if re.search(r"`[^`]*\btell \S+ nudge\b[^`]*`", s) or prose.search(re.sub(r"`[^`]*`", "", s))]
good = [s for s in told if form.search(s)]
print("%d of %d" % (len(good), len(told)))
PY
}
SWARM_MD="${HERE}/../commands/swarm.md"
# The epic brief's five (the review rule's stop note and its dequeued merge, and the clash, stacked and
# give-up rules), the backlog's the same, and the lead's seven in swarm.md (the unsent-brief, conflict,
# unpushed: and idle-builder: arms, the restart rule's tell once the agent is back, and Your own story
# merges' builder nudge and pull nudge; its builder stopped on an API error gets a resume, not a nudge).
check "every nudge instruction in the epic conductor brief is wait --stall --idle, then tell, in the background" "6 of 6" "$(forms "${BRIEF_E}" "wait --stall --idle")"
check "every nudge instruction in the backlog conductor brief is wait --stall --idle, then tell, in the background" "6 of 6" "$(forms "${BRIEF_B}" "wait --stall --idle")"
check "every nudge instruction in commands/swarm.md is wait --idle, then tell, in the background" "7 of 7" "$(forms "${SWARM_MD}" "wait --idle")"

# --- Run the forms. Builders, each in a pane this project recorded: nb-busy busy throughout, nb-stall
# busy with no sign of life in its worktree for two hours, nb-gone listed by herdr with no Claude
# session left, nb-idle idle, nb-bg busy at its prompt with a background shell running (its turn over),
# nb-tool busy in a tool call.
"${GIT[@]}" init -q "${ROOT}/svc"
item "${p}/docs/stories/nb-stall.md" "status: ready" "kind: code" "repo: svc" "epic: e"
old=$(($(date +%s) - 7200))
"${GIT[@]}" init -q "${ROOT}/svc-wt/nb-stall"
GIT_COMMITTER_DATE="@${old}" "${GIT[@]}" -C "${ROOT}/svc-wt/nb-stall" commit -q --allow-empty -m old
n=1
for b in nb-busy nb-stall nb-gone nb-idle nb-bg nb-tool; do
  printf 'w:%s %s\n' "${n}" "${b}" > "${p}/.swarm/state/${b}"
  printf '2026-10-28\tcode\t%s\tclaude\topus\thigh\ts-%s\n' "${b}" "${b}" >> "${p}/.swarm/agents.tsv"
  n=$((n + 1))
done
printf 'nb-busy w:1 working\nnb-stall w:2 working\nnb-gone w:3 idle\nnb-idle w:4 idle\nnb-bg w:5 done\nnb-tool w:6 working\n' > "${ROOT}/agents"
echo '[{"sessionId":"s-nb-busy","status":"busy"},{"sessionId":"s-nb-stall","status":"busy"},{"sessionId":"s-nb-idle","status":"idle"},
  {"sessionId":"s-nb-bg","status":"busy"},{"sessionId":"s-nb-tool","status":"busy"}]' > "${CLAUDE_STUB_AGENTS}"
# Their session logs. nb-bg launched its tests in the background a moment ago (no task notification
# since, so the shell is live) and ended its turn; nb-tool's last entry is a Bash call with no result yet.
mkdir -p "${CLAUDE_PROJECTS_DIR}/p"
at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
cat > "${CLAUDE_PROJECTS_DIR}/p/s-nb-bg.jsonl" <<JSONL
{"type":"assistant","timestamp":"${at}","message":{"model":"claude-opus-5-5","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"make test","run_in_background":true}}]}}
{"type":"user","timestamp":"${at}","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"Command running in background with ID: b1"}]},"toolUseResult":{"stdout":"","backgroundTaskId":"b1"}}
{"type":"assistant","timestamp":"${at}","message":{"model":"claude-opus-5-5","stop_reason":"end_turn","content":[{"type":"text","text":"The tests run in the background."}]}}
JSONL
cat > "${CLAUDE_PROJECTS_DIR}/p/s-nb-tool.jsonl" <<JSONL
{"type":"assistant","timestamp":"${at}","message":{"model":"claude-opus-5-5","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"make test"}}]}}
JSONL

# distinct <file> — the distinct forms <file> gives, each placeholder made <slug> or <file>, one per line.
distinct() {
  python3 - "$1" <<'PY'
import re, sys
text = " ".join(open(sys.argv[1]).read().split())
seen = []
for s in re.findall(r"`([^`]*)`", text):
    if re.search(r"\btell \S+ nudge\b", s):
        s = re.sub(r"<(slug|child)>", "<slug>", s)
        s = re.sub(r"nudge <[^>]+>$", "nudge <file>", s)
        if s not in seen:
            seen.append(s)
print("\n".join(seen))
PY
}
distinct "${BRIEF_E}" > "${ROOT}/forms-brief"; distinct "${SWARM_MD}" > "${ROOT}/forms-lead"
check "the epic brief gives one nudge form, and swarm.md one" "1|1" "$(grep -c . "${ROOT}/forms-brief")|$(grep -c . "${ROOT}/forms-lead")"

WAIT_MS=3000
CONFIG="${p}/.claude/swarm/config"; BASE_CONFIG="$(cat "${CONFIG}")"
LOCK="${p}/.swarm/locks/step-up-nb-stall"
# nudge <form> <builder> [env...] — run <form> for <builder> as its sender would, from the project, with
# its wait cut to WAIT_MS: "<the first 8 characters it printed>|exit <rc>".
nudge() {
  local cmd="$1" b="$2" rc=0 out; shift 2
  echo "merge origin/main in and push (${b})" > "${ROOT}/nudge-${b}.md"
  # The wait's timeout, after its slug. Split, not ${cmd/.../...}: bash 5.2 reads & in a replacement as
  # the matched text, which would mangle the &&.
  [[ "${cmd}" != *" && "* ]] || cmd="${cmd%% && *} ${WAIT_MS} && ${cmd#* && }"
  cmd="${cmd//<slug>/${b}}"; cmd="${cmd//<file>/${ROOT}/nudge-${b}.md}"
  out="$(cd "${p}" && env -u SWARM_PROJECT -u HERDR_PANE_ID HERDR_ENV=1 SWARM_NOTE_WAKE_SECS=1 SWARM_STALL_POLL_MS=1000 \
    PATH="${ROOT}/bin:${PATH}" "$@" bash -c "${cmd}" 2>/dev/null)" || rc=$?
  printf '%s|exit %s' "$(head -1 <<< "${out}" | cut -c1-8)" "${rc}"
}
# tells <builder> — the outcome of each tell:nudge row for <builder>, joined by |.
tells() { no_version < "${p}/.swarm/events.tsv" | awk -F'\t' -v b="$1" '$2 == "tell:nudge" && $3 == b { printf "%s%s", (n++ ? "|" : ""), $5 }'; }
# prompts <builder> — herdr prompts that carried <builder>'s nudge.
prompts() { grep -c "(${1})" "${ROOT}/keys.log" || true; }
# fresh — each case's own rows: no events, prompts or queued nudges, the config as set up.
fresh() { : > "${p}/.swarm/events.tsv"; : > "${ROOT}/keys.log"; rm -f "${Q:?}"/*.nudge; echo "${BASE_CONFIG}" > "${CONFIG}"; }

# common <form> — the cases every form meets: busy to the timeout, a gone session, idle.
common() {
  fresh
  check "a builder busy past the wait's timeout: the wait fails, and no tell is tried" "busy|exit 1||0" \
    "$(nudge "$1" nb-busy)|$(tells nb-busy)|$(prompts nb-busy)"
  check "a builder whose session is gone: wait --idle exits 5, and no tell is tried" "gone|exit 5||0" \
    "$(nudge "$1" nb-gone)|$(tells nb-gone)|$(prompts nb-gone)"
  check "an idle builder is told the nudge" "idle|exit 0|ok|1" \
    "$(nudge "$1" nb-idle)|$(tells nb-idle)|$(prompts nb-idle)"
  check "a builder at its prompt with a background shell running (busy, its turn over): wait --idle prints idle, and the tell goes" \
    "idle|exit 0|ok|1" "$(nudge "$1" nb-bg)|$(tells nb-bg)|$(prompts nb-bg)"
  check "a builder mid tool call (busy, its log ends on the call): the wait fails, and no tell is tried" "busy|exit 1||0" \
    "$(nudge "$1" nb-tool)|$(tells nb-tool)|$(prompts nb-tool)"
}
while IFS= read -r form; do
  [[ -n "${form}" ]] || continue
  echo "     brief form: ${form}"
  common "${form}"
  check "a builder whose wait ends stalled: no tell is tried" "stalled:|exit 3||0" \
    "$(nudge "${form}" nb-stall SWARM_WAIT_STARTED="${old}")|$(tells nb-stall)|$(prompts nb-stall)"
  # With the ladder on, the stall finds another step-up of nb-stall running (its lock held by this
  # shell): wait prints stepping up: and exits 0, and --idle makes that 5.
  fresh; echo "escalate_ladder = sonnet,opus" >> "${CONFIG}"
  mkdir -p "${LOCK}"; echo "$$" > "${LOCK}/pid"
  check "a stall another step-up already handles (stepping up:, exit 0): wait --idle exits 5, and no tell is tried" "stepping|exit 5||0" \
    "$(nudge "${form}" nb-stall SWARM_WAIT_STARTED="${old}")|$(tells nb-stall)|$(prompts nb-stall)"
  rm -f "${LOCK:?}/pid"; rmdir "${LOCK}"
done < "${ROOT}/forms-brief"
while IFS= read -r form; do
  [[ -n "${form}" ]] || continue
  echo "     swarm.md form: ${form}"
  common "${form}"
done < "${ROOT}/forms-lead"

# tell on its own, with no wait before it, reads nb-tool as the wait did: busy, so it queues the nudge.
fresh; echo "carry on (nb-tool)" > "${ROOT}/nudge-nb-tool.md"
told="$(run tell nb-tool nudge "${ROOT}/nudge-nb-tool.md")" || true
told="${told%%$'\n'*}"; told="${told%% *}"
check "a builder mid tool call: tell queues the nudge, as wait --idle reads it busy" "queued:|0" "${told}|$(prompts nb-tool)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
