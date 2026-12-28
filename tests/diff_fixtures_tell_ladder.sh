# shellcheck shell=bash
# diff_fixtures_tell_ladder.sh — tests/diff_run.sh's fixtures for a findings tell under escalate_ladder
# (tell_agent's step-up and top-rung gates, bin/lib/agents.sh, through ladder_step and top_rung_hold in
# bin/lib/lifecycle.sh), and tell's two body fixtures. A base and a head that port tell must print the
# same lines, exit the same way, write the same files and make the same herdr and gh calls. Each runs on
# tests/diff_fixtures_tell.sh's project and stubs (tell_project, tell_cmd); a ladder fixture's b1 is a
# ready code story of epic e whose builder runs on a ladder model, with its worktree beside the project
# and a gh that lists no PR on story/b1. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets.
# shellcheck disable=SC2034,SC2016 # diff_run.sh reads the FX_ settings; each command (a bash -c) expands its own names

# TLF_START: b1's build start, the ok story line every count here goes from.
TLF_START=2026-12-17T10:00:00Z

# tlf_project <model> <counted> — tell_project's project (b1 and sb idle) under escalate_ladder =
# sonnet,opus, with b1 a ready code story whose builder runs on <model>, and <counted> ok findings tells
# to b1 since its build started in events.tsv. P has one commit on main, pushed to its origin
# ROOT/origin.git, and b1's worktree ROOT/proj-wt/b1 on story/b1; ROOT/gh-stub lists no PR (pr list) and
# fails any other call. sb's log has a fixed mtime, which the gzip copy a close archives keeps.
tlf_project() {
  local model="$1" n="$2" i
  tell_project idle idle
  echo "escalate_ladder = sonnet,opus" > "${P}/.claude/swarm/config"
  touch -t 202612170000 "${ROOT}/claude-config/projects/proj/sb.jsonl"
  printf '%s\n' --- "status: ready" "kind: code" "epic: e" --- "" "# b1" > "${P}/docs/stories/b1.md"
  printf '2026-12-17\tcode\tb1\tclaude\t%s\thigh\tsb\n' "${model}" > "${P}/.swarm/agents.tsv"
  { printf '%s\tstory\tb1\tw:lead\tok\n' "${TLF_START}"
    for ((i = 1; i <= n; i++)); do printf '2026-12-17T10:0%s:00Z\ttell:findings\tb1\tw:r\tok\n' "${i}"; done
  } > "${P}/.swarm/events.tsv"
  printf '%s\n' '.swarm/' > "${P}/.gitignore"
  callers_git init -q --bare "${ROOT}/origin.git"
  callers_git -C "${P}" add -A
  callers_git -C "${P}" commit -qm init
  callers_git -C "${P}" branch -M main
  callers_git -C "${P}" remote add origin "${ROOT}/origin.git"
  callers_git -C "${P}" push -q origin main 2>/dev/null
  callers_git -C "${P}" worktree add -q -b story/b1 "${ROOT}/proj-wt/b1" main 2>/dev/null
  printf '#!/bin/sh\ncase "$1 $2" in "pr list") echo "[]" ;; *) exit 1 ;; esac\n' > "${ROOT}/gh-stub"
  chmod +x "${ROOT}/gh-stub"
  FX_GH="${ROOT}/gh-stub"
  FX_ENV+=(GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1)
}

# tlf_never_sent — a findings tell to b1 that herdr never sent, after the build started: not counted.
tlf_never_sent() { printf '2026-12-17T10:30:00Z\ttell:findings\tb1\tw:r\tdie: could not reach b1\n' >> "${P}/.swarm/events.tsv"; }

# The step lock held by a live pid (the command's own): the findings at step_up_findings - 1 told are
# not sent, as another step-up or a restart runs (ladder_step's STEP_UP_BUSY, 5).
fx_tell_ladder_busy() {
  tlf_project sonnet 2
  FX_CMD=(bash -c 'mkdir -p .swarm/locks/step-up-b1; echo $$ > .swarm/locks/step-up-b1/pid; rc=0; bash "$1" tell b1 findings "$2" || rc=$?
rm -rf .swarm/locks/step-up-b1; exit "${rc}"' _ "${TREE}/bin/swarm.sh" "${ROOT}/msg")
}

# The step-up starts, closes b1's builder, and fails starting the next rung (tell's herdr opens no
# pane): the findings are not sent, and tell says the step-up failed partway (STEP_UP_PARTWAY, 4). The close
# archives b1's session, compared by its content (archive_plain, tests/diff_fixtures_archive.sh).
fx_tell_ladder_partway() {
  tlf_project sonnet 2
  tell_cmd findings; archive_plain
  FX_CALLS+=("gh pr list")
}

# tlf_start_herdr — herdr as two stubs: tell's (ROOT/herdr-tell, state in H) for a prompt or read of b1's
# pane w:9, and diff_fixtures_start.sh's (ROOT/herdr-start, state in ROOT/hs) for every other call, with
# b1 in w:9 and conduct-e in w:7 listed idle, so a step-up closes w:9 and opens its rung in w:1.
tlf_start_herdr() {
  mv "${ROOT}/herdr-stub" "${ROOT}/herdr-tell"
  start_herdr_stub "${ROOT}/herdr-start" "${ROOT}/hs"
  mkdir -p "${ROOT}/hs"
  printf 'b1 w:9 idle\nconduct-e w:7 idle\n' > "${ROOT}/hs/agents"
  printf 'w:9 %s w\nw:7 %s w\n' "${ROOT}/proj-wt/b1" "${P}" > "${ROOT}/hs/panes"
  printf '#!/bin/sh\ncase "$1 $2 $3" in "agent prompt w:9"|"agent read w:9") exec %q "$@" ;; esac\nexec %q "$@"\n' \
    "${ROOT}/herdr-tell" "${ROOT}/herdr-start" > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/herdr-stub"
}

# One findings tell counted and one herdr never sent: the first tell is sent (the never-sent one is not
# counted, so it is round 2), and the next, at step_up_findings - 1 told, steps the build up to opus in
# w:1 (ladder_step's 0), with the findings in its handover brief, and is not sent. b1's archived session is
# compared as fx_tell_ladder_partway's is.
fx_tell_ladder_step_up() {
  tlf_project sonnet 1
  tlf_never_sent
  tlf_start_herdr
  FX_ENV+=(HERDR_WORKSPACE_ID=w)
  FX_CMD=(bash -c 'rc=0; bash "$1" tell b1 findings "$2" || rc=$?; echo "first exit=${rc}"
echo "[{\"sessionId\": \"sb\", \"status\": \"idle\"}]" > "$3/claude.json"
bash "$1" tell b1 findings "$2"' _ "${TREE}/bin/swarm.sh" "${ROOT}/msg" "${H}")
  archive_plain
  FX_CALLS+=("herdr agent prompt w:9" "gh pr list" "herdr agent start b1")
}

# b1's builder on opus, the ladder's top rung, with no findings told there yet: the first findings tell
# is round 1 there, under top_rung_rounds (2), and is sent; the next is round 2, and is not sent: b1 is
# held for the lead (held_for: top-rung, kind: lead) with the findings in its block, its builder kept.
fx_tell_ladder_top_hold() {
  tlf_project opus 0
  FX_CMD=(bash -c 'rc=0; bash "$1" tell b1 findings "$2" || rc=$?; echo "first exit=${rc}"
echo "[{\"sessionId\": \"sb\", \"status\": \"idle\"}]" > "$3/claude.json"
bash "$1" tell b1 findings "$2"' _ "${TREE}/bin/swarm.sh" "${ROOT}/msg" "${H}")
  FX_CALLS+=("herdr agent prompt w:9" "gh pr list")
}

# tlf_body [before] — a body fixture's command, after tell_project: on a tree with tell's marker
# (bin/ported/tell), the bash [before] from P, then the tree's binary (nxf_bin) run straight as
# `tell b1 nudge ROOT/msg`, with the frame that tree's swarm.sh hands it (read in the build through a
# stand-in binary that writes its environment for tell and passes every other call to the real one, as
# wpb_body reads wait-pr's) and swarm.sh's gh shim first on its PATH, its output and exit dropped. On a
# tree without the marker it runs nothing, so the two trees match, as fx_pane_clear_body does. The
# command is for tests/nopy_list.txt to bar the programs the port removes from. Against a tree from
# before the marker, a body adds the tell's herdr calls and the files it writes, which the switch's
# allow entry names, as scripts/allow/stage-3/red-scan-switch.md does for its bodies.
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

# A nudge to an idle builder, as fx_tell_nudge.
fx_tell_body() { tell_project idle idle; tlf_body; }
# A nudge to a busy builder whose queue's check is live (b1.later holds the command's own pid, looked
# just now), so the tell is queued and no check starts.
fx_tell_queue_body() {
  tell_project working busy
  tlf_body 'mkdir -p .swarm/tells; echo "$(date +%s) 1.1 $$" > .swarm/tells/b1.later'
}
