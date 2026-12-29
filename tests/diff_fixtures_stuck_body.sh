# shellcheck shell=bash
# diff_fixtures_stuck_body.sh — tests/diff_run.sh's body fixture for the binary's entry behind wait
# --lead's stuck: lines (cmd/swarm/lead_stuck.go): _stuck-lines. It is for tests/nopy_test.sh, which bars
# python3, awk, sed, perl and curl for it. It runs the tree's binary straight, with the frame the tree's
# swarm.sh hands that entry, never through swarm.sh, whose own start runs awk (bin/swarm.sh's
# SWARM_SLEEP_SCALE check). Its stdin is a herdr agent list, with --agents-ok. SWARMDEV_HOME names a stub
# plugin root whose swarm.sh starts no program and fails every call, but for the _lead-reads reads an older
# tree's binary asks: review-pass (a pass for sb-p alone), claude-agents (every builder's session idle) and
# process-info (shell 4242 under sb-t's pane, none under any other). This tree's makes them in process: sb-p's
# review file, and claude and herdr stubs on PATH that answer the same. ps on PATH prints a make test under
# shell 4242. The fixture runs
# the entry over six open story PRs, checks its exit, that its output is the three stuck: lines it must
# print and that .swarm/lead/pr-heads is as it must leave it, then prints SB_DONE, which its FX_EXPECT
# names. A tree with no marker for the entry (bin/ported/_stuck-lines) prints SB_DONE alone, so a --base
# run against a tree from before the switch matches; tests/diff_fixtures_lead_stuck.sh compares the real
# lines through wait --lead on both trees. The herdr stub is the fixture's own, so no call is logged.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a
# fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# SB_DONE: the line the body prints once the entry did its work.
SB_DONE="stuck lines body: done"
# SB_SLUGS: the six stories, each with its open PR, in LEAD_PRS' order. SB_SEEN: when a poll first saw
# each head, and sb-c's conflict, long before any tell (epoch seconds). SB_TELL: when each findings tell
# was made, long past SWARM_STUCK_MINUTES' default.
SB_SLUGS="sb-b sb-c sb-f sb-p sb-t sb-u"
SB_SEEN=1790000000
SB_TELL=2026-12-01T00:00:00Z

# SB_CHECK: the body's command, as bash -c's program: run <binary> _stuck-lines [arg...] and print
# <done line> when it exits 0, prints <want> and leaves <heads file> holding <heads>, else say what it
# did on stderr and exit 1. Its words: <binary> <want> <heads> <heads file> <done line> [arg...]. stdin
# goes to the entry, which finds claude, herdr and ps in SB_BIN, ahead of diff_run.sh's herdr shim.
# shellcheck disable=SC2016 # the program's own $1 to $5 and names
SB_CHECK='bin="$1" want="$2" heads="$3" file="$4" done="$5"; shift 5
out="$(PATH="${SB_BIN}:${PATH}" HERDR_BIN_PATH="${SB_BIN}/herdr" "${bin}" _stuck-lines "$@")" && rc=0 || rc=$?
got=""; [[ ! -f "${file}" ]] || got="$(< "${file}")"
if [[ ${rc} -ne 0 || "${out}" != "${want}" || "${got}" != "${heads}" ]]; then
  printf "_stuck-lines exited %s and printed:\n%s\nnot:\n%s\nand left pr-heads:\n%s\nnot:\n%s\n" "${rc}" "${out}" "${want}" "${got}" "${heads}" >&2
  exit 1
fi
printf "%s\n" "${done}"'

# sb_bin — the tree's binary, as its swarm.sh finds it under diff_run.sh, which passes make test's
# SWARMDEV_BIN on only for a tree with no .git: that one, else the one binary_path builds from the tree.
# Run in the fixture's build, which keeps the real programs.
sb_bin() {
  local drop=()
  [[ ! -e "${TREE}/.git" ]] || drop=(-u SWARMDEV_BIN)
  # shellcheck disable=SC2016 # the inner bash expands $1
  env ${drop[@]+"${drop[@]}"} bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")"
}

# sb_url <n> — PR <n> of o/r. sb_head <n> — its head, forty of digit <n>.
sb_url() { echo "https://github.com/o/r/pull/$1"; }
sb_head() { printf "%040d" 0 | tr 0 "$1"; }

# sb_line <slug> <n> <findings|conflict> — <slug>'s stuck: line for PR <n>.
sb_line() { echo "stuck: $1 $(sb_url "$2") ($3 pending 60 min), exit: swarm.sh tell $1 resume <file>"; }

# sb_project — the project the body reads. Each story of SB_SLUGS is ready, its builder in pane w:<letter>
# of herdr's list, idle, its PR n (1 to 6) open on head n, first seen at SB_SEEN. sb-c's PR is CONFLICTING
# since SB_SEEN, and agents.tsv records no session for it, so herdr's idle answers for it. sb-u's PR reads
# UNKNOWN, and the seen file holds its stuck: line. Every other PR is MERGEABLE with a findings tell at
# SB_TELL: sb-f's builder is stuck; sb-p's review passed on its head; sb-t runs a make
# test under its pane's shell; sb-b's session launched a background task now. Then the stub plugin root
# and the claude, herdr and ps stubs.
sb_project() {
  local s n=0 l mg agents="" sessions=""
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.swarm/lead" "${P}/.swarm/state" \
    "${P}/.swarm/reviews" "${ROOT}/bin" "${ROOT}/stub-home/bin" "${ROOT}/claude-config/projects/p"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"; : > "${P}/.swarm/events.tsv"; : > "${P}/.swarm/agents.tsv"
  echo "= . o/r" > "${P}/.swarm/lead/prs"
  : > "${P}/.swarm/lead/pr-heads"
  for s in ${SB_SLUGS}; do
    n=$((n + 1)); l="${s#sb-}"; mg=MERGEABLE
    printf -- '---\nkind: code\nstatus: ready\n---\n\n# %s\n' "${s}" > "${P}/docs/stories/${s}.md"
    echo "w:${l} ${s}" > "${P}/.swarm/state/${s}"
    agents+="${agents:+,}{\"name\":\"${s}\",\"agent_status\":\"idle\",\"pane_id\":\"w:${l}\"}"
    case "${s}" in
      sb-c) mg=CONFLICTING ;;
      sb-u) mg=UNKNOWN ;;
      *) printf '%s\ttell:findings\t%s\tw:r\tok\n' "${SB_TELL}" "${s}" >> "${P}/.swarm/events.tsv" ;;
    esac
    if [[ "${s}" != sb-c ]]; then
      printf '2026-11-01\tcode\t%s\tclaude\tsonnet\thigh\ts-%s\n' "${s}" "${s}" >> "${P}/.swarm/agents.tsv"
      sessions+="${sessions:+,}{\"sessionId\":\"s-${s}\",\"status\":\"idle\"}"
    fi
    printf '+ o/r %s %s %s %s green 1790000000\n' "${s}" "$(sb_url "${n}")" "$(sb_head "${n}")" "${mg}" >> "${P}/.swarm/lead/prs"
    if [[ "${s}" == sb-c ]]; then echo "${s} $(sb_head "${n}") ${SB_SEEN} ${SB_SEEN}"; else echo "${s} $(sb_head "${n}") ${SB_SEEN} -"; fi \
      >> "${P}/.swarm/lead/pr-heads"
  done
  { echo "held: z (a question)"; sb_line sb-u 6 findings; } > "${P}/.swarm/lead/seen"
  printf '{"result":{"agents":[%s]}}\n' "${agents}" > "${ROOT}/stdin"
  printf '{"type":"user","timestamp":"%s","message":{"content":[{"type":"tool_result","content":"started"}]},"toolUseResult":{"backgroundTaskId":"bx-1"}}\n' \
    "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "${ROOT}/claude-config/projects/p/s-sb-b.jsonl"
  {
    printf "C='claude-agents\t[%s]'\n" "${sessions}"
    # shellcheck disable=SC2016 # the stub's own $1, $2, $# and $*
    printf '%s\n' 'case "$1 $2" in' \
      '  "_lead-reads review-pass") shift 2; while [ $# -ge 2 ]; do r=1; [ "$1" != sb-p ] || r=0; printf "review-pass\t%s\t%s\t%s\n" "$1" "$2" "${r}"; shift 2; done; exit 0 ;;' \
      '  "_lead-reads claude-agents") printf "%s\n" "${C}"; exit 0 ;;' \
      '  "_lead-reads process-info") if [ "$3" = w:t ]; then printf "process-info\t%s\n" "{\"result\":{\"process_info\":{\"pane_id\":\"w:t\",\"shell_pid\":4242}}}"; else printf "process-info\t{\"result\":{}}\n"; fi; exit 0 ;;' \
      'esac' \
      'printf "stub swarm.sh: no answer for %s\n" "$*" >&2; exit 1'
  } > "${ROOT}/stub-home/bin/swarm.sh"
  printf 'head: %s\n\n## Findings\n\nnone\n' "$(sb_head 4)" > "${P}/.swarm/reviews/sb-p.md"
  printf '#!/bin/sh\n[ "$*" = "agents --json" ] || exit 1\necho %q\n' "[${sessions}]" > "${ROOT}/bin/claude"
  # shellcheck disable=SC2016 # the stub's own $*
  printf '%s\n' '#!/bin/sh' 'case "$*" in' \
    '  "pane process-info --pane w:t") echo "{\"result\":{\"process_info\":{\"pane_id\":\"w:t\",\"shell_pid\":4242}}}" ;;' \
    '  "pane process-info --pane w:"*) echo "{\"result\":{}}" ;;' \
    '  *) exit 1 ;;' 'esac' > "${ROOT}/bin/herdr"
  printf '#!/bin/sh\nprintf "%%s\\n" "    1     0 10-00:00:00 /sbin/launchd" " 4242     1    02:00:00 -zsh" " 6000  4242    01:59:00 claude" " 6100  6000    00:30:00 make test JOBS=4"\n' \
    > "${ROOT}/bin/ps"
  chmod +x "${ROOT}/bin/ps" "${ROOT}/bin/claude" "${ROOT}/bin/herdr"
}

# _stuck-lines over sb_project's six PRs: sb-c's conflict line and sb-f's findings line, then sb-u's line
# from the seen file. pr-heads keeps each head's first sighting and sb-c's conflict time, in LEAD_PRS' order.
# Its frame is the one the tree's swarm.sh hands the binary for _stuck-lines in the project, read in the
# build through a stand-in binary: it passes every other call (such as _settings-load) to the real one,
# and for _stuck-lines writes its SWARMDEV_ names alone and exits; the file goes once read. So the run
# gets every setting and log path swarm.sh would give it, and no other name of the build's. SWARMDEV_BIN
# is left out, and SWARMDEV_HOME is the stub plugin root. That swarm.sh runs in the build with
# diff_run.sh's CLAUDE_CONFIG_DIR, ${ROOT}/claude-config, and none of the caller's names that move a frame
# path (CLAUDE_PROJECTS_DIR, SWARM_GH_CACHE), so the frame names the fixture's own Claude projects folder
# and gh cache, never the caller's session logs.
fx_stuck_lines_body() {
  local bin line want heads="" s n=0
  FX_CALLS=(); FX_EXPECT="${SB_DONE}"
  if ! tree_runs "${TREE}" _stuck-lines; then
    # shellcheck disable=SC2016 # the inner bash expands $1
    FX_CMD=(bash -c 'printf "%s\n" "$1"' _ "${SB_DONE}")
    return 0
  fi
  sb_project
  want="$(sb_line sb-c 2 conflict; sb_line sb-f 3 findings; sb_line sb-u 6 findings)"
  for s in ${SB_SLUGS}; do
    n=$((n + 1))
    if [[ "${s}" == sb-c ]]; then line="${SB_SEEN}"; else line=-; fi
    heads+="${heads:+$'\n'}${s} $(sb_head "${n}") ${SB_SEEN} ${line}"
  done
  bin="$(sb_bin)"
  # The stand-in writes the frame's own names alone, never the rest of the build's environment, which
  # holds the caller's: a token exported there must not land in a file.
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" = _stuck-lines ] || exec %q "$@"\nenv | grep "^SWARMDEV_" > %q\n' "${bin}" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  env -u CLAUDE_PROJECTS_DIR -u SWARM_GH_CACHE CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
    SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${P}" bash "${TREE}/bin/swarm.sh" _stuck-lines < /dev/null > /dev/null
  FX_ENV=("SWARMDEV_HOME=${ROOT}/stub-home" "SB_BIN=${ROOT}/bin")
  while IFS= read -r line; do
    case "${line}" in SWARMDEV_BIN=*|SWARMDEV_HOME=*) ;; SWARMDEV_*) FX_ENV+=("${line}") ;; esac
  done < "${ROOT}/frame.env"
  rm -f "${ROOT}/frame.env" "${ROOT}/frame-dump"
  FX_CWD="${P}"; FX_STDIN="${ROOT}/stdin"
  FX_CMD=(bash -c "${SB_CHECK}" _ "${bin}" "${want}" "${heads}" "${P}/.swarm/lead/pr-heads" "${SB_DONE}" --agents-ok)
}
