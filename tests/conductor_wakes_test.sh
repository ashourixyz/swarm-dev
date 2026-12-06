#!/usr/bin/env bash
# conductor_wakes_test.sh — flow's conductor_wakes section and the conductor's watch hold.
# 1. `flow --epic e` prints conductor_wakes over a stand-in conductor session and events.tsv: each wake's
#    reason, tokens read, turn length, whether it acted and its event-to-action time (a wake-held line's
#    seconds included), then per reason, by session age, the pace and the replay, matching a hand count.
# 2. A conductor's watch, with gh a stub on PATH: with wake_action_floor off it returns a no-checks line
#    at once and logs no wake-held; with the floor on and that reason below it, it holds the line
#    for the repo's median CI time since the conductor's last wake for it, and no poll past that, then
#    logs wake-held; a line that needs action (a conflict) is never held; and a line found during a hold
#    ends the hold at once; a watch stopped by TERM during a hold leaves no watcher polling on, and still
#    prints the line it held.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT   # stop_test_group: the cancellation case's watch, on any exit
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

# --- 1. The section, by hand. The session's four wakes (the Go test's stand-in, at 12:00 UTC):
#  1 the brief at 12:00:00, a watch started, ended 12:00:10: 300 read, no action.
#  2 that watch's end at 12:01:40: checks finished, read 2000 (m3 twice counts once), ended at 12:02:10.
#  3 the next watch's end at 12:03:20: a PR opened, the review agent started at 12:03:25: 500 read; the
#    wake-held line at 12:03:15 says the watch held it 30 s, so 35 s from the event to the action.
#  4 the lead's note at 12:06:40, the report written at 12:06:50: 50 read, 10 s to action.
# The pace: CI 300 s and 540 s (two PRs), one review round of 600 s, 2 PRs opened on 1 day.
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
  $'2026-12-01T12:03:15Z\twake-held\tconduct-e\t-\tok ~~ reason=watch:opened seconds=30' \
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
watch:opened	1	1	0%	500	35	35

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

replay_floor	held	merged	tokens_saved	worst_event_to_action_change_s
10%	0	0	0	0
25%	0	0	0	0
50%	0	0	0	0

wake	at	reason	tokens_read	turn_seconds	acted	held_s	event_to_action_s
1	2026-12-01T12:00:00Z	start	300	10	false	0	-
2	2026-12-01T12:01:40Z	watch:checks-finished	2000	30	false	0	-
3	2026-12-01T12:03:20Z	watch:opened	500	5	true	30	35
4	2026-12-01T12:06:40Z	note	50	10	true	0	10

- is no sample in the window, not zero.
WANT
)"
check "flow's conductor_wakes matches the hand count" "${want}" "${got}"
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

# --- 2. The hold. gh answers PR lists from prlist.json, each PR's mergeable state from mergeable-<n>
# (MERGEABLE without one) and every head as having no check runs, so with WATCH_STALL_SECS at 1 a PR
# last updated an hour ago gives watch's no-checks line. A file swap, when there, replaces
# prlist.json after the first list, so a hold's own polls see a PR the first watch did not.
cat > "${ROOT}/bin/gh" <<EOF
#!/bin/sh
F="${ROOT}"
EOF
cat >> "${ROOT}/bin/gh" <<'EOF'
echo "$*" >> "$F/calls"
q=""; p=""; for a in "$@"; do [ "$p" = -q ] && q="$a"; p="$a"; done
case "$1 $2" in "repo view") echo "${3#https://github.com/}"; exit 0 ;; esac
case "$2 $3" in
  "--paginate repos/o/svc/pulls?"*) jq -r "$q" "$F/prlist.json" || exit 1
    [ ! -f "$F/swap" ] || mv "$F/swap" "$F/prlist.json"; exit 0 ;;
esac
case "$2" in
  repos/o/svc/pulls/*) n="${2##*/}"; n="${n%%\?*}"; if [ -f "$F/mergeable-$n" ]; then cat "$F/mergeable-$n"; else echo MERGEABLE; fi ;;
  repos/o/svc/commits/*/check-runs*) echo '0 0' ;;
  *) exit 1 ;;
esac
EOF
chmod +x "${ROOT}/bin/gh"
today="$(date -u +%F)"
ago() { date -u -v-"$1"S +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d "-$1 seconds" +%Y-%m-%dT%H:%M:%SZ; }   # BSD, then GNU
now="$(ago 3600)"
pr() { echo "{\"number\": $1, \"head\": {\"ref\": \"story/$2\", \"sha\": \"head$1\"}, \"updated_at\": \"${now}\"}"; }
# hold_case <floor> — reset the watch's state and the logs: eleven no-checks wakes of conduct-e, none
# acting, the last 1 s ago, and a CI pace of 15 s (one PR, opened to first green), so a hold is ~14 s
# less swarm.sh's start.
hold_case() {
  rm -rf "${P}/.swarm/state" "${ROOT}/swap" "${ROOT}"/mergeable-* "${ROOT}/calls"
  mkdir -p "${P}/.swarm/state"; echo "opened o/svc#1" > "${P}/.swarm/state/watch-seen"; echo "opened o/svc#2" >> "${P}/.swarm/state/watch-seen"
  echo "[$(pr 1 a)]" > "${ROOT}/prlist.json"
  echo "repos_dir = ${ROOT}/repos" > "${P}/.claude/swarm/config"
  [[ "$1" == off ]] || echo "wake_action_floor = $1" >> "${P}/.claude/swarm/config"
  printf '%s\tconduct\tconduct-e\tclaude\topus\thigh\ts-hold\n' "${today}" > "${P}/.swarm/agents.tsv"
  python3 -I - "${PROJECTS}/x/s-hold.jsonl" <<'PY'
import datetime as dt, json, sys
now = dt.datetime.now(dt.timezone.utc)
T = lambda ago: (now - dt.timedelta(seconds=ago)).strftime("%Y-%m-%dT%H:%M:%SZ")
out = [{"type": "user", "timestamp": T(400), "message": {"content": "the brief"}}]
for k in range(11):
    ago = 1 + 30 * (10 - k)
    out += [{"type": "assistant", "timestamp": T(ago + 5), "message": {"id": f"l{k}", "stop_reason": "tool_use", "content": [
                {"type": "tool_use", "id": f"t{k}", "name": "Bash", "input": {"command": "swarm.sh watch --epic e", "run_in_background": True}}]}},
            {"type": "user", "timestamp": T(ago + 5), "toolUseResult": {"backgroundTaskId": f"b{k}"},
             "message": {"content": [{"type": "tool_result", "tool_use_id": f"t{k}", "content": "started"}]}},
            {"type": "assistant", "timestamp": T(ago + 4), "message": {"id": f"e{k}", "stop_reason": "end_turn", "content": []}},
            {"type": "user", "timestamp": T(ago), "message": {"content": f"<task-notification><task-id>b{k}</task-id><status>completed</status></task-notification>"}},
            {"type": "assistant", "timestamp": T(ago), "message": {"id": f"r{k}", "stop_reason": "tool_use", "content": [
                {"type": "tool_use", "id": f"o{k}", "name": "Read", "input": {"file_path": f"/tmp/tasks/b{k}.output"}}]}},
            {"type": "user", "timestamp": T(ago), "message": {"content": [{"type": "tool_result", "tool_use_id": f"o{k}", "content": "o/svc #1 story/a has had no checks for 3600s"}]}}]
open(sys.argv[1], "w").write("\n".join(json.dumps(d) for d in out) + "\n")
PY
  printf '%s\tpr-opened\ts1\t-\tok ~~ url=u1\n%s\tfirst-green\ts1\t-\tok ~~ sha=a\n' \
    "$(ago 60)" "$(ago 45)" > "${P}/.swarm/events.tsv"
}
# watch_run — the conductor's watch's stdout, its no-checks ages made <n>, a |, and the whole seconds it
# took; ${ROOT}/watch-rc holds its exit code. Each case returns on its own: a line at once, or a hold's end. WATCH_SCALE, when set, is its
# sleep scale (0.002 else, a 0.12 s poll).
watch_run() {
  local start out
  echo 0 > "${ROOT}/watch-rc"
  start="$(date +%s)"
  out="$(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT CLAUDE_PROJECTS_DIR="${PROJECTS}" SWARM_SLEEP_SCALE="${WATCH_SCALE:-0.002}" WATCH_STALL_SECS=1 PATH="${ROOT}/bin:${PATH}" \
    bash "${SWARM}" watch --epic e 2>/dev/null)" || echo $? > "${ROOT}/watch-rc"
  # shellcheck disable=SC2001 # a pattern with an anchor, which ${//} has no form for
  printf '%s|%s' "$(sed 's/no checks for [0-9]*s$/no checks for <n>s/' <<< "${out}")" "$(( $(date +%s) - start ))"
}
held_lines() { awk -F'\t' '$2 == "wake-held" { print $3 " " $5 }' "${P}/.swarm/events.tsv"; }
fin="o/svc #1 story/a has had no checks for <n>s"

hold_case off
r="$(watch_run)"
check "floor off: the no-checks line comes at once" "${fin}" "${r%|*}"
check "floor off: well before the pace (under 10 s)" 1 "$(( ${r##*|} < 10 ))"
check "floor off: no wake-held line" "" "$(held_lines)"
check "floor off: the watch exits 0" 0 "$(cat "${ROOT}/watch-rc")"

# At the real 60 s poll, so a hold that ran its last pause whole would end a minute late.
hold_case 50
r="$(WATCH_SCALE=1 watch_run)"
check "floor on, a reason below it: the line still comes, once" "${fin}" "${r%|*}"
check "floor on, a reason below it: held until the CI pace passed (12 s or more)" 1 "$(( ${r##*|} >= 12 ))"
check "floor on: at the real poll, the hold ends with its pace, not a poll late (under 30 s)" 1 "$(( ${r##*|} < 30 ))"
check "floor on, held: the watch exits 0" 0 "$(cat "${ROOT}/watch-rc")"
check "floor on: one wake-held line, naming the reason" "conduct-e ok ~~ reason=watch:no-checks" "$(held_lines | sed 's/ seconds=[0-9]*//; s/ version=.*//')"

hold_case 50
echo CONFLICTING > "${ROOT}/mergeable-1"
r="$(watch_run)"
check "floor on: a conflict, which needs action, comes at once" "o/svc #1 story/a CONFLICTS with its base" "${r%|*}"
check "floor on: the conflict well before the pace (under 10 s)" 1 "$(( ${r##*|} < 10 ))"
check "floor on: a conflict logs no wake-held" "" "$(held_lines)"
check "floor on, a conflict: the watch exits 0" 0 "$(cat "${ROOT}/watch-rc")"

hold_case 50
echo "[$(pr 1 a), $(pr 2 r)]" > "${ROOT}/swap"; echo CONFLICTING > "${ROOT}/mergeable-2"
r="$(watch_run)"
check "floor on: a line found during the hold ends it, both lines printed" "${fin}"$'\n'"o/svc #2 story/r CONFLICTS with its base" "${r%|*}"
check "floor on: that hold ended well before the pace (under 10 s)" 1 "$(( ${r##*|} < 10 ))"
check "floor on, a hold a line ended: the watch exits 0" 0 "$(cat "${ROOT}/watch-rc")"

# A watch stopped by TERM during its hold leaves no watcher behind: a PR that conflicts after the stop is
# never marked seen, so the next watch still reports it. The stop comes once the hold's own watch has
# listed the PRs (the second list call). That watch sleeps out the rest of the hold, then polls once more,
# so the check waits past the hold's end.
hold_case 50
(cd "${P}" && exec env -u HERDR_ENV -u SWARM_PROJECT CLAUDE_PROJECTS_DIR="${PROJECTS}" SWARM_SLEEP_SCALE=0.002 WATCH_STALL_SECS=1 \
  PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" watch --epic e > "${ROOT}/stopped.out" 2>/dev/null) &
wpid=$!
for _ in $(seq 1 300); do [[ $(grep -c 'pulls?' "${ROOT}/calls" 2>/dev/null || true) -ge 2 ]] && break; sleep 0.1; done
kill -TERM "${wpid}" 2>/dev/null || true
wait "${wpid}" 2>/dev/null || true
echo "[$(pr 1 a), $(pr 2 r)]" > "${ROOT}/prlist.json"; echo CONFLICTING > "${ROOT}/mergeable-2"
sleep 18   # past the hold's end (a 15 s pace), when a watcher left behind would poll once more
check "a watch stopped during its hold leaves no watcher to mark a later conflict seen" "" "$(grep -x 'conflict head2' "${P}/.swarm/state/watch-seen" || true)"
check "a watch stopped during its hold still prints the line it held, which watch-seen already marks" "${fin}" \
  "$(sed 's/no checks for [0-9]*s$/no checks for <n>s/' "${ROOT}/stopped.out")"

[[ ${fails} -eq 0 ]] || { echo "${fails} check(s) failed"; exit 1; }
echo "all conductor_wakes checks passed"
