# shellcheck shell=bash
# diff_fixtures_close.sh — tests/speed_run.sh's fixtures for `swarm.sh close <name> [cause] [--drop]
# [--all]` (cmd/swarm/close.go, internal/closeagent): a builder kept, counted,
# dropped, paused, held or refused, a review agent, a conductor kept, closed, refused or read between
# turns, and the refusals of a cut and a pane herdr cannot close. A base and a head that port close
# must print the same lines, exit the same way, write the same files (events.tsv, the tab records,
# the board state) and make the same herdr and gh calls. Each runs in cl_project's project, with
# start_herdr_stub's herdr (tests/diff_fixtures_start.sh) behind a wrapper that lists tabs and panes
# with their tab ids, start_claude_stub's claude, and a gh stub shaped as tests/close_test.sh's.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# CL_URL: the PRs' URL stem the gh stub answers with.
CL_URL=https://github.com/o/proj/pull
# CL_LONG: a builder's slug past 32 characters (AGENT_NAME_MAX), and CL_CUT its first 32, the name
# herdr lists it by.
CL_LONG=close-fixtures-builder-of-a-long-slug
CL_CUT=close-fixtures-builder-of-a-long

# cl_project — bw_project's project (tests/diff_fixtures_board_writers.sh: a git repo with a bare
# origin, an empty config, the board under docs/), the stubs and the command's environment. Its state
# is in ROOT/h (H): herdr's tabs ("<tab> <label>" lines), panes ("<pane> <tab>") and agents ("<name>
# <pane> <status>"), and gh's prs.json (pr list's answer, [] by default), open-heads (pr list --state
# open's) and pr-states ("<url> <state>", pr view's). With H/pane-close-fail, herdr's pane close fails.
cl_project() {
  P="${ROOT}/proj" H="${ROOT}/h"
  bw_project
  mkdir -p "${P}/.swarm/state" "${P}/.swarm/briefs" "${H}"
  : > "${H}/tabs"; : > "${H}/panes"; : > "${H}/agents"; echo '[]' > "${H}/prs.json"
  start_herdr_stub "${ROOT}/herdr-start" "${H}"
  { printf '#!/bin/sh\nH=%q\nS=%q\n' "${H}" "${ROOT}/herdr-start"
    cat <<'STUB'
case "$1 $2" in
  "tab list") awk 'BEGIN { printf "{\"result\":{\"tabs\":[" } { printf "%s{\"tab_id\":\"%s\",\"label\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
                   END { print "]}}" }' "$H/tabs" ;;
  "pane list") awk 'BEGIN { printf "{\"result\":{\"panes\":[" } { printf "%s{\"pane_id\":\"%s\",\"tab_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
                    END { print "]}}" }' "$H/panes" ;;
  "tab close") awk -v t="$3" '$1 != t' "$H/tabs" > "$H/tabs.tmp"; mv "$H/tabs.tmp" "$H/tabs"; exec "$S" "$@" ;;
  "pane close") if [ -e "$H/pane-close-fail" ]; then echo '{"error":{"code":"server_error","message":"herdr is busy"}}' >&2; exit 1; fi
                exec "$S" "$@" ;;
  *) exec "$S" "$@" ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  start_claude_stub "${ROOT}/bin"
  { printf '#!/bin/sh\nH=%q\n' "${H}"
    cat <<'STUB'
case "$1 $2 $*" in
  "pr list "*"--state open"*) cat "$H/open-heads" 2>/dev/null ;;
  "pr list "*) cat "$H/prs.json" ;;
  "pr view "*) awk -v u="$3" '$1 == u { printf "{\"state\":\"%s\"}\n", $2 }' "$H/pr-states" 2>/dev/null ;;
esac
exit 0
STUB
  } > "${ROOT}/gh-stub"
  chmod +x "${ROOT}/herdr-stub" "${ROOT}/gh-stub"
  start_bin
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"; FX_GH="${ROOT}/gh-stub"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:lead)
  FX_CALLS=("herdr agent list")
}

# cl_builder <slug> <pane> <tab> <status> [line...] — story <slug> on the board (<status>, kind code,
# epic e, and each [line]), its builder open in <pane> of herdr tab <tab> (labelled <slug>) and in its
# tab record, and its agents.tsv line.
cl_builder() {
  local slug="$1" pane="$2" tab="$3" st="$4"; shift 4
  bw_item "${P}/docs/stories" "${slug}" "status: ${st}" "kind: code" "epic: e" "$@"
  cl_agent "${slug}" "${pane}" "${tab}" "${slug}" idle code
}

# cl_agent <name> <pane> <tab> <label> <status> <role> — agent <name> open in <pane> of herdr tab <tab>
# (labelled <label>, added once), herdr listing it <status>, recorded in <label>'s tab record, with its
# agents.tsv line under <role> and no session.
cl_agent() {
  grep -q "^$3 " "${H}/tabs" || echo "$3 $4" >> "${H}/tabs"
  echo "$2 $3" >> "${H}/panes"
  echo "$(cut -c1-32 <<< "$1") $2 $5" >> "${H}/agents"
  echo "$2 $1" >> "${P}/.swarm/state/$4"
  printf '2026-12-01\t%s\t%s\tclaude\topus\thigh\t-\n' "$6" "$(cut -c1-32 <<< "$1")" >> "${P}/.swarm/agents.tsv"
}

# cl_conductor <status> — epic ep's conductor conduct-ep (its brief, so close_epic names ep), on pane
# w:20 of tab w:t2 (labelled ep), herdr listing it <status>, and builder b1 working on w:21 there.
cl_conductor() {
  bw_item "${P}/docs/epics" ep "status: active"
  : > "${P}/.swarm/briefs/conduct-ep.md"
  echo "w:t2 ep" >> "${H}/tabs"
  printf '%s\n' "w:20 w:t2" "w:21 w:t2" >> "${H}/panes"
  printf '%s\n' "conduct-ep w:20 $1" "b1 w:21 working" >> "${H}/agents"
  printf '%s\n' "w:20 conductor" "w:21 b1" > "${P}/.swarm/state/ep"
  printf '2026-12-01\tconduct\tconduct-ep\tclaude\topus\thigh\t-\n2026-12-01\tcode\tb1\tclaude\topus\thigh\t-\n' >> "${P}/.swarm/agents.tsv"
}

# cl_close <arg>... — the command: `swarm.sh close <arg>...`.
cl_close() { FX_CMD=(bash "${TREE}/bin/swarm.sh" close "$@"); }

# cl_twice <first> <second> — the command: `swarm.sh close <first>`, its exit, then `swarm.sh close
# <second>`, each a list of words split at spaces.
# shellcheck disable=SC2016 # the inner bash expands $1
cl_twice() {
  FX_CMD=(bash -c 's="$1"; rc=0; bash "$s" close $2 || rc=$?; echo "first exit=${rc}"; bash "$s" close $3' _
    "${TREE}/bin/swarm.sh" "$1" "$2")
}

# A review agent, review-rv, beside builder rv in rv's tab record: its pane alone closes, with its
# pane-closed line, and nothing is counted.
fx_close_review() {
  cl_project; cl_builder rv w:1 w:t1 review; cl_agent review-rv w:2 w:t1 rv idle review; cl_close review-rv
  FX_CALLS=("herdr pane close w:2")
}

# An idle conductor whose epic's tab holds a working builder: the tab is kept for it and the
# conductor's pane closes alone; then close --all closes the tab with the builder in it.
fx_close_conductor() {
  cl_project; cl_conductor idle; cl_twice conduct-ep "conduct-ep --all"
  FX_CALLS+=("herdr pane close w:20" "herdr tab close w:t2")
}
