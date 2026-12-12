# shellcheck shell=bash
# diff_fixtures_graph.sh — tests/diff_run.sh's fixtures for the board graph that status and next walk:
# swarm.sh status --all and swarm.sh next on a populated board, where the seed fixtures in
# diff_fixtures_cmds.sh run them on an empty one. A port of the graph reads (blocked_why, open_item,
# money_why and the readers under them) must print the same lines, write the same files and log the
# same events on it, and tests/speed_list.txt times fx_status_board and fx_next_board. A port that
# starts a process per story costs too little on this board's 26 stories to show there, so
# diff_fixtures_large_board.sh times the same commands on 500. fx_status_board_unreadable adds a story no one can read,
# which holds every PR, so it gets a board of its own. fx_reader_graph_body runs each graph form of the
# binary's _reader on the board directly, for tests/nopy_list.txt.
# The project has no origin and runs outside herdr, so no fixture makes a gh or herdr call: FX_CALLS
# names none. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# graph_item <dir> <slug> <front matter line>... — a story or epic file under <dir>.
graph_item() {
  local dir="$1" slug="$2"; shift 2
  { echo ---; printf '%s\n' "$@"; printf -- '---\n\n# %s\n' "${slug}"; } > "${dir}/${slug}.md"
}

# graph_board <proj> — the board, and FX_ENV with an hour for the report's reads: a git repo with no
# commit, an empty config (merge = human) and 26 stories across 7 epics.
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
  # An hour for the report's reads, so none is cut on a slow host and a run never differs by one.
  FX_ENV=(SWARM_REPORT_SECONDS=3600)
}

# The board, status --all: its waiting rows, one per blocked story with blocked_why's reason, and the
# awaiting-your-merge rows with their costs tags.
fx_status_board() {
  graph_board "${ROOT}/proj"
  FX_CWD="${ROOT}/proj"; FX_CMD=(bash "${TREE}/bin/swarm.sh" status --all)
}

# The board, next: the step it names, read through the same graph.
fx_next_board() {
  graph_board "${ROOT}/proj"
  FX_CWD="${ROOT}/proj"; FX_CMD=(bash "${TREE}/bin/swarm.sh" next)
}

# The board with one more story in review whose file no one can read: pr_stories cannot tell which
# stories list a PR, so every review row is held as costs money (fails closed). The command is
# ${ROOT}/unreadable.sh, which takes the file's read mode away, runs status --all, and gives it back
# before it exits as status did, so diff_run.sh can read every file the run left. Run as root, the
# file reads anyway, and both trees print the board's rows as fx_status_board does.
fx_status_board_unreadable() {
  local f="${ROOT}/proj/docs/stories/rev-unreadable.md"
  graph_board "${ROOT}/proj"
  graph_item "${f%/*}" rev-unreadable "status: review" "kind: code" "epic: e-core" "prs: https://github.com/o/r/pull/15"
  # shellcheck disable=SC2016 # the script expands $1 and $2 when it runs
  printf '%s\n' 'chmod 000 "$1"; bash "$2" status --all; rc=$?; chmod 644 "$1"; exit "${rc}"' > "${ROOT}/unreadable.sh"
  FX_CWD="${ROOT}/proj"; FX_CMD=(bash "${ROOT}/unreadable.sh" "${f}" "${TREE}/bin/swarm.sh")
}

# READER_GRAPH_BODY: fx_reader_graph_body's command, run as bash -c with the binary and the board as $1
# and $2. Each form gets arguments from the board, and the script exits 1 unless each one exits 0 and
# prints one line for each argument. costs-money answers by its exit alone: 0 on rev-money, 1 on rev-none.
# It counts lines with read, writes no file, and starts no program but the binary.
# shellcheck disable=SC2016 # the inner bash expands $1, $2 and the rest
READER_GRAPH_BODY='
bin="$1"; s="$2/stories"; e="$2/epics"
lines() { local out n=-1 want=$(($# - 1)); out="$("${bin}" _reader "$@" 2> /dev/null; echo "rc=$?")"
  [[ "${out}" == *rc=0 ]] || exit 1
  while IFS= read -r _; do n=$((n + 1)); done <<< "${out}"; [[ ${n} -eq ${want} ]] || exit 1; }
lines blocked-why "${s}/waits-open.md" "${s}/hand-step.md" "${s}/by-hand.md" "${s}/dep-done.md" "${s}/ew-story.md" "${s}/waits-lead.md" "${s}/waits-loop.md"
lines open-deps "core-open core-done" "" "operator:x" "e-split e-after"
lines open-parents "${s}/waits-open.md" "${s}/rev-stacked.md"
lines open-item "${s}/core-open.md" "${s}/core-done.md" "${e}/e-split.md" "${e}/e-after.md" "${e}/e-loop-a.md"
lines has-child-epics e-split e-loop-a
lines epic-after-only "${e}/e-after.md" "${e}/e-core.md"
lines money-walk rev-money rev-stacked rev-none
lines money-why rev-unknown rev-none
lines costs-value "${s}/rev-money.md" "${s}/rev-unknown.md" "${s}/rev-none.md"
"${bin}" _reader costs-money "${s}/rev-money.md" 2> /dev/null || exit 1
! "${bin}" _reader costs-money "${s}/rev-none.md" 2> /dev/null || exit 1
'

# The body: every graph form of _reader on the board, run as the tree's binary (reader_plugin_bin) with
# the frame set here, never through swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE
# check), so tests/nopy_list.txt can bar python3, awk, sed and perl for it. Its stdout and stderr are
# dropped, and it exits 1 when a form fails or prints the wrong number of lines. A tree with no
# cmd/swarm/reader_graph.go runs nothing, so both trees match and the run shows only whether a form
# starts a program it must not.
fx_reader_graph_body() {
  local p
  graph_board "${ROOT}/proj"
  if [[ ! -f "${TREE}/cmd/swarm/reader_graph.go" ]]; then FX_CMD=(true); return 0; fi
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_ENV+=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs")
  FX_CMD=(bash -c "${READER_GRAPH_BODY}" _ "$(reader_plugin_bin)" "${p}/docs")
}
