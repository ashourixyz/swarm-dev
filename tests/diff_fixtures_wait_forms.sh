# shellcheck shell=bash
# diff_fixtures_wait_forms.sh — tests/diff_run.sh's fixtures for `swarm.sh wait`'s forms beside a
# builder's plain wait (tests/diff_fixtures_wait.sh has those): --past (past_target's refusals and a
# push), a conductor's wait and --until-report, a review agent's wait, a builder whose slug starts
# review-, the refusals of wait_command and wait_body, and the --lead route's odd forms (wait_command,
# wait_body and past_target in bin/lib/lifecycle.sh; wait_conductor in bin/lib/agents.sh). Each is the
# same command on both trees. They build on diff_fixtures_wait.sh's wa_project and wa_wait, which
# diff_run.sh has sourced with every other tests/diff_fixtures_*.sh before any fixture runs.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# WF_SHA: a full sha no commit here has, the one each --past waits to see pushed past.
WF_SHA=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

# wf_agent <name> <role> <session> — wa_project's builder s re-recorded as <name> with role <role>
# and its Claude session sess-s <session> (idle, busy): its agents.tsv row, its tab record, herdr's
# agent list, and the pane record whose epoch run.sh makes <epoch>.
wf_agent() {
  printf '2026-12-01\t%s\t%s\tclaude\topus\thigh\tsess-s\n' "$2" "$1" > "${P}/.swarm/agents.tsv"
  echo "w:7 $1" > "${P}/.swarm/state/s"
  printf '[{"sessionId":"sess-s","status":"%s"}]\n' "$3" > "${H}/claude.json"
  perl -pi -e "s/\"name\":\"s\"/\"name\":\"$1\"/" "${ROOT}/herdr-stub"
  perl -pi -e "s{\\.swarm/panes/s\\b}{.swarm/panes/$1}g" "${ROOT}/run.sh"
}

# wf_after_wait <script> — run <script> (its text, as sh) once, at herdr's second agent wait, after that
# wait has slept out its slice: so the first slice and the second's first read see the stub as it
# stood, and every later read sees what <script> changed. H/waits counts the agent waits.
wf_after_wait() {
  printf '#!/bin/sh\n%s\n' "$1" > "${H}/then"; chmod +x "${H}/then"
  perl -pi -e 's/^  "agent wait"\) /  "agent wait") echo >> "\$H\/waits"; [ "\$(wc -l < "\$H\/waits")" -lt 2 ] || [ ! -x "\$H\/then" ] || { "\$H\/then"; rm -f "\$H\/then"; }; /' "${ROOT}/herdr-stub"
}

# The --past refusals, each before any herdr call: a sha that is not 40 hex characters.
fx_wait_past_short_sha() { wa_project busy '⏺ Working.'; wa_wait --past abc1234 s 60000; FX_CALLS=(); }

# --past on a conductor.
fx_wait_past_conductor() { wa_project busy '⏺ Working.'; wa_wait --past "${WF_SHA}" conduct-e 60000; FX_CALLS=(); }

# --past on a review agent, by its recorded role.
fx_wait_past_review() {
  wa_project busy '⏺ Working.'; wf_agent review-s review sess-s
  wa_wait --past "${WF_SHA}" review-s 60000; FX_CALLS=()
}

# --past on a name with no story file on the board.
fx_wait_past_no_story() { wa_project busy '⏺ Working.'; wa_wait --past "${WF_SHA}" t 60000; FX_CALLS=(); }

# --past on a story with no worktree (ROOT/proj-wt/s).
fx_wait_past_no_worktree() { wa_project busy '⏺ Working.'; wa_wait --past "${WF_SHA}" s 60000; FX_CALLS=(); }

# --past on a busy builder whose worktree is clean at a commit (fixed dates, so one sha on both trees)
# that gh names as its PR's head: `pushed <sha>`, exit 0, on the first read.
fx_wait_past_pushed() {
  local wt="${ROOT}/proj-wt/s" sha
  wa_project busy '⏺ Pushing.'
  git init -q "${wt}"
  GIT_AUTHOR_DATE='2026-12-01T10:00:00Z' GIT_COMMITTER_DATE='2026-12-01T10:00:00Z' \
    git -C "${wt}" -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false commit -q --allow-empty -m s
  sha="$(git -C "${wt}" rev-parse HEAD)"
  # shellcheck disable=SC2016 # the stub expands it when it runs
  printf '#!/bin/sh\ncase "$1 $2" in "pr view") echo %s ;; "pr list") echo 1 ;; *) exit 1 ;; esac\n' "${sha}" > "${ROOT}/gh-stub"
  wa_wait --past "${WF_SHA}" s 60000
  FX_CALLS=("gh pr view story/s")
}

# WF_NO_REPORT_MS, WF_NO_REPORT_POLL: the timeout of a wait that never gets its report, and its poll, as long in
# seconds. So it reads the agent twice, at the start and once the poll has slept to the deadline, as long as the
# first read takes under 10 s: with a short poll, how many reads fit before the deadline would depend on the machine.
WF_NO_REPORT_MS=10000
WF_NO_REPORT_POLL=10

# wf_conductor — wa_project's agent made the conductor conduct-e (its session idle), for epic e.
wf_conductor() {
  wa_project idle '⏺ Waiting on the builders.'; wf_agent conduct-e conduct idle
  mkdir -p "${P}/docs/epics"; printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/e.md"
}

# A conductor that has written its report: idle, exit 0.
fx_wait_conductor_report() {
  wf_conductor; echo '# e done' > "${P}/.swarm/conduct-e.report.md"
  wa_wait conduct-e 60000; FX_CALLS=("herdr agent list")
}

# A conductor idle with no report, to the timeout (WF_NO_REPORT_MS): idle, as it stood.
fx_wait_conductor_no_report() {
  wf_conductor; FX_ENV+=(SWARM_CONDUCTOR_POLL="${WF_NO_REPORT_POLL}")
  wa_wait conduct-e "${WF_NO_REPORT_MS}"; FX_CALLS=("herdr agent list")
}

# --until-report on a busy conductor whose first slice (1 s) runs out busy: it waits again, and the
# second slice finds it idle with its report written meanwhile: idle, exit 0.
fx_wait_until_report() {
  wf_conductor; echo '[{"sessionId":"sess-s","status":"busy"}]' > "${H}/claude.json"
  wf_after_wait "echo '[{\"sessionId\":\"sess-s\",\"status\":\"idle\"}]' > '${H}/claude.json'; echo '# e done' > '${P}/.swarm/conduct-e.report.md'"
  FX_ENV+=(SWARM_CONDUCTOR_SLICE_MS=1000 SWARM_STALL_POLL_MS=5000)
  wa_wait --until-report conduct-e; FX_CALLS=("herdr agent wait w:7")
}

# --until-report on a builder: refused.
fx_wait_until_report_builder() { wa_project idle '⏺ Done.'; wa_wait --until-report s; FX_CALLS=(); }

# --past with --until-report: refused by wait_command.
fx_wait_past_until_report() {
  wa_project idle '⏺ Done.'; wa_wait --until-report --past "${WF_SHA}" conduct-e; FX_CALLS=()
}

# A review agent whose findings file (.swarm/reviews/s.md) is there: idle, exit 0.
fx_wait_review_findings() {
  wa_project idle '⏺ Reviewed.'; wf_agent review-s review idle
  mkdir -p "${P}/.swarm/reviews"; echo 'pass' > "${P}/.swarm/reviews/s.md"
  wa_wait review-s 60000; FX_CALLS=("herdr agent list")
}

# A review agent idle with no findings file at the timeout (WF_NO_REPORT_MS): exit 1 and its line.
fx_wait_review_no_findings() {
  wa_project idle '⏺ Reviewed.'; wf_agent review-s review idle
  FX_ENV+=(SWARM_CONDUCTOR_POLL="${WF_NO_REPORT_POLL}")
  wa_wait review-s "${WF_NO_REPORT_MS}"; FX_CALLS=("herdr agent list")
}

# A builder whose slug starts review-, by its role (code): a builder's wait, idle with its PR, exit 0.
fx_wait_review_slug_builder() {
  wa_project idle '⏺ Done.'; wf_agent review-s code idle
  printf -- '---\nstatus: ready\nkind: code\n---\n\n# review-s\n' > "${P}/docs/stories/review-s.md"
  wa_wait review-s 60000; FX_CALLS=("gh pr list" "herdr agent read")
}

# Outside a herdr pane (HERDR_ENV unset): require_herdr's line.
fx_wait_no_herdr() {
  wa_project idle '⏺ Done.'; FX_ENV=("${FX_ENV[@]/HERDR_ENV=1/HERDR_ENV=}"); FX_CALLS=()
}

# The --lead route's odd forms, each ending on its wait-failed: line: --past with --lead, refused
# before wait_lead runs.
fx_wait_past_lead() { wa_project idle '⏺ Done.'; wa_wait --past "${WF_SHA}" s --lead; FX_CALLS=(); }

# --stall with --lead after it: wait_body takes --lead for an agent's name, and finds no such agent.
fx_wait_stall_lead() { wa_project idle '⏺ Done.'; wa_wait --stall --lead; FX_CALLS=("herdr agent list"); }

# No name: bash's ${1:?name} line, with its file and its line number made <n>, since any change to
# bin/lib/lifecycle.sh above it moves the number and the stage run compares with a tag.
fx_wait_no_name() {
  wa_project idle '⏺ Done.'; wa_wait
  # shellcheck disable=SC2016 # the wrapper expands them when it runs
  FX_CMD=(bash -c '{ "$@" 2>&1 1>&3 3>&- | perl -pe "s/: line [0-9]+: /: line <n>: /" >&2; exit "${PIPESTATUS[0]}"; } 3>&1' _ "${FX_CMD[@]}") # vacuous-test: ok, a shell block, not JSON
  FX_CALLS=()
}
