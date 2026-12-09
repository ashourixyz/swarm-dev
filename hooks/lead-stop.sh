#!/usr/bin/env bash
# lead-stop.sh — the plugin's Stop hook for the lead (hooks/hooks.json). A Claude Code session acts
# only when a message or a notification wakes it, so a lead that ends its turn promising the step
# `next` names leaves that step waiting until the user asks. It runs in the lead's session alone,
# as lead-session.sh's lead_project finds it from session_dir: no agent, a session folder outside any
# worktree, and a swarm project. The session folder is the one the session started in, never the
# shell's when the session names one, and none in a plugin copy.
# The hook keeps only that gate. The decision is the swarm binary's, `_lead-stop <plugin root>
# <project>` (cmd/swarm/lead_stop.go), which reads the hook's stdin and prints the block decision, when
# there is one, on the hook's stdout. The binary is found by bin/lib/binary.sh's binary_find rule,
# written here in sh, as agent-state.sh finds it: SWARMDEV_BIN when it is set (a bare name is a file in
# the cwd, never a PATH lookup), else <root>/swarm, the root one level up from this file's folder; it
# must be an executable file. With no binary the hook allows the stop. It exits 0 whatever the binary
# exits, with the binary's stderr dropped: Claude Code reads a Stop hook's exit 2 as a block, and a Go
# panic, or a stale binary with no _lead-stop, exits 2.
# The session folder is CLAUDE_PROJECT_DIR, which Claude Code sets for each hook it runs. Only when that
# names no folder does the hook read the input's cwd, by python3 -I (so no json.py in the lead's folder
# stands in for the stdlib's), and hand the binary the input it read; otherwise the binary reads the
# hook's stdin itself, and the hook starts no python3. In an agent's session (SWARM_AGENT or
# SWARM_GH_CALLER, lead_project's first rule) it exits before it reads anything.
# The binary decides as this hook did up to v0.40.0. It reads next's step with
# `swarm.sh _step`, next_step alone: next adds gh calls (conductors_queued) for lines past the first.
# When the step is plan-epic, plan-hld, hld, story, resume, collect or conduct and has not started,
# it prints a block decision naming the line; any other step allows the stop. collect is the lead's
# own step, so it always blocks. hld has started once its finish board-PR worktree,
# <repo>-wt/_board-finish-<hld>, exists. Another step has started when herdr runs an agent in one of
# the project's panes (.swarm/state) named as agent_name names it (the subject, or conduct-<epic> for
# conduct; for story and resume, the backlog conductor too, not a retired one), or for plan-epic any
# agent in tab scope-<epic> or scope-<epic>-<n> (plan-hld: plan-<hld>). A pane with no agent, or one
# herdr calls unknown, is no agent. The stops the lead makes to wait on the user count as started
# too: plan-epic once its plan is reported (the critic's answer in .swarm/<epic>/, newer than the
# epic and parsing, or stories committed on the board/scope-<epic> branch, the small path's), and
# plan-hld the same with the HLD and board/plan-<hld>; story once the backlog conductor's
# report is newer than every story and epic (commands/swarm.md); and resume once that holds or the
# report lists the slug under `not started:`. stop_hook_active (the turn was blocked once already)
# allows the stop, so a lead with a reason not to act says so and stops. The whole decision runs
# within 45 seconds (times SWARM_SLEEP_SCALE, as make test sets it; 1 at least), under hooks.json's
# 60: next_step alone takes up to half a minute on a busy board, so nothing runs it twice.
# Every verdict after the step was read is one events.tsv line, `lead-stop <step> blocked|allowed`, its
# outcome's tail role=lead and version= the plugin's; the checkout the tests run from (SWARM_FORBID_PROJECT), or a worktree of it, gets none.
# Any error (no swarm.sh, no herdr, a lookup that fails, the deadline) allows the stop, with nothing
# on stdout.
# With the project's lead_stop = off (swarm.sh config lead_stop), it allows every stop at once: it
# reads no step and logs no line. With it on, it keeps the step it read in .swarm/lead/stop-step,
# dated to when the read started, and reuses it for 60 seconds, unless a story or epic changed since
# that read started. The board and the panes started checks are read on every stop.
# Two parts differ from the hook as it was. The binary runs the herdr on PATH, where the hook ran
# ${HERDR_BIN_PATH:-herdr}; herdr sets HERDR_BIN_PATH in its panes to the herdr swarm.sh already runs
# from PATH. And at the deadline it stops waiting for a swarm.sh call, which runs on to its own end
# with its output dropped, where the hook killed its process group.
set -uo pipefail

# lead_project's first rule, checked before anything else: every agent's turn ends with this hook, and
# in an agent's session it then forks and starts nothing. lead_project still checks it.
[[ -z "${SWARM_AGENT:-}" && -z "${SWARM_GH_CALLER:-}" ]] || exit 0
here="${0%/*}"
[[ "${here}" != "$0" ]] || here=.
[[ -n "${here}" ]] || here=/
# shellcheck source=hooks/lead-session.sh
. "${here}/lead-session.sh" || exit 0

cwd="" input="" read_input=""
if [[ -z "${CLAUDE_PROJECT_DIR:-}" || ! -d "${CLAUDE_PROJECT_DIR}" ]]; then
  input="$(cat)" read_input=1
  command -v python3 >/dev/null || exit 0
  out="$(printf '%s' "${input}" | python3 -I -c '
import json, sys
try:
    d = json.load(sys.stdin)
except ValueError:
    d = None
d = d if isinstance(d, dict) else {}
c = d.get("cwd")
print(c if isinstance(c, str) and "\n" not in c else "")' 2>/dev/null)" || exit 0
  read -r cwd <<< "${out}"
fi
dir="$(session_dir "${cwd:-${PWD}}")" && project="$(lead_project "${dir}")" || exit 0
root="$(cd "${here}/.." && pwd)" || exit 0
if [[ -n "${SWARMDEV_BIN+set}" ]]; then bin="${SWARMDEV_BIN}"; else bin="${root}/swarm"; fi
[[ "${bin}" == */* ]] || bin="./${bin}"
[[ -f "${bin}" && -x "${bin}" ]] || exit 0
if [[ -n "${read_input}" ]]; then
  "${bin}" _lead-stop "${root}" "${project}" <<< "${input}" 2>/dev/null
else
  "${bin}" _lead-stop "${root}" "${project}" 2>/dev/null
fi
exit 0
