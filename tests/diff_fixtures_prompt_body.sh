# shellcheck shell=bash
# diff_fixtures_prompt_body.sh — tests/diff_run.sh's body fixture for the binary's entries behind wait
# --lead's prompt: lines (cmd/swarm/prompt_lines.go): _prompt-lines (prompt_lines) and _resend-busy
# (resend_busy). It is for tests/nopy_test.sh, which bars python3, awk, sed, perl and curl for it. It runs
# the tree's binary straight, with the frame the tree's swarm.sh hands _prompt-lines, never through
# swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check). SWARMDEV_HOME names a stub
# plugin root whose swarm.sh logs the resume's `tell` of pbs, starts no program, and fails every other call.
# It also answers the arms an older tree's binary asks: _lead-reads manual-slug (pbm builds ready story pbm;
# no other agent is a builder) and builder-model (opus), which this tree reads in process, off agents.tsv and
# the board, and _lead-starts sleep-exit (resumed, a new stop), which internal/leadstart's SleepExit does. The process list is a file handed in, as resend_pass's read, so
# no ps runs.
# Six agents, all in panes the project opened: pba blocked on a permission prompt, pbm in manual mode,
# pbs on a sleep stop (each read by resend_pass, in the reads folder), pbq on a prompt but with a tell to
# it running, pbr blocked with no read and pbt the same after it. The poll's read budget is spent
# (<seconds left> 0), so the entry makes its first read of its own, pbr's, and no other: herdr's one call.
# The fixture checks the entry's exit, its lines, the stuck record and pbm's manual mark, then that
# _resend-busy finds pbq's tell and nothing for pba, then prints PB_DONE, which its FX_EXPECT names. A
# tree with no marker for _prompt-lines (bin/ported/_prompt-lines) makes the same one herdr read and
# prints PB_DONE, so a --base run against a tree from before the switch matches;
# tests/diff_fixtures_prompt_lines.sh and diff_fixtures_prompt_stops.sh compare the real lines through
# wait --lead on both trees. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by
# a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# PB_DONE: the line the body prints once both entries did their work.
PB_DONE="prompt body: done"
# PB_ASKS: bin/lib/lifecycle.sh's NO_AGENT_ASKS.
PB_ASKS="tell story review-agent step-up _step-up restart agent"
# PB_PANES: the panes the project opened, as own_panes prints them.
PB_PANES="w:p1 w:p2 w:p3 w:p4 w:p5 w:p6"
# PB_WANT: the lines _prompt-lines must print.
PB_WANT="prompt: pba (prompt), exit: the user answers it in pane w:p1
prompt: pbm (manual), exit: herdr pane close w:p2 then swarm.sh restart pbm, or swarm.sh hold pbm <reason>
prompt: pbs (sleep), exit: none, wait --lead resumed it (swarm.sh tell pbs resume <file>)
prompt: pbr (prompt), exit: the user answers it in pane w:p5"

# PB_CHECK: the body's command, as bash -c's program: <binary> <project> <ps file> <agents file> <reads
# dir> <asks> <panes> <want> <done line>. It runs _prompt-lines and _resend-busy and prints <done line>
# when each did its work, once it has removed what _prompt-lines wrote (the stuck record, the manual marks,
# its pane reads, @<n>, and pbs' resume, once its tell has ended and said what it was told), so the files a run leaves are the ones a tree with no marker leaves; else it
# says what went wrong on stderr and exits 1. Bash's own tests and builtins only, sleep and rm, so it starts no
# program the fixture bars.
# shellcheck disable=SC2016 # the program's own names
PB_CHECK='bin="$1" p="$2" ps="$3" agents="$4" reads="$5" asks="$6" panes="$7" want="$8" done="$9"
fail() { printf "%s\n" "$@" >&2; exit 1; }
out="$("${bin}" _prompt-lines 1 "${panes}" "hld epic" conduct-backlog-x "${asks}" 60 10 0 "${reads}" "${ps}" < "${agents}")" && rc=0 || rc=$?
[[ ${rc} -eq 0 && "${out}" == "${want}" ]] || fail "_prompt-lines exited ${rc} and printed:" "${out}" "not:" "${want}"
names=""
while IFS=$'\''\t'\'' read -r n _; do names+="${n} "; done < "${p}/.swarm/lead/stuck"
[[ "${names}" == "pba pbm pbs pbr " ]] || fail "_prompt-lines recorded ${names}in .swarm/lead/stuck, not pba pbm pbs pbr"
[[ "$(< "${p}/.swarm/lead/manual/pbm")" == s-pbm ]] || fail "_prompt-lines marked pbm with session $(< "${p}/.swarm/lead/manual/pbm"), not s-pbm"
"${bin}" _resend-busy "${asks}" pbq "" < "${ps}" || fail "_resend-busy found no delivery to pbq"
"${bin}" _resend-busy "${asks}" pba "" < "${ps}" && rc=0 || rc=$?
[[ ${rc} -eq 1 ]] || fail "_resend-busy exited ${rc} for pba, not 1"
r="${p}/.swarm/lead/resume"
if [[ -d "${r}" ]]; then
  read -r pid _ < "${r}/pbs.pid" || fail "_prompt-lines recorded no resume of pbs"
  for ((i = 0; i < 300; i++)); do kill -0 "${pid}" 2>/dev/null || break; sleep 0.1; done
  [[ "$(< "${r}/pbs.out")" == "tell pbs resume ${r}/pbs.md" ]] || fail "the resume of pbs ran: $(< "${r}/pbs.out")"
fi
rm -rf "${p}/.swarm/lead/manual" "${p}/.swarm/lead/stuck" "${r}" "${reads}"/@*
printf "%s\n" "${done}"'

# pb_agent <name> <pane> <status> [<screen>] — an agent the project opened in <pane>, listed by herdr
# with <status>, its agents.tsv line naming session s-<name>, and with <screen> (printf text) resend_pass's
# read of its pane in the reads folder.
pb_agent() {
  printf '2026-12-01\tcode\t%s\tclaude\topus\thigh\ts-%s\n' "$1" "$1" >> "${P}/.swarm/agents.tsv"
  PB_LIST="${PB_LIST:+${PB_LIST},}{\"name\":\"$1\",\"pane_id\":\"$2\",\"agent_status\":\"$3\"}"
  # shellcheck disable=SC2059 # <screen> is printf text
  [[ -z "${4:-}" ]] || printf "$4" > "${P}/.swarm/lead/reads/$2"
}

# pb_project — the project the body reads, the stub plugin root, herdr's list, the ps file and the herdr
# stub, which answers pbr's read with a permission prompt (${ROOT}/pbr.txt) and fails every other call. The screens are
# diff_fixtures_prompt_lines.sh's and diff_fixtures_prompt_stops.sh's, sourced by the same glob.
pb_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.swarm/lead/reads" "${ROOT}/stub-home/bin" \
    "${ROOT}/claude-config/projects" "${ROOT}/proj-wt/pbm"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"; : > "${P}/.swarm/events.tsv"
  printf -- '---\nkind: code\nstatus: ready\n---\n\n# pbm\n' > "${P}/docs/stories/pbm.md"
  PB_LIST=""
  pb_agent pba w:p1 blocked "${PL_PROMPT}"
  pb_agent pbm w:p2 idle "${PST_MANUAL}"
  pb_agent pbs w:p3 idle "${PST_SLEEP}"
  pb_agent pbq w:p4 idle "${PL_PROMPT}"
  pb_agent pbr w:p5 blocked
  pb_agent pbt w:p6 blocked
  printf '{"result":{"agents":[%s]}}\n' "${PB_LIST}" > "${ROOT}/agents.json"
  printf '%s\n' "/bin/bash /plugin/bin/swarm.sh tell pbq nudge /tmp/n.md" "/bin/zsh -l" > "${ROOT}/ps.txt"
  # shellcheck disable=SC2016 # the stub's own $1, $2, $# and $*
  printf '%s\n' 'case "$1 $2" in' \
    '  "_lead-reads manual-slug") shift 2; for a in "$@"; do if [ "${a}" = pbm ]; then printf "manual-slug\tpbm\tpbm\t0\n"; else printf "manual-slug\t%s\t-\t1\n" "${a}"; fi; done; exit 0 ;;' \
    '  "_lead-reads builder-model") shift 2; for s in "$@"; do printf "builder-model\t%s\topus\n" "${s}"; done; exit 0 ;;' \
    '  "tell pbs") printf "%s\n" "$*"; exit 0 ;;' \
    '  "_lead-starts sleep-exit") printf "sleep-exit\t1\tnone, wait --lead resumed it (swarm.sh tell %s resume <file>)\n" "$3"; exit 0 ;;' \
    'esac' \
    'printf "stub swarm.sh: no answer for %s\n" "$*" >&2; exit 1' > "${ROOT}/stub-home/bin/swarm.sh"
  # shellcheck disable=SC2059 # PL_PROMPT is printf text
  printf "${PL_PROMPT}" > "${ROOT}/pbr.txt"
  # shellcheck disable=SC2016 # the stub's own $1, $2 and $3
  printf '#!/bin/sh\n[ "$1 $2 $3" = "agent read w:p5" ] || exit 1\nexec cat %q\n' "${ROOT}/pbr.txt" > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/herdr-stub"
}

# pb_frame <entry> — the frame the tree's swarm.sh hands the binary for <entry> in the project, as
# FX_ENV words: read in the build through a stand-in binary, as nab_body (diff_fixtures_noagent_body.sh)
# reads it, which writes its SWARMDEV_ names alone and exits; the file goes once read. SWARMDEV_BIN is
# left out, and SWARMDEV_HOME is the stub plugin root.
pb_frame() {
  local bin="$2" env_line
  # The stand-in writes the frame's own names alone, never the rest of the build's environment, which
  # holds the caller's: a token exported there must not land in a file.
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" = %q ] || exec %q "$@"\nenv | grep "^SWARMDEV_" > %q\n' "$1" "${bin}" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  env -u CLAUDE_PROJECTS_DIR -u SWARM_GH_CACHE CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
    SWARMDEV_BIN="${ROOT}/frame-dump" SWARM_PROJECT="${P}" bash "${TREE}/bin/swarm.sh" "$1" < /dev/null > /dev/null
  FX_ENV=("SWARMDEV_HOME=${ROOT}/stub-home")
  while IFS= read -r env_line; do
    case "${env_line}" in SWARMDEV_BIN=*|SWARMDEV_HOME=*) ;; SWARMDEV_*) FX_ENV+=("${env_line}") ;; esac
  done < "${ROOT}/frame.env"
  rm -f "${ROOT}/frame.env" "${ROOT}/frame-dump"
}

# _prompt-lines over six agents, then _resend-busy twice, on the tree's binary (ll_bin,
# tests/diff_fixtures_lead_lines.sh's); on a tree with no marker for _prompt-lines, the one herdr read
# and PB_DONE.
fx_prompt_lines_body() {
  local bin
  pb_project
  FX_HERDR="${ROOT}/herdr-stub"; FX_CALLS=("herdr agent read w:p5"); FX_EXPECT="${PB_DONE}"
  if [[ ! -f "${TREE}/bin/ported/_prompt-lines" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands $1
    FX_CMD=(bash -c 'herdr agent read w:p5 --source recent-unwrapped > /dev/null; printf "%s\n" "$1"' _ "${PB_DONE}")
    return 0
  fi
  bin="$(ll_bin)"
  pb_frame _prompt-lines "${bin}"
  FX_CWD="${P}"
  FX_CMD=(bash -c "${PB_CHECK}" _ "${bin}" "${P}" "${ROOT}/ps.txt" "${ROOT}/agents.json" "${P}/.swarm/lead/reads" \
    "${PB_ASKS}" "${PB_PANES}" "${PB_WANT}" "${PB_DONE}")
}
