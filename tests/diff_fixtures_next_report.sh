# shellcheck shell=bash
# diff_fixtures_next_report.sh — tests/diff_run.sh's fixtures for the lines swarm.sh next prints after
# its step (next_report in bin/lib/board.sh): the queued: and conduct_ready lines it puts after the
# step's why, the unlisted:, skipped: and release-held: lines, the idle: lines, the board edit a report
# does not see until the next one, .swarm/lead/next-seen, and swarm.sh status's Next section.
# Each runs on the project tests/merge_fixture.sh builds, through diff_ci_gate_project
# (tests/diff_fixtures_ci_gate.sh), inside herdr unless it says otherwise: conductor conduct-e works on
# the active epic e in pane w:c, story s is in review on ${URL}, and herdr's stub starts a conductor in
# pane w:new. nr-gh goes in front of that project's gh: it answers unlisted_prs' read of the user's open
# PRs from ${ROOT}/mine and passes every other call on. The report deadline is 240 s, under diff_run.sh's
# 300 s timeout, so a loaded machine cuts no read, unless the fixture is about a cut. The release-held
# fixture runs on tests/diff_fixtures_release_stage.sh's project instead.
# Two of conduct_ready's cases cannot reach it through next, which runs it only on a wait step, and a
# wait needs herdr to list a conductor: herdr's list failing, and HERDR_ENV unset. Their fixtures hold the
# step next prints instead, conduct f.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and the rest

# nr_project — the project, with nr-gh as gh. ${ROOT}/mine is the user's open PRs: none at first.
# With ${ROOT}/open.sleep, gh's list of the repo's open PRs first sleeps that many seconds.
# With ${ROOT}/mine.sleep, the read first sleeps that many seconds; with ${ROOT}/mine.fail it fails as a
# 502; with ${ROOT}/mine.edit it first runs that file once, as sh.
nr_project() {
  diff_ci_gate_project
  mkdir -p "${P}/docs/epics"
  nr_item epics e "status: active"
  item s "status: review" "prs: ${URL}" "epic: e" "kind: code"
  echo '[]' > "${ROOT}/mine"
  { printf '#!/bin/sh\nR=%q\n' "${ROOT}"
    cat <<'GH'
case " $* " in
  *" --author @me "*)
    if [ -e "${R}/mine.edit" ]; then sh "${R}/mine.edit"; rm -f "${R}/mine.edit"; fi
    [ ! -e "${R}/mine.sleep" ] || sleep "$(cat "${R}/mine.sleep")"
    [ ! -e "${R}/mine.fail" ] || { echo "gh: HTTP 502" >&2; exit 1; }
    cat "${R}/mine"; exit 0 ;;
  *" --state open "*) [ ! -e "${R}/open.sleep" ] || sleep "$(cat "${R}/open.sleep")" ;;
esac
exec "${R}/gh-jq" "$@"
GH
  } > "${ROOT}/nr-gh"
  chmod +x "${ROOT}/nr-gh"
  FX_GH="${ROOT}/nr-gh"
  FX_ENV+=(HERDR_ENV=1 HERDR_PANE_ID=w:lead SWARM_REPORT_SECONDS=240)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" next)
  FX_CALLS=("herdr agent list" "gh pr list")
}

# nr_item <stories|epics> <slug> <front matter line>... — a story or epic file on the board.
nr_item() {
  local d="$1" s="$2"; shift 2
  { echo ---; printf '%s\n' "$@"; printf -- '---\n\n# %s\n' "${s}"; } > "${P}/docs/${d}/${s}.md"
}

# --- The step's lines: queued: and conduct_ready's, after the why.

# Story s's PR #7 is open, mergeable and green 45 minutes on ${H1}, with no review agent: conduct-e's
# queued: line. Lead story l is ready and blocks story b, so the wait's step has a third line, an
# also: line, and the queued: line goes before it, after the why.
fx_next_report_queued() {
  nr_project
  : > "${FX}/checks-age"
  printf '[{"number":7,"url":"%s","headRefOid":"%s","headRefName":"story/s","mergeable":"MERGEABLE"}]\n' "${URL}" "${H1}" > "${FX}/prlist"
  : > "${P}/.swarm/poll-cache"
  item l "status: ready" "kind: lead" "epic: e"
  item b "status: blocked" "kind: code" "epic: e" "depends_on: [l]"
  diff_ci_gate_calls "${H1}"
  FX_CALLS+=("herdr agent list")
}

# The same board, whose head a watch or a tell sent conduct-e before: no queued: line, and no read of its CI.
fx_next_report_queued_seen() {
  fx_next_report_queued
  printf 'queued %s\n' "${H1:0:7}" > "${P}/.swarm/state/watch-seen"
  FX_CALLS=("herdr agent list" "gh pr list")
}
# gh cannot list the repo's open PRs: a warning on stderr, and no line.
fx_next_report_queued_fails() {
  fx_next_report_queued
  : > "${FX}/prlist.fail"
  FX_CALLS=("herdr agent list" "gh pr list")
}
# The list outlives the report: a not checked: line, and gh pr list on the skipped line.
fx_next_report_queued_cut() {
  fx_next_report_queued
  echo 60 > "${ROOT}/open.sleep"; FX_ENV+=(SWARM_REPORT_SECONDS=20)
  FX_CALLS=("herdr agent list" "gh pr list")
}

# --- conduct_ready's lines: epic f is active with story u ready and no conductor, while conduct-e works.

# nr_ready — nr_project with epic f and its ready story u, and nr_herdr in front of the project's herdr.
# nr_herdr sleeps that many seconds first on an agent list with ${ROOT}/list.sleep, and on an agent read
# of pane <p> with ${ROOT}/read.sleep.<p>; with ${ROOT}/ws.fail it fails a workspace create with one
# line. It removes the stub's own log of its calls, ${ROOT}/agents.log, after each call: that log holds
# the run's pid and herdr's --seq, which no mask covers in a file. In ${ROOT}/nr-bin, first on PATH, a
# claude stub gives a version swarm.sh accepts and lists no session, so a conductor can start, and a
# python3 stub answers a new session's uuid4 with NR_NEW_SID and runs the real python3 for every other
# call, and SWARM_SESSION_PIN gives the binary's start NR_NEW_SID.
nr_ready() {
  local py
  nr_project
  nr_item epics f "status: active"
  item u "status: ready" "kind: code" "epic: f"
  mkdir -p "${ROOT}/nr-bin"
  { printf '#!/bin/sh\nR=%q\n' "${ROOT}"
    cat <<'HERDR'
case "$1 $2" in
  "agent list") [ ! -e "${R}/list.sleep" ] || sleep "$(cat "${R}/list.sleep")" ;;
  "agent read") [ ! -e "${R}/read.sleep.$3" ] || sleep "$(cat "${R}/read.sleep.$3")" ;;
  "workspace create") [ ! -e "${R}/ws.fail" ] || { echo "herdr: the server refused a new workspace" >&2; exit 1; } ;;
esac
"${R}/bin/herdr" "$@"; rc=$?
rm -f "${R}/agents.log"
exit "${rc}"
HERDR
  } > "${ROOT}/nr-herdr"
  { echo '#!/bin/sh'
    cat <<'CLAUDE'
case "$*" in
  --version) echo '99.0.0 (Claude Code)' ;;
  "agents --json") echo '[]' ;;
esac
CLAUDE
  } > "${ROOT}/nr-bin/claude"
  py="$(command -v python3)"
  { printf '#!/bin/sh\ncase "$*" in\n'
    printf '  %q) echo %s ;;\n' "-I -c import uuid; print(uuid.uuid4())" "${NR_NEW_SID}"
    printf '  *) exec %q "$@" ;;\nesac\n' "${py}"
  } > "${ROOT}/nr-bin/python3"
  chmod +x "${ROOT}/nr-herdr" "${ROOT}/nr-bin/claude" "${ROOT}/nr-bin/python3"
  FX_HERDR="${ROOT}/nr-herdr"
  FX_ENV+=("PATH=${ROOT}/nr-bin:${ROOT}/bin:${PATH}" "SWARM_SESSION_PIN=${NR_NEW_SID}")
}

# nr_screen <line>... — the text herdr's agent read gives for conduct-e's pane, w:c.
nr_screen() { printf '%s\n' "$@" > "${ROOT}/agents.screen.w:c"; }

# nr_session <log line>... — agents.tsv records conduct-e's Claude session, whose log holds <log line>s.
nr_session() {
  mkdir -p "${CLAUDE_CONFIG_DIR}/projects/p"
  printf '2026-11-01\tconduct\tconduct-e\tclaude\topus\thigh\t%s\n' "${NR_SID}" > "${P}/.swarm/agents.tsv"
  printf '%s\n' "$@" > "${CLAUDE_CONFIG_DIR}/projects/p/${NR_SID}.jsonl"
}
# NR_SID: conduct-e's Claude session, as agents.tsv records it.
NR_SID=00000000-0000-4000-8000-0000000000e1
# NR_NEW_SID: the session id a new conductor gets, which python3's uuid4 would make new on each run.
NR_NEW_SID=00000000-0000-4000-8000-0000000000f1

# nr_report <epic> — the report of <epic>'s conductor, dated NR_REPORT_AT. Every touch -t here runs
# under TZ=UTC, as touch reads its time in the local zone and events.tsv's times are UTC: west of UTC a
# close at NR_REPORT_AT would come before the report, and report_collected would not count it.
nr_report() { echo "# report" > "${P}/.swarm/conduct-$1.report.md"; TZ=UTC touch -t "${NR_REPORT_TOUCH}" "${P}/.swarm/conduct-$1.report.md"; }
NR_REPORT_TOUCH=202611020000
NR_REPORT_AT=2026-11-02T00:00:00Z

# herdr cannot list its agents: next sees no conductor, so it never reaches conduct_ready, and its step
# is conduct f.
fx_next_report_herdr_fails() { nr_ready; : > "${ROOT}/agents.fail"; FX_CALLS=("herdr agent list"); }

# conduct-e stopped on an API error, its login expired: the wait's auth: line, and no conductor starts.
fx_next_report_stop_auth() {
  nr_ready
  nr_screen '⏺ Working on it.' '⏺ API Error: 401 {"type":"error","error":{"type":"authentication_error"}}'
  nr_session '{"type":"assistant","isSidechain":false,"error":"authentication_failed","message":{"role":"assistant","content":[{"type":"text","text":"Login expired · Please run /login"}]}}'
}

# conduct-e stopped on an API error: stuck, and no conductor starts.
fx_next_report_stop_stuck() { nr_ready; nr_screen '⏺ Working on it.' '⏺ API Error: 500 {"type":"error","error":{"type":"api_error"}}'; }

# conduct-e stopped on a model error: stuck on the model, and no conductor starts.
fx_next_report_stop_model() {
  nr_ready; nr_screen '⏺ Working on it.' '⏺ API Error: 400 The provided model identifier is invalid.'
}

# conduct-f runs in this project's pane w:f and has written its report: collect it first.
fx_next_report_reported() {
  nr_ready
  echo 'w:f conduct-f' > "${P}/.swarm/state/f"; echo 'conduct-f w:f' >> "${ROOT}/agents"
  nr_report f
}

# conduct-f is the name of an agent in pane w:x, which no tab record of this project names.
fx_next_report_name_held() { nr_ready; echo 'conduct-f w:x' >> "${ROOT}/agents"; }

# conduct-f is gone and its report is there, with no close of it since: nobody collected it.
fx_next_report_uncollected() { nr_ready; nr_report f; }

# merge = agent, and Claude Code's settings have no allow rule for swarm.sh merge.
fx_next_report_merge_rule() { nr_ready; echo '{}' > "${CLAUDE_CONFIG_DIR}/settings.json"; }

# conduct-f's report was collected (an ok close after it), and no board file changed since it.
fx_next_report_no_change() {
  local f
  nr_ready
  nr_report f
  printf '%s\tclose\tconduct-f\t-\tok\n' "${NR_REPORT_AT}" >> "${P}/.swarm/events.tsv"
  for f in "${P}/docs/stories" "${P}/docs/epics" "${P}/docs/stories"/*.md "${P}/docs/epics"/*.md; do TZ=UTC touch -t 202611010000 "${f}"; done
}

# In place of epic f, backlog story v is ready, with its worktree there, and the backlog conductor's collected report lists
# it under not started: its build died.
fx_next_report_backlog() {
  local name
  nr_ready
  rm -f "${P}/docs/stories/u.md" "${P}/docs/epics/f.md"
  item v "status: ready" "kind: code"
  mkdir -p "${ROOT}/proj-wt/v"
  printf '# report\n\nnot started: v (its build died)\n' > "${P}/.swarm/conduct-backlog.report.md"
  TZ=UTC touch -t "${NR_REPORT_TOUCH}" "${P}/.swarm/conduct-backlog.report.md"
  name="$(nr_backlog_name)"
  printf '%s\tclose\t%s\t-\tok\n' "${NR_REPORT_AT}" "${name}" >> "${P}/.swarm/events.tsv"
}
# nr_backlog_name — the backlog conductor's name, as conductor_name backlog gives it for the project.
nr_backlog_name() {
  local d crc
  d="$(git -C "${P}" rev-parse --show-toplevel)"
  crc="$(printf '%s' "${d}" | cksum)"
  printf '%s-%06x' "$(printf 'conduct-backlog-%s' "$(basename "${d}")" | cut -c1-25)" $((${crc%% *} % 16777216))
}

# Outside herdr: next sees no conductor, so it never reaches conduct_ready, and its step is conduct f.
fx_next_report_outside_herdr() { nr_ready; FX_ENV+=(HERDR_ENV=); FX_CALLS=("gh pr list"); }

# conduct-e's pane read in next_step outlasts the report's 15 s: every read after it is cut, so
# conduct_ready names f's conductor and starts none.
fx_next_report_cut() { nr_ready; echo 60 > "${ROOT}/read.sleep.w:c"; FX_ENV+=(SWARM_REPORT_SECONDS=15); FX_CALLS=("herdr agent list"); }

# conduct-f starts: its started: line, and one conduct line in events.tsv.
fx_next_report_started() { nr_ready; FX_CALLS+=("herdr agent start"); }

# herdr refuses conduct-f's workspace: the start dies with one line, named in a warning, and events.tsv
# logs the conduct line with it.
fx_next_report_start_fails() { nr_ready; : > "${ROOT}/ws.fail"; FX_CALLS+=("herdr workspace create"); }

# --- An active epic whose only story is in review, with no conductor.

# nr_in_review — nr_ready's stubs with no epic f, and no conductor: epic e's story s is in review on
# ${URL}, whose PR #7 is open, mergeable and green with no review, under merge = agent, so s waits on a
# review agent only a conductor of e starts.
nr_in_review() {
  nr_ready
  rm -f "${P}/docs/epics/f.md" "${P}/docs/stories/u.md" "${P}/.swarm/state/e"; : > "${ROOT}/agents"
  : > "${FX}/checks-age"
  printf '[{"number":7,"url":"%s","headRefOid":"%s","headRefName":"story/s","mergeable":"MERGEABLE"}]\n' "${URL}" "${H1}" > "${FX}/prlist"
}

# next starts conduct-e for s's review: its started: line, and one conduct line in events.tsv. The
# start's agents.tsv line begins with today's date, which no mask covers, and the base tree starts no
# conductor here, so an allow hunk names that line: the command sets the date to <day> after next.
fx_next_report_in_review() {
  nr_in_review
  # shellcheck disable=SC2016 # the inner bash expands $1 and $2
  FX_CMD=(bash -c 'bash "$1" next; rc=$?; [ ! -f "$2" ] || perl -pi -e "s/^\d{4}-\d\d-\d\d\t/<day>\t/" "$2"; exit "${rc}"' \
    _ "${TREE}/bin/swarm.sh" "${P}/.swarm/agents.tsv")
}

# s's last merge waits on the user's merge since its review: no review agent acts on it, so no
# conductor starts.
fx_next_report_in_review_user() {
  nr_in_review
  printf '2026-11-01T10:00:00Z\treview\ts\t-\tok\n2026-11-01T10:05:00Z\tmerge\ts\t-\theld: it waits on the user'"'"'s merge\n' >> "${P}/.swarm/events.tsv"
}

# _step on fx_next_report_in_review's board: the step alone, which starts no conductor.
fx_next_report_in_review_step() { nr_in_review; FX_CMD=(bash "${TREE}/bin/swarm.sh" _step); FX_CALLS=("herdr agent list"); }

# s costs money: its merge is the user's under merge = agent, so no conductor starts for it.
fx_next_report_in_review_costs() { nr_in_review; item s "status: review" "prs: ${URL}" "epic: e" "kind: code" "costs: money"; }

# --- unlisted_prs' lines, the last read.

# The user's open PRs: #8, which epic e lists; #9, which nothing lists; and #10, on a story branch.
fx_next_report_unlisted() {
  nr_project
  nr_item epics e "status: active" "prs: https://github.com/o/r/pull/8"
  printf '[%s,%s,%s]\n' '{"url":"https://github.com/o/r/pull/8","headRefName":"fix/listed"}' \
    '{"url":"https://github.com/o/r/pull/9","headRefName":"fix/unlisted"}' \
    '{"url":"https://github.com/o/r/pull/10","headRefName":"story/s"}' > "${ROOT}/mine"
}
# gh's list of the user's open PRs fails.
fx_next_report_unlisted_fails() { nr_project; : > "${ROOT}/mine.fail"; }
# The list outlasts the report's 40 s. It is the last read, so the ones before it must fit in that time: on a
# slow machine 15 s ran out first, and the list was never asked for.
fx_next_report_unlisted_cut() { nr_project; echo 60 > "${ROOT}/mine.sleep"; FX_ENV+=(SWARM_REPORT_SECONDS=40); }
# gh answers with an object, not a list of PRs.
fx_next_report_unlisted_no_list() { nr_project; echo '{"message":"Not Found"}' > "${ROOT}/mine"; }

# --- report_skipped's line and the release-held: line.

# herdr's agent list outlasts the report's 1 s: the skipped: line names it and every read after it.
# It names no call: on a slow machine the board snapshot can use up the 1 s before the list starts, and
# report_read then names the list as skipped without running herdr at all.
fx_next_report_skipped() { nr_ready; echo 60 > "${ROOT}/list.sleep"; FX_ENV+=(SWARM_REPORT_SECONDS=1); FX_CALLS=(); }

# tests/diff_fixtures_release_stage.sh's fx_stage_next_patch, the stage held, with PR #9 of the user's
# open and listed nowhere: the release-held: line after the step, then the unlisted: line.
fx_next_report_release_held() {
  diff_gate_next_project; rs_stage; rs_fix; diff_gate_next
  echo '[{"url":"https://github.com/o/r/pull/9","headRefName":"fix/unlisted"}]' > "${ROOT}/mine"
  { printf '#!/bin/sh\nR=%q\n' "${ROOT}"
    cat <<'GH'
case " $* " in *" --author @me "*) cat "${R}/mine"; exit 0 ;; esac
exec "${R}/bin/gh" "$@"
GH
  } > "${ROOT}/rh-gh"
  chmod +x "${ROOT}/rh-gh"
  FX_GH="${ROOT}/rh-gh"; FX_CALLS=("gh pr list")
}

# --- A board edit during the report.

# Draft epic d has ready story w, so it can start. unlisted_prs' read sets w blocked: this run's idle:
# lines still read the report's snapshot, and the next run reads the edit, and prints no line for d.
fx_next_report_mid_edit() {
  nr_project
  nr_item epics d "status: draft"
  item w "status: ready" "kind: code" "epic: d"
  printf 'sed "s/^status: ready$/status: blocked/" %q > %q.new && mv %q.new %q\n' \
    "${P}/docs/stories/w.md" "${P}/docs/stories/w.md" "${P}/docs/stories/w.md" "${P}/docs/stories/w.md" > "${ROOT}/mine.edit"
  # shellcheck disable=SC2016 # the inner bash expands $1
  FX_CMD=(bash -c 'bash "$1" next; echo "--- the next run"; bash "$1" next' _ "${TREE}/bin/swarm.sh")
}

# --- idle_lines' lines.

# Blocked story b2 waits on a2, which is ready in held epic h, and they touch different files.
fx_next_report_idle_blocked() {
  nr_project
  nr_item epics h "status: later"
  item a2 "status: ready" "kind: code" "epic: h" "touches: [a.sh]"
  item b2 "status: blocked" "kind: code" "epic: h" "depends_on: [a2]" "touches: [b.sh]"
}
# Story r2 has been ready in the active epic e for a day with no build.
fx_next_report_idle_ready() {
  nr_project
  item r2 "status: ready" "kind: code" "epic: e"
  TZ=UTC touch -t "$(TZ=UTC date -v-1d +%Y%m%d%H%M 2>/dev/null || TZ=UTC date -d "1 day ago" +%Y%m%d%H%M)" "${P}/docs/stories/r2.md"
}
# Draft epic d has a ready story: it can start.
fx_next_report_idle_epic_start() { nr_project; nr_item epics d "status: draft"; item w "status: ready" "kind: code" "epic: d"; }
# Active epics g1 and g2 have no stories: the step plans g1, and g2 gets the idle: line.
fx_next_report_idle_epic_plan() {
  nr_project
  rm -f "${P}/.swarm/state/e"; : > "${ROOT}/agents"
  nr_item epics g1 "status: active"; nr_item epics g2 "status: active"
}
# The same board while an agent scopes g2: its tab record stands for it, so no idle: line.
fx_next_report_idle_epic_scoping() { fx_next_report_idle_epic_plan; printf 'w:s scope-g2\n' > "${P}/.swarm/state/scope-g2"; }
# Outside herdr with only a later story on the board: the gate, then the open out-of-scope finding to
# file as a one-off.
fx_next_report_idle_findings() {
  local d
  nr_project
  rm -f "${P}/docs/epics/e.md"
  item s "status: later" "kind: code"
  d="$(TZ=UTC date -v-2d +%F 2>/dev/null || TZ=UTC date -d '2 days ago' +%F)"
  printf '%s\tdocs\to/r#3\tthe README names a gone flag\tdeclined\tcodex\tout-of-scope\n' "${d}" > "${P}/.swarm/findings.tsv"
  FX_ENV+=(HERDR_ENV= TZ=UTC); FX_CALLS=("gh pr list")
}

# --- .swarm/lead/next-seen.

# Story n1 started and its builder closed with no PR: the no-agent step, which next-seen keeps. next-seen
# already names gone, whose line the read no longer has: it is dropped.
fx_next_report_seen() {
  nr_project
  item n1 "status: ready" "kind: code" "epic: e"
  mkdir -p "${ROOT}/proj-wt/n1" "${P}/.swarm/lead"
  printf '2026-11-01T10:00:00Z\t%s\tn1\t-\tok\n' story close >> "${P}/.swarm/events.tsv"
  printf '2026-11-01\tcode\tn1\tclaude\tsonnet\thigh\ts-n1\n' >> "${P}/.swarm/agents.tsv"
  echo 'no-agent: gone, exit: swarm.sh restart gone, or swarm.sh hold gone <reason>' > "${P}/.swarm/lead/next-seen"
}

# --- swarm.sh status's Next section: next_lines, then idle_warned.

# fx_next_report_queued's board with draft epic d and its ready story: status's Next names the wait,
# its also: line and d's idle: line. status reads no queued: line, so it makes no ci_gate call. Its
# Agents rows say herdr gave no agent list: merge_fixture.sh's herdr stub prints nothing for a pane
# list, and the rows' reader takes a pane list that is not JSON for no list.
fx_next_report_status() {
  fx_next_report_queued
  nr_item epics d "status: draft"; item w "status: ready" "kind: code" "epic: d"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" status)
  FX_CALLS=("herdr agent list")
}
