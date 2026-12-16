#!/usr/bin/env bash
# record.sh <agents.sh> — rewrites expected.tsv from the bash the Go in stop.go replaces: pane_stop,
# stop_id and pane_sum, read out of <agents.sh>, a bin/lib/agents.sh that still has them
# (`git show <commit>:bin/lib/agents.sh > <file>`). pane_text reads the case's file, as herdr's read.
#
# Its cases are every screen in tests/fixtures/panes (panes/<file>) and in this folder (stop/<file>).
# It prints one row per case to expected.tsv: <case>, pane_stop's line as pane_check fed it the text
# (a here-string of $(...)), Go-quoted without its quotes (\\ \" \t \n), then stop_id's id for that
# line's fields as pane_check read them ("" with no stop), then pane_sum's checksum.
#
# The recorded rows came from this script under bash 3.2 and awk 20200816 (macOS). Run it again only
# to add a case.
set -uo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
panes="${here}/../../../../tests/fixtures/panes"
src="${1:?usage: record.sh <agents.sh>}"

eval "$(sed -n '/^pane_sum() {/p; /^pane_stop() {/,/^}/p; /^stop_id() {/,/^}/p' "${src}")"
pane_text() { cat "$1"; }

# quote — stdin's bytes Go-quoted without the quotes.
quote() { perl -0777 -pe 's/\\/\\\\/g; s/"/\\"/g; s/\t/\\t/g; s/\n/\\n/g'; }

# row <case> <file> — the case's row.
row() {
  local text hit n p line id=""
  text="$(cat "$2")"
  hit="$(pane_stop <<< "${text}")"
  if [[ -n "${hit}" ]]; then
    IFS=$'\t' read -r n _ p line <<< "${hit}"
    id="$(stop_id "${text}" "${n}" "${p}" "${line}")"
  fi
  printf '%s\t%s\t%s\t%s\n' "$1" "$(printf '%s' "${hit}" | quote)" "${id}" "$(pane_sum "$2")"
}

{
  echo "# expected.tsv: record.sh's rows, from the bash before the port. One row a case: <case>, pane_stop's"
  echo "# line Go-quoted, stop_id's id for it (empty with no stop) and pane_sum's checksum."
  for f in "${panes}"/*.txt; do row "panes/$(basename "${f}")" "${f}"; done
  for f in "${here}"/*.txt; do row "stop/$(basename "${f}")" "${f}"; done
} > "${here}/expected.tsv"
