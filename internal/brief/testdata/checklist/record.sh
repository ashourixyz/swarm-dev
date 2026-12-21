#!/usr/bin/env bash
# record.sh — records bash's review_checklist (bin/lib/build.sh, before review-shared-rules-go moved it to
# internal/brief's Checklist), one <case>.txt file per case beside this script, for scope_test.go to
# compare its Go with. Run it from anywhere in a checkout whose review_checklist is still bash:
#   bash internal/brief/testdata/checklist/record.sh
# Each case's project is under a scratch folder; the checklist names its files relative to the project,
# so the files hold no path of the machine that recorded them. Its cases match scope_test.go's, name for
# name.
# shellcheck disable=SC2016 # the backquotes are the stories' text, not run
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
scratch="$(cd "$(mktemp -d)" && pwd -P)"
trap 'rm -rf "${scratch}"' EXIT
P="${scratch}/proj"; B="${P}/docs"
mkdir -p "${B}/stories" "${B}/epics" "${P}/.swarm/state"

# long <n> <char> — <char> written <n> times.
long() { local s="" i; for ((i = 0; i < $1; i++)); do s+="$2"; done; printf '%s' "${s}"; }

# The epic, with a decision in its own Done when (which counts: only the story's is quoted elsewhere).
printf '%s\n' --- 'status: active' --- '' '# e' '' 'Scope (user, 2026-12-01): only the reader.' '' \
  '**Done when:**' '- the epic holds (user, 2026-12-02)' > "${B}/epics/e.md"
# A story of epic e: a decision in plain text, in a fence, in a code span, with an unpaired backtick, in
# its Done when (left out), and after the Done when, under the next bold line.
printf '%s\n' --- 'status: review' 'epic: e' --- '' '# s' '' 'Keep the cap (user, 2026-12-03).' '```' \
  'not one (user, 2026-12-04)' '  ```' 'span `(user, 2026-12-05)` only' 'odd ` tick (user, 2026-12-06)' '' \
  '**Done when:**' '- it holds (user, 2026-12-07)' '' '**From review:**' '- after it (user, 2026-12-08)' \
  > "${B}/stories/s.md"
# A story with no epic and no decision.
printf '%s\n' --- 'status: review' --- '' '# plain' '' '**Done when:**' '- it holds' > "${B}/stories/plain.md"
# A story whose one decision is over 1,500 bytes, with a 3-byte character across byte 1,500.
printf '%s\n' --- 'status: review' --- '' '# cut' '' "(user, 2026-12-09) $(long 1480 a)$(long 10 €)" \
  > "${B}/stories/cut.md"
# A story of epic big and that epic, whose decisions take past 2,000 bytes together.
printf '%s\n' --- 'status: active' --- '' '# big' '' "(user, 2026-12-10) $(long 900 b)" \
  "(user, 2026-12-11) $(long 50 c)" "(user, 2026-12-12) $(long 900 d)" > "${B}/epics/big.md"
printf '%s\n' --- 'status: review' 'epic: big' --- '' '# many' '' "(user, 2026-12-13) $(long 900 e)" \
  "(user, 2026-12-14) $(long 1100 f)" > "${B}/stories/many.md"
# A story whose epic file is gone.
printf '%s\n' --- 'status: review' 'epic: gone' --- '' '# orphan' '' 'x (user, 2026-12-15)' > "${B}/stories/orphan.md"

# rec <case> [story file] — review_checklist's output, with build.sh and board.sh sourced.
rec() {
  PROJECT_DIR="${P}" BOARD="${B}" STATE_DIR="${P}/.swarm/state" SWARM_HOME="${root}" bash -c '
    . "${SWARM_HOME}/bin/lib/board.sh"; . "${SWARM_HOME}/bin/lib/build.sh"; review_checklist "$1"' _ "${2:-}" \
    > "${here}/$1.txt"
}
rec none
rec plain "${B}/stories/plain.md"
rec epic "${B}/stories/s.md"
rec cut "${B}/stories/cut.md"
rec many "${B}/stories/many.md"
rec orphan "${B}/stories/orphan.md"
