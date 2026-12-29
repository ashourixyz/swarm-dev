# shellcheck shell=bash
# diff_fixtures_overlap.sh — tests/diff_run.sh's fixtures for `swarm.sh story`'s overlap check
# (bin/lib/build.sh's touches_overlap, which build_story runs before it makes anything): a story of
# another epic whose touches overlap the one started is open (in review, held, or ready with its builder
# open in herdr), or herdr cannot list its agents to tell. With --strict (before or after the slug) the
# start is refused, naming it, and nothing is made; without, it warns on stderr and goes on. A base and a
# head that port the check must print the same lines, exit the same way, write the same files and make
# the same herdr and gh calls. Each fixture runs in diff_fixtures_start_callers.sh's callers_project,
# story s of epic e touching a.sh, with diff_fixtures_start.sh's herdr and claude stubs, and a start
# that goes on runs through diff_fixtures_clash.sh's clash_cmd, whose herdr refuses the agent start, so
# no fixture holds a brief's text. Expected exits on the bash: 1 for each, the refusals at the check and
# the starts that go on at herdr's refused agent start. fx_story_strict_body runs the passing --strict
# start through the tree's binary, with the frame story_body takes, once bin/ported/story is there.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# overlap_project <status> <touches> [front line]... — callers_project's project with story s ready, and
# story o of epic e2 with <status>, touches [<touches>] and the [front line]s, committed and pushed.
overlap_project() {
  local status="$1" touches="$2"; shift 2
  callers_project ready code
  printf '%s\n' --- "status: ${status}" "kind: code" "epic: e2" "touches: [${touches}]" "$@" --- "" "# o" \
    > "${P}/docs/stories/o.md"
  callers_git -C "${P}" add -A
  callers_git -C "${P}" commit -qm "story o"
  callers_git -C "${P}" push -q origin main 2>/dev/null
}

# overlap_herdr_no_list — FX_HERDR becomes a herdr whose agent list fails, then the stub for the rest.
# shellcheck disable=SC2016 # the stub expands its own arguments
overlap_herdr_no_list() {
  { printf '#!/bin/sh\n'
    printf 'case "$1 $2" in "agent list") echo "herdr: cannot reach the server" >&2; exit 1 ;; esac\n'
    printf 'exec %q "$@"\n' "${ROOT}/herdr-stub"
  } > "${ROOT}/herdr-no-list"
  chmod +x "${ROOT}/herdr-no-list"
  FX_HERDR="${ROOT}/herdr-no-list"
}

# --strict s while o (epic e2), in review, touches a.sh: refused, naming o, with no call made.
fx_overlap_strict_review() {
  overlap_project review a.sh
  FX_CMD=(bash "${TREE}/bin/swarm.sh" story --strict s)
}

# --strict s while o, held until its parent merges (held_by:, its PR open), touches a.sh: refused.
fx_overlap_strict_held() {
  overlap_project blocked a.sh "held_by: [p]"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" story --strict s)
}

# --strict s while o, ready, touches a.sh and herdr cannot list its agents: whether o's builder is open
# is unknown, so it is refused, after the one agent list.
fx_overlap_strict_unknown() {
  overlap_project ready a.sh
  overlap_herdr_no_list
  FX_CMD=(bash "${TREE}/bin/swarm.sh" story --strict s)
  FX_CALLS=("herdr agent list")
}

# --strict s while o, in review, touches only b.sh: no overlap, so the start goes on to herdr.
fx_overlap_strict_pass() {
  overlap_project review b.sh
  clash_cmd story --strict s
  FX_CALLS=("herdr agent start s")
}

# s --strict, the flag after the slug, while o in review touches a.sh: refused as --strict s is.
fx_overlap_strict_after() {
  overlap_project review a.sh
  FX_CMD=(bash "${TREE}/bin/swarm.sh" story s --strict)
}

# Plain s while o, in review, touches a.sh: a warning naming o on stderr, and the start goes on.
fx_overlap_plain_warns() {
  overlap_project review a.sh
  clash_cmd story s
  FX_CALLS=("herdr agent start s")
}

# The body: fx_overlap_strict_pass's start. A tree with bin/ported/story runs its binary straight, with
# the frame an older binary.sh's binary_run hands it, never through swarm.sh, whose own start runs awk, so
# tests/nopy_list.txt can bar python3, awk, sed and perl for it. An older tree runs `swarm.sh story
# --strict s`, the bash, less the run's own events.tsv line. diff_fixtures_story.sh's story_body sets up both, and
# both trees' streams are compared. The brief goes after the run, as clash_cmd removes it.
# shellcheck disable=SC2016 # the inner bash expands its own arguments
fx_story_strict_body() {
  fx_overlap_strict_pass
  story_body --strict s
  FX_CMD=(bash -c 'b=$1; shift; "$@"; rc=$?; rm -f "${b}"/*.md; exit "${rc}"' _ "${P}/.swarm/briefs" "${FX_CMD[@]}")
}
