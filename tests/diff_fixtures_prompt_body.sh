# shellcheck shell=bash
# diff_fixtures_prompt_body.sh — tests/speed_run.sh's body fixture for the binary's entries behind wait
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
# prints PB_DONE, so a --base run against a tree from before the switch matches.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by
# a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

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
