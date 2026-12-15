#!/usr/bin/env bash
# backlog_test.sh — `swarm.sh conduct --backlog`: the backlog conductor for the ready stories with no
# epic. Its brief (scope, waves, review, merge rule by merge mode), its refusal on a board with an
# epics/backlog.md, and how `next` waits on it and collects it. herdr, gh and claude are stubs on PATH.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
# No trust file here, so require_trusted lets the fixture agents start whatever ~/.claude.json says.
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects"
# The user's settings allow swarm.sh merge, so a conductor may start under merge = agent (merge_rule_stop).
mkdir -p "${CLAUDE_CONFIG_DIR}"; echo '{"permissions":{"allow":["Bash(swarm.sh merge *)"]}}' > "${CLAUDE_CONFIG_DIR}/settings.json"
# The claude stub goes first on PATH, so no run here reaches the real claude.
STUB_BIN="${ROOT}/stub-bin"; mkdir -p "${STUB_BIN}"; cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${STUB_BIN}/claude"
export PATH="${STUB_BIN}:${PATH}"
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo "no, got: $2"; fi; }
hasnt() { if grep -qF -- "$1" <<< "$2"; then echo "has '$1'"; else echo no; fi; }
# para <pattern> <text> — the paragraph of <text> that starts on the line matching <pattern>.
para() { awk -v pat="$1" 'index($0, pat) { on = 1 } on && /^$/ { exit } on' <<< "$2"; }
item() { # <board> <path> <front-matter line>...
  local path="$1/$2" title; shift 2
  title="$(basename "${path}" .md)"
  mkdir -p "$(dirname "${path}")"
  { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${title}"; } > "${path}"
}

# herdr: logs every call; each new pane is w:<n>, each tab t<n>; agent start and list track agents.
mkdir -p "${ROOT}/bin"
printf '#!/bin/sh\nH="%s"\n' "${ROOT}" > "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'EOF'
echo "$*" >> "$H/herdr.log"
next() { n=$(($(cat "$H/n" 2>/dev/null || echo 0) + 1)); echo "$n" > "$H/n"; }
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;   # start_agent's require_herdr_version
  "workspace list")   echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t0"}}}' ;;
  "tab create")       next; echo "t$n $(echo "$*" | sed 's/.*--label \([^ ]*\).*/\1/')" >> "$H/tabs"
                      echo "{\"result\":{\"root_pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "tab list")         awk 'BEGIN { printf "{\"result\":{\"tabs\":[" }
                           { printf "%s{\"tab_id\":\"%s\",\"label\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
                           END { print "]}}" }' "$H/tabs" 2>/dev/null || echo '{"result":{"tabs":[]}}' ;;
  "agent prompt")     echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent start")      echo "$3 $(echo "$*" | sed 's/.*--pane \([^ ]*\).*/\1/')" >> "$H/agents" ;;
  "agent list")       awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                           { printf "%s{\"name\":\"%s\",\"agent_status\":\"idle\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
                           END { print "]}}" }' "$H/agents" 2>/dev/null || echo '{"result":{"agents":[]}}' ;;
  # Only once a test writes pane-cwds ("<pane> <cwd>" lines): its panes, and each agent's with no cwd.
  "pane list")        [ -e "$H/pane-cwds" ] || exit 0
                      awk 'BEGIN { printf "{\"result\":{\"panes\":[" }
                           { printf "%s{\"pane_id\":\"%s\",\"cwd\":\"%s\"}", (n++ ? "," : ""), (FILENAME ~ /cwds$/ ? $1 : $2), (FILENAME ~ /cwds$/ ? $2 : "") }
                           END { print "]}}" }' "$H/agents" "$H/pane-cwds" 2>/dev/null ;;
  "pane close"|"tab close") p=$3; [ "$1" = tab ] && p="w:${3#t}"
                      [ -e "$H/agents" ] && awk -v p="$p" '$2 != p' "$H/agents" > "$H/agents.tmp" && mv "$H/agents.tmp" "$H/agents" ;;
esac
EOF
printf '#!/bin/sh\necho "[]"\n' > "${ROOT}/bin/gh"
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/gh"

p="${ROOT}/proj"; b="${p}/docs"
mkdir -p "${p}/.claude/swarm"; : > "${p}/.claude/swarm/config"
git -C "${p}" init -q
run() { (cd "${p}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" "$@" 2>&1); }
item "${b}" epics/e.md "status: active"
item "${b}" stories/s1.md "status: ready" "kind: code" "epic: e"
item "${b}" stories/o1.md "status: ready" "kind: code"
brief="${p}/.swarm/briefs/conduct-backlog.md"

# --- unblock --startable: o1 is running (its worktree exists) and o2 is ready with no build, as a board
# PR adds one: unblock readies neither, so it prints no ready: line.
mkdir -p "${ROOT}/proj-wt/o1"
item "${b}" stories/o2.md "status: ready" "kind: code"
check "unblock --startable --backlog lists the ready story with no epic and no build, not the running one" "startable: o2" \
  "$(run unblock --startable --backlog)"
check "unblock --startable <epic> lists only that epic's ready stories with no build" "startable: s1" "$(run unblock --startable e)"
check "unblock --startable with no scope is refused" "yes" "$(has "--startable takes <epic> or --backlog" "$(run unblock --startable || true)")"
check "unblock --startable refuses a third argument and a slug that is not [a-z0-9-]" "yes|yes" \
  "$(has "--startable takes <epic> or --backlog" "$(run unblock --startable e --backlog || true)")|$(has "--startable takes <epic> or --backlog" "$(run unblock --startable ../e || true)")"
# An epic whose file is gone has finished: unblock still runs (bx, blocked on the finished fin, is
# readied), then nothing is startable; a bare backlog is such an epic, never --backlog.
item "${b}" stories/bx.md "status: blocked" "kind: code" "epic: other" "depends_on: [fin]"
check "unblock --startable of an epic whose file is gone runs unblock, then lists nothing and exits 0; a bare backlog is that, not --backlog" "ready: bx|0|" \
  "$(run unblock --startable gone)|$(run unblock --startable gone >/dev/null; echo $?)|$(run unblock --startable backlog)"
# st depends on o1, still open (running): it starts stacked on it. rp's last event is reconcile's reopen
# (its PR closed unmerged; a pane-closed line after it does not count), which the lead decides on.
item "${b}" stories/st.md "status: ready" "kind: code" "depends_on: [o1]"
item "${b}" stories/rp.md "status: ready" "kind: code" "prs: https://github.com/o/r/pull/9"
printf '2026-10-22T10:00:00Z\treconcile\trp\t-\tok (reopened)\n' >> "${p}/.swarm/events.tsv"
# A tidy after the reopen closed rp's empty pane: its pane-closed line does not hide the reopen.
printf '2026-10-22T10:05:00Z\tpane-closed\trp\t-\tok ~~ pane=w:9 slug=rp\n' >> "${p}/.swarm/events.tsv"
check "unblock --startable marks a story stacked on an open parent, and one whose PR closed unmerged" \
  "startable: o2|startable: rp (its PR https://github.com/o/r/pull/9 was closed unmerged)|startable: st (stacked on o1)" \
  "$(run unblock --startable --backlog | paste -sd'|' -)"
rm -r "${ROOT}/proj-wt/o1" "${b}/stories/o2.md" "${b}/stories/bx.md" "${b}/stories/st.md" "${b}/stories/rp.md"

# --- epic deps: ws's own depends_on (fin, gone) is finished, but its epic ew waits on the open epic
# ed, so unblock leaves it blocked and status says why; once ed is done, unblock readies it. wc's epic
# ec names its split parent px in depends_on, which is open while ec is: that never holds wc.
item "${b}" epics/ed.md "status: active"
item "${b}" epics/ew.md "status: active" "depends_on: [ed]"
item "${b}" epics/px.md "status: split"
item "${b}" epics/ec.md "status: active" "parent: px" "depends_on: [px]"
item "${b}" stories/ws.md "status: blocked" "kind: code" "epic: ew" "depends_on: [fin]"
item "${b}" stories/wc.md "status: blocked" "kind: code" "epic: ec" "depends_on: [fin]"
out="$(run unblock)"
check "epic deps: unblock leaves ws blocked while its epic waits on an open epic, and readies wc, whose epic names only its parent" \
  "ready: wc|yes" \
  "${out}|$(has "blocked: ws (its depends_on is finished, but its epic ew waits on ed)" "$(run status --all)")"
item "${b}" epics/ed.md "status: done"
check "epic deps: once the epic it waits on is done, unblock readies ws" "ready: ws" "$(run unblock)"
rm -r "${b}/epics/ed.md" "${b}/epics/ew.md" "${b}/epics/px.md" "${b}/epics/ec.md" "${b}/stories/ws.md" "${b}/stories/wc.md"
# A board PR merged on GitHub: --startable reads the board as reconcile last left it and never fetches,
# so the upstream's new n1 is not listed and the checkout's upstream ref has not moved.
g() { git -c user.name=t -c user.email=t@t "$@"; }
git init -q --bare "${ROOT}/up.git"; g clone -q "${ROOT}/up.git" "${ROOT}/up"
mkdir -p "${ROOT}/up/.claude/swarm" "${ROOT}/up/docs/stories"; : > "${ROOT}/up/.claude/swarm/config"
g -C "${ROOT}/up" add -A; g -C "${ROOT}/up" commit -qm init; g -C "${ROOT}/up" push -q origin HEAD
g clone -q "${ROOT}/up.git" "${ROOT}/ff"
item "${ROOT}/up/docs" stories/n1.md "status: ready" "kind: code"
g -C "${ROOT}/up" add -A; g -C "${ROOT}/up" commit -qm "board PR"; g -C "${ROOT}/up" push -q origin HEAD
was="$(git -C "${ROOT}/ff" rev-parse '@{upstream}')"
check "unblock --startable never fetches or pulls: the upstream's new story is not listed and the upstream ref is unchanged" "|same" \
  "$(cd "${ROOT}/ff" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" unblock --startable --backlog 2>/dev/null)|$([[ "$(git -C "${ROOT}/ff" rev-parse '@{upstream}')" == "${was}" ]] && echo same || echo moved)"

# --- A board with an epic named backlog: conduct --backlog starts nothing.
item "${b}" epics/backlog.md "status: active"
out="$(run conduct --backlog || echo "exit $?")"
check "with an epics/backlog.md, conduct --backlog fails naming it, and starts nothing" "yes|yes|no|no" \
  "$(has "exit 1" "${out}")|$(has "epics/backlog.md" "${out}")|$(grep -q '^agent start' "${ROOT}/herdr.log" 2>/dev/null && echo yes || echo no)|$([[ -e "${brief}" ]] && echo yes || echo no)"
out="$(run conduct backlog || echo "exit $?")"
check "conduct backlog (an epic of that name) is refused too, and starts nothing" "yes|no" \
  "$(has "exit 1" "${out}")|$(grep -q '^agent start' "${ROOT}/herdr.log" 2>/dev/null && echo yes || echo no)"
rm "${b}/epics/backlog.md"

# --- merge = human: the brief, and next waiting on it, then collecting it.
run conduct --backlog >/dev/null
bl="$(cat "${brief}" 2>/dev/null || true)"
bn="$(sed -n 's/^agent start \(conduct-backlog-[^ ]*\) .*/\1/p' "${ROOT}/herdr.log" | head -1)"
check "conduct --backlog starts conduct-backlog-<project dir>-<path hash> in a workspace labelled <project> · backlog" "yes|yes" \
  "$([[ "${bn}" =~ ^conduct-backlog-proj-[0-9a-f]{6}$ ]] && echo yes || echo "no, got: ${bn}")|$(has "workspace create --label proj · backlog " "$(cat "${ROOT}/herdr.log")")"
# shellcheck disable=SC2016 # the backticks are the brief's
check "the backlog brief names stories with no epic:, story --strict and watch --backlog" "yes|yes|yes|yes" \
  "$(has 'You are the backlog conductor: you build the ready stories on the board with no `epic:`.' "${bl}")|$(has 'Start only stories with no `epic:`, and leave every epic and its stories alone.' "${bl}")|$(has 'swarm.sh story --strict <slug>' "${bl}")|$(has 'swarm.sh watch --backlog` in the background' "${bl}")"
check "the backlog brief has no epic file, no epic scope and no 'of this epic'" "no|no|no|no" \
  "$(hasnt "epics/backlog.md" "${bl}")|$(hasnt "Stay inside this epic" "${bl}")|$(hasnt "of this epic" "${bl}")|$(hasnt "or verify" "${bl}")"
# shellcheck disable=SC2016 # the backticks are the brief's
check "the backlog brief never runs story for a started story, and reports one it could not start or whose build died" "yes|yes|yes|0" \
  "$(has 'has already started: never
run `swarm.sh story` for it again.' "${bl}")|$(has 'report it as not started, with the reason `build died`.' "${bl}")|$(has 'one line each:
`not started: <slug> (<the refusal'"'"'s first line>)`.' "${bl}")|$(grep -c 'swarm.sh story <slug>' <<< "${bl}" || true)"
# shellcheck disable=SC2016 # the backticks are the brief's
check "with merge = human, the backlog brief leaves the handover to the review agent, never runs swarm.sh merge, and stops only once no agent work is left" "yes|no|yes|no" \
  "$(has 'A story'"'"'s review agent hands its PR to the user itself, with `swarm.sh review`, unless an HLD' "${bl}")|$(hasnt "swarm.sh merge --" "${bl}")|$(has 'ends `finish: the backlog has no agent work left` says none is' "$(tr -s '[:space:]' ' ' <<< "${bl}")")|$(hasnt "swarm.sh review <epic>" "${bl}")"
# shellcheck disable=SC2016 # the backticks are the brief's
check "with merge = human, a refusal naming another one-off in review is reported as not started, not waited on" "yes" \
  "$(has "Report the
refused story as \`not started: <slug> (waits on <other>'s merge)\`." "${bl}")"
# startable_bl <brief> — the startable rule after a merge, after an inbox note and after each wait, and
# no wording that starts only what unblock readied.
startable_bl() {
  local b; b="$(tr -s '[:space:]' ' ' <<< "$1")"
  # shellcheck disable=SC2016 # the backticks are the brief's
  echo "$(grep -oF 'run `swarm.sh unblock --startable --backlog`, and start each story it prints as `startable:` (every ready backlog story whose build has not started, whether or not this unblock readied it) that clashes with no running one, with `swarm.sh story --strict <slug>`. It reads the board as reconcile last left it, and never pulls. Skip a story you closed in this wave (the give-up rule starts it again in a later one), one the give-up rule says not to start again, and one a `not held:` line left `ready` for the lead. Never start a line that ends `(its PR <url> was closed unmerged)`: list it in your report for the lead.' <<< "${b}" | wc -l | tr -d ' ')|$(has 'If that last pass read a note, then run `swarm.sh unblock --startable --backlog`' "${b}")|$(grep -qE 'start what it readies|it prints as `ready:`|starts? (only )?(the )?stories (its own )?unblock readie' <<< "${b}" && echo limited || echo no)"
}
check "with merge = human, the backlog conductor starts every ready story with no epic and no build after a merge and after a note" "3|yes|no" "$(startable_bl "${bl}")"
check "the backlog conductor reports to conduct-backlog.report.md" "yes" "$(has "${p}/.swarm/conduct-backlog.report.md" "${bl}")"
nx="$(run next)"
# e's front line (its conductor's record not yet written when next read it) comes first, then the step.
check "with the backlog conductor alive, next waits on it, after e's front line" "conduct e|wait ${bn}" "$(sed -n 1p <<< "${nx}")|$(sed -n 2p <<< "${nx}")"
echo reported > "${p}/.swarm/conduct-backlog.report.md"; TZ=UTC touch -t 202610010800 "${p}/.swarm/conduct-backlog.report.md"
nx="$(run next)"
# Its report is a front line first, named as conductor_name backlog names it, with the report's time
# and path, and the close that collects it under that name.
check "once the backlog conductor has reported, next names its report, then collects it" \
  "idle: conductor ${bn} has reported (2026-10-01T08:00:00Z), exit: read $(cd "${p}" && pwd -P)/.swarm/conduct-backlog.report.md and relay it, then swarm.sh close ${bn}|collect ${bn}" "$(sed -n 1p <<< "${nx}")|$(sed -n 2p <<< "${nx}")"
run close "${bn}" >/dev/null
run close conduct-e >/dev/null   # next started it: e has a ready story and no conductor

# --- The epic conductor's brief: the same review paragraph, and no 'or verify'. The paragraph starts each
# PR's review agent once and leaves it alone: if a brief again waits on reviews, tells findings or logs
# them, the review agent and the conductor would both drive one PR, and these go red.
run conduct e >/dev/null
eb="$(cat "${p}/.swarm/briefs/conduct-e.md")"
check "the backlog brief's review paragraph is the epic conductor's" "same" \
  "$([[ -n "$(para "A story is reviewed only by" "${bl}")" && "$(para "A story is reviewed only by" "${bl}")" == "$(para "A story is reviewed only by" "${eb}")" ]] && echo same || echo differs)"
check "the epic conductor keeps its scope and drops 'or verify'" "yes|no" "$(has "Stay inside this epic" "${eb}")|$(hasnt "or verify" "${eb}")"
for which in bl eb; do
  rflat="$(tr -s '[:space:]' ' ' <<< "$(para "A story is reviewed only by" "${!which}")")"; all="$(tr -s '[:space:]' ' ' <<< "${!which}")"
  # shellcheck disable=SC2016 # the backticks are the brief's
  check "the ${which} brief's review paragraph starts review-agent on watch's opened line, on queued: and for a kept: PR, and never waits on a PR or a review agent" "yes|yes|yes|yes" \
    "$(has '`<repo> #<n> story/<slug> opened`, a PR of yours has opened: start its review agent once, at once, with `'"${SWARM}"' review-agent <slug> <PR URL>`.' "${rflat}")|$(has '`queued: <repo> #<n> <branch> green <m>m with no review on <sha>`, that head has had no review: start its review agent then, the same way.' "${rflat}")|$(has 'lists as `kept:` (a close kept its PR unreviewed) gets one the same way' "${rflat}")|$(has 'Never wait on a PR or a review agent' "${rflat}")"
  # Its one wait on a review agent: on a head moved: stop note, while the agent that sent it ends its turn.
  check "the ${which} brief waits on a review agent only once, and never tells findings, logs a declined finding or reviews the moment a head is green" "1|0|0|0" \
    "$(grep -c 'swarm.sh wait review-<slug>' <<< "${all}" || true)|$(grep -c 'tell <slug> findings' <<< "${all}" || true)|$(grep -c 'log-finding --declined' <<< "${all}" || true)|$(grep -c "The moment a story's PR head is green" <<< "${all}" || true)"
done
check "the conductor briefs have no batch wording" "no|no|no|no" \
  "$(hasnt batch "${eb}${bl}")|$(hasnt "later round" "${eb}${bl}")|$(hasnt "wait for any" "${eb}${bl}")|$(hasnt "Do not wait for other PRs" "${eb}${bl}")"
check "with merge = human, the epic conductor still puts the epic in review" "yes" "$(has "swarm.sh review <epic> <every PR URL still waiting>" "${eb}")"
run close conduct-e >/dev/null

# --- merge = agent: the conductor merges each pinned head.
echo "merge = agent" > "${p}/.claude/swarm/config"
run conduct --backlog >/dev/null
check "a conduct that removes an earlier run's report logs the report's time first, for outcomes' held_min" "ok (2026-10-01T08:00:00Z)|gone" \
  "$(awk -F'\t' '$2 == "report" && $3 == "backlog" { print $5 }' "${p}/.swarm/events.tsv" | no_version)|$([[ -e "${p}/.swarm/conduct-backlog.report.md" ]] && echo there || echo gone)"
bl="$(cat "${brief}")"
# shellcheck disable=SC2016 # the backticks are the brief's
check "with merge = agent, the backlog conductor waits on its own one-off's merge, as an epic's does, unless it costs money" "yes" \
  "$(has 'If the refusal ends `(costs money)`, only the user merges the named story, maybe days later: do not wait for it, and report yours as `not started: <slug> (waits on <other>'"'"'s merge)`.' "${bl}")"
# shellcheck disable=SC2016 # the backticks are the brief's
check "with merge = agent, the backlog conductor also stops when CI on the base timed out or is red with no fix-main line" "yes" \
  "$(has 'The one exception: stop and report at once when CI on the base timed out, or is red with no `fix-main:` line.' "$(tr -s '[:space:]' ' ' <<< "${bl}")")"
# shellcheck disable=SC2016 # the backticks are the brief's
check "with merge = agent, the backlog brief leaves the merge to the review agent, starts unblocked stories with no epic, and finishes no epic" "yes|yes|no|no" \
  "$(has "A story's review agent merges its PR itself, with \`swarm.sh merge\`: never merge a story's PR yourself." "$(tr -s '[:space:]' ' ' <<< "${bl}")")|$(has 'start each story it prints as `startable:` (every ready backlog story whose build has not started' "${bl}")|$(hasnt "of this epic" "${bl}")|$(hasnt "swarm.sh finish <epic>" "${bl}")"

check "with merge = agent, the backlog conductor starts every ready story with no epic and no build after a merge and after a note" "3|yes|no" "$(startable_bl "${bl}")"
run close "${bn}" >/dev/null
run conduct e >/dev/null
# shellcheck disable=SC2016 # the backticks are the brief's
check "with merge = agent, the epic conductor still finishes the epic" "yes" "$(has '`swarm.sh finish <epic>` only on a board outside the repo' "$(cat "${p}/.swarm/briefs/conduct-e.md")")"

# --- An epic conductor's workspace: the epic's parent:, read as the template writes it (a trailing
# comment) or quoted, else the epic's own slug.
item "${b}" epics/c1.md "status: active" "parent: big-epic            # only on a child epic of a split one"
item "${b}" epics/c2.md "status: active" 'parent: "big-epic"'
item "${b}" stories/c1s.md "status: ready" "kind: code" "epic: c1"
item "${b}" stories/c2s.md "status: ready" "kind: code" "epic: c2"
item "${b}" epics/solo.md "status: active"
item "${b}" stories/solos.md "status: ready" "kind: code" "epic: solo"
: > "${ROOT}/herdr.log"
o1="$(run conduct c1 || echo "exit $?")"; o2="$(run conduct c2 || echo "exit $?")"; o3="$(run conduct solo || echo "exit $?")"
check "conduct names the workspace <project> · a commented or quoted parent:, else the epic" "yes|yes|yes|2|yes" \
  "$(has "workspace proj · big-epic (w)" "${o1}")|$(has "workspace proj · big-epic (w)" "${o2}")|$(has "workspace proj · solo (w)" "${o3}")|$(grep -c 'workspace create --label proj · big-epic ' "${ROOT}/herdr.log")|$(has "workspace create --label proj · solo " "$(cat "${ROOT}/herdr.log")")"

# --- The clash check between two backlog stories compares parts: a bare file does not clash with a
# part of it, the same part does. Built in svc, a repo beside the project with a main on its remote.
g -c init.defaultBranch=main init -q --bare "${ROOT}/svc.git"; g clone -q "${ROOT}/svc.git" "${ROOT}/svc" 2>/dev/null
g -C "${ROOT}/svc" commit -q --allow-empty -m init && git -C "${ROOT}/svc" push -q origin HEAD:main
item "${b}" stories/kopen.md "status: review" "kind: code" "repo: svc" "touches: [bin/swarm.sh:load_config]"
item "${b}" stories/kbare.md "status: ready" "kind: code" "repo: svc" "touches: [bin/swarm.sh]"
item "${b}" stories/kpart.md "status: ready" "kind: code" "repo: svc" "touches: [bin/swarm.sh:load_config and the dispatch]"
rc1=0; out1="$(run story --strict kbare)" || rc1=$?; rc2=0; out2="$(run story --strict kpart)" || rc2=$?
check "story --strict between backlog stories starts one whose bare file the open one names a part of, and refuses one naming the same part" \
  "0|no|fail|yes" "${rc1}|$(hasnt "kopen" "${out1}")|$([[ ${rc2} -ne 0 ]] && echo fail || echo ok)|$(has "kpart: kopen (epic none) is open and touches bin/swarm.sh:load_config" "${out2}")"

# --- stack on clash: with stack_on_clash = on, a ready story whose touches clash with one open PR's
# story starts stacked on that PR's branch; with off, or with two such PRs, it waits as before. gh
# answers `pr list --head story/<p>` with a URL only where ${ROOT}/open-prs/<p> exists, so a parent with
# no open PR reads as one. pa is in review with an open PR; pb and pc both are, on another part, and
# pd is ready with its build started (its worktree is there) and no PR yet.
cat > "${ROOT}/bin/gh" <<EOF
#!/bin/sh
case "\$*" in
  *"--head story/"*) b="\$*"; b="\${b##*--head story/}"; b="\${b%% *}"
                     [ -e "${ROOT}/open-prs/\${b}" ] && cat "${ROOT}/open-prs/\${b}"; exit 0 ;;
esac
echo "[]"
EOF
mkdir -p "${ROOT}/open-prs"
for o in pa:a:1 pb:b:2 pc:b:3 pd:d:4; do
  n="${o##*:}"; f="${o#*:}"; f="${f%:*}"; o="${o%%:*}"
  if [[ "${o}" == pd ]]; then
    mkdir -p "${ROOT}/svc-wt/pd"; item "${b}" stories/pd.md "status: ready" "kind: code" "repo: svc" "touches: [lib/d.sh:shared part]"
    continue
  fi
  echo "https://github.com/o/svc/pull/${n}" > "${ROOT}/open-prs/${o}"
  item "${b}" "stories/${o}.md" "status: review" "kind: code" "repo: svc" "prs: https://github.com/o/svc/pull/${n}" \
    "touches: [lib/${f}.sh:shared part]"
  g -C "${ROOT}/svc" checkout -q -b "story/${o}" origin/main
  g -C "${ROOT}/svc" commit -q --allow-empty -m "${o}"; g -C "${ROOT}/svc" push -q origin "story/${o}"
done
g -C "${ROOT}/svc" checkout -q --detach origin/main
item "${b}" stories/ca.md "status: ready" "kind: code" "repo: svc" "touches: [lib/a.sh:shared part]"
item "${b}" stories/cb.md "status: ready" "kind: code" "repo: svc" "touches: [lib/b.sh:shared]"
: > "${p}/.claude/swarm/config"
rc=0; out="$(run story --strict ca)" || rc=$?
check "stack on clash off: ca, clashing with pa's open PR, is listed plain, and story --strict refuses it naming pa and makes nothing" \
  "yes|no|fail|yes|no" \
  "$(has "startable: ca" "$(run unblock --startable --backlog)")|$(hasnt "startable: ca (stacked" "$(run unblock --startable --backlog)")|$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "ca: pa (epic none) is open and touches lib/a.sh:shared part" "${out}")|$([[ -e "${ROOT}/svc-wt/ca" ]] && echo made || echo no)"
echo "stack_on_clash = on" > "${p}/.claude/swarm/config"
st="$(run unblock --startable --backlog)"
rc=0; out="$(run story --strict cb)" || rc=$?
check "stack on clash on, two open PRs: cb, clashing with pb's and pc's, is listed plain, and story --strict refuses it and makes nothing" \
  "yes|no|fail|yes|no" \
  "$(has "startable: cb" "${st}")|$(hasnt "startable: cb (stacked" "${st}")|$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "cb: pb (epic none) is open" "${out}")|$([[ -e "${ROOT}/svc-wt/cb" ]] && echo made || echo no)"
rc=0; out="$(run story --strict ca)" || rc=$?
check "stack on clash on, one open PR: ca is listed stacked on pa, and story --strict starts it on story/pa with Merge after pa's PR, recorded as its stacked_on" \
  "yes|0|same|yes|yes|stacked_on: pa" \
  "$(has "startable: ca (stacked on pa)" "${st}")|${rc}|$([[ "$(git -C "${ROOT}/svc-wt/ca" rev-parse HEAD 2>/dev/null)" == "$(git -C "${ROOT}/svc" rev-parse origin/story/pa)" ]] && echo same || echo differs)|$(has "Merge after $(cat "${ROOT}/open-prs/pa")" "$(cat "${p}/.swarm/briefs/ca.md" 2>/dev/null)")|$(has "pa is no depends_on of this story" "$(cat "${p}/.swarm/briefs/ca.md" 2>/dev/null)")|$(grep '^stacked_on:' "${p}/.swarm/board-state/stories/ca" 2>/dev/null)"
# cd clashes only with pd, whose build has started but has no PR on story/pd yet: nothing to stack on.
item "${b}" stories/cd.md "status: ready" "kind: code" "repo: svc" "touches: [lib/d.sh:shared part]"
st="$(run unblock --startable --backlog)"
check "stack on clash on: a clash with one running build that has no open PR is listed plain" "yes|no" \
  "$(has "startable: cd" "${st}")|$(hasnt "startable: cd (stacked" "${st}")"

# ce clashes with pf, in review with an open PR, and with pe, a story of repo svc2 whose touches name
# svc's file and whose build has started in svc2: two running builds, so ce waits.
g -c init.defaultBranch=main init -q "${ROOT}/svc2"; mkdir -p "${ROOT}/svc2-wt/pe"
echo "https://github.com/o/svc/pull/6" > "${ROOT}/open-prs/pf"
item "${b}" stories/pf.md "status: review" "kind: code" "repo: svc" "prs: https://github.com/o/svc/pull/6" "touches: [lib/e.sh:shared part]"
item "${b}" stories/pe.md "status: ready" "kind: code" "repo: svc2" "touches: [svc: lib/e.sh:shared part]"
item "${b}" stories/ce.md "status: ready" "kind: code" "repo: svc" "touches: [lib/e.sh:shared part]"
st="$(run unblock --startable --backlog)"
check "stack on clash on: a clash with one open PR and with a build started in another repo is listed plain" "yes|no" \
  "$(has "startable: ce" "${st}")|$(hasnt "startable: ce (stacked" "${st}")"

# --- A reused slug: each story's old build (worktree and story/<slug>, one commit pushed to origin) is
# still there from an earlier build, with no builder in herdr. ru's is clean with no open PR, so story
# clears it and starts afresh from origin/main, and so does rg's, whose folder was removed by hand; rd's
# has uncommitted work, rp's branch has an open PR, rw's has a pane open in it and ra's worktree has a
# commit origin lacks, so each is refused naming what holds it, and keeps its build.
# herdr's pane list (pane-cwds) has a pane, but in none of their worktrees.
old_build() { # <slug> — the old worktree on story/<slug>, its one commit pushed
  g -C "${ROOT}/svc" worktree add -q -b "story/$1" "${ROOT}/svc-wt/$1" origin/main
  g -C "${ROOT}/svc-wt/$1" commit -q --allow-empty -m "old $1"; g -C "${ROOT}/svc-wt/$1" push -q origin "story/$1"
  item "${b}" "stories/$1.md" "status: ready" "kind: code" "repo: svc"
}
started_n() { grep -c "^agent start $1 " "${ROOT}/herdr.log" || true; }
echo "w:98 ${ROOT}/elsewhere" > "${ROOT}/pane-cwds"
old_build ru; rc=0; out="$(run story ru)" || rc=$?
check "a reused slug whose old build is clean, pushed and has no open PR: story clears it, says so, and starts afresh from origin/main with the force-push line in its brief" \
  "0|yes|same|yes|1" \
  "${rc}|$(has "ru: cleared its old build (its worktree ${ROOT}/svc-wt/ru and its branch story/ru)" "${out}")|$([[ "$(git -C "${ROOT}/svc-wt/ru" rev-parse HEAD 2>/dev/null)" == "$(git -C "${ROOT}/svc" rev-parse origin/main)" ]] && echo same || echo differs)|$(has "git push --force-with-lease origin story/ru" "$(cat "${p}/.swarm/briefs/ru.md" 2>/dev/null)")|$(started_n ru)"
# rg's folder was removed by hand, so git still records a worktree for story/rg, which keeps the branch.
old_build rg; rm -rf "${ROOT}/svc-wt/rg"; rc=0; out="$(run story rg)" || rc=$?
check "a reused slug whose old worktree folder was removed by hand: story drops git's record of it and its branch, and starts" "0|yes|1" \
  "${rc}|$(has "rg: cleared its old build (its branch story/rg)" "${out}")|$(started_n rg)"
old_build rd; echo wip > "${ROOT}/svc-wt/rd/wip.txt"; rc=0; out="$(run story rd)" || rc=$?
check "a reused slug whose old worktree has uncommitted work is refused naming it, and keeps its worktree, its work and its branch" \
  "fail|yes|yes|yes|0" \
  "$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "rd has a build already (story/rd or ${ROOT}/svc-wt/rd exists in ${ROOT}/svc), and ${ROOT}/svc-wt/rd has uncommitted work" "${out}")|$([[ -f "${ROOT}/svc-wt/rd/wip.txt" ]] && echo yes || echo no)|$(git -C "${ROOT}/svc" show-ref -q --verify refs/heads/story/rd && echo yes || echo no)|$(started_n rd)"
old_build rp; echo "https://github.com/o/svc/pull/7" > "${ROOT}/open-prs/rp"; rc=0; out="$(run story rp)" || rc=$?
check "a reused slug whose old branch has an open PR is refused naming the PR, and keeps its worktree" "fail|yes|yes|0" \
  "$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "story/rp has an open PR, https://github.com/o/svc/pull/7" "${out}")|$([[ -d "${ROOT}/svc-wt/rp" ]] && echo yes || echo no)|$(started_n rp)"
# rw's worktree is clean and pushed with no open PR, but a plain shell pane is open in a folder under it.
old_build rw; mkdir -p "${ROOT}/svc-wt/rw/sub"; echo "w:99 ${ROOT}/svc-wt/rw/sub" > "${ROOT}/pane-cwds"; rc=0; out="$(run story rw)" || rc=$?
check "a reused slug whose old worktree has a pane open under it is refused naming the pane, and keeps its worktree" "fail|yes|yes|0" \
  "$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "pane w:99 is open in ${ROOT}/svc-wt/rw" "${out}")|$([[ -d "${ROOT}/svc-wt/rw" ]] && echo yes || echo no)|$(started_n rw)"
old_build ra; g -C "${ROOT}/svc-wt/ra" commit -q --allow-empty -m "not pushed"; rc=0; out="$(run story ra)" || rc=$?
check "a reused slug whose old worktree has a commit origin lacks is refused naming it, and keeps that commit" "fail|yes|not pushed|0" \
  "$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "its worktree has commits not on origin" "${out}")|$(git -C "${ROOT}/svc-wt/ra" log -1 --format=%s 2>/dev/null)|$(started_n ra)"
# rf was built on another machine: only origin/story/rf is here, with no worktree or local branch.
g -C "${ROOT}/svc" branch -q story/rf origin/main; g -C "${ROOT}/svc" push -q origin story/rf; g -C "${ROOT}/svc" fetch -q origin
g -C "${ROOT}/svc" branch -q -D story/rf; item "${b}" stories/rf.md "status: ready" "kind: code" "repo: svc"
st="$(run unblock --startable --backlog)"; rc=0; out="$(run story --strict rf)" || rc=$?
check "a story whose only build is origin/story/rf is listed started elsewhere, not startable, and story --strict refuses it naming that branch and makes nothing" \
  "yes|no|fail|yes|no|0" \
  "$(has "started elsewhere: origin/story/rf has no worktree here" "${st}")|$(hasnt "startable: rf" "${st}")|$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "rf: started elsewhere: origin/story/rf has no worktree here, so nothing was started" "${out}")|$([[ -e "${ROOT}/svc-wt/rf" ]] && echo made || echo no)|$(started_n rf)"

# --- max_load: the uptime stub on run's PATH gives ${ROOT}/load as the 1-minute load, and the getconf
# stub gives 4 cores. Over max_load per core, story --strict refuses naming the load and makes nothing,
# and the backlog brief says to hold the story. Each build of this project started in the last 60
# seconds (a story ok line in events.tsv) counts as 5 more load; with none, a load under it starts.
# events.tsv is emptied first, as the starts above may be under a minute old.
# shellcheck disable=SC2016 # the $(cat ...) is the stub's, run when it is called
printf '#!/bin/sh\necho "10:00  up 1 day, 2 users, load averages: $(cat "%s/load") 0.00 0.00"\n' "${ROOT}" > "${ROOT}/bin/uptime"
printf '#!/bin/sh\necho 4\n' > "${ROOT}/bin/getconf"
chmod +x "${ROOT}/bin/uptime" "${ROOT}/bin/getconf"
: > "${p}/.swarm/events.tsv"
item "${b}" stories/la.md "status: ready" "kind: code" "repo: svc" "touches: [lib/load.sh]"
echo "max_load = 1.5" > "${p}/.claude/swarm/config"
echo 100000.00 > "${ROOT}/load"
rc=0; out="$(run story --strict la)" || rc=$?
check "max_load 1.5, a load far over it: story --strict refuses la naming the load and max_load, and makes nothing" \
  "fail|yes|yes|no" \
  "$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "la: the machine's 1-minute load is 100000.00 on " "${out}")|$(has "a core, over max_load 1.5: hold it and start it once the load drops" "${out}")|$([[ -e "${ROOT}/svc-wt/la" ]] && echo made || echo no)"
run conduct --backlog >/dev/null
# shellcheck disable=SC2016 # the backticks are the brief's
check "with max_load set, the backlog brief says to hold a story the load refuses and start it once the load drops" "yes" \
  "$(has 'On one that names `over max_load`, run `swarm.sh hold <slug> '"'"'<the load it names>'"'"'` once, and start the story again in a later wave, once the load has dropped.' "$(tr -s '[:space:]' ' ' < "${brief}")")"
run close "$(sed -n 's/^agent start \(conduct-backlog-[^ ]*\) .*/\1/p' "${ROOT}/herdr.log" | tail -1)" >/dev/null
# 4.00 on 4 cores is 1.00 a core, under 1.5; one build started 10 seconds ago adds 5, so 2.25 a core.
echo 4.00 > "${ROOT}/load"
printf '%s\tstory\tlb\tw1:p1\tok ~~ version=0.0.0\n' "$(date -u -v-10S +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d '10 seconds ago' +%Y-%m-%dT%H:%M:%SZ)" >> "${p}/.swarm/events.tsv"
rc=0; out="$(run story --strict la)" || rc=$?
check "max_load 1.5, a load under it and one build started 10 seconds ago: story --strict refuses la naming both, and makes nothing" \
  "fail|yes|no" \
  "$([[ ${rc} -ne 0 ]] && echo fail || echo ok)|$(has "la: the machine's 1-minute load is 4.00 on 4 cores, plus 5 for the 1 build of this project started in the last 60 seconds: 2.25 a core, over max_load 1.5: hold it" "${out}")|$([[ -e "${ROOT}/svc-wt/la" ]] && echo made || echo no)"
# The same load, with that start gone and one from long ago in its place.
printf '2026-01-01T00:00:00Z\tstory\tlb\tw1:p1\tok ~~ version=0.0.0\n' > "${p}/.swarm/events.tsv"
rc=0; out="$(run story --strict la)" || rc=$?
check "max_load 1.5, the same load with no build started in the last 60 seconds: story --strict starts la" "0|no|made" \
  "${rc}|$(hasnt "over max_load" "${out}")|$([[ -e "${ROOT}/svc-wt/la" ]] && echo made || echo no)"

[[ "${fails}" -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
