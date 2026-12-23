# shellcheck shell=bash
# diff_fixtures_builder_model.sh — tests/diff_run.sh's body fixture for the binary's _builder-model entry
# (cmd/swarm/builder_model.go), which bash's builder_model (bin/lib/lifecycle.sh) runs. It is for
# tests/nopy_test.sh, which bars python3, awk, sed, perl, curl and tr for it. A tree with the entry's marker
# (bin/ported/_builder-model) runs its binary straight, as `<binary> _builder-model <slug>` with the frame
# binary_run hands it set here, never through swarm.sh, whose own start runs awk. An older tree runs its
# own builder_model, the function's lines out of that tree's bin/lib/lifecycle.sh, after bin/swarm.sh's
# agent_name. The agents.tsv holds, for each case: several lines for one name (the last wins), another
# agent's line after them, a name past 32 characters (agents.tsv keeps it cut, and an uncut line of the
# same name is no match), a last line with an empty model, an upper-case slug, and no line at all. The
# command prints `<case>: <model>` for each, then BM_DONE, which its FX_EXPECT names. diff_run.sh sources
# this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# BM_DONE: the line the body prints once every case has run.
BM_DONE="builder model body: done"

# BM_LONG: a slug whose agent name is cut at 32 characters; BM_SIBLING shares those 32 and differs after.
BM_LONG="bm-long-slug-aaaaaaaaaaaaaaaaaaaaaaaa-one"
BM_SIBLING="bm-long-slug-aaaaaaaaaaaaaaaaaaaaaaaa-two"

# BM_CHECK: the body's cases, as bash -c's program after a bm_model function that prints builder_model
# of its argument. Its words are BM_DONE, then BM_LONG and BM_SIBLING.
# shellcheck disable=SC2016 # the program's own $1, $2 and names
BM_CHECK='done_line="$1" long="$2" sibling="$3"
one() { local got rc=0; got="$(bm_model "$2")" || rc=$?; echo "$1: ${got}"
  [[ ${rc} -eq 0 ]] || { echo "builder model body: $1 exited ${rc}" >&2; exit 1; }; }
one last bm-one
one other-after bm-one
one cut "${long}"
one cut-sibling "${sibling}"
one empty-last bm-empty
one upper BM-UPPER
one none bm-none
printf "%s\n" "${done_line}"'

# bm_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
bm_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}" )
}

# bm_log <file> — agents.tsv's lines (date, role, name, kind, model, effort, session): bm-one three
# times and then bm-other's, the long name uncut with a wrong model and then cut, and bm-empty's last
# line with no model.
bm_log() {
  local cut="${BM_LONG:0:32}"
  printf '%s\t%s\t%s\tclaude\t%s\thigh\tsid\n' \
    2026-12-14 code bm-one sonnet 2026-12-15 code bm-one haiku 2026-12-16 code bm-one opus \
    2026-12-17 critic bm-other fable "2026-12-14" code "${BM_LONG}" wrong 2026-12-15 code "${cut}" fable \
    2026-12-14 code bm-empty opus 2026-12-15 code bm-empty "" 2026-12-16 code bm-upper sonnet > "$1"
}

# The cases, through the tree's binary, or its bash builder_model on an older tree.
fx_builder_model_body() {
  local p="${ROOT}/proj" fn
  mkdir -p "${p}/.swarm" "${p}/docs"
  bm_log "${p}/.swarm/agents.tsv"
  FX_CALLS=(); FX_EXPECT="${BM_DONE}"
  if [[ -f "${TREE}/bin/ported/_builder-model" ]]; then
    FX_ENV=("BM_BIN=$(bm_bin)" "SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs"
      SWARMDEV_BOARD_REL=docs/ SWARMDEV_BOARD_IN_REPO=1 SWARMDEV_DIE_FILE= SWARMDEV_FIELDS_FILE=
      "SWARMDEV_AGENTS_LOG=${p}/.swarm/agents.tsv" SWARMDEV_AGENT_NAME_MAX=32)
    # shellcheck disable=SC2016 # the program expands BM_BIN
    FX_CMD=(bash -c 'bm_model() { "${BM_BIN}" _builder-model "$1"; }
'"${BM_CHECK}" _ "${BM_DONE}" "${BM_LONG}" "${BM_SIBLING}")
  else
    fn="$(sed -n -e '/^builder_model() {/,/^}/p' "${TREE}/bin/lib/lifecycle.sh"; sed -n '/^agent_name() {/,/^}/p' "${TREE}/bin/swarm.sh")"
    [[ -n "${fn}" ]] || { echo "builder model body: no builder_model() in ${TREE}/bin/lib/lifecycle.sh" >&2; return 1; }
    FX_ENV=()
    # shellcheck disable=SC2016 # the program expands its own bm_model argument
    FX_CMD=(bash -c "AGENT_NAME_MAX=32 AGENTS_LOG=${p}/.swarm/agents.tsv
${fn}"'
bm_model() { builder_model "$1"; }
'"${BM_CHECK}" _ "${BM_DONE}" "${BM_LONG}" "${BM_SIBLING}")
  fi
}
