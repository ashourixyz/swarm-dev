# shellcheck shell=bash
# diff_fixtures_usage.sh — tests/diff_run.sh's fixtures for usage_line (bin/lib/lifecycle.sh): one
# `swarm.sh wait --lead 0` poll with usage_warn_percent set, over a session log under a stand-in projects
# folder and a /usage reading. A base tree runs bin/lib/usage_estimate.py under within; a head tree with
# the binary's _usage-estimate entry (its marker under bin/ported/) runs that. Each poll reads the logs
# (SWARM_USAGE_EVERY=0), and the reading is from this week, an hour ago with the reset three days off, so
# the week runs from four days ago and no poll falls near the week's edge. The malformed reading's week
# runs from Monday, which its percent of 99 never reaches, so the poll prints no line wherever that edge is.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# ue_project <percent> — a project at ${ROOT}/proj with usage_warn_percent <percent>, no story, no origin
# and herdr listing no agent, the session logs under ${ROOT}/usage-projects, and the command's cwd there.
ue_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.swarm" "${ROOT}/usage-projects/-proj"
  git -C "${P}" init -q
  printf 'usage_warn_percent = %s\n' "$1" > "${P}/.claude/swarm/config"
  cat > "${ROOT}/herdr-stub" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[]}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  chmod +x "${ROOT}/herdr-stub"
  FX_HERDR="${ROOT}/herdr-stub"
  # The tree's binary is built here, where a git checkout builds it, so the poll does not spend its
  # time on the build.
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  FX_CWD="${P}"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:lead "CLAUDE_PROJECTS_DIR=${ROOT}/usage-projects"
    SWARM_USAGE_EVERY=0)
}

# ue_iso <seconds from now> — that time as an ISO time stamp in UTC, to the millisecond.
ue_iso() {
  perl -MPOSIX -MTime::HiRes=time -e 'my $t = time + shift; printf "%s.%03dZ\n", strftime("%Y-%m-%dT%H:%M:%S", gmtime($t)), ($t - int($t)) * 1000' -- "$1"
}

# ue_log — the session log: 4 USD on Opus and 10 on Fable before the reading, the Opus turn logged on
# two lines, and 4 USD on Opus and 20 on Fable since, which the calibrated case of
# tests/usage_estimate_test.sh puts at 68% of the week and 60% of Fable's limit.
ue_log() {
  local t at id model
  for t in "-5400 o1 claude-opus-5-5" "-5399.5 o1 claude-opus-5-5" "-4800 f1 claude-fable-5-2" "-1800 o2 claude-opus-5-5" \
    "-1200 f2 claude-fable-5-2" "-600 f3 claude-fable-5-2"; do
    read -r at id model <<< "${t}"
    printf '{"timestamp":"%s","type":"assistant","message":{"id":"%s","model":"%s","usage":{"input_tokens":1000000,"output_tokens":0}}}\n' \
      "$(ue_iso "${at}")" "${id}" "${model}"
  done > "${ROOT}/usage-projects/-proj/s1.jsonl"
}

# ue_reading [line] — .swarm/usage-reading: the given line, or a reading of this week an hour ago, the
# reset three days off, 30% of the week and 20% of Fable's limit.
ue_reading() {
  if [[ $# -gt 0 ]]; then
    printf '%s\n' "$1"
  else
    printf '%s %s 30 20\n' "$(ue_iso -3600)" "$(ue_iso $((3 * 86400)))"
  fi > "${P}/.swarm/usage-reading"
}

# ue_poll — the command: the poll, then what differs between two runs masked in what it printed and left.
# The line's week and the reading's time, to the day and the minute, are masked in stdout and in the
# lead's seen queue, as two runs may fall either side of a minute. usage-at and usage-warned hold the
# time of a read, and events-at events.tsv's inode.
ue_poll() {
  cat > "${ROOT}/poll.sh" <<'POLL'
#!/usr/bin/env bash
mask='s/ from \d{4}-\d\d-\d\d / from <day> /; s/calibrated \d{4}-\d\d-\d\dT\d\d:\d\d\+00:00/calibrated <minute>/'
rc=0; out="$(bash "$1" wait --lead 0)" || rc=$?
[[ -z "${out}" ]] || perl -pe "${mask}" <<< "${out}"
[[ ! -f .swarm/lead/seen ]] || perl -pi -e "${mask}" .swarm/lead/seen
rm -f .swarm/lead/events-at
for f in .swarm/lead/usage-at .swarm/lead/usage-warned; do
  [[ ! -f "${f}" ]] || echo '<epoch>' > "${f}"
done
exit "${rc}"
POLL
  FX_CMD=(bash "${ROOT}/poll.sh" "${TREE}/bin/swarm.sh")
  FX_CALLS=("herdr agent list")
}

# Over the percent: the line prints, and its estimate's time moves to usage-warned.
fx_usage_estimate() { ue_project 25; ue_log; ue_reading; ue_poll; }
# Under the percent: no line, and only the read's time in usage-at.
fx_usage_estimate_under() { ue_project 90; ue_log; ue_reading; ue_poll; }
# A malformed reading: the read warns on stderr, naming its line, and the estimate runs uncalibrated.
fx_usage_estimate_malformed() { ue_project 99; ue_log; ue_reading '2026-11-12T12:00Z 30 20'; ue_poll; }
# A warned week: usage-warned holds a time a minute ago, inside the week, so the poll reads no log and
# prints nothing.
fx_usage_estimate_warned() {
  ue_project 25; ue_log; ue_reading
  mkdir -p "${P}/.swarm/lead"
  perl -MTime::HiRes=time -e 'printf "%.6f\n", time - 60' > "${P}/.swarm/lead/usage-warned"
  ue_poll
}

# For tests/nopy_list.txt: `swarm.sh _usage-estimate` on the session log over the percent and a reading,
# with stdout, stderr and the exit status dropped. It runs in a copy of the project, removed after, so the
# state files and the event line it writes leave no file behind. A tree with no bin/ported/_usage-estimate
# runs nothing, so both trees match; tests/nopy_test.sh reads that the entry starts no python3.
fx_usage_estimate_body() {
  ue_project 25; ue_log; ue_reading
  if tree_runs "${TREE}" _usage-estimate; then
    FX_CWD="${ROOT}"
    FX_CMD=(bash -c 'cp -R proj run && cd run && "$@" > /dev/null 2>&1; cd .. && rm -rf run; exit 0' _
      bash "${TREE}/bin/swarm.sh" _usage-estimate "${ROOT}/usage-projects" --warn 25 --state .swarm/lead --every 0
      --reading .swarm/usage-reading)
  else
    FX_CMD=(true)
  fi
}
