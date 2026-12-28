# shellcheck shell=bash
# diff_fixtures_flow_cmd.sh — tests/diff_run.sh's fixtures for the rules of swarm.sh flow itself
# (internal/flow's Report, once bin/lib/reports.sh's flow_report), not of any one section: its flags
# and dates, a project with no agents.tsv, the lead's session read from herdr, and --no-cache.
# fx_flow_args runs every bad flag; fx_flow_no_agents runs two sections with no rows; fx_flow_lead and
# fx_flow_lead_not_json run the cost section from a herdr pane, whose agent list names the pane's
# session or is not JSON; fx_flow_no_cache runs --no-cache over flow_rows_scene with a stale gh cache;
# fx_flow_body runs flow alone, with no swarm.sh around it on a tree that has it in Go.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# FLOW_ARGS_RUNS: what fx_flow_args runs, one flow call for each bad flag, each with its output and
# exit. Each dies with flow's usage line before any section runs. Three pass the flag's YYYY-MM-DD
# shape and fail only the date check: 2026-02-30 is no day, 9999-12-31 has no day after it, and
# 2026-13-01 has no month 13. Then an --epic that is not a slug, a --since with no value, and a flag
# flow does not know.
# shellcheck disable=SC2016 # the inner bash expands $1 and $args
FLOW_ARGS_RUNS='
for args in "--since 2026-02-30" "--until 9999-12-31" "--since 2026-13-01" "--epic Bad_Epic" "--since" "--bogus"; do
  echo "== flow ${args}"
  # shellcheck disable=SC2086 # one flag or value per word
  bash "$1" flow ${args} 2>&1
  echo "exit=$?"
done
exit 0
'

# flow's bad flags and dates, on the empty project. None reaches a section, so none calls gh or
# herdr, and FX_CALLS names none. SWARM_FLOW_SECTIONS names one section that reads only the logs, so
# a tree that lets a bad date through runs that one and no gh call.
fx_flow_args() {
  diff_empty_project
  FX_ENV=(SWARM_FLOW_SECTIONS=incidents)
  FX_CMD=(bash -c "${FLOW_ARGS_RUNS}" _ "${TREE}/bin/swarm.sh")
}

# flow on a project with no agents.tsv, so it builds no outcomes rows and calls no gh: time_in_state
# prints its all row over no PRs, and incidents reads events.tsv's one stall. SWARM_FLOW_SECTIONS names
# them split by two spaces, which flow splits as one. No gh or herdr call, so FX_CALLS names none.
fx_flow_no_agents() {
  local t=$'\t'
  diff_empty_project
  printf '%s\n' "2026-11-12T10:00:00Z${t}close:stalled${t}omega${t}w:1${t}ok" > "${ROOT}/proj/.swarm/events.tsv"
  FX_ENV=("SWARM_FLOW_SECTIONS=time_in_state  incidents")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}

# flow_lead_scene <agent list> — flow_rows_scene's project, run from the herdr pane w:9, whose
# herdr agent list herdr's stub prints as <agent list>. s-pane is a session log in the window that no
# agents.tsv line names, so the cost section counts it as lead only when flow passes it as the lead's
# session. FX_CALLS gains herdr's agent list, the one herdr call flow makes, beside outcomes' gh calls.
flow_lead_scene() {
  flow_rows_scene
  mkdir -p "${ROOT}/claude-config/projects/p"
  printf '%s\n' '{"type":"user","timestamp":"2026-11-12T02:00:00Z"}' \
    '{"message":{"id":"m-pane","model":"claude-opus-5-5","usage":{"input_tokens":90000,"cache_creation_input_tokens":2000,"cache_read_input_tokens":40000,"output_tokens":9000}}}' \
    > "${ROOT}/claude-config/projects/p/s-pane.jsonl"
  printf '%s\n' '#!/bin/sh' "printf '%s\\n' '$1'" > "${ROOT}/bin/herdr"
  chmod +x "${ROOT}/bin/herdr"
  FX_HERDR="${ROOT}/bin/herdr"
  FX_CALLS+=("herdr agent list")
  FX_ENV+=(TZ=UTC SWARM_FLOW_SECTIONS=cost HERDR_ENV=1 HERDR_PANE_ID=w:9)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}

# The cost section from pane w:9, whose agent list names its session s-pane, beside another pane's:
# cost's lead row counts s-pane.
fx_flow_lead() {
  flow_lead_scene '{"result":{"agents":[{"pane_id":"w:1","agent_session":{"value":"so1"}},{"pane_id":"w:9","agent_session":{"value":"s-pane"}}]}}'
}

# The same, with an agent list that is not JSON: flow finds no session for the pane, so cost has no
# lead row.
fx_flow_lead_not_json() {
  flow_lead_scene 'herdr: not json'
}

# flow --no-cache over flow_rows_scene, with two records written stale first: alpha's PR rows in
# outcomes-prs.tsv, which outcomes reads for a story a merge took off the board, and #1's createdAt in
# the gh cache, which throughput reads. --no-cache reads neither. alpha's PRs come from gh again and
# their line is rewritten; every PR's createdAt comes from gh-nc, which answers each the same time, and
# is written to the cache, #1's over the stale one. The files stream shows each write. FX_CALLS names
# alpha's pr list and #1's pr view beside flow_rows_scene's calls: a run that read either stale record
# would not make its call.
fx_flow_no_cache() {
  local P="${ROOT}/proj"
  flow_rows_scene "${ROOT}/bin/gh-nc"
  printf '%s\t%s\t%s\n' alpha 2026-11-02/1 "${OUTCOMES_PR}/1 MERGED stale" > "${P}/.swarm/outcomes-prs.tsv"
  mkdir -p "${P}/.swarm/gh-cache/o--r/created"
  printf '"%s"' 2026-01-01T00:00:00Z > "${P}/.swarm/gh-cache/o--r/created/1.json"
  # shellcheck disable=SC2016 # the stub's own shell expands $1 and $2
  printf '%s\n' '#!/bin/sh' '[ "$1 $2" = "pr view" ] && { echo 2026-11-10T09:00:00Z; exit 0; }' \
    "echo 'error connecting to api.github.com' >&2" 'exit 1' > "${ROOT}/bin/gh-nc"
  chmod +x "${ROOT}/bin/gh-nc"
  FX_CALLS+=("gh pr list --head story/alpha" "gh pr view ${OUTCOMES_PR}/1")
  FX_ENV+=(TZ=UTC SWARM_FLOW_SECTIONS=throughput)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}" --no-cache)
}

# flow_cmd_frame <out> — write to <out> the environment bash's binary_run hands `flow` on this tree,
# one NAME=value line each: the SWARMDEV_ frame (its die and fields files empty, as at a nested
# level, and less the word that says swarm.sh dispatched it), the backlog conductor's name among it, and the gh shim's SWARM_GH_ settings. It runs the
# tree's swarm.sh flow in the fixture's build, with SWARMDEV_BIN a wrapper that writes its environment
# for `flow` and runs the tree's binary for every other entry (swarm.sh's own start runs a few), so the
# run reads and writes nothing of the scene's. dataset_build_env (tests/diff_fixtures_dataset.sh)
# gives the run the environment diff_run.sh gives a command.
flow_cmd_frame() {
  local wrap="${ROOT}/flow-cmd-frame" P
  P="$(cd "${ROOT}/proj" && pwd -P)"
  # shellcheck disable=SC2016 # the wrapper's own shell expands its variables
  printf '%s\n' '#!/bin/sh' '[ "$1" = flow ] || exec "${FLOW_CMD_REAL}" "$@"' 'env > "${FLOW_CMD_OUT}"' > "${wrap}"
  chmod +x "${wrap}"
  (cd "${P}" && dataset_build_env SWARMDEV_BIN="${wrap}" FLOW_CMD_REAL="$(moved_bin)" FLOW_CMD_OUT="${ROOT}/flow-cmd-env" \
    bash "${TREE}/bin/swarm.sh" flow)
  rm -f "${wrap}"
  { grep -E '^(SWARMDEV_|SWARM_GH_)' "${ROOT}/flow-cmd-env" | grep -vE '^SWARMDEV_(BIN|DIE_FILE|FIELDS_FILE|DISPATCHED)='
    printf '%s\n' SWARMDEV_DIE_FILE= SWARMDEV_FIELDS_FILE=; } > "$1"
  rm -f "${ROOT}/flow-cmd-env"
}

# fx_flow_body — flow alone over flow_rows_scene, both trees running the same command: the
# time_in_state section over the window, whose rows outcomes builds from the scene's builds and gh
# answers. A tree with bin/ported/flow runs its binary directly as `flow`, with flow_cmd_frame's
# environment and the tree's bin/gh-shim first on PATH, before diff_run.sh's shims, as swarm.sh puts
# it, so the gh call log is written as before. It never runs through swarm.sh, whose own start runs
# awk, so tests/nopy_list.txt can bar awk, sed and perl for it. An older tree runs `swarm.sh flow`, the
# bash. So stdout, stderr, exit, files and calls are all compared. Its FX_EXPECT is the section's
# heading.
fx_flow_body() {
  local line
  flow_rows_scene
  FX_ENV+=(SWARM_FLOW_SECTIONS=time_in_state)
  FX_EXPECT="## time_in_state"
  if [[ -f "${TREE}/bin/ported/flow" ]]; then
    flow_cmd_frame "${ROOT}/flow-cmd-frame.env"
    while IFS= read -r line; do FX_ENV+=("${line}"); done < "${ROOT}/flow-cmd-frame.env"
    rm -f "${ROOT}/flow-cmd-frame.env"
    # shellcheck disable=SC2016 # the inner bash expands its own arguments
    FX_CMD=(bash -c 'PATH="$1:${PATH}" exec "$2" flow "${@:3}"' _ "${TREE}/bin/gh-shim" "$(moved_bin)"
      --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
  else
    FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
  fi
}
