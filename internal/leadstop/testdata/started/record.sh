#!/usr/bin/env bash
# record.sh <hook> <fixtures> — run <hook>'s started() (v0.40.0's hooks/lead-stop.sh, the last that
# holds it) over each case TestStarted wrote to <fixtures> with -leadstop-fixtures, and print one line
# per case: the case, its verdict
# (started, not, or error where the hook allows the stop on a lookup that failed) and the lookups it
# called in order (board, herdr; - for none). It is how started.tsv was recorded. The hook's own
# functions run, pulled out of it; board, which runs swarm.sh, and allow, which logs, are stand-ins.
# The hook's functions arrive by eval, so shellcheck sees neither their reads nor the stand-ins' calls;
# the stub's text is single-quoted on purpose.
# shellcheck disable=SC2016,SC2034,SC2329
set -uo pipefail
hook="$1" dir="$2"
for f in name within live board_newer not_started backlog_stopped plan_drafted started; do
  eval "$(sed -n '/^'"${f}"'() {/,/^}/p' "${hook}")"
done
printf '#!/bin/sh\necho herdr >> "${CALLS}"\n[ -f "${HERDR_JSON}" ] || exit 1\nexec cat "${HERDR_JSON}"\n' > "${dir}/herdr-stub"
chmod +x "${dir}/herdr-stub"
export HERDR_ENV=1 HERDR_BIN_PATH="${dir}/herdr-stub" GIT_CEILING_DIRECTORIES="${dir}"
while IFS=$'\t' read -r case step subject board_fails; do
  project="${dir}/${case}/proj" REPORT="${dir}/${case}/proj/.swarm/conduct-backlog.report.md"
  export CALLS="${dir}/${case}/calls" HERDR_JSON="${dir}/${case}/herdr.json"
  : > "${CALLS}"
  verdict="$(
    board() { echo board >> "${CALLS}"; [[ "${board_fails}" == 0 ]] && echo "${project}/board"; }
    allow() { echo error; exit 0; }
    deadline="$(perl -MTime::HiRes=time -e 'printf "%.3f", time + 45')"
    if started; then echo started; else echo not; fi
  )"
  calls="$(paste -sd, "${CALLS}")"
  printf '%s\t%s\t%s\n' "${case}" "${verdict}" "${calls:--}"
done < "${dir}/cases.tsv"
