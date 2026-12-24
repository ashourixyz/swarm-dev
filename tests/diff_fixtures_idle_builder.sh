# shellcheck shell=bash
# diff_fixtures_idle_builder.sh — tests/diff_run.sh's fixtures for wait --lead's idle-builder: line
# (internal/leadagents/idlebuilder.go, wired in cmd/swarm/lead_queue.go): a ready story's builder idle
# with uncommitted edits and no background task running, queue_minutes (30) after the first poll that
# saw it so. Each builds on tests/diff_fixtures_lead_prs.sh's project (lp_project: origin o/r, the gh,
# herdr and ps stubs, poll.sh) and adds builder ib: idle in pane w:b, its session s-ib idle in claude's
# list, an untracked file in its worktree, and a session log whose last own work is a background test
# run's launch, 40 minutes ago, writing to an output file (tests/diff_fixtures_bg.sh's transcripts). It
# runs one `swarm.sh wait --lead 0` poll through poll-ib.sh, which masks the epoch seconds of
# .swarm/lead/idle-builders and .swarm/lead/stuck (prompt_lines' read times of an idle pane, which
# hang on the seeded own work's time and the poll's). diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# ib_project [record] — lp_project's project with builder ib as above, and with [record] when given:
# the line `ib <own work> <first idle poll>` with the first idle poll an hour ago, so it is due.
ib_project() {
  lp_project
  local own t
  own=$(( $(date +%s) - 40 * 60 ))
  t="$(perl -MPOSIX -e 'print strftime("%Y-%m-%dT%H:%M:%S.000Z", gmtime(shift))' "${own}")"
  lp_item ib "kind: code" "status: ready"
  echo "w:b ib" > "${P}/.swarm/state/ib"
  printf '2026-12-01\tcode\tib\tclaude\tsonnet\thigh\ts-ib\n' > "${P}/.swarm/agents.tsv"
  printf '{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"},{"name":"ib","agent_status":"idle","pane_id":"w:b"}]}}\n' > "${FXD}/agents"
  printf '#!/bin/sh\n[ "$*" = "agents --json" ] || exit 1\necho %s\n' "'[{\"sessionId\":\"s-ib\",\"status\":\"idle\"}]'" > "${ROOT}/bin/claude"
  git init -q "${ROOT}/proj-wt/ib"; echo edit > "${ROOT}/proj-wt/ib/edit.txt"
  mkdir -p "${ROOT}/tasks" "${ROOT}/claude-config/projects/p"; : > "${ROOT}/tasks/b2.output"
  {
    printf '{"type":"assistant","timestamp":"%s","message":{"content":[{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"make test JOBS=4","run_in_background":true}}]}}\n' "${t}"
    printf '{"type":"user","timestamp":"%s","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t2","content":"Command running in background with ID: b2. Output is being written to: %s. You will be notified when it completes"}]},"toolUseResult":{"stdout":"","backgroundTaskId":"b2"}}\n' "${t}" "${ROOT}/tasks/b2.output"
  } > "${ROOT}/claude-config/projects/p/s-ib.jsonl"
  [[ -z "${1:-}" ]] || echo "ib ${own} $(( $(date +%s) - 3600 ))" > "${P}/.swarm/lead/idle-builders"
  cat > "${ROOT}/poll-ib.sh" <<'POLL'
#!/usr/bin/env bash
rc=0; bash "$(dirname "$0")/poll.sh" "$@" || rc=$?
f=.swarm/lead/idle-builders
[[ ! -f "${f}" ]] || perl -i -lane 'for my $c (1, 2) { $F[$c] = "<epoch>" if defined $F[$c] && $F[$c] =~ /^\d{10}$/ } print "@F"' "${f}"
[[ ! -f .swarm/lead/stuck ]] || perl -pi -e 's/\b\d{10}\b/<epoch>/g' .swarm/lead/stuck
exit "${rc}"
POLL
  FX_CMD=(bash "${ROOT}/poll-ib.sh" "${TREE}/bin/swarm.sh" 0)
}

# Its record an hour old and its task ended unnotified (no process holds its output file): the line.
fx_idle_builder_ended() {
  ib_project record
}

# The same builder with its task running, its output file held open while the poll runs: no line, and
# its record goes, so its clock starts again.
fx_idle_builder_running() {
  ib_project record
  # shellcheck disable=SC2016 # the bash -c script expands these, not this shell
  FX_CMD=(bash -c 'exec 9>> "$1"; shift; "$@" 9>&-; rc=$?; exec 9>&-; exit "${rc}"' _ "${ROOT}/tasks/b2.output" "${FX_CMD[@]}")
}

# The ended-task builder with no record: the first poll that sees it idle prints nothing and starts its
# clock.
fx_idle_builder_first() {
  ib_project
}
