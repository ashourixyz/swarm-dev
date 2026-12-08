# shellcheck shell=bash
# stall_age_helpers.sh — sourced by the tests that check which events.tsv lines the stall rule counts
# as a sign of life. They read it from outside: `swarm.sh wait --stall <builder>` on a busy builder in
# a stand-in project prints `stalled: working <minutes> min ...`, and those minutes count from the
# builder's newest sign of life. The wait is begun STALL_WAIT_AGO minutes ago, so with no sign since,
# it reports that many; a line the rule counts, logged later, brings the minutes down to its own age.
# It defines no check and runs nothing when sourced. It needs bash, git and the tests' claude stub.
STALL_HELPERS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# STALL_WAIT_AGO: how many minutes before now each stall_wait's wait began, its age with no sign since.
STALL_WAIT_AGO=120
# STALL_LINE_AGO: how many minutes before now stall_age_after logs the line it is given. Both are past
# stall_minutes (30 by default), so the builder stalls either way and the wait returns at once.
STALL_LINE_AGO=40

# iso_ago <minutes> — the UTC time that many minutes before now, as events.tsv writes it.
iso_ago() {
  local t=$(( $(date +%s) - $1 * 60 ))
  date -u -d "@${t}" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -r "${t}" +%Y-%m-%dT%H:%M:%SZ
}

# stall_project <dir> <slug>... — make <dir> a stand-in swarm project (or add to one events_project
# made) whose board has a ready story for each <slug>, each one's builder, named as the slug, busy in
# its own pane of this project: a pane record, an agents.tsv row with a session the claude stub says
# is busy, and a herdr stub under <dir>/bin that lists them working. The builders have no worktree,
# session log or PR, so the wait's start and events.tsv are their only signs of life.
stall_project() {
  local dir="$1" slug n=0 agents="" panes="" sessions=""
  shift
  mkdir -p "${dir}/.claude/swarm" "${dir}/docs/stories" "${dir}/.swarm/state" "${dir}/bin" "${dir}/claude-projects" || return 1
  : >> "${dir}/.claude/swarm/config"; touch "${dir}/docs/stories/README.md"
  [[ -d "${dir}/.git" ]] || git -C "${dir}" init -q || return 1
  for slug in "$@"; do
    n=$((n + 1))
    printf -- '---\nstatus: ready\nkind: code\n---\n\n# %s\n' "${slug}" > "${dir}/docs/stories/${slug}.md"
    printf 'w:%s %s\n' "${n}" "${slug}" > "${dir}/.swarm/state/${slug}"
    printf '2026-10-22\tcode\t%s\tclaude\topus\thigh\tsess-%s\n' "${slug}" "${slug}" >> "${dir}/.swarm/agents.tsv"
    agents+="${agents:+,}{\"name\":\"${slug}\",\"agent_status\":\"working\",\"pane_id\":\"w:${n}\"}"
    panes+="${panes:+,}{\"pane_id\":\"w:${n}\"}"
    sessions+="${sessions:+,}{\"sessionId\":\"sess-${slug}\",\"status\":\"busy\"}"
  done
  printf '[%s]\n' "${sessions}" > "${dir}/claude-agents.json"
  cp "${STALL_HELPERS_DIR}/claude_stub.sh" "${dir}/bin/claude"
  # herdr: the lists above; an agent wait that returns at once; a pane that reads as one line and
  # gives no process info, so no test run or tool shell is seen.
  cat > "${dir}/bin/herdr" <<STUB
#!/bin/sh
case "\$1 \$2" in
  "agent list") echo '{"result":{"agents":[${agents}]}}' ;; # vacuous-test: ok, the heredoc fills in ${agents}
  "pane list") echo '{"result":{"panes":[${panes}]}}' ;; # vacuous-test: ok, the heredoc fills in ${panes}
  "pane process-info") ;;
  "agent read") echo '⏺ Working.' ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  *) exit 1 ;;
esac
STUB
  printf '#!/bin/sh\nexit 1\n' > "${dir}/bin/gh"
  chmod +x "${dir}/bin/"*
}

# stall_wait <dir> <slug> — run `swarm.sh wait --stall <slug> 3000` in project <dir>, begun STALL_WAIT_AGO
# minutes ago, and print the minutes its stalled line reports. A wait that ends with no stalled line
# prints `no stall: ` and its first line, so a check that wants minutes fails on it.
stall_wait() {
  local out
  out="$(cd "$1" || exit 1; env -u HERDR_SOCKET_PATH -u SWARM_PROJECT HERDR_ENV=1 HERDR_PANE_ID=w:me \
    SWARM_STALL_POLL_MS=500 SWARM_WAIT_STARTED=$(( $(date +%s) - STALL_WAIT_AGO * 60 )) \
    CLAUDE_PROJECTS_DIR="$1/claude-projects" CLAUDE_STUB_AGENTS="$1/claude-agents.json" PATH="$1/bin:${PATH}" \
    bash "${STALL_HELPERS_DIR}/../bin/swarm.sh" wait --stall "$2" 3000 2>&1)" || true
  if [[ "${out}" =~ ^stalled:\ working\ ([0-9]+)\ min ]]; then echo "${BASH_REMATCH[1]}"; else echo "no stall: ${out%%$'\n'*}"; fi
}

# stall_age_after <dir> <line> — the minutes stall_wait reports for the builder an events.tsv <line>
# names (its third field), in a new project <dir> whose events.tsv holds only <line>, logged
# STALL_LINE_AGO minutes ago (its first field replaced). STALL_WAIT_AGO when the stall rule skips the
# line, STALL_LINE_AGO when it counts it as a sign of life.
stall_age_after() {
  local slug rest
  IFS=$'\t' read -r _ _ slug _ <<< "$2"; rest="${2#*$'\t'}"
  stall_project "$1" "${slug}" || { echo "no stall: could not set up $1"; return 0; }
  printf '%s\t%s\n' "$(iso_ago "${STALL_LINE_AGO}")" "${rest}" > "$1/.swarm/events.tsv"
  stall_wait "$1" "${slug}"
}
