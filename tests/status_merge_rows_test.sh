#!/usr/bin/env bash
# status_merge_rows_test.sh — status's awaiting-your-merge rows (the binary's _reader merge-rows): a
# reviewed story's one PR that its review agent merges gets no row, under merge = agent, and under
# merge = human with an agreed HLD that grants merge. An epic's PR, and a story's two, keep their row:
# no review agent merges them. A PR the user does merge still gets its row and tag: one held for a
# protected path or for dropped base lines, a costs: money one with merge_costs off, and any under
# merge = human with no grant, one a swarm.sh merge since its review handed to the user, and one whose
# costs walk cannot read a story, as it fails closed.
# status reads files only. On merge_fixture.sh, as merge_costs_setting_test.sh is.
# shellcheck disable=SC2153,SC2154 # merge_fixture.sh sets URL, P and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'chmod -R u+rwx "${ROOT}" 2>/dev/null || true; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/merge_fixture.sh"

# rows — status's awaiting-your-merge rows, and its rows for a review item whose rows could not be read, one a line.
rows() {
  (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" status > "${ROOT}/out" 2>&1) || true
  grep -E '^  (awaiting your merge|review: )' "${ROOT}/out" || true
}
# hold <what> — s's protected: state holds ${URL} for <what>, as swarm.sh merge records it.
hold() { mkdir -p "${P}/.swarm/board-state/stories"; printf 'protected: %s %s 100 %s\n' "${URL}" "${H1}" "$1" > "${P}/.swarm/board-state/stories/s"; }
# granted — story s under epic g, under an agreed HLD h that grants merge.
granted() {
  mkdir -p "${P}/docs/hld" "${P}/docs/epics"
  printf -- '---\nstatus: agreed\ngrants: [merge]\n---\n\n# h\n' > "${P}/docs/hld/h.md"
  printf -- '---\nstatus: active\nhld: h\n---\n\n# g\n' > "${P}/docs/epics/g.md"
  item s "status: review" "prs: ${URL}" "epic: g" "$@"
}
ungrant() { rm -rf "${P}/docs/hld" "${P}/docs/epics"; }

fresh; is "merge = agent: a reviewed PR the swarm merges has no row" "" "$(rows)"
fresh "merge = agent" "merge_costs = on"; item s "status: review" "prs: ${URL}" "costs: money"
is "merge = agent, merge_costs on: a costs: money PR the swarm merges has no row" "" "$(rows)"
fresh "merge = human"; granted
is "merge = human, an HLD that grants merge: the PR has no row" "" "$(rows)"
ungrant

fresh; item s "status: review" "prs: ${URL} ${URL%/*}/8"
is "merge = agent, a story with two PRs: no review agent merges them, so they keep their row" "  awaiting your merge: s ${URL} ${URL%/*}/8" "$(rows)"
fresh; rm "${P}/docs/stories/s.md"; mkdir -p "${P}/docs/epics"; printf -- '---\nstatus: review\nprs: %s\n---\n\n# e\n' "${URL}" > "${P}/docs/epics/e.md"
is "merge = agent, an epic in review: no review agent merges its PR, so it keeps its row" "  awaiting your merge: epic e ${URL}" "$(rows)"
rm -rf "${P}/docs/epics"

fresh "merge = human"
is "merge = human, no grant: the PR is the user's" "  awaiting your merge: s ${URL}" "$(rows)"
fresh; hold hooks/x.sh
is "merge = agent, a protected path: the PR is the user's, tagged" "  awaiting your merge (protected path): s ${URL}" "$(rows)"
fresh; hold "dropped base lines: 2, first a.sh: x"
is "merge = agent, dropped base lines: the PR is the user's, tagged" "  awaiting your merge (dropped base lines): s ${URL}" "$(rows)"
fresh; item s "status: review" "prs: ${URL}" "costs: money"
is "merge = agent, costs: money with merge_costs off: the PR is the user's, tagged" "  awaiting your merge (costs money): s ${URL}" "$(rows)"
fresh; printf '2026-11-01T10:00:00Z\treview\ts\t-\tok\n2026-11-01T10:05:00Z\tmerge\ts\t-\theld: it waits on the user'"'"'s merge\n' >> "${P}/.swarm/events.tsv"
is "merge = agent, swarm.sh merge handed the PR to the user since its review: the PR is the user's" "  awaiting your merge: s ${URL}" "$(rows)"
fresh; item o "status: ready" "prs: ${URL%/*}/9"; chmod 000 "${P}/docs/stories/o.md"
is "merge = agent, a story on the board it cannot read: whether it costs money is unknown, so the PR is the user's" \
  "  awaiting your merge (costs money): s ${URL}" "$(rows)"
chmod 644 "${P}/docs/stories/o.md"; rm "${P}/docs/stories/o.md"
fresh "merge = human"; granted "costs: money"
is "merge = human, a grant, costs: money: the PR is the user's, tagged" "  awaiting your merge (costs money): s ${URL}" "$(rows)"
ungrant

finish status_merge_rows
