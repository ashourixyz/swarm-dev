# shellcheck shell=bash
# diff_fixtures_role.sh — tests/diff_run.sh's fixtures for story_role (bin/lib/build.sh), the role a
# story is built as, and `swarm.sh _role`, its test hook. A tree with bin/ported/_role runs the binary's
# _role entry (internal/story's Role) for both; an older one runs bash's story_role, and its _role arm.
# fx_role runs `swarm.sh _role` on one story per arm of story_role, a story whose attempts: comes from its
# board state, a bad attempts: and a missing story, so both trees must print the same roles and dies.
# fx_role_body runs the binary's entry alone, for tests/nopy_list.txt: the tree's binary, straight, with
# the SWARMDEV_ frame set here and never through swarm.sh, whose own start runs awk. It makes no gh or
# herdr call, so FX_CALLS names none. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# ROLE_SLUGS: role_board's stories, and one it lacks (gone), in the order the fixtures ask for them.
ROLE_SLUGS="esc esc-docs lead docs chore risky easy-0 easy-4 logged-1 plain state bad gone"

# ROLE_WANT: what the binary's _role prints for each of ROLE_SLUGS but bad and gone, space-separated.
ROLE_WANT="escalate escalate lead docs chore code-risky code-sonnet code code code escalate"

# ROLE_BODY_LINE: what fx_role_body prints on both trees, and nopy_test.sh's FX_EXPECT.
ROLE_BODY_LINE="role_body: every arm"

# role_story <project> <slug> <front-matter line>... — write the story to the project's board.
role_story() {
  local p="$1" s="$2"
  shift 2
  { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${s}"; } > "${p}/docs/stories/${s}.md"
}

# role_board — a project at ROOT/proj with sonnet_share = 4 and escalate_after = 2, holding a story for
# each arm: escalate for code and for docs, a lead story past escalate_after (its own kind), docs,
# chore, code-risky, easy-0 (whose cksum mod 4 is 0) as code-sonnet with a trailing space and a CRLF
# after easy: true, easy-4 (not sampled), logged-1 (sampled, but agents.tsv has its line), a story
# with no kind, one whose attempts: its board state sets, and one with a bad attempts:. It sets FX_CWD.
role_board() {
  local p="${ROOT}/proj"
  mkdir -p "${p}/docs/stories" "${p}/.claude/swarm" "${p}/.swarm/board-state/stories"
  git -C "${p}" init -q
  printf '%s\n' "sonnet_share = 4" "escalate_after = 2" > "${p}/.claude/swarm/config"
  role_story "${p}" esc "kind: code" "attempts: 2"
  role_story "${p}" esc-docs "kind: docs" "attempts: 3"
  role_story "${p}" lead "kind: lead" "attempts: 5"
  role_story "${p}" docs "kind: docs" "attempts: 1"
  role_story "${p}" chore "kind: chore"
  role_story "${p}" risky "kind: code" "risk: high" "easy: true"
  role_story "${p}" easy-0 "kind: code" $'easy: true \r'
  role_story "${p}" easy-4 "kind: code" "easy: true"
  role_story "${p}" logged-1 "easy: true"
  role_story "${p}" plain "status: ready"
  role_story "${p}" state "kind: code"
  printf 'attempts: 2\n' > "${p}/.swarm/board-state/stories/state"
  role_story "${p}" bad "attempts: 2x"
  printf '2026-12-01\tcode\tlogged-1\tclaude\topus\thigh\n' > "${p}/.swarm/agents.tsv"
  FX_CWD="${p}"
}

fx_role() {
  role_board
  FX_CALLS=()
  # shellcheck disable=SC2016 # the inner bash expands $1, $2 and s
  FX_CMD=(bash -c 'for s in $2; do echo "== ${s}"; bash "$1" _role "${s}"; echo "exit=$?"; done' _ "${TREE}/bin/swarm.sh" "${ROLE_SLUGS}")
}

# The body: the binary's _role for each story, then a refusal with --reason, as story_role runs it.
# Both trees print ROLE_BODY_LINE and exit 0: a tree with bin/ported/_role only when the entry printed
# ROLE_WANT, refused bad and gone, and gave bad's reason on stdout with --reason.
fx_role_body() {
  local p
  role_board
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_CALLS=()
  FX_EXPECT="${ROLE_BODY_LINE}"
  if [[ ! -f "${TREE}/bin/ported/_role" ]]; then
    FX_CMD=(echo "${ROLE_BODY_LINE}")
    return 0
  fi
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs"
    "SWARMDEV_AGENTS_LOG=${p}/.swarm/agents.tsv" "SWARMDEV_AGENT_KINDS=code docs chore" "SWARMDEV_AGENT_NAME_MAX=32"
    "SWARMDEV_CFG_escalate_after=2" "SWARMDEV_CFG_sonnet_share=4")
  # shellcheck disable=SC2016 # the inner bash expands $1 to $5, s, got and why
  FX_CMD=(bash -c 'got=""
    for s in $2; do
      [[ "${s}" == bad || "${s}" == gone ]] && continue
      got+="${got:+ }$("$1" _role "${s}")" || exit 1
    done
    [[ "${got}" == "$3" ]] || exit 1
    ! "$1" _role bad 2> /dev/null && ! "$1" _role gone 2> /dev/null || exit 1
    why="$("$1" _role --reason bad 2> /dev/null)" && exit 1
    [[ "${why}" == "$5/docs/stories/bad.md: attempts must be a non-negative whole number, not '"'"'2x'"'"'" ]] || exit 1
    echo "$4"' _ "$(reader_plugin_bin)" "${ROLE_SLUGS}" "${ROLE_WANT}" "${ROLE_BODY_LINE}" "${p}")
}
