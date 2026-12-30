# shellcheck shell=bash
# diff_fixtures_stuck_rows.sh — tests/speed_run.sh's fixtures for prompt_lines' row program (bin/lib/
# lifecycle.sh): the agents a wait --lead poll may read for a prompt: line, each with its key, oldest
# read first. Each runs one `swarm.sh wait --lead 0` poll in a project whose pane state lists its
# agents, with a herdr stub that answers the agent list and each pane read, and a claude stub that
# answers nothing. So the panes the poll reads, in their order, the lines it prints and the record it
# leaves in .swarm/lead/stuck are compared between two trees: a base whose prompt_lines runs its inline
# Python, and a head that runs the binary's _stuck-rows entry. speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# STUCK_CLEAR: a box with nothing in it, which no stop reads as stuck.
STUCK_CLEAR='╭───╮\n│ Claude Code │\n╰───╯\n\n────\n❯ \n────\n'
# STUCK_WORK: the time of the own work in each agent's main session log, and STUCK_WORK_EPOCH that time
# as an epoch, the key's second part. Each log's subagents log has newer work, which the key leaves out.
STUCK_WORK=2026-12-01T10:00:00Z
STUCK_WORK_EPOCH=1796119200

# stuck_project — an empty project with herdr's pane state, agents.tsv, a claude-projects folder and an
# empty stuck record, the claude stub, and the command: one wait --lead poll from the lead's pane
# (w:lead), through stuck_poll_script's poll.sh. A fixture adds agents with stuck_agent and records
# with a record helper, then writes the herdr stub. The tree's binary is built here, where
# a git checkout builds it, so the poll's own passes do not spend their read deadline on the build.
stuck_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.swarm/state" "${P}/.swarm/lead" \
    "${ROOT}/claude-config/projects/proj" "${ROOT}/panes" "${ROOT}/bin"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"; : > "${P}/.swarm/lead/seen"; : > "${P}/.swarm/state/tab"; : > "${P}/.swarm/events.tsv"
  STUCK_LIST=""
  printf '#!/bin/sh\nexit 1\n' > "${ROOT}/bin/claude"; chmod +x "${ROOT}/bin/claude"
  # The backlog conductor's name holds a hash of the project's path, which differs between two runs:
  # poll.sh writes it as <backlog> in what the poll printed and wrote.
  STUCK_BACKLOG="conduct-backlog-proj-$(printf '%06x' $(( $(printf '%s' "$(cd "${P}" && pwd -P)" | cksum | cut -d' ' -f1) % 16777216 )))"
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  stuck_poll_script
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("CLAUDE_PROJECTS_DIR=${ROOT}/claude-config/projects" HERDR_ENV=1 HERDR_PANE_ID=w:lead "PATH=${ROOT}/bin:${PATH}")
  FX_CMD=(bash "${ROOT}/poll.sh" "${TREE}/bin/swarm.sh" "${STUCK_BACKLOG}")
  FX_CALLS=("herdr agent list")
}

# stuck_poll_script — write ${ROOT}/poll.sh <swarm.sh> <backlog name>: run `<swarm.sh> wait --lead 0`
# in the cwd and exit as it did, with its stdout, stderr and each file it left under .swarm/ passed
# through the same mask: the backlog name becomes <backlog>. It deletes .swarm/lead/events-at, whose
# events.tsv inode differs between two runs, and writes each epoch second of the poll's own time in
# .swarm/lead/stuck, a whole ten-digit field (a read time, or when a prompt was first found), as <epoch>.
stuck_poll_script() {
  cat > "${ROOT}/poll.sh" <<'POLL'
#!/usr/bin/env bash
mask() { B="$1" perl -pe 's/\Q$ENV{B}\E/<backlog>/g'; }
out="$(mktemp)"; err="$(mktemp)"; rc=0
bash "$1" wait --lead 0 > "${out}" 2> "${err}" || rc=$?
rm -f .swarm/lead/events-at
[[ ! -f .swarm/lead/stuck ]] || perl -pi -e 's/\t\d{10}(?=\t|$)/\t<epoch>/g' .swarm/lead/stuck
find .swarm -type f -exec env B="$2" perl -pi -e 's/\Q$ENV{B}\E/<backlog>/g' {} +
mask "$2" < "${out}"; mask "$2" < "${err}" >&2
rm -f "${out}" "${err}"
exit "${rc}"
POLL
}

# stuck_agent <name> <pane> <status> <box> [role] [own] — an agent in <pane>, as herdr lists it with
# <status>, whose pane read gives <box> (printf text), with agents.tsv role [role] (code). Its session
# log has own work at STUCK_WORK, and a subagents log newer. The pane is this project's unless [own]
# is no.
stuck_agent() {
  local s="sess-$1" log="${ROOT}/claude-config/projects/proj/sess-$1"
  [[ "${6:-yes}" == no ]] || printf '%s %s\n' "$2" "$1" >> "${P}/.swarm/state/tab"
  printf '2026-12-01\t%s\t%s\tclaude\topus\thigh\t%s\n' "${5:-code}" "$1" "${s}" >> "${P}/.swarm/agents.tsv"
  mkdir -p "${log}/subagents"
  printf '{"type":"assistant","timestamp":"%s","message":{"model":"claude-opus-5-5","content":[]}}\n' "${STUCK_WORK}" > "${log}.jsonl"
  printf '{"type":"assistant","timestamp":"%s","message":{"model":"claude-opus-5-5","content":[]}}\n' 2026-12-01T12:00:00Z > "${log}/subagents/a1.jsonl"
  # shellcheck disable=SC2059 # <box> is printf text
  printf "$4" > "${ROOT}/panes/${2#w:}.txt"
  STUCK_LIST="${STUCK_LIST:+${STUCK_LIST},}{\"name\":\"$1\",\"pane_id\":\"$2\",\"agent_status\":\"$3\"}"
}

# stuck_stub — the herdr stub: the agent list stuck_agent built, each pane's box for a read, and an
# empty result for anything else.
stuck_stub() {
  { printf '#!/bin/sh\nR=%q; LIST=%q\n' "${ROOT}/panes" "{\"result\":{\"agents\":[${STUCK_LIST}]}}"
    cat <<'STUB'
case "$1 $2" in
  "agent list") printf '%s\n' "${LIST}" ;;
  "agent read") cat "${R}/${3#w:}.txt" ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/herdr-stub"
}

# stuck_prompt — the box of an agent on a permission prompt.
stuck_prompt() { cat "${TREE}/tests/fixtures/panes/prompt.txt"; }

# A blocked agent on a permission prompt: its pane is read, its prompt: line printed and its stop recorded.
fx_stuck_rows_blocked() {
  stuck_project
  stuck_agent sra w:p1 blocked "$(stuck_prompt)"
  stuck_stub
  FX_CALLS+=("herdr agent read w:p1")
}
