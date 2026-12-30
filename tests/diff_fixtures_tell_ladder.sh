# shellcheck shell=bash
# diff_fixtures_tell_ladder.sh — tests/speed_run.sh's fixtures for a findings tell under escalate_ladder
# (tell_agent's step-up and top-rung gates, bin/lib/agents.sh, through ladder_step and top_rung_hold in
# bin/lib/lifecycle.sh), and tell's two body fixtures. A base and a head that port tell must print the
# same lines, exit the same way, write the same files and make the same herdr and gh calls. Each runs on
# tests/diff_fixtures_tell.sh's project and stubs; a ladder fixture's b1 is a
# ready code story of epic e whose builder runs on a ladder model, with its worktree beside the project
# and a gh that lists no PR on story/b1. speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets.
# shellcheck disable=SC2034,SC2016 # speed_run.sh reads the FX_ settings; each command (a bash -c) expands its own names

# TLF_START: b1's build start, the ok story line every count here goes from.
TLF_START=2026-12-17T10:00:00Z

# <model> <counted> — the tell project (b1 and sb idle) under escalate_ladder =
# sonnet,opus, with b1 a ready code story whose builder runs on <model>, and <counted> ok findings tells
# to b1 since its build started in events.tsv. P has one commit on main, pushed to its origin
# ROOT/origin.git, and b1's worktree ROOT/proj-wt/b1 on story/b1; ROOT/gh-stub lists no PR (pr list) and
# fails any other call. sb's log has a fixed mtime, which the gzip copy a close archives keeps.

# tlf_body [before] — a body fixture's command, after tell_project: on a tree with tell's marker
# (bin/ported/tell), the bash [before] from P, then the tree's binary (nxf_bin) run straight as
# `tell b1 nudge ROOT/msg`, with the frame that tree's swarm.sh hands it (read in the build through a
# stand-in binary that writes its environment for tell and passes every other call to the real one, as
# the wait-pr body reads) and swarm.sh's gh shim first on its PATH, its output and exit dropped. On a
# tree without the marker it runs nothing, so the two trees match. The
# command is for tests/nopy_list.txt to bar the programs the port removes from. Against a tree from
# before the marker, a body adds the tell's herdr calls and the files it writes.
tlf_body() {
  local runs="" bin="" line
  FX_CALLS=()
  if tree_runs "${TREE}" tell; then
    runs=yes
    bin="$(nxf_bin)"
    printf '#!/bin/sh\n[ "$1" = tell ] || exec %q "$@"\nenv > %q\n' "${bin}" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
    chmod +x "${ROOT}/frame-dump"
    # tell_project's prompt limit, as the run has it: an older tree's swarm.sh hands it over in the frame.
    (cd "${P}" && env -u CLAUDE_PROJECTS_DIR -u SWARM_GH_CACHE CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
      SWARM_PROMPT_TIMEOUT_MS=5000 SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${P}" bash "${TREE}/bin/swarm.sh" tell b1 nudge "${ROOT}/msg" > /dev/null)
    while IFS= read -r line; do
      case "${line}" in SWARMDEV_BIN=*) ;; SWARMDEV_*|SWARM_GH_LOG=*|SWARM_GH_VIA=*) FX_ENV+=("${line}") ;; esac
    done < "${ROOT}/frame.env"
  fi
  FX_CMD=(bash -c '[ -n "$1" ] || exit 0; '"${1:-:}"'
PATH="$2/bin/gh-shim:${PATH}"; shift 2; (exec -a swarm.sh "$@") > /dev/null 2>&1; exit 0' _ "${runs}" "${TREE}" "${bin}" tell b1 nudge "${ROOT}/msg")
}

# A nudge to an idle builder.
fx_tell_body() { tell_project idle idle; tlf_body; }
