#!/usr/bin/env bash
# lead-stop.sh — the plugin's Stop hook for the lead (hooks/hooks.json). A Claude Code session acts
# only when a message or a notification wakes it, so a lead that ends its turn promising the step
# `next` names leaves that step waiting until the user asks. It runs in the lead's session alone,
# as lead-session.sh's lead_project finds it from session_dir: no agent, a session folder outside any
# worktree, and a swarm project. The session folder is the one the session started in, never the
# shell's when the session names one, and none in a plugin copy. It reads next's step with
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
# allows the stop, so a lead with a reason not to act says so and stops. The whole hook runs within
# LEAD_STOP_SECONDS (times SWARM_SLEEP_SCALE, as make test sets it; 1 at least), under hooks.json's
# 60: next_step alone takes up to half a minute on a busy board, so nothing here runs it twice.
# Every verdict after the step was read is one events.tsv line, `lead-stop <step> blocked|allowed`, its
# outcome's tail role=lead and version= the plugin's; the checkout the tests run from (SWARM_FORBID_PROJECT) gets none.
# Any error (no swarm.sh or python3, no herdr, a lookup that fails, the deadline) allows the stop,
# with nothing on stdout.
# With the project's lead_stop = off (swarm.sh config lead_stop), it allows every stop at once: it
# reads no step and logs no line. With it on, it keeps the step it read in .swarm/lead/stop-step
# (STOP_STEP), dated to when the read started, and reuses it for LEAD_STOP_CACHE_SECONDS, unless a
# story or epic changed since that read started. The board and the panes started checks are read on
# every stop.
set -uo pipefail
LEAD_STOP_SECONDS=45
LEAD_STOP_CACHE_SECONDS=60

input="$(cat)"
# shellcheck source=hooks/lead-session.sh
. "$(dirname "$0")/lead-session.sh" || exit 0
command -v python3 >/dev/null || exit 0
out="$(printf '%s' "${input}" | python3 -I -c '
import json, sys
try:
    d = json.load(sys.stdin)
except ValueError:
    d = None
d = d if isinstance(d, dict) else {}
print("1" if d.get("stop_hook_active") is True else "")
c = d.get("cwd")
print(c if isinstance(c, str) and "\n" not in c else "")' 2>/dev/null)" || exit 0
{ read -r active; read -r cwd; } <<EOF
${out}
EOF
[[ -z "${active}" ]] || exit 0
dir="$(session_dir "${cwd:-${PWD}}")" && project="$(lead_project "${dir}")" || exit 0
deadline="$(perl -MTime::HiRes=time -e 'my $s = shift() * shift(); printf "%.3f", time + ($s < 1 ? 1 : $s)' \
  "${LEAD_STOP_SECONDS}" "${SWARM_SLEEP_SCALE:-1}")" || exit 0

sw="$(cd "$(dirname "$0")/.." && pwd)/bin/swarm.sh"
[[ -x "${sw}" ]] || exit 0

# within <command>... — the command in its own process group, KILLed at the deadline (exit 142), as
# merge.sh's within does: a call that hangs never holds the stop past it.
within() {
  perl -MTime::HiRes=alarm,time -e 'my $t = shift() - time; exit 142 if $t <= 0;
    defined(my $p = fork) or exit 127;
    if (!$p) { setpgrp; exec @ARGV or exit 127 }
    $SIG{ALRM} = sub { kill "KILL", -$p; exit 142 };
    alarm $t; waitpid $p, 0;
    exit($? & 127 ? 128 + ($? & 127) : $? >> 8)' "${deadline}" "$@" < /dev/null 2>/dev/null
}

swarm() { SWARM_PROJECT="${project}" within "${sw}" "$@"; }

# EVENT_SEP: what parts an events.tsv outcome from its key=value tail, as bin/lib/agents.sh's EVENT_SEP.
EVENT_SEP=" ~~ "

# forbidden — the project is the checkout the tests run from (SWARM_FORBID_PROJECT), compared by
# physical path as swarm.sh compares it. A worktree of it (SWARM_PROJECT can name one) logs to its own
# .swarm, never that checkout's.
forbidden() {
  local f
  [[ -n "${SWARM_FORBID_PROJECT:-}" ]] && f="$(cd "${SWARM_FORBID_PROJECT}" 2>/dev/null && pwd -P)" \
    && [[ "$(cd "${project}" 2>/dev/null && pwd -P)" == "${f}" ]]
}

# version — the plugin's version, from its .claude-plugin/plugin.json; fails when that cannot be read
# or holds no version without whitespace, so a line gets no version= rather than an empty one.
version() {
  python3 -I -c 'import json, re, sys
v = json.load(open(sys.argv[1], encoding="utf-8")).get("version")
if not (isinstance(v, str) and re.fullmatch(r"\S+", v)):
    sys.exit(1)
print(v)' "$(dirname "$0")/../.claude-plugin/plugin.json" 2>/dev/null
}

# log <step> <verdict> — append record_event's five fields, the outcome with append_event's tail:
# role=lead, and version= when version gives one. A log that cannot be written changes nothing, and
# the checkout the tests run from gets none.
log() {
  local tail=role=lead v
  forbidden && return 0
  v="$(version)" && tail+=" version=${v}"
  { mkdir -p "${project}/.swarm" \
    && printf '%s\t%s\t%s\t%s\t%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" lead-stop "$1" "${HERDR_PANE_ID:--}" "$2${EVENT_SEP}${tail}" \
      >> "${project}/.swarm/events.tsv"; } 2>/dev/null || true
}

# allow — a lookup failed: allow the stop, which proves nothing either way.
allow() { log "${step}" allowed; exit 0; }

# name <slug> — swarm.sh's agent_name: the agent name swarm.sh gives <slug>.
name() {
  local n
  n="$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]' | tr -c 'a-z0-9_-' '-')"
  [[ "${n}" =~ ^[a-z] ]] || n="s${n}"
  printf '%s' "${n:0:32}"
}

# live <name> <tab> <backlog> — herdr runs, in a pane of this project's (.swarm/state/<tab>, a
# `<pane> [<name>]` line each, as own_panes reads it), the agent <name>, an agent in tab <tab> or
# <tab>-<n> (next_pane's later panes), or with <backlog> 1 the backlog conductor (not a retired one,
# renamed <name>-done, -done2 ...). Outside herdr, or with no agent list, the lookup allows.
live() {
  local agents
  [[ "${HERDR_ENV:-}" == 1 ]] || allow
  agents="$(within "${HERDR_BIN_PATH:-herdr}" agent list)" || allow
  printf '%s' "${agents}" | python3 -I -c '
import glob, json, os, re, sys
state, name, tab, backlog = sys.argv[1:5]
try:
    agents = {a.get("pane_id"): a for a in json.load(sys.stdin)["result"]["agents"]}
except (ValueError, KeyError, TypeError, AttributeError):
    sys.exit(2)
for path in glob.glob(os.path.join(state, "*")):
    t = os.path.basename(path)
    if not os.path.isfile(path) or t.endswith(".tmp"):
        continue
    for line in open(path, errors="replace"):
        f = line.split()
        if not f or len(f) > 2 or not re.fullmatch(r"[A-Za-z0-9]+:[A-Za-z0-9]+", f[0]):
            continue
        a = agents.get(f[0])
        if a is None or a.get("agent_status") in (None, "unknown"):
            continue
        n = a.get("name") or (f[1] if len(f) > 1 else "")
        if name and n == name or backlog == "1" and n.startswith("conduct-backlog-") and not re.search(r"-done[0-9]*$", n):
            sys.exit(0)
        if tab and (t == tab or re.fullmatch(re.escape(tab) + r"-[0-9]+", t)):
            sys.exit(0)
sys.exit(1)' "${project}/.swarm/state" "$1" "$2" "$3" 2>/dev/null
  case $? in 0) return 0 ;; 1) return 1 ;; *) allow ;; esac
}

REPORT="${project}/.swarm/conduct-backlog.report.md"
STOP_STEP="${project}/.swarm/lead/stop-step"

# board — the board's directory (config board_dir), or board_dir once fresh_step has read it; fails
# when the lookup does.
board_dir=""
board() {
  local b="${board_dir}"
  [[ -n "${b}" ]] || b="$(swarm config board_dir)" && [[ -d "${b}" ]] && echo "${b}"
}

# board_newer <file> <board> — a story or epic in <board>, or either folder, is newer than <file>; a
# folder's time moves when a file in it is added or removed.
board_newer() {
  [[ -n "$(find "$2/stories" "$2/epics" \( -name '*.md' -o -type d \) -newer "$1" 2>/dev/null)" ]]
}

# fresh_step — set line to the step STOP_STEP keeps (the step's line alone, the file's time the whole
# second its read started) when that read started under LEAD_STOP_CACHE_SECONDS ago and no story or
# epic is newer than the file; fails otherwise, and for
# the checkout the tests run from, which keeps none. A kept collect is never reused: it always blocks,
# and it clears when the conductor's tab closes, which changes no story or epic. It reads the board
# through board, and keeps it in board_dir for started.
fresh_step() {
  local age l
  ! forbidden && [[ -f "${STOP_STEP}" ]] || return 1
  IFS= read -r l < "${STOP_STEP}" 2>/dev/null || return 1
  # The file's age in seconds; a time in the future prints a negative one, which is never fresh.
  age="$(perl -e 'my @s = stat shift or exit 1; print time - $s[9]' "${STOP_STEP}" 2>/dev/null)" || return 1
  [[ "${age}" =~ ^[0-9]+$ && -n "${l}" && "${l}" != "collect "* ]] && (( age < LEAD_STOP_CACHE_SECONDS )) || return 1
  board_dir="$(board)" || { board_dir=""; return 1; }
  ! board_newer "${STOP_STEP}" "${board_dir}" || return 1
  line="${l}"
}

# keep_step <start> — write STOP_STEP for line, read from <start> (whole seconds), and give the file
# <start> as its time, so a story or epic written while the read ran makes the next stop read again.
# A file that cannot be written changes nothing, and the checkout the tests run from gets none.
keep_step() {
  local tmp
  forbidden && return 0
  { mkdir -p "$(dirname "${STOP_STEP}")" && tmp="$(mktemp "${STOP_STEP}.XXXXXX")"; } 2>/dev/null || return 0
  { printf '%s\n' "${line}" > "${tmp}" && perl -e 'utime $ARGV[0], $ARGV[0], $ARGV[1] or exit 1' "$1" "${tmp}" \
    && mv -f "${tmp}" "${STOP_STEP}"; } 2>/dev/null || rm -f "${tmp}"
}

# not_started <slug> — the backlog conductor's report lists <slug> as `not started: <slug> (...)`.
not_started() {
  awk -v k="not started: $1" '{ i = index($0, k); c = substr($0, i + length(k), 1)
    if (i && (c == "" || c == " " || c == "(")) f = 1 } END { exit !f }' "${REPORT}" 2>/dev/null
}

# backlog_stopped — the backlog conductor's report is newer than every story and epic: a new one
# would stop the same way, so the lead tells the user why and stops (commands/swarm.md, story).
backlog_stopped() {
  local b
  [[ -f "${REPORT}" ]] || return 1
  b="$(board)" || allow
  ! board_newer "${REPORT}" "${b}"
}

# plan_drafted <subject> <branch> <file> — the plan is reported and waits on the user: the critic's
# answer (verify's, the last a planner writes) in .swarm/<subject>/ parses as JSON and is newer than
# the board's <file>, the epic or HLD (an older one belongs to a previous plan, as /plan-epic reads
# it), or the small path's stories are committed on <branch>, past origin's default branch
# (board-pr start makes the branch empty). board-pr done removes the critic's answer of a plan PR
# that closed unmerged, so that plan no longer counts.
plan_drafted() {
  local b base past
  if git -C "${project}" show-ref -q --verify "refs/heads/$2" 2>/dev/null; then
    base="$(git -C "${project}" symbolic-ref -q --short refs/remotes/origin/HEAD 2>/dev/null)" || allow
    past="$(git -C "${project}" rev-list -n 1 "${base}..refs/heads/$2" 2>/dev/null)" || allow
    [[ -z "${past}" ]] || return 0
  fi
  b="$(board)" || allow
  python3 -I -c '
import json, os, sys
try:
    t = os.path.getmtime(sys.argv[2])
except OSError:
    t = 0
try:
    if os.path.getmtime(sys.argv[1]) > t:
        with open(sys.argv[1]) as h:
            json.load(h)
        sys.exit(0)
except (OSError, ValueError):
    pass
sys.exit(1)' "${project}/.swarm/$1/critic.json" "${b}/$3" 2>/dev/null
}

# started — the step next names is under way, or is a stop that waits on the user.
started() {
  case "${step}" in
    plan-epic) plan_drafted "${subject}" "board/scope-${subject}" "epics/${subject}.md" || live "" "scope-${subject}" 0 ;;
    plan-hld)  plan_drafted "${subject}" "board/plan-${subject}" "hld/${subject}.md" || live "" "plan-${subject}" 0 ;;
    hld)       [[ -d "$(dirname "${project}")/$(basename "${project}")-wt/_board-finish-${subject}" ]] ;;
    story)     backlog_stopped || live "$(name "${subject}")" "" 1 ;;
    resume)    not_started "${subject}" || backlog_stopped || live "$(name "${subject}")" "" 1 ;;
    conduct)   live "$(name "conduct-${subject}")" "" 0 ;;
    collect)   return 1 ;;
    *)         return 0 ;;
  esac
}

step=-
lead_stop="$(swarm config lead_stop)" || allow
[[ "${lead_stop}" != off ]] || exit 0
if ! fresh_step; then
  start="$(date +%s)" || allow
  line="$(swarm _step | sed -n 1p)" && [[ -n "${line}" ]] || allow
  keep_step "${start}"
fi
read -r step subject _ <<< "${line}"
subject="${subject:-}"
if started; then log "${step}" allowed; exit 0; fi
log "${step}" blocked
LINE="${line}" python3 -I -c 'import json, os
print(json.dumps({"decision": "block", "reason": "next says: " + os.environ["LINE"] + ". Start it now, or tell the user why it cannot start."}))'
exit 0
