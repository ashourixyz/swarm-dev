# shellcheck shell=bash
# diff_fixtures_close.sh — tests/diff_run.sh's fixtures for `swarm.sh close <name> [cause] [--drop]
# [--all]` (cmd/swarm/close.go, internal/closeagent): a builder kept, counted,
# dropped, paused, held or refused, a review agent, a conductor kept, closed, refused or read between
# turns, and the refusals of a cut and a pane herdr cannot close. A base and a head that port close
# must print the same lines, exit the same way, write the same files (events.tsv, the tab records,
# the board state) and make the same herdr and gh calls. Each runs in cl_project's project, with
# start_herdr_stub's herdr (tests/diff_fixtures_start.sh) behind a wrapper that lists tabs and panes
# with their tab ids, start_claude_stub's claude, and a gh stub shaped as tests/close_test.sh's.
# fx_close_body_review and fx_close_body_conductor run the binary's close alone, for
# tests/nopy_list.txt. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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

# cl_pr <slug> <state> — one PR on story/<slug>, number 1, head feed1, in <state>, as gh lists it.
cl_pr() {
  printf '[{"number":1,"state":"%s","url":"%s/1","headRefOid":"feed1","autoMergeRequest":null}]\n' "$2" "${CL_URL}" > "${H}/prs.json"
  [[ "$2" != OPEN ]] || echo "story/$1" > "${H}/open-heads"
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

# A bare close of a builder whose PR is open: the kept: line, the story in review with the PR, a kept
# event, and the builder's tab closed; nothing counted or cleared.
fx_close_kept() {
  cl_project; cl_builder kp w:1 w:t1 ready; cl_pr kp OPEN; cl_close kp
  FX_CALLS+=("gh pr list" "herdr tab close w:t1")
}

# A ready story's builder closed met, with no PR: attempts 1, its build cleared, the idle-no-pr incident.
fx_close_counted() {
  cl_project; cl_builder ct w:1 w:t1 ready; cl_close ct met
  FX_CALLS+=("gh pr list" "herdr tab close w:t1")
}

# --drop with a PR open on story/dr, pushed to origin and held locally: attempts 1, and the dropped:
# lines for the branch, the PR and origin's branch.
fx_close_drop() {
  cl_project; cl_builder dr w:1 w:t1 ready; cl_pr dr OPEN
  git -C "${P}" branch -q story/dr; git -C "${P}" push -q origin story/dr
  cl_close dr --drop
  FX_CALLS+=("gh pr list" "gh pr close ${CL_URL}/1" "herdr tab close w:t1")
}

# --all before --drop: refused, before anything is read.
fx_close_flag_order() { cl_project; cl_close x --all --drop; FX_CALLS=(); }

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

# A working conductor: refused, nothing closed.
fx_close_busy() { cl_project; cl_conductor working; cl_close conduct-ep; }

# A long name nothing records, whose cut herdr lists on a pane this project recorded (another
# agent's): refused, with the `no pane was closed` die, exit 1.
fx_close_cut() {
  cl_project; cl_agent helper w:5 w:t5 other idle code
  echo "${CL_CUT} w:5 idle" >> "${H}/agents"
  cl_close "${CL_LONG}"
}

# The cut of two recorded names: the close arm's die, naming both, and nothing closed.
fx_close_shared_cut() {
  cl_project; cl_agent "${CL_LONG}-one" w:6 w:t6 sa idle code; cl_agent "${CL_LONG}-two" w:7 w:t7 sb idle code
  cl_close "${CL_CUT}"; FX_CALLS=()
}

# herdr cannot close a ready story's builder's pane (beside a helper's in its tab record): the not
# closed: line, the story still ready with no attempt.
fx_close_pane_fail() {
  cl_project; cl_builder pf w:1 w:t1 ready; cl_agent helper w:2 w:t1 pf idle code
  : > "${H}/pane-close-fail"; cl_close pf
  FX_CALLS+=("herdr pane close w:1")
}

# impossible for a story in review: refused, naming its status, nothing closed.
fx_close_impossible_refused() { cl_project; cl_builder ir w:1 w:t1 review; cl_close ir impossible; FX_CALLS=(); }

# A bare close of a long slug's builder with no PR, escalate_ladder off: the idle-no-pr incident, its
# slug= the whole slug from the argument (herdr and agents.tsv hold only its cut), and attempts 1.
fx_close_idle_no_pr() {
  cl_project; cl_builder "${CL_LONG}" w:1 w:t1 ready; cl_close "${CL_LONG}"
  FX_CALLS+=("gh pr list" "herdr tab close w:t1")
}

# pa closed paused, then pb closed cleared-on-error, neither with a PR: each story held for the lead,
# its build cleared, no attempt.
fx_close_paused() {
  cl_project; cl_builder pa w:1 w:t1 ready; cl_builder pb w:2 w:t2 ready; cl_twice "pa paused" "pb cleared-on-error"
  FX_CALLS+=("gh pr list" "herdr tab close w:t1" "herdr tab close w:t2")
}

# A ready story under the lead's hold, closed with no cause: back to ready, its build cleared, the
# paused: line, no attempt and no incident.
fx_close_lead_hold() {
  cl_project; cl_builder lh w:1 w:t1 ready; bw_event hold lh "lead (waits for the epic)"; cl_close lh
  FX_CALLS+=("gh pr list" "herdr tab close w:t1")
}

# A conductor whose Claude Code session reads busy while herdr reads it idle, and whose session log
# shows its turn ended with only its own swarm.sh watch live: between turns, so the close goes on.
fx_close_conductor_between() {
  local sid=c1c1c1c1-0000-4000-8000-000000000001
  cl_project; cl_conductor idle; cl_conductor_session
  mkdir -p "${ROOT}/claude-config/projects/proj"
  printf '%s\n' \
    '{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"swarm.sh watch --epic ep","run_in_background":true}}]}}' \
    '{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"Command running in background with ID: b1"}]},"toolUseResult":{"stdout":"","backgroundTaskId":"b1"}}' \
    '{"type":"assistant","message":{"model":"claude-opus-5-5","stop_reason":"end_turn","content":[{"type":"text","text":"Waiting on the builders."}]}}' \
    > "${ROOT}/claude-config/projects/proj/${sid}.jsonl"
  # Fixed, as gzip keeps it in the archived copy close makes, which archive_plain then compares by its
  # content (tests/diff_fixtures_archive.sh).
  touch -t "${ARCHIVE_MTIME}" "${ROOT}/claude-config/projects/proj/${sid}.jsonl"
  FX_ENV+=("CLAUDE_PROJECTS_DIR=${ROOT}/claude-config/projects")
  cl_close conduct-ep; archive_plain
  FX_CALLS+=("herdr pane close w:20")
}

# cl_conductor_session — conduct-ep's Claude Code session on record, which Claude Code lists busy.
cl_conductor_session() {
  local sid=c1c1c1c1-0000-4000-8000-000000000001
  perl -pi -e "s/\tconduct-ep\t(.*)\t-\$/\tconduct-ep\t\$1\t${sid}/" "${P}/.swarm/agents.tsv"
  printf '#!/bin/sh\ncase "$*" in\n  --version) echo "2.1.296 (Claude Code)" ;;\n  "agents --json") echo %q ;;\n  *) exit 1 ;;\nesac\n' \
    "[{\"sessionId\":\"${sid}\",\"status\":\"busy\"}]" > "${ROOT}/bin/claude"
}

# A conductor whose Claude Code session reads busy while its turn ended on an API error and herdr reads it
# idle: stopped, so the close goes on.
fx_close_conductor_api_stopped() {
  cl_project; cl_conductor idle; cl_conductor_session
  perl -0pi -e 's/^case "\$1 \$2" in\n/case "\$1 \$2" in\n  "agent read") echo "⏺ API Error: 529 Overloaded" ;;\n/m' "${ROOT}/herdr-stub"
  cl_close conduct-ep
  FX_CALLS+=("herdr agent read w:20" "herdr pane close w:20")
}

# A conductor whose session reads busy and that herdr does not list: no pane is read, and it is refused as
# working. A base with the _api-stopped arm says bash's own `line <n>: 2: pane` of the missing pane on
# stderr, which the command drops.
# shellcheck disable=SC2016 # the inner bash expands its own arguments
fx_close_conductor_unlisted() {
  cl_project; cl_conductor idle; cl_conductor_session
  echo "b1 w:21 working" > "${H}/agents"
  FX_CMD=(bash -c 'set +e; { bash "$1" close conduct-ep 2>&1 >&3 | grep -v "^$1: line [0-9]*: 2: pane$" >&2; exit "${PIPESTATUS[0]}"; } 3>&1' _
    "${TREE}/bin/swarm.sh")
}

# cl_body <name> — a body fixture's command, after its scene: on a tree with close's marker
# (bin/ported/close), the tree's binary run straight as `close <name>`, with the frame that tree's
# swarm.sh hands it (oc_frame, tests/diff_fixtures_outcomes_cmd.sh) and swarm.sh's gh shim first on its
# PATH, its stderr and exit dropped and its stdout kept, so tests/nopy_list.txt can read its FX_EXPECT
# line; on a tree without the marker, nothing, so two such trees match, as fx_pane_clear_body does.
# A tree whose bash logs each command logs the frame's own swarm.sh close here, so that line is dropped.
cl_body() {
  local runs="" bin="" line
  FX_CALLS=()
  if tree_runs "${TREE}" close; then
    runs=yes
    bin="$(moved_bin)"
    oc_frame "${ROOT}/close-frame.env" close
    while IFS= read -r line; do FX_ENV+=("${line}"); done < "${ROOT}/close-frame.env"
    rm -f "${ROOT}/close-frame.env" "${P}/.swarm/events.tsv"
  fi
  # shellcheck disable=SC2016 # the inner bash expands its own arguments
  FX_CMD=(bash -c '[ -n "$1" ] || exit 0; PATH="$2/bin/gh-shim:${PATH}"; shift 2
(exec -a swarm.sh "$@") 2> /dev/null; exit 0' _ "${runs}" "${TREE}" "${bin}" close "$1")
}

# fx_close_review's close alone, through the binary.
fx_close_body_review() {
  cl_project; cl_builder rv w:1 w:t1 review; cl_agent review-rv w:2 w:t1 rv idle review; cl_body review-rv
  FX_EXPECT="closed pane review-rv"
}

# fx_close_conductor's first close alone, through the binary.
fx_close_body_conductor() {
  cl_project; cl_conductor idle; cl_body conduct-ep
  FX_EXPECT="closed pane conduct-ep"
}
