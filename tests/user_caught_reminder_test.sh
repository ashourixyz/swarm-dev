#!/usr/bin/env bash
# user_caught_reminder_test.sh — hooks/user-caught-reminder.sh on UserPromptSubmit inputs: it prints
# the reminder in the lead's session in a swarm project, and nothing for an agent (SWARM_AGENT or
# SWARM_GH_CALLER), from a story worktree or outside a swarm project; it exits 0 every time. With no
# binary it prints nothing and builds or fetches none, and with a stale binary that exits 2 it prints
# nothing and exits 0. Also: hooks.json runs it on UserPromptSubmit beside agent-state.sh.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
HOOK="${REPO}/hooks/user-caught-reminder.sh"
root="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${root}"' EXIT
root="$(cd "${root}" && pwd -P)"
export CLAUDE_CONFIG_DIR="${root}/claude-config"   # under its own root, so parallel runs share no ~/.claude
unset SWARM_AGENT SWARM_GH_CALLER SWARM_PROJECT CLAUDE_PROJECT_DIR   # a builder running make test, or a hook, has them
REMINDER='If this message points out a problem the swarm or the lead missed, log it first: swarm.sh intervene user-caught <cause> "<what they found>". The cause is one word from the list in /swarm-dev:swarm; an unknown one fails and lists them.'
fails=0

check() { # <name> <test...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi
}

g() { git -C "${project}" -c user.name=t -c user.email=t@t -c commit.gpgsign=false "$@"; }

# A swarm project's main checkout, with a story worktree beside it, and a git repo with no config.
project="${root}/project" other="${root}/other"
mkdir -p "${project}/.claude/swarm" "${project}/docs" "${other}"
: > "${project}/.claude/swarm/config"
g init -q && g add -A && g commit -q -m init
g worktree add -q "${root}/project-wt/story-a" -b story/story-a
git -C "${other}" init -q

# run <cwd> [<from>] [<input>] — the hook on a UserPromptSubmit input naming <cwd> (or on <input>),
# run from <from> (<cwd> by default); its stdout in out, its exit code in rc.
run() {
  local input
  input="$(printf '{"hook_event_name":"UserPromptSubmit","cwd":"%s","prompt":"you missed a red CI run"}' "$1")"
  rc=0
  out="$(cd "${2:-$1}" && printf '%s' "${3:-${input}}" | "${HOOK}")" || rc=$?
}

run "${project}"
check "the lead's session in a swarm project gets the reminder" [ "${out}|${rc}" = "${REMINDER}|0" ]
run "${project}/docs"
check "and from a folder inside the project" [ "${out}|${rc}" = "${REMINDER}|0" ]
run "${project}" "${project}" 'not json'
check "an input it cannot read falls back to the hook's cwd" [ "${out}|${rc}" = "${REMINDER}|0" ]
run "${project}" "${other}"
check "the input's cwd counts, not the hook's: the project's from elsewhere gets the reminder" [ "${out}|${rc}" = "${REMINDER}|0" ]
run "${other}" "${project}"
check "and a folder outside a swarm project, run from the project, gets nothing" [ "${out}|${rc}" = "|0" ]
run "${root}/project-wt/story-a" "${project}"
check "and a story worktree, run from the project, gets nothing" [ "${out}|${rc}" = "|0" ]

SWARM_GH_CALLER=story-a run "${project}"
check "an agent's session (SWARM_GH_CALLER) gets nothing" [ "${out}|${rc}" = "|0" ]
SWARM_AGENT=story-a run "${project}"
check "a Claude agent's session (SWARM_AGENT) gets nothing" [ "${out}|${rc}" = "|0" ]
run "${root}/project-wt/story-a"
check "a session in a story worktree gets nothing" [ "${out}|${rc}" = "|0" ]
SWARM_PROJECT="${project}" run "${root}/project-wt/story-a"
check "nor with SWARM_PROJECT naming the project" [ "${out}|${rc}" = "|0" ]
run "${other}"
check "outside a swarm project it prints nothing" [ "${out}|${rc}" = "|0" ]
# The lead's session folder (CLAUDE_PROJECT_DIR) counts before the shell's, and a plugin copy (which
# holds swarm-dev's own config) is no lead's project.
cache="${CLAUDE_CONFIG_DIR}/plugins/cache/swarm-dev/swarm-dev/1.0.0"
mkdir -p "${cache}/.claude/swarm"; : > "${cache}/.claude/swarm/config"
CLAUDE_PROJECT_DIR="${project}" run "${other}"
check "the session folder counts before the shell's: the lead's shell elsewhere still gets the reminder" [ "${out}|${rc}" = "${REMINDER}|0" ]
run "${cache}"
check "a shell in the plugin cache with no session folder gets nothing" [ "${out}|${rc}" = "|0" ]

# With no binary found (SWARMDEV_BIN unset, and a plugin copy holding no swarm), the hook runs nothing, so
# the lead's prompt gets nothing. The copy is a source tree (go.mod, cmd/swarm/) that can also fetch
# (scripts/build.sh), and a go and a gh that log their calls go first on PATH, so a wrapper that built or
# fetched a binary shows here.
copy="${root}/plugin"
mkdir -p "${copy}/hooks" "${copy}/bin/lib" "${copy}/cmd/swarm" "${copy}/scripts" "${root}/nobin-stubs"; : > "${copy}/go.mod"
cp "${HOOK}" "${copy}/hooks/"; cp "${REPO}/bin/lib/binary.sh" "${copy}/bin/lib/"
cp "${REPO}/scripts/build.sh" "${copy}/scripts/"
for s in gh go; do printf '#!/bin/sh\necho "%s $*" >> "%s"\nexit 1\n' "${s}" "${root}/nobin-calls" > "${root}/nobin-stubs/${s}"; done
chmod +x "${root}/nobin-stubs/gh" "${root}/nobin-stubs/go"
rc=0
out="$(cd "${project}" && printf '{"cwd":"%s"}' "${project}" | env -u SWARMDEV_BIN PATH="${root}/nobin-stubs:${PATH}" "${copy}/hooks/user-caught-reminder.sh")" || rc=$?
check "with no binary found the lead's prompt gets nothing" [ "${out}|${rc}" = "|0" ]
check "and no binary is built or fetched for it" [ ! -e "${root}/nobin-calls" -a ! -e "${copy}/swarm" ]

# A stale binary, one older than the entry, says it has no such command and exits 2, as Go does on a name
# its table lacks and on a panic. A UserPromptSubmit hook's exit 2 drops the prompt, so the hook exits 0,
# and it says nothing on either stream.
printf '#!/bin/sh\necho "swarm: the binary has no command %s" >&2\nexit 2\n' "'_user-caught-reminder'" > "${root}/stale-swarm"
chmod +x "${root}/stale-swarm"
rc=0
out="$(cd "${project}" && printf '{"cwd":"%s"}' "${project}" | SWARMDEV_BIN="${root}/stale-swarm" "${HOOK}" 2> "${root}/stale-err")" || rc=$?
check "a stale binary that exits 2 gives the lead's prompt nothing, and the hook exits 0" [ "${out}|${rc}|$(cat "${root}/stale-err")" = "|0|" ]

# hooks.json's UserPromptSubmit commands, run as Claude Code would (through sh, under
# CLAUDE_PLUGIN_ROOT), on an input naming the project, from outside it: agent-state.sh prints
# nothing, so the reminder is all.
cmds="$(python3 -c '
import json, sys
for entry in json.load(open(sys.argv[1]))["hooks"]["UserPromptSubmit"]:
    for h in entry["hooks"]:
        print(h["command"], h.get("timeout"))' "${REPO}/hooks/hooks.json")"
# shellcheck disable=SC2016 # the literal hooks.json holds
check "hooks.json runs it on UserPromptSubmit after agent-state.sh, each with a 30 s timeout" [ "${cmds}" = \
  '"${CLAUDE_PLUGIN_ROOT}/hooks/agent-state.sh" working 30
"${CLAUDE_PLUGIN_ROOT}/hooks/user-caught-reminder.sh" 30' ]
printed=""
while IFS= read -r cmd; do
  printed+="$(cd "${other}" && printf '{"cwd":"%s"}' "${project}" | CLAUDE_PLUGIN_ROOT="${REPO}" sh -c "${cmd% *}")"
done <<< "${cmds}"
check "and the lead's prompt gets the reminder through them" [ "${printed}" = "${REMINDER}" ]

[[ "${fails}" -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
