# shellcheck shell=bash
# diff_fixtures_flow_predictions.sh — tests/diff_run.sh's fixtures for flow's predictions section:
# fx_flow_predictions runs it through swarm.sh flow, fx_flow_predictions_body runs it alone through
# flow_body over the same project, and fx_flow_predictions_fails runs it through flow_runner over a
# dataset whose planner models Python cannot sort. None makes a gh call. The section is
# internal/sections/flow_predictions.go, once bin/lib/flow_predictions.py.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# FLOW_PRED_SINCE and FLOW_PRED_UNTIL: the window, long past. FLOW_PRED_TZ is nine hours ahead of UTC,
# so a merge late in a UTC day falls on the local day after it.
FLOW_PRED_SINCE=2026-11-10
FLOW_PRED_UNTIL=2026-11-12
FLOW_PRED_TZ=Asia/Tokyo

# flow_pred_line <slug> <inputs> <results> [<was_easy>] — one dataset.jsonl line, as swarm.sh dataset
# writes it: inputs and results are JSON objects' members, without their braces.
flow_pred_line() {
  printf '{"slug": "%s", "inputs": {%s}, "results": {%s}, "was_easy": %s}\n' "$1" "$2" "$3" "${4:-null}" # vacuous-test: ok, a printf template, JSON once its %s are filled
}

# flow_predictions_scene — an empty project whose .swarm/dataset.jsonl holds, by planner model:
#   opus     four stories in epic e1: easy and was easy (error 20), easy and was not (80), not easy and
#            was not (170), and easy with was_easy null (in neither score), merged 15:30Z on 11-09, which
#            is 00:30 on 11-10 in Tokyo, so in the window.
#   fable    three stories in epic e2 whose errors are 9007199254740993, 0 and 0, so est_err_mean is
#            3002399751580331, where a mean rounded twice prints 3002399751580330; one has a JSON true
#            as its estimate_lines and a null easy, so it is no estimate and in neither score.
#   huge     a diff_lines past int64, so its error and the all row's mean are Python big ints.
#   -        a story with no planner_model, and one with "", whose text has no front matter.
#   op?us    a planner model holding a byte that is not UTF-8, read as U+FFFD.
# Out of the window: an opus story merged 14:30Z on 11-09 (23:30 on 11-09 local), one merged after
# the window, one with a merged_at that is no time, one with a naive merged_at, and one with none.
# Left out: a line that is not JSON, one with no results, one whose inputs is a list, and a JSON
# array; blank and space-only lines are not counted at all.
flow_predictions_scene() {
  local P="${ROOT}/proj" e1='"text": "---\nkind: code\nepic: e1\n---\n"' e2='"text": "---\nepic:  e2 \n---\n"'
  local in=2026-11-11T03:00:00Z
  diff_empty_project
  {
    flow_pred_line easy-easy "${e1}, \"easy\": true, \"estimate_lines\": 30, \"planner_model\": \"opus\"" \
      "\"diff_lines\": 10, \"merged_at\": \"${in}\"" true
    flow_pred_line easy-hard "${e1}, \"easy\": true, \"estimate_lines\": 40, \"planner_model\": \"opus\"" \
      "\"diff_lines\": 120, \"merged_at\": \"${in}\"" false
    flow_pred_line hard-hard "${e1}, \"easy\": false, \"estimate_lines\": 200, \"planner_model\": \"opus\"" \
      "\"diff_lines\": 30, \"merged_at\": \"2026-11-12T10:00:00+09:00\"" false
    flow_pred_line midnight "${e1}, \"easy\": true, \"estimate_lines\": 5, \"planner_model\": \"opus\"" \
      "\"diff_lines\": null, \"merged_at\": \"2026-11-09T15:30:00Z\""
    flow_pred_line before-midnight "${e1}, \"easy\": true, \"estimate_lines\": 5, \"planner_model\": \"opus\"" \
      "\"diff_lines\": 9, \"merged_at\": \"2026-11-09T14:30:00Z\"" true
    flow_pred_line late "${e1}, \"easy\": true, \"estimate_lines\": 5, \"planner_model\": \"opus\"" \
      "\"diff_lines\": 9, \"merged_at\": \"2026-11-12T15:00:00Z\"" true
    flow_pred_line no-time "${e1}, \"planner_model\": \"opus\"" "\"diff_lines\": 9, \"merged_at\": \"soon\"" true
    flow_pred_line naive "${e1}, \"planner_model\": \"opus\"" "\"diff_lines\": 9, \"merged_at\": \"2026-11-11T03:00:00\"" true
    flow_pred_line unmerged "${e1}, \"planner_model\": \"opus\"" "\"diff_lines\": 9, \"merged_at\": null" true
    flow_pred_line big "${e2}, \"easy\": false, \"estimate_lines\": 0, \"planner_model\": \"fable\"" \
      "\"diff_lines\": 9007199254740993, \"merged_at\": \"${in}\"" false
    flow_pred_line zero "${e2}, \"easy\": false, \"estimate_lines\": 0, \"planner_model\": \"fable\"" \
      "\"diff_lines\": 0, \"merged_at\": \"${in}\"" true
    flow_pred_line same "${e2}, \"easy\": true, \"estimate_lines\": 7, \"planner_model\": \"fable\"" \
      "\"diff_lines\": 7, \"merged_at\": \"${in}\"" true
    flow_pred_line counted-true "${e2}, \"easy\": null, \"estimate_lines\": true, \"planner_model\": \"fable\"" \
      "\"diff_lines\": 3, \"merged_at\": \"${in}\"" true
    flow_pred_line huge "${e2}, \"easy\": true, \"estimate_lines\": 1, \"planner_model\": \"huge\"" \
      "\"diff_lines\": 100000000000000000000, \"merged_at\": \"${in}\"" true
    flow_pred_line no-model '"text": "kind: code\nepic: e1\n", "easy": true, "estimate_lines": 3' \
      "\"diff_lines\": 4, \"merged_at\": \"${in}\"" false
    flow_pred_line empty-model '"easy": false, "estimate_lines": 3, "planner_model": ""' \
      "\"diff_lines\": 1, \"merged_at\": \"${in}\"" true
    flow_pred_line bad-byte "${e1}, \"easy\": true, \"planner_model\": \"op"$'\xff'"us\"" \
      "\"merged_at\": \"${in}\"" true
    printf '%s\n' 'not JSON' '{"slug": "no-results", "inputs": {"planner_model": "opus"}}' \
      "{\"slug\": \"list-inputs\", \"inputs\": [], \"results\": {\"merged_at\": \"${in}\"}}" '[1, 2]' '' '   '
  } > "${P}/.swarm/dataset.jsonl"
}

# swarm.sh flow with predictions alone over the scene, in Tokyo's time.
fx_flow_predictions() {
  flow_predictions_scene
  FX_ENV=(SWARM_FLOW_SECTIONS=predictions "TZ=${FLOW_PRED_TZ}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_PRED_SINCE}" --until "${FLOW_PRED_UNTIL}")
}

# predictions alone through flow_body over the same scene, with --epic e1, so only the stories whose
# text says epic: e1 count, and the one whose text has no front matter does not.
fx_flow_predictions_body() {
  flow_predictions_scene
  FX_CALLS=()
  FX_ENV=("TZ=${FLOW_PRED_TZ}")
  flow_body predictions "${FLOW_PRED_SINCE}" "${FLOW_PRED_UNTIL}" e1
}

# predictions through flow's section runner over two lines merged in the window, planned by 5 (a JSON
# number) and by "opus": Python's sorted() raises comparing them, so stdout holds `## predictions` and
# `error: predictions: '<' not supported between instances of 'str' and 'int'`, and the exit is 1. The
# Python runner also prints the traceback on stderr, which the Go has no form of.
fx_flow_predictions_fails() {
  local in=2026-11-11T03:00:00Z
  diff_empty_project
  {
    flow_pred_line number '"planner_model": 5' "\"merged_at\": \"${in}\""
    flow_pred_line named '"planner_model": "opus"' "\"merged_at\": \"${in}\""
  } > "${ROOT}/proj/.swarm/dataset.jsonl"
  FX_ENV=(TZ=UTC)
  flow_runner predictions -- "${FLOW_PRED_SINCE}" "${FLOW_PRED_UNTIL}" ""
}
