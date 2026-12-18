#!/usr/bin/env bash
# record.sh <agents.sh> — run bash's tell_undelivered once for each why below, with date stubbed to
# 2026-12-18T09:08:07Z, under a queue at <root>/it's a q/.swarm/tells, and print one row a why:
# the why, the line it wrote and the outcome it logged, tab-separated, <root> written <ROOT>.
# handoff_test.go reads the rows from undelivered.tsv: bash testdata/record.sh ../../bin/lib/agents.sh > undelivered.tsv
set -euo pipefail
root="$(mktemp -d)"
trap 'rm -rf "${root}"' EXIT
mkdir "${root}/bin"
printf '#!/bin/sh\necho 2026-12-18T09:08:07Z\n' > "${root}/bin/date"
chmod +x "${root}/bin/date"
PATH="${root}/bin:${PATH}"
eval "$(sed -n '/^tell_undelivered() {/,/^}/p' "$1")"
note_lock() { mkdir "$1.lock" 2>/dev/null; }
record_event() { printf '%s' "$3" > "${root}/event"; }
TELL_QUEUE="${root}/it's a q/.swarm/tells"
mkdir -p "${TELL_QUEUE}"
while IFS= read -r why; do
  printf 'body\n' > "${root}/body"
  tell_undelivered b1 st-x findings "${root}/body" "${why}" log
  printf '%s\t%s\t%s\n' "${why}" "$(cat "${TELL_QUEUE}/b1.findings.undelivered")" "$(cat "${root}/event")" | sed "s#$(printf '%q' "${root}")#<ROOT>#g"
done <<'WHYS'
the findings were delivered, but its goal failed
herdr sent it the brief, but the pane read failed
its check stopped while a delivery of it ran, so b1 may or may not have the brief
herdr's reply to the brief could not be read
b1 is no longer in pane w1-2
WHYS
