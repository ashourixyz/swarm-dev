# shellcheck shell=bash
# diff_fixtures_deliver.sh — tests/diff_run.sh's body fixture for deliver_prompt (bin/lib/agents.sh),
# which the binary's _deliver-prompt entry (cmd/swarm/deliver_prompt.go, internal/prompt's Deliver)
# runs. It sends one brief four times, each to its own pane, and prints each run's exit status and
# output, its stderr merged in:
#   w:1  deliver-x (codex)   herdr refuses it as agent_blocked: nothing sent, HerdrBlockedUnsent's words
#   w:2  deliver-c (claude)  herdr sends it, then its reply to the second try cannot be read; the session
#                            reads idle throughout, so the brief goes again, and it was not taken up
#   w:3  deliver-x (codex)   herdr sends it and reads it idle with no turn since: a warning, sent once
#   w:4  deliver-t (claude)  herdr sends it, and Claude Code lists the session busy once it has: taken
# herdr reads every agent idle with no completion_seq. A tree with bin/ported/_deliver-prompt runs its
# binary straight, with the frame set here, never through swarm.sh, whose own start runs awk, so
# tests/nopy_list.txt can bar python3, awk, sed and perl for it; the claude stub runs none of them
# either. An older tree runs its own bash deliver_prompt, sourced from bin/lib/agents.sh and
# bin/lib/binary.sh, with the stand-ins tests/agent_liveness_test.sh gives it and bin/swarm.sh's json
# line, which a tree whose agent_info read herdr in Python (v0.47.2, the stage's from tag) calls. Once the entry is on
# main every base has the marker, so that side runs only on the PR that ported it. diff_run.sh
# sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a
# fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# DELIVER_DONE: the line the body prints once every send has run.
DELIVER_DONE="deliver body: done"

# DELIVER_C and DELIVER_T: the Claude sessions agents.tsv records for deliver-c and deliver-t.
DELIVER_C=cccccccc-1111-2222-3333-444444444444
DELIVER_T=dddddddd-1111-2222-3333-444444444444

# DELIVER_LOOP: the body's program, after the tree's send function (send <name> <pane>). Builtins only
# between the sends.
# shellcheck disable=SC2016 # the program expands its own names
DELIVER_LOOP='for c in "deliver-x w:1" "deliver-c w:2" "deliver-x w:3" "deliver-t w:4"; do
  out="$(send ${c} 2>&1)" && rc=0 || rc=$?
  printf "%s exit=%s\n%s\n" "${c}" "${rc}" "${out}"
done
printf "%s\n" "${DELIVER_DONE}"'

fx_deliver_body() {
  local p h bin
  P="${ROOT}/proj" h="${ROOT}/h"
  diff_empty_project
  mkdir -p "${h}" "${ROOT}/bin" "${ROOT}/claude-config/projects/proj"
  p="$(cd "${P}" && pwd -P)"
  printf '2026-12-16\tcode\tdeliver-%s\t%s\topus\thigh\t%s\n' x codex - c claude "${DELIVER_C}" t claude "${DELIVER_T}" > "${p}/.swarm/agents.tsv"
  : > "${ROOT}/claude-config/projects/proj/${DELIVER_C}.jsonl"
  : > "${ROOT}/claude-config/projects/proj/${DELIVER_T}.jsonl"
  printf '\nRerun the flaky test\n\nThe second run failed.\n' > "${ROOT}/brief.md"
  { printf '#!/bin/sh\nH=%q\n' "${h}"
    cat <<'STUB'
case "$1 $2" in
  "agent get") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent prompt") n=$(($(cat "$H/n-$3" 2>/dev/null || echo 0) + 1)); echo "$n" > "$H/n-$3"; : > "$H/prompted-$3"
    case "$3:$n" in
      w:1:*) echo '{"error":{"code":"agent_blocked"}}' >&2 ;;
      w:2:1|w:3:*|w:4:*) echo '{"error":{"code":"timeout"}}' >&2 ;;
      *) echo 'herdr: connection refused' >&2 ;;
    esac
    exit 1 ;;
  *) exit 1 ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  # Builtins and printf only, so the nopy stubs never reach it.
  { printf '#!/bin/sh\nH=%q; C=%q; T=%q\n' "${h}" "${DELIVER_C}" "${DELIVER_T}"
    cat <<'STUB'
t=idle; [ ! -e "$H/prompted-w:4" ] || t=busy
printf '[{"sessionId":"%s","status":"idle"},{"sessionId":"%s","status":"%s"}]\n' "$C" "$T" "$t"
STUB
  } > "${ROOT}/bin/claude"
  chmod +x "${ROOT}/herdr-stub" "${ROOT}/bin/claude"
  FX_HERDR="${ROOT}/herdr-stub"; FX_EXPECT="${DELIVER_DONE}"
  FX_CALLS=("herdr agent prompt w:1" "herdr agent get w:2" "herdr agent prompt w:4")
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" SWARM_PROMPT_TIMEOUT_MS=5000 SWARM_SLEEP_SCALE=0.01 "DELIVER_DONE=${DELIVER_DONE}")
  bin="$(moved_bin)"
  if [[ -f "${TREE}/bin/ported/_deliver-prompt" ]]; then
    FX_ENV+=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_AGENTS_LOG=${p}/.swarm/agents.tsv"
      "SWARMDEV_CLAUDE_PROJECTS=${ROOT}/claude-config/projects" SWARMDEV_PROMPT_TIMEOUT_MS=5000)
    # shellcheck disable=SC2016 # the program expands its own names
    FX_CMD=(bash -c 'b="$1" f="$2"; send() { "${b}" _deliver-prompt "$1" "${f}" "$2" "" "" 1 0 3; }
'"${DELIVER_LOOP}" _ "${bin}" "${ROOT}/brief.md")
    return 0
  fi
  sed -n '/^json() {/p' "${TREE}/bin/swarm.sh" > "${ROOT}/json.sh"
  # shellcheck disable=SC2016 # the program expands its own names
  FX_CMD=(bash -c 'PROJECT_DIR="$2" BOARD="$2/docs" SWARM_HOME="$1"; f="$3"
source "$1/bin/lib/agents.sh"; source "$1/bin/lib/binary.sh"; source "$4"
die() { echo "swarm: $*" >&2; exit 1; }; DIE_FILE=""; DIE_LEVEL=-1; CONFIG_KEYS=""; board_rel() { :; }; BOARD_IN_REPO=0
send() { ( deliver_prompt "$1" "${f}" "$2" ); }
'"${DELIVER_LOOP}" _ "${TREE}" "${p}" "${ROOT}/brief.md" "${ROOT}/json.sh")
}
