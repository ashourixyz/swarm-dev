# shellcheck shell=bash
# diff_fixtures_lead_wait_body.sh — tests/diff_run.sh's body fixtures for wait's --lead form in the binary
# (cmd/swarm/lead_wait.go), for tests/nopy_list.txt, which bars python3, awk, sed, perl and curl for them.
# Each runs the tree's binary straight, `<bin> wait --lead 0`, with the frame the tree's swarm.sh hands the
# binary (diff_fixtures_prompt_body.sh's pb_frame), never through swarm.sh, whose own start runs awk
# (bin/swarm.sh's SWARM_SLEEP_SCALE check). Each builds on tests/diff_fixtures_lead_prs.sh's project
# (lp_project: origin o/r, the gh, herdr and ps stubs), and SWARMDEV_HOME names a stub plugin root whose
# swarm.sh answers each _lead-reads kind an older tree's poll asks for with the lines the real read gives on
# the fixture's board (this tree's poll makes those reads in process), logs each `_fix-main` and `review-agent` start (and `_lead-starts review-restart`, which
# starts review-agent) to ${ROOT}/stub.log and exits 0, starting no listed program. So the real detached
# children stay out of the check; tests/diff_fixtures_lead_wait.sh's fixtures cover them.
# Each runs one poll on work it must do, then LWB_CHECK checks the poll's exit and the lines it must leave
# (in its stdout, a file it writes, herdr's log or the stub's), with shell builtins, sleep, cp, rm and mv only,
# and prints LWB_DONE, which its FX_EXPECT names. So a run that stops before its work is red.
# A tree with no Go --lead form (no cmd/swarm/lead_wait.go, so its binary runs no poll for --lead) prints
# LWB_DONE alone, so a --base run against a tree from before the form matches, as does a run against the
# stage's tag. For that, the poll leaves nothing else to compare: it reaches the gh
# and herdr stubs straight from ${ROOT}/bin, ahead of diff_run.sh's shims, so no call is logged (FX_CALLS
# names none), and LWB_CHECK puts the project and the gh stub's files back as the build left them.
# tests/diff_fixtures_lead_wait.sh's fixtures compare the poll's lines, files and calls on both trees.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a
# fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# LWB_DONE: the line each body prints once the poll did its work.
LWB_DONE="lead wait body: done"

# LWB_HELD: the held: line fx_lead_wait_body's story gives.
LWB_HELD="held: lwb-h (a call the user must make)"

# LWB_CHECK: the body's command, as bash -c's program, run in the fixture root: <binary> <exit> <done line>
# [<file> <line>]... It runs `<binary> wait --lead 0` in proj, with bin (the gh and herdr stubs) first on
# PATH, and is red, saying why on stderr, unless the run exits <exit> and each <file> holds its <line> as a
# whole line within 10 s (a detached start logs after the poll ends), and the stub swarm.sh (stub.log) logged
# no call it had no answer for. A <file> of - is the run's stdout. Then it puts proj and fx (the gh stub's
# files) back from the copies it took first, removes the two logs and prints <done line>.
# shellcheck disable=SC2016 # the program's own names
LWB_CHECK='bin="$1" want="$2" done="$3"; shift 3
R="${PWD}"
fail() { printf "%s\n" "$@" >&2; exit 1; }
# has <text> <line> — <text> holds <line> as a whole line.
has() { local l; while IFS= read -r l; do [[ "${l}" != "$2" ]] || return 0; done <<< "$1"; return 1; }
# holds <file> <line> — <file> holds <line> as a whole line within 10 s.
holds() {
  local i
  for ((i = 0; i < 100; i++)); do
    [[ ! -f "$1" ]] || ! has "$(< "$1")" "$2" || return 0
    sleep 0.1
  done
  return 1
}
cp -R proj proj.was; cp -R fx fx.was
out="$(cd proj && PATH="${R}/bin:${PATH}" HERDR_BIN_PATH="${R}/bin/herdr" "${bin}" wait --lead 0)" && rc=0 || rc=$?
[[ ${rc} -eq ${want} ]] || fail "wait --lead 0 exited ${rc}, not ${want}, and printed:" "${out}"
while [[ $# -ge 2 ]]; do
  if [[ "$1" == - ]]; then has "${out}" "$2" || fail "wait --lead 0 printed no line \"$2\", but:" "${out}"
  else holds "$1" "$2" || fail "$1 holds no line \"$2\" within 10 s"; fi
  shift 2
done
if [[ -f stub.log ]]; then
  while IFS= read -r l; do [[ "${l}" != unanswered* ]] || fail "the stub swarm.sh had no answer: ${l#unanswered }"; done < stub.log
fi
rm -rf proj fx stub.log herdr.log
mv proj.was proj; mv fx.was fx
printf "%s\n" "${done}"'

# lwb_old — whether TREE has no Go --lead form (no cmd/swarm/lead_wait.go), and then the command: LWB_DONE
# alone. Each fixture asks it first, so it builds nothing on such a tree.
lwb_old() {
  FX_EXPECT="${LWB_DONE}"; FX_CALLS=()
  [[ ! -f "${TREE}/cmd/swarm/lead_wait.go" ]] || return 1
  FX_CMD=(printf '%s\n' "${LWB_DONE}")
}

# lwb_project [config line]... — lp_project's project, the stub plugin root (lwb_stub writes its swarm.sh)
# and the frame, with the command: LWB_CHECK over the tree's binary (ll_bin,
# tests/diff_fixtures_lead_lines.sh's), its <exit> and pairs set by lwb_want. It runs in the fixture root,
# and ${ROOT}/bin gains gh and herdr, links to the two stubs, for LWB_CHECK's PATH.
lwb_project() {
  local keep bin
  lp_project "$@"
  keep=("${FX_ENV[@]}")
  bin="$(ll_bin)"
  mkdir -p "${ROOT}/stub-home/bin"
  lwb_stub
  pb_frame _lead-queue "${bin}"
  : > "${P}/.swarm/events.tsv"
  FX_ENV+=("${keep[@]}")
  ln -s ../gh-stub "${ROOT}/bin/gh"; ln -s ../herdr-stub "${ROOT}/bin/herdr"
  FX_CWD="${ROOT}"; FX_CALLS=()
  LWB_BIN="${bin}"
}

# lwb_want <exit> [<file> <line>]... — the command: LWB_CHECK over the binary, wanting these.
lwb_want() { FX_CMD=(bash -c "${LWB_CHECK}" _ "${LWB_BIN}" "$1" "${LWB_DONE}" "${@:2}"); }

# lwb_stub [case arm]... — the stub plugin root's swarm.sh: these arms first, then a `_fix-main`,
# `review-agent` or `_lead-starts review-restart` call logged to ${ROOT}/stub.log (the last as the
# review-agent start it stands for, answering that it started), and any other call logged and failed. A
# review-agent start logs its try (SWARM_START_TRY) as the restart's line does, so the in-process restart's
# start and bash's _lead-starts one log the same line.
lwb_stub() {
  { printf '#!/bin/sh\nLOG=%q\n' "${ROOT}/stub.log"
    # shellcheck disable=SC2016 # the stub's own $1, $2, $3, $4, $5, $* and SWARM_START_TRY
    printf '%s\n' 'case "$1 $2" in' "$@" \
      '  "_lead-reads holds") exit 0 ;;' \
      '  "_lead-starts review-restart") printf "review-agent %s %s try %s\n" "$3" "$4" "$5" >> "${LOG}"; printf "review-restart\t0\n"; exit 0 ;;' \
      'esac' \
      'case "$1" in _fix-main) printf "%s\n" "$*" >> "${LOG}"; exit 0 ;; esac' \
      'case "$1" in review-agent) printf "%s try %s\n" "$*" "${SWARM_START_TRY:-}" >> "${LOG}"; exit 0 ;; esac' \
      'printf "unanswered %s\n" "$*" >> "${LOG}"' \
      'printf "stub swarm.sh: no answer for %s\n" "$*" >&2; exit 1'
  } > "${ROOT}/stub-home/bin/swarm.sh"
}

# A story held for the lead, first seen: the poll prints its held: line and saves it in .swarm/lead/seen.
fx_lead_wait_body() {
  if lwb_old; then return 0; fi
  lwb_project
  lq_held lwb-h "a call the user must make"
  lwb_want 0 - "${LWB_HELD}" proj/.swarm/lead/seen "${LWB_HELD}"
}

# lwb_herdr_log — herdr's stub as it is, behind one that first logs each call's argv to ${ROOT}/herdr.log.
lwb_herdr_log() {
  mv "${ROOT}/herdr-stub" "${ROOT}/herdr-answers"
  # shellcheck disable=SC2016 # the stub's own $*
  printf '#!/bin/sh\nprintf "%%s\\n" "$*" >> %q\nexec %q "$@"\n' "${ROOT}/herdr.log" "${ROOT}/herdr-answers" > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/herdr-stub"
}

# An idle builder with a new story delivery, its brief still a paste in its box and no turn since
# (tests/diff_fixtures_resend.sh's fx_resend_delivery): the poll's resend pass sends its pane Enter.
fx_lead_wait_resend_body() {
  if lwb_old; then return 0; fi
  lwb_project
  mkdir -p "${ROOT}/panes" "${ROOT}/claude-config/projects/proj"
  : > "${ROOT}/claude-config/projects/proj/${RESEND_SESSION}.jsonl"
  RESEND_LIST=""
  RESEND_AT="$(python3 -I -c 'import time; print(time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() - 120)))')"
  resend_agent lwb-r w:p1 idle "${RESEND_PASTE}"
  resend_event story lwb-r
  resend_stub
  lwb_herdr_log
  lwb_want 1 herdr.log "pane send-keys w:p1 Enter"
}

# A red base head (main's one check failed) that no main-red covers, and a review agent's start cut short with
# tries left (tests/diff_fixtures_lead_wait.sh's fx_lead_wait_fix_main and fx_lead_wait_review_restart): the
# poll starts `_fix-main` for the head, detached, and restarts review-lwb-s through `_lead-starts`.
fx_lead_wait_start_body() {
  if lwb_old; then return 0; fi
  lwb_project "merge = agent"
  lp_checks failure
  lp_review lwb-s "${LP_URL}"
  na_builder lwb-s; na_ev story lwb-s ok
  na_brief lwb-s "${LP_URL}"
  na_ev review-agent:try lwb-s "(try 1 of 3) started"
  na_ev review-agent lwb-s "review-agent: review-lwb-s did not start (try 1 of 3)"
  na_live lwb-s w:b1
  # shellcheck disable=SC2016 # the stub's own $@ and ${f}
  lwb_stub \
    '  "_next-reads rows") shift 4; for f in "$@"; do printf "item\t%s\n" "${f}"; done; exit 0 ;;' \
    '  "_lead-reads red-checks") while read -r _; do :; done; printf "red-checks\ttest (failure)\n"; exit 0 ;;' \
    '  "_lead-reads ci-data") while read -r _; do :; done; printf "ci-data\ttest (failure)\n"; exit 0 ;;'
  lwb_want 0 stub.log "_fix-main . main ${LP_MAIN}" stub.log "review-agent lwb-s ${LP_URL} try 2"
}
