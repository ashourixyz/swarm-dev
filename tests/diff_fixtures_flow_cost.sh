# shellcheck shell=bash
# diff_fixtures_flow_cost.sh — tests/diff_run.sh's fixtures for flow's cost section: fx_flow_cost runs
# it through swarm.sh flow, fx_flow_cost_body runs it alone through flow_body over the same inputs, and
# fx_flow_cost_fails runs it through flow_runner over an agents.tsv that is not UTF-8. diff_run.sh
# sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture
# sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# flow_cost_log <file> <time or -> <message id> <model> <input> <output> — a session log written by hand:
# a first line with the time (none for -), then one turn with its usage.
flow_cost_log() {
  mkdir -p "$(dirname "$1")"
  {
    [[ "$2" == - ]] || printf '{"type":"user","timestamp":"%s"}\n' "$2"
    printf '{"message":{"id":"%s","model":"%s","usage":{"input_tokens":%s,"cache_creation_input_tokens":2000,"cache_read_input_tokens":40000,"output_tokens":%s}}}\n' \
      "$3" "$4" "$5" "$6"
  } > "$1"
}

# flow_cost_own <name> <time or -> <message id> <model> <input> <output> — one of the lead's own
# sessions, in the project's folder under Claude's projects dir, as swarm.sh flow (the project's
# physical path) and flow_body (its path as given) each name that folder.
flow_cost_own() {
  local projects="${ROOT}/claude-config/projects" P="${ROOT}/proj" real d
  real="$(cd "${P}" && pwd -P)"
  for d in "${projects}/${P//[^A-Za-z0-9]/-}" "${projects}/${real//[^A-Za-z0-9]/-}"; do
    flow_cost_log "${d}/$1.jsonl" "${@:2}"
  done
}

# flow_cost_scene — flow_rows_scene's project, with what cost reads added to it, and TZ=Asia/Tokyo, so
# a step-up's and a session's local day is not its UTC day. agents.tsv gains a split-critic and an
# epic critic, a codex agent, a survey whose log is in the lead's own folder, and the builders of four
# step-ups, one for each way a build ends: beta's (outcomes_scene's) merged, epsilon's handed to the
# lead, zeta's failed by a later attempt (its opus rung's three costs sum at a rounding edge) and eta's, a codex build with no row, open. epsilon has an
# escalate build logged after the window, and zeta a build before it, which only the per-rung block
# prices. Two step-ups fall outside the window's local days, one on either side. The lead's own folder
# holds a session started on the window's first local day (its UTC day is the day before), one whose
# first lines carry no timestamp that reads, one with no timestamp, one started after the window, and
# s-named, which agents.tsv names. s-own's turn repeats so1's message id, so it counts once. s-pane is
# the calling pane's session, which no agents.tsv line names.
flow_cost_scene() {
  local P="${ROOT}/proj" S="${ROOT}/claude-config/projects/p" t=$'\t' own
  flow_rows_scene
  flow_cost_log "${S}/s-split.jsonl" 2026-11-12T01:00:00Z m-split claude-opus-5-5 10000 1000
  flow_cost_log "${S}/s-crit.jsonl" 2026-11-13T01:00:00Z m-crit claude-sonnet-5-5 20000 2000
  flow_cost_log "${S}/se1.jsonl" 2026-11-14T01:00:00Z m-se1 claude-sonnet-5-5 30000 3000
  flow_cost_log "${S}/se2.jsonl" 2026-11-14T11:00:00Z m-se2 claude-opus-5-5 1500000 4000
  flow_cost_log "${S}/se3.jsonl" 2026-11-20T01:00:00Z m-se3 claude-fable-5-2 50000 5000
  flow_cost_log "${S}/sz0.jsonl" 2026-10-30T01:00:00Z m-sz0 claude-sonnet-5-5 60000 6000
  # zeta's opus rung costs $0.044, $0.051 and $0.050, which Python's sum() makes 0.145 ($0.14) where a
  # plain loop makes 0.14500000000000002 ($0.15).
  flow_cost_log "${S}/sz1.jsonl" 2026-11-15T11:00:00Z m-sz1 claude-opus-5-5 0 1000
  flow_cost_log "${S}/sz2.jsonl" 2026-11-17T10:00:00Z m-sz2 claude-opus-5-5 2000 950
  flow_cost_log "${S}/sz3.jsonl" 2026-11-17T12:00:00Z m-sz3 claude-opus-5-5 1500 1000
  flow_cost_log "${S}/s-pane.jsonl" 2026-11-12T02:00:00Z m-pane claude-opus-5-5 90000 9000
  flow_cost_own s-own 2026-10-31T15:30:00Z m-so1 claude-opus-5-5 30000 3000
  flow_cost_own s-own2 2026-11-13T03:00:00Z m-own2 claude-haiku-5-5 11000 1100
  flow_cost_own s-nostamp - m-nostamp claude-opus-5-5 12000 1200
  flow_cost_own s-late 2026-11-19T16:00:00Z m-late claude-opus-5-5 13000 1300
  flow_cost_own s-named 2026-11-13T04:00:00Z m-named claude-sonnet-5-5 14000 1400
  # s-own2's first lines are not JSON, an array, a number as the timestamp and a time that does not read.
  for own in "${ROOT}/claude-config/projects/"*/s-own2.jsonl; do
    { printf '%s\n' 'not json' '[1]' '{"timestamp":5}' '{"timestamp":"yesterday"}'; cat "${own}"; } > "${own}.new"
    mv "${own}.new" "${own}"
  done
  outcomes_rows_to "${ROOT}/agents-more.tsv" \
    "2026-11-12|critic|split-critic|claude|opus|high|s-split" \
    "2026-11-13|critic|epic-critic|claude|sonnet|high|s-crit" \
    "2026-11-12|codex|codex|codex|default|high|-" \
    "2026-11-13|survey|survey-x|claude|sonnet|high|s-named" \
    "2026-11-14|code-sonnet|epsilon|claude|sonnet|medium|se1" \
    "2026-11-14|code|epsilon|claude|opus|high|se2" \
    "2026-11-20|escalate|epsilon|claude|fable|xhigh|se3" \
    "2026-10-30|code-sonnet|zeta|claude|sonnet|medium|sz0" \
    "2026-11-15|code|zeta|claude|opus|high|sz1" \
    "2026-11-17|code|zeta|claude|opus|high|sz2" \
    "2026-11-17|code|zeta|claude|opus|high|sz3" \
    "2026-10-31|code|eta|codex|haiku|high|-"
  cat "${ROOT}/agents-more.tsv" >> "${P}/.swarm/agents.tsv"
  rm "${ROOT}/agents-more.tsv"
  printf '%s\n' "2026-10-31T10:00:00Z${t}escalate${t}zeta${t}w:1${t}ok (stalled: haiku -> sonnet)" \
    "2026-10-31T16:00:00Z${t}escalate${t}eta${t}w:1${t}ok (red: haiku -> sonnet)" \
    "2026-11-14T10:00:00Z${t}escalate${t}epsilon${t}w:1${t}ok (review-rounds: sonnet -> opus)" \
    "2026-11-14T13:00:00Z${t}held${t}epsilon${t}w:1${t}ok" \
    "2026-11-15T10:00:00Z${t}escalate${t}zeta${t}w:1${t}ok (stalled: sonnet -> opus)" \
    "2026-11-17T09:00:00Z${t}story${t}zeta${t}w:1${t}ok" \
    "2026-11-19T16:00:00Z${t}escalate${t}theta${t}w:1${t}ok (stalled: opus -> fable)" >> "${P}/.swarm/events.tsv"
  FX_ENV+=(TZ=Asia/Tokyo)
}

# flow's cost section through swarm.sh flow, over the window FLOW_ROWS_SINCE to FLOW_ROWS_UNTIL, a
# past day, from the herdr pane w:9, whose session is s-pane.
fx_flow_cost() {
  flow_cost_scene
  printf '%s\n' '#!/bin/sh' \
    "echo '{\"result\":{\"agents\":[{\"pane_id\":\"w:9\",\"agent_session\":{\"value\":\"s-pane\"}}]}}'" > "${ROOT}/bin/herdr"
  chmod +x "${ROOT}/bin/herdr"
  FX_HERDR="${ROOT}/bin/herdr"
  FX_CALLS+=("herdr agent list")
  FX_ENV+=(SWARM_FLOW_SECTIONS=cost HERDR_ENV=1 HERDR_PANE_ID=w:9)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}

# The cost section alone, through flow_body, over flow_cost_scene with rows that end each step-up's
# build its own way and give the reach table builds on and outside the window. Its lead session is so1,
# which agents.tsv already names, so it counts once, as omega's builder. It makes no gh call, so it
# names none.
fx_flow_cost_body() {
  local t=$'\t' i projects="${ROOT}/claude-config/projects" P="${ROOT}/proj"
  flow_cost_scene
  FX_CALLS=()
  FX_ENV+=("SWARM_ROWS=$(printf '%s\n' "date|slug|attempts|model|pr_state|story_merged|closes|close_cause" \
    "2026-11-02|alpha|1|opus|MERGED|true|0|" \
    "2026-11-04|beta|1|sonnet||true|1|step-up:stalled" \
    "2026-11-04|beta|1|opus|MERGED|true|0|" \
    "2026-11-14|epsilon|1|sonnet||false|1|step-up:review-rounds" \
    "2026-11-14|epsilon|1|opus|OPEN|false|0|" \
    "2026-10-30|zeta|1|haiku||false|1|step-up:stalled" \
    "2026-10-31|zeta|1|sonnet||false|1|step-up:stalled" \
    "2026-11-15|zeta|1|opus||false|1|stalled" \
    "2026-11-17|zeta|2|opus|OPEN|false|0|" \
    "2026-11-20|theta|1|fable|OPEN|false|0|" | tr '|' "${t}")")
  flow_body cost "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}"
  # flow_body passes no lead session: put so1 in its place, the argument before the lead's own folder.
  for i in "${!FX_CMD[@]}"; do
    if [[ "${FX_CMD[i]}" == "${projects}/${P//[^A-Za-z0-9]/-}" && "${FX_CMD[i - 1]}" == "" ]]; then
      FX_CMD[i - 1]=so1
      return 0
    fi
  done
  echo "fx_flow_cost_body: flow_body's command has no empty lead argument before the lead's own folder; read its new shape here" >&2
  return 1
}

# The cost section through flow's runner, over an agents.tsv that is not UTF-8: past its first read
# of 8 KiB, a three-byte character cut by that read's end, then a 0xff byte. open() reads it as
# strict UTF-8, so the section fails on both trees with the error Python's reader gives, whose
# position counts from the start of the read that holds the byte, and flow exits 1.
fx_flow_cost_fails() {
  local P="${ROOT}/proj" t=$'\t' i size
  diff_empty_project
  {
    for i in $(seq 1 150); do printf '2026-11-12%scode%salpha%sclaude%sopus%shigh%ss-%04d\n' "${t}" "${t}" "${t}" "${t}" "${t}" "${t}" "${i}"; done
  } > "${P}/.swarm/agents.tsv"
  # Pad to one byte short of 8 KiB, then a three-byte character the read's end cuts, then 0xff.
  size="$(wc -c < "${P}/.swarm/agents.tsv")"
  head -c "$((8192 - size - 1))" /dev/zero | tr '\0' x >> "${P}/.swarm/agents.tsv"
  printf '\xe2\x82\xac ok \xff\n' >> "${P}/.swarm/agents.tsv"
  FX_ENV=(TZ=UTC)
  flow_runner cost -- 2026-11-01 2026-11-19
}
