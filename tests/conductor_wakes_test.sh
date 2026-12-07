#!/usr/bin/env bash
# conductor_wakes_test.sh — flow's conductor_wakes section.
# `flow --epic e` prints conductor_wakes over a stand-in conductor session and events.tsv: each wake's
# reason, tokens read, turn length, whether it acted and its event-to-action time, then per reason, by
# session age and the pace, matching a hand count. With no --epic it prints the same tables and no
# list of wakes. A window with none of the wakes, and a log last changed before the window, print the
# no-wakes line.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
export TZ=UTC   # events.tsv's days are local: one zone, so the stand-in day is the day
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$2") <(echo "$3") || true; fails=$((fails + 1)); fi
}
[[ -n "${SWARMDEV_BIN:-}" && -x "${SWARMDEV_BIN}" ]] || { echo "FAIL SWARMDEV_BIN names no binary: run this under make test"; exit 1; }

P="${ROOT}/proj"; PROJECTS="${ROOT}/projects"
mkdir -p "${P}/.claude/swarm" "${P}/docs/epics" "${P}/docs/stories" "${P}/.swarm" "${PROJECTS}/x" "${ROOT}/bin" "${ROOT}/repos"
echo "repos_dir = ${ROOT}/repos" > "${P}/.claude/swarm/config"
git init -q "${ROOT}/repos/svc" && git -C "${ROOT}/repos/svc" remote add origin https://github.com/o/svc
printf -- '---\nstatus: active\n---\n' > "${P}/docs/epics/e.md"
printf -- '---\nstatus: ready\nkind: code\nepic: e\nrepo: svc\n---\n' > "${P}/docs/stories/a.md"
printf -- '---\nstatus: ready\nkind: code\nepic: e\nrepo: svc\n---\n' > "${P}/docs/stories/r.md"

# The section, by hand. The session's four wakes (the Go test's stand-in, at 12:00 UTC):
#  1 the brief at 12:00:00, a watch started, ended 12:00:10: 300 read, no action.
#  2 that watch's end at 12:01:40: checks finished, read 2000 (m3 twice counts once), ended at 12:02:10.
#  3 the next watch's end at 12:03:20: a PR opened, the review agent started at 12:03:25: 500 read, 5 s
#    from the event to the action.
#  4 the lead's note at 12:06:40, the report written at 12:06:50: 50 read, 10 s to action.
# The pace: CI 300 s and 540 s (two PRs), one review round of 600 s, 2 PRs opened on 1 day. The
# stand-in has no builder, so outcomes has no row and merge_wait_min no sample (the Go test counts it).
python3 -I - "${PROJECTS}/x/s-cond.jsonl" <<'PY'
import json, sys
T = lambda s: f"2026-12-01T12:{s // 60:02d}:{s % 60:02d}Z"
out = []
def add(d): out.append(json.dumps(d))
def prompt(s, text): add({"type": "user", "timestamp": T(s), "message": {"role": "user", "content": text}})
def call(s, mid, read, tool, tid, inp, stop=False):
    add({"type": "assistant", "timestamp": T(s), "message": {"id": mid, "stop_reason": "end_turn" if stop else "tool_use",
         "usage": {"cache_read_input_tokens": read}, "content": [{"type": "tool_use", "id": tid, "name": tool, "input": inp}]}})
def reply(s, mid, read):
    add({"type": "assistant", "timestamp": T(s), "message": {"id": mid, "stop_reason": "end_turn",
         "usage": {"cache_read_input_tokens": read}, "content": [{"type": "text", "text": "ok"}]}})
def result(s, tid, content, task=""):
    add({"type": "user", "timestamp": T(s), "toolUseResult": {"backgroundTaskId": task} if task else {},
         "message": {"content": [{"type": "tool_result", "tool_use_id": tid, "content": content}]}})
def ended(s, task): prompt(s, f"<task-notification>\n<task-id>{task}</task-id>\n<status>completed</status>\n</task-notification>")
bg = lambda c: {"command": c, "run_in_background": True}
prompt(0, "You are the conductor for the epic docs/epics/e.md.")
call(5, "m1", 100, "Bash", "tu1", bg("swarm.sh watch --epic e"))
result(6, "tu1", "Output is being written to: /tmp/tasks/b1.output", "b1")
reply(10, "m2", 200)
add({"type": "user", "isSidechain": True, "timestamp": T(50), "message": {"content": "a subagent's prompt"}})
ended(100, "b1")
call(101, "m3", 1000, "Read", "tu2", {"file_path": "/tmp/tasks/b1.output"})
call(101, "m3", 1000, "Read", "tu2", {"file_path": "/tmp/tasks/b1.output"})
result(102, "tu2", "     1\to/svc #1 story/a checks finished on abc1234")
call(110, "m4", 500, "Bash", "tu3", bg("swarm.sh watch --epic e"))
result(111, "tu3", "started", "b2")
reply(130, "m5", 500)
ended(200, "b2")
call(201, "m6", 200, "Bash", "tu4", {"command": "cat /tmp/tasks/b2.output"})
result(202, "tu4", "o/svc #2 story/r opened")
call(205, "m7", 300, "Bash", "tu5", {"command": "swarm.sh review-agent r https://github.com/o/svc/pull/2"}, True)
prompt(400, "From swarm: the lead left you a note in /p/.swarm/inbox/conduct-e.md. Process your inbox now.")
call(410, "m8", 50, "Write", "tu6", {"file_path": "/p/.swarm/conduct-e.report.md", "content": "done"}, True)
open(sys.argv[1], "w").write("\n".join(out) + "\n")
PY
# The session started three days before the window, and its wakes are all in it. Its log changed
# today (the test wrote it), after both windows below, so neither skips it unread.
printf '2026-11-28\tconduct\tconduct-e\tclaude\topus\thigh\ts-cond\n' > "${P}/.swarm/agents.tsv"
printf '%s\n' \
  $'2026-12-01T12:00:00Z\tpr-opened\ts1\t-\tok ~~ url=u1' \
  $'2026-12-01T12:01:00Z\tpr-opened\ts2\t-\tok ~~ url=u2' \
  $'2026-12-01T12:05:00Z\tfirst-green\ts1\t-\tok ~~ sha=a' \
  $'2026-12-01T12:06:00Z\treview-agent\ts1\t-\tok' \
  $'2026-12-01T12:10:00Z\tfirst-green\ts2\t-\tok ~~ sha=b' \
  $'2026-12-01T12:16:00Z\treview-finished\ts1\t-\tok ~~ round=1 verdict=pass' > "${P}/.swarm/events.tsv"
printf '#!/bin/sh\nexit 1\n' > "${ROOT}/bin/gh"; chmod +x "${ROOT}/bin/gh"   # flow reads nothing from gh here
got="$(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT CLAUDE_PROJECTS_DIR="${PROJECTS}" PATH="${ROOT}/bin:${PATH}" \
  SWARM_FLOW_SECTIONS=conductor_wakes bash "${SWARM}" flow --since 2026-12-01 --until 2026-12-01 --epic e 2>&1)" || true
want="$(cat <<'WANT'
## conductor_wakes
conductors	wakes	acted	no_action_share	tokens_read_median	tokens_read_p90	turn_seconds_median
1	4	2	50%	300	2000	10

reason	wakes	acted	no_action_share	tokens_read_median	event_to_action_median_s	event_to_action_p90_s
note	1	1	0%	50	10	10
start	1	0	100%	300	-	-
watch:checks-finished	1	0	100%	2000	-	-
watch:opened	1	1	0%	500	5	5

session_age	wakes	tokens_read_median
1-10	4	300
11-50	0	-
51-200	0	-
201+	0	-

pace	samples	median	p90
ci_min	2	5.0	9.0
review_round_min	1	10.0	10.0
merge_wait_min	0	-	-
prs_opened_per_day	2	2.0	-

wake	at	reason	tokens_read	turn_seconds	acted	event_to_action_s
1	2026-12-01T12:00:00Z	start	300	10	false	-
2	2026-12-01T12:01:40Z	watch:checks-finished	2000	30	false	-
3	2026-12-01T12:03:20Z	watch:opened	500	5	true	5
4	2026-12-01T12:06:40Z	note	50	10	true	10

- is no sample in the window, not zero.
WANT
)"
check "flow's conductor_wakes matches the hand count" "${want}" "${got}"
got="$(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT CLAUDE_PROJECTS_DIR="${PROJECTS}" PATH="${ROOT}/bin:${PATH}" \
  SWARM_FLOW_SECTIONS=conductor_wakes bash "${SWARM}" flow --since 2026-12-01 --until 2026-12-01 2>&1)" || true
check "with no --epic, the same tables and no list of wakes" "$(sed '/^wake\tat\t/,/^$/d' <<< "${want}")" "${got}"
got="$(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT CLAUDE_PROJECTS_DIR="${PROJECTS}" PATH="${ROOT}/bin:${PATH}" \
  SWARM_FLOW_SECTIONS=conductor_wakes bash "${SWARM}" flow --since 2026-12-02 --until 2026-12-02 --epic e 2>&1 | sed -n 2p)" || true
check "a window after the wakes counts none of them, though their log changed in it" \
  "no conductor wakes: no conduct session in agents.tsv has a readable log with a wake in the window" "${got}"
# A log last changed before the window is not read, so its wakes, dated in the window here, are not
# counted: no real wake can postdate its log's last change.
touch -t 202611300000 "${PROJECTS}/x/s-cond.jsonl"
got="$(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT CLAUDE_PROJECTS_DIR="${PROJECTS}" PATH="${ROOT}/bin:${PATH}" \
  SWARM_FLOW_SECTIONS=conductor_wakes bash "${SWARM}" flow --since 2026-12-01 --until 2026-12-01 --epic e 2>&1 | sed -n 2p)" || true
check "a log last changed before the window is not read" \
  "no conductor wakes: no conduct session in agents.tsv has a readable log with a wake in the window" "${got}"

[[ ${fails} -eq 0 ]] || { echo "${fails} check(s) failed"; exit 1; }
echo "all conductor_wakes checks passed"
