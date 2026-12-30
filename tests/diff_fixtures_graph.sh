# shellcheck shell=bash
# diff_fixtures_graph.sh — the populated board reader_lists_test.sh runs swarm.sh status and next on, with
# one story for each case the board graph's readers (blocked_why, open_item, money_why and those under
# them) tell apart. The project has no origin.

# graph_item <dir> <slug> <front matter line>... — a story or epic file under <dir>.
graph_item() {
  local dir="$1" slug="$2"; shift 2
  { echo ---; printf '%s\n' "$@"; printf -- '---\n\n# %s\n' "${slug}"; } > "${dir}/${slug}.md"
}

# graph_board <proj> — the board: a git repo with no commit, an empty config (merge = human) and 26
# stories across 7 epics.
# Each story is named for the case it covers:
#   e-core     active: a done, two ready and a later story; blocked ones on an open story (waits-open),
#              a hand step (hand-step), nothing (by-hand), a depends_on with a # comment (dep-comment),
#              one whose depends_on line ends in a CR (cr-line), and a done story (dep-done); a ready
#              lead story, a blocked lead story with no depends_on and a story blocked on it
#              (waits-lead); and the costs holds, each a story in review with a PR: costs money,
#              none, a value nothing knows, and none on a story stacked on an open money story.
#   e-wait     active, waits on e-core: a story whose own depends_on is done but whose epic waits.
#   e-split    split, its child e-split-a active with a ready story: a story blocked on e-split waits.
#   e-after    active, its only open story an after: lead story: a story blocked on it is free.
#   e-loop-a and e-loop-b, split, each the other's parent: a story blocked on e-loop-a is free.
graph_board() {
  local s="$1/docs/stories" e="$1/docs/epics"
  mkdir -p "$1/.claude/swarm" "$1/.swarm" "${s}" "${e}"
  git -C "$1" init -q
  : > "$1/.claude/swarm/config"
  printf '# the board\n' > "${s}/README.md"
  graph_item "${e}" e-core "status: active"
  graph_item "${s}" core-done "status: done" "kind: code" "epic: e-core"
  graph_item "${s}" core-ready "status: ready" "kind: code" "epic: e-core"
  graph_item "${s}" core-open "status: ready" "kind: code" "epic: e-core"
  graph_item "${s}" later-one "status: later" "kind: code" "epic: e-core"
  graph_item "${s}" waits-open "status: blocked" "kind: code" "epic: e-core" "depends_on: [core-open]"
  graph_item "${s}" hand-step "status: blocked" "kind: code" "epic: e-core" "depends_on: [operator:x]"
  graph_item "${s}" by-hand "status: blocked" "kind: code" "epic: e-core"
  graph_item "${s}" dep-comment "status: blocked" "kind: code" "epic: e-core" "depends_on: [core-open] # waits on the core"
  graph_item "${s}" cr-line "status: blocked" "kind: code" "epic: e-core" $'depends_on: [core-open]\r'
  graph_item "${s}" dep-done "status: blocked" "kind: code" "epic: e-core" "depends_on: [core-done]"
  graph_item "${s}" lead-step "status: ready" "kind: lead" "epic: e-core"
  graph_item "${s}" lead-blocks "status: blocked" "kind: lead" "epic: e-core"
  graph_item "${s}" waits-lead "status: blocked" "kind: code" "epic: e-core" "depends_on: [lead-blocks]"
  graph_item "${s}" rev-money "status: review" "kind: code" "epic: e-core" "costs: money" "prs: https://github.com/o/r/pull/11"
  graph_item "${s}" rev-none "status: review" "kind: code" "epic: e-core" "costs: none" "prs: https://github.com/o/r/pull/12"
  graph_item "${s}" rev-unknown "status: review" "kind: code" "epic: e-core" "costs: maybe" "prs: https://github.com/o/r/pull/13"
  graph_item "${s}" money-parent "status: ready" "kind: code" "epic: e-core" "costs: money"
  graph_item "${s}" rev-stacked "status: review" "kind: code" "epic: e-core" "costs: none" "depends_on: [money-parent]" "prs: https://github.com/o/r/pull/14"
  graph_item "${e}" e-wait "status: active" "depends_on: [e-core]"
  graph_item "${s}" ew-story "status: blocked" "kind: code" "epic: e-wait" "depends_on: [core-done]"
  graph_item "${s}" ew-ready "status: ready" "kind: code" "epic: e-wait"
  graph_item "${e}" e-split "status: split"
  graph_item "${e}" e-split-a "status: active" "parent: e-split"
  graph_item "${s}" split-child "status: ready" "kind: code" "epic: e-split-a"
  graph_item "${s}" waits-split "status: blocked" "kind: code" "depends_on: [e-split]"
  graph_item "${e}" e-after "status: active"
  graph_item "${s}" after-done "status: done" "kind: code" "epic: e-after"
  graph_item "${s}" after-lead "status: blocked" "kind: lead" "epic: e-after" "after: e-after"
  graph_item "${s}" waits-after "status: blocked" "kind: code" "depends_on: [e-after]"
  graph_item "${e}" e-loop-a "status: split" "parent: e-loop-b"
  graph_item "${e}" e-loop-b "status: split" "parent: e-loop-a"
  graph_item "${s}" waits-loop "status: blocked" "kind: code" "depends_on: [e-loop-a]"
}
