# shellcheck shell=bash
# diff_fixtures_next_front.sh — tests/diff_run.sh's fixture for next's front lines: swarm.sh next on a
# board that gives neither a conduct nor a held line. A tree with the _next-front marker runs the
# binary's entry first (internal/next's Front) and it prints nothing here; an older tree has no entry.
# Both must print the same lines, write the same files and log the same events. Epic e is active with a
# ready story and its conductor's tab record, epic f has a ready story but waits on e, which is open,
# and no story is held.
# The project has no origin, so next makes no gh call, and it runs outside herdr: FX_CALLS names none.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# next_front_item <dir> <slug> <front matter line>... — a story or epic file under <dir>.
next_front_item() {
  local dir="$1" slug="$2"; shift 2
  { echo ---; printf '%s\n' "$@"; printf -- '---\n\n# %s\n' "${slug}"; } > "${dir}/${slug}.md"
}

fx_next_front_none() {
  local p="${ROOT}/proj"
  mkdir -p "${p}/.claude/swarm" "${p}/.swarm/state" "${p}/docs/stories" "${p}/docs/epics"
  git -C "${p}" init -q
  : > "${p}/.claude/swarm/config"
  printf '# the board\n' > "${p}/docs/stories/README.md"
  next_front_item "${p}/docs/epics" e "status: active"
  next_front_item "${p}/docs/stories" s "status: ready" "kind: code" "epic: e"
  printf 'w1:p1 conductor\n' > "${p}/.swarm/state/e"
  next_front_item "${p}/docs/epics" f "status: active" "depends_on: [e]"
  next_front_item "${p}/docs/stories" t "status: ready" "kind: code" "epic: f"
  FX_CWD="${p}"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" next)
}
