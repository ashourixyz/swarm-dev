#!/usr/bin/env bash
# gh_calls_test.sh — bin/gh-shim/gh in front of a stub gh: the stub's exit code, stdout and stdin pass
# through unchanged; each call logs one line with its agent, via, subcommand (an API path's numbers as
# :id, flags anywhere before the subcommand skipped), budget and many marker, and no argument past the
# subcommand (a token-like one checked); an unwritable log still runs the call; a killed shim ends gh.
# The signal contract: a gh that dies of TERM or KILL gives 143 or 137; an INT reaches gh as TERM and
# gives 130; a HUP or INT ignored at start is never sent on; gh always sees INT and QUIT ignored; and
# the shim exits with gh, though a child of gh still holds its stdout.
# Then `swarm.sh flow`'s gh_calls section over a fixture log: gh runs per hour by role (agents.tsv's)
# and by subcommand, each hour's budget under its all row, with many and the share of 5000; what it
# says with no log or none in the window; and where swarm.sh's own calls are logged.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
export TZ=UTC
# The shim's own variables, as a swarm.sh or an agent running this test would have them set.
unset SWARM_GH_VIA SWARM_GH_CALLER SWARM_GH_LOG SWARM_AGENT

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${dir}" ] || { echo "mktemp -d failed" >&2; exit 1; }
trap 'stop_test_group; rm -rf "${dir}"' EXIT
export CLAUDE_CONFIG_DIR="${dir}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0
check() { # <name> <output> <exact expected output>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}

# The stub: with STUB_STARTED, makes that file once its TERM trap is set; with STUB_SLEEP, sleeps that
# long then touches STUB_MARK; with STUB_TRAP, waits on a sleep and exits 7 on TERM; prints its
# arguments and stdin, exits with STUB_RC.
mkdir -p "${dir}/stub"
# shellcheck disable=SC2016 # the stub expands them
printf '#!/bin/sh\n[ -z "${STUB_TRAP:-}" ] || trap "exit 7" TERM\n[ -z "${STUB_STARTED:-}" ] || : > "${STUB_STARTED}"\n[ -z "${STUB_SLEEP:-}" ] || { sleep "${STUB_SLEEP}"; touch "${STUB_MARK}"; }\n[ -z "${STUB_TRAP:-}" ] || { sleep 5 & wait $!; }\necho "args: $*"\ncat\nexit "${STUB_RC:-0}"\n' > "${dir}/stub/gh"; chmod +x "${dir}/stub/gh"
# started <file> — wait up to 10 s for the stub to make <file>, so a signal sent next finds the shim
# past its start, which a fixed sleep cannot promise on a loaded machine.
started() { local n=0; until [[ -e "$1" ]] || (( n++ > 100 )); do sleep 0.1; done; }
LOG="${dir}/gh-calls.tsv"
shim() { PATH="${REPO}/bin/gh-shim:${dir}/stub:${PATH}" SWARM_GH_LOG="${LOG}" SWARM_GH_CALLER=b1 "$@"; }

rc=0; out="$(echo hello | STUB_RC=3 shim gh pr view 12 --json state)" || rc=$?
check "stdout and stdin pass through" "${out}" "$(printf 'args: pr view 12 --json state\nhello')"
check "the exit code passes through" "${rc}" 3
# The real gh runs with none of the agent variables a session sets (rent: if the shim stops unsetting
# them, a gh that prints hints for an agent writes them beside every answer). A second stub prints
# each variable's value, or "unset".
mkdir -p "${dir}/envstub"
# shellcheck disable=SC2016 # the stub expands them
printf '#!/bin/sh\necho "CLAUDECODE=${CLAUDECODE-unset} CLAUDE_CODE_ENTRYPOINT=${CLAUDE_CODE_ENTRYPOINT-unset} AI_AGENT=${AI_AGENT-unset}"\n' > "${dir}/envstub/gh"; chmod +x "${dir}/envstub/gh"
out="$(PATH="${REPO}/bin/gh-shim:${dir}/envstub:${PATH}" CLAUDECODE=1 CLAUDE_CODE_ENTRYPOINT=cli AI_AGENT=claude gh api user < /dev/null)"
check "the real gh runs with CLAUDECODE, CLAUDE_CODE_ENTRYPOINT and AI_AGENT unset" "${out}" "CLAUDECODE=unset CLAUDE_CODE_ENTRYPOINT=unset AI_AGENT=unset"
# A token-like argument, put together here so the secret scanners never see one in the file.
TOKEN="ghp_$(printf 'SECRET%s' 123)"
shim gh api -H "Authorization: token ${TOKEN}" repos/o/r/pulls/12/comments?per_page=100 < /dev/null > /dev/null
shim gh api graphql -f query="${TOKEN}" < /dev/null > /dev/null
shim gh run view "${TOKEN}" < /dev/null > /dev/null
shim gh browse "${TOKEN}" < /dev/null > /dev/null
shim gh pr diff 12 < /dev/null > /dev/null
shim gh -R o/r pr view 12 < /dev/null > /dev/null
shim gh pr --repo o/r view 1 < /dev/null > /dev/null
shim gh api https://api.github.com/graphql -f query=q < /dev/null > /dev/null
shim gh status < /dev/null > /dev/null
shim gh label list < /dev/null > /dev/null
shim gh api --paginate --slurp repos/o/r/pulls/7/files < /dev/null > /dev/null
shim gh pr checks 7 --watch < /dev/null > /dev/null
shim gh run watch 9 < /dev/null > /dev/null
SWARM_GH_VIA="swarm.sh wait-pr" shim gh api repos/o/r/commits/abc1234/check-runs < /dev/null > /dev/null
shim gh config get editor < /dev/null > /dev/null
shim gh --version < /dev/null > /dev/null
shim gh pr view 3 --help < /dev/null > /dev/null
shim gh auth token < /dev/null > /dev/null
shim gh api rate_limit < /dev/null > /dev/null
shim gh search prs "${TOKEN}" < /dev/null > /dev/null
shim gh < /dev/null > /dev/null
rc=0; timeout -k 2 10 env PATH="${REPO}/bin/gh-shim:${dir}/stub:${PATH}" SWARM_GH_LOG="${LOG}" SWARM_GH_CALLER=b1 STUB_RC=2 gh api --header < /dev/null > /dev/null || rc=$?
check "a flag missing its value ends the parse: gh's exit code, no hang" "${rc}" 2
check "one line per call: agent, via, subcommand, API path with ids collapsed, budget, many, exit code" "$(cut -f2- "${LOG}")" "$(printf '%s\n' \
  $'b1\t-\tpr view\tgraphql\t-\t3' $'b1\t-\tapi repos/o/r/pulls/:id/comments\trest\t-\t0' $'b1\t-\tapi graphql\tgraphql\t-\t0' \
  $'b1\t-\trun view\trest\t-\t0' $'b1\t-\tbrowse\tnone\t-\t0' $'b1\t-\tpr diff\trest\t-\t0' $'b1\t-\tpr view\tgraphql\t-\t0' \
  $'b1\t-\tpr view\tgraphql\t-\t0' $'b1\t-\tapi graphql\tgraphql\t-\t0' $'b1\t-\tstatus\tgraphql\t-\t0' $'b1\t-\tlabel list\tgraphql\t-\t0' \
  $'b1\t-\tapi repos/o/r/pulls/:id/files\trest\tpaginate\t0' $'b1\t-\tpr checks\tgraphql\twatch\t0' $'b1\t-\trun watch\trest\twatch\t0' \
  $'b1\tswarm.sh wait-pr\tapi repos/o/r/commits/:id/check-runs\trest\t-\t0' \
  $'b1\t-\tconfig get\tnone\t-\t0' $'b1\t-\tversion\tnone\t-\t0' $'b1\t-\tpr view\tnone\t-\t0' \
  $'b1\t-\tauth token\tnone\t-\t0' $'b1\t-\tapi rate_limit\tnone\t-\t0' $'b1\t-\tsearch prs\tnone\t-\t0' $'b1\t-\tgh\tnone\t-\t0' \
  $'b1\t-\tapi ?\trest\t-\t2')"
check "no argument past the subcommand is logged" "$(grep -c SECRET "${LOG}" || true)" 0
check "the time is UTC, to the second" "$(cut -f1 "${LOG}" | grep -cvE '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$' || true)" 0

# SWARM_GH_TRIM_EVERY=1, so the trim's line count runs on the unreadable log too.
rc=0; out="$(PATH="${REPO}/bin/gh-shim:${dir}/stub:${PATH}" SWARM_GH_LOG="${dir}/no/such/dir/log" SWARM_GH_TRIM_EVERY=1 gh auth status < /dev/null 2>&1)" || rc=$?
check "an unwritable log still runs the call, quietly" "${rc} ${out}" "0 args: auth status"

# A TERM to the shim reaches gh, and the shim waits for gh's own exit code (7 from its trap), not the
# 143 of its cut-short wait. A simple command, not the shim function, so $! is the shim's own PID.
PATH="${REPO}/bin/gh-shim:${dir}/stub:${PATH}" SWARM_GH_LOG="${LOG}" STUB_TRAP=1 STUB_STARTED="${dir}/term.started" gh pr view 15 < /dev/null > /dev/null 2>&1 &
sh_pid=$!
started "${dir}/term.started"; kill -TERM "${sh_pid}"; rc=0; wait "${sh_pid}" || rc=$?
check "a signal to the shim waits for gh's own exit code, and logs it" "${rc}|$(tail -1 "${LOG}" | cut -f4,7)" $'7|pr view\t7'

# An INT (Ctrl-C) to the shim: gh, a background job that ignores INT, gets TERM, and the shim exits
# 130 and logs 130, as an interrupted gh would. Started through python with INT at its default, as a
# terminal's foreground command has it (a background job of this test would ignore INT too).
python3 -c 'import os, signal, sys; signal.signal(signal.SIGINT, signal.SIG_DFL); os.execvpe(sys.argv[1], sys.argv[1:], os.environ)' \
  env PATH="${REPO}/bin/gh-shim:${dir}/stub:${PATH}" SWARM_GH_LOG="${LOG}" STUB_SLEEP=3 STUB_MARK="${dir}/int" STUB_STARTED="${dir}/int.started" gh pr view 16 < /dev/null > /dev/null 2>&1 &
int_pid=$!
started "${dir}/int.started"; kill -INT "${int_pid}"; rc=0; wait "${int_pid}" || rc=$?
check "an INT to the shim ends gh and exits 130, as an interrupted gh would, and logs 130" "${rc}|$(tail -1 "${LOG}" | cut -f4,7)" $'130|pr view\t130'

# The signal contract, case by case, against a perl stub (perl reads IGNORE in %SIG for a signal ignored
# at start): it logs to STUB_LOG its INT and QUIT dispositions, then each TERM, INT or HUP it gets, one
# ignored at start too (so a shim that sends one on shows), and dies of it by the default action. With STUB_SELFKILL it kills itself
# with KILL; with STUB_CHILD it leaves a sleeping child holding its stdout and writes the child's PID
# there; else it sleeps STUB_SLEEP seconds, prints done and exits STUB_RC. Each case runs the shim in a
# child process, started through LAUNCH with INT and QUIT at their default (as a terminal's foreground
# command has them) and the signals its first argument names ignored, so a signal never reaches the test.
mkdir -p "${dir}/sigstub"
cat > "${dir}/sigstub/gh" <<'STUB'  # data: a perl stub
#!/usr/bin/env perl
use strict; use warnings;
sub note { open(my $f, ">>", $ENV{STUB_LOG}) or return; print $f "@_\n"; close $f }
my $start = "start INT=" . ($SIG{INT} // "DEFAULT") . " QUIT=" . ($SIG{QUIT} // "DEFAULT");
for my $s (qw(TERM INT HUP)) {
  $SIG{$s} = sub { note("got $s"); $SIG{$s} = "DEFAULT"; kill $s, $$; sleep 5; exit 99 };
}
note($start);   # only once the handlers are set: the test signals the shim when it sees this line
kill "KILL", $$ if $ENV{STUB_SELFKILL};
if ($ENV{STUB_CHILD}) {
  my $c = fork() // die "fork: $!";
  exec("sleep", "30") if $c == 0;
  open(my $f, ">", $ENV{STUB_CHILD}) or die; print $f "$c\n"; close $f;
}
sleep($ENV{STUB_SLEEP} // 0);
print "done\n";
exit($ENV{STUB_RC} // 0);
STUB
chmod +x "${dir}/sigstub/gh"
LAUNCH='import os, signal, sys
for s in ["SIGINT", "SIGQUIT", "SIGHUP", "SIGTERM"]: signal.signal(getattr(signal, s), signal.SIG_DFL)
for s in sys.argv[1].split(): signal.signal(getattr(signal, "SIG" + s), signal.SIG_IGN)
os.execvpe(sys.argv[2], sys.argv[2:], os.environ)'
SIGLOG="${dir}/sig.log"
SIGENV=(PATH="${REPO}/bin/gh-shim:${dir}/sigstub:${PATH}" SWARM_GH_LOG="${LOG}" STUB_LOG="${SIGLOG}")
# sigcase <ignored signals> <signal> <VAR=value>... — the shim (gh pr view 20) in front of the perl stub,
# started through LAUNCH in the background; once the stub has logged its start, <signal> goes to the
# shim. Sets rc to the shim's exit code; the stub's log is in SIGLOG.
sigcase() {
  local ign="$1" s="$2" n=0
  shift 2
  : > "${SIGLOG}"
  python3 -c "${LAUNCH}" "${ign}" env "${SIGENV[@]}" "$@" gh pr view 20 < /dev/null > /dev/null 2>&1 &
  local pid=$!
  until [[ -s "${SIGLOG}" ]] || (( n++ > 100 )); do sleep 0.1; done
  kill "-${s}" "${pid}" 2>/dev/null || true
  rc=0; wait "${pid}" || rc=$?
}
sigcase "" TERM STUB_SLEEP=5
check "a TERM to the shim: gh dies of it, and the shim exits 143 and logs 143" "${rc}|$(sed 1d "${SIGLOG}")|$(tail -1 "${LOG}" | cut -f4,7)" \
  $'143|got TERM|pr view\t143'
sigcase "" INT STUB_SLEEP=5
check "an INT to the shim: gh, started with INT and QUIT ignored, gets TERM, and the shim exits 130" "${rc}|$(cat "${SIGLOG}")" \
  "$(printf '130|start INT=IGNORE QUIT=IGNORE\ngot TERM')"
sigcase HUP HUP STUB_SLEEP=2 STUB_RC=5
check "a shim started with HUP ignored: a HUP never reaches gh, which runs to its own exit code" "${rc}|$(sed 1d "${SIGLOG}")|$(tail -1 "${LOG}" | cut -f7)" "5||5"
sigcase INT INT STUB_SLEEP=2 STUB_RC=5
check "a shim started with INT ignored: an INT never reaches gh, which runs to its own exit code" "${rc}|$(sed 1d "${SIGLOG}")|$(tail -1 "${LOG}" | cut -f7)" "5||5"
rc=0; env "${SIGENV[@]}" STUB_SELFKILL=1 gh pr view 20 < /dev/null > /dev/null 2>&1 || rc=$?
check "a gh that dies of KILL: the shim exits 137 and logs 137" "${rc}|$(tail -1 "${LOG}" | cut -f7)" "137|137"
# An & job of a script, which bash starts with INT and QUIT ignored; the script starts with both at their default.
: > "${SIGLOG}"
python3 -c "${LAUNCH}" "" env "${SIGENV[@]}" bash -c 'gh pr view 20 < /dev/null > /dev/null 2>&1 & wait $!'
check "a shim started as an & job of a script: gh sees INT and QUIT ignored" "$(cat "${SIGLOG}")" "start INT=IGNORE QUIT=IGNORE"
# A gh that leaves a sleeping child holding its stdout: the shim exits once gh does, while the child sleeps on.
rm -f "${dir}/child.pid"
rc=0; env "${SIGENV[@]}" STUB_CHILD="${dir}/child.pid" STUB_RC=4 gh pr view 20 < /dev/null > "${dir}/child.out" 2>&1 || rc=$?
child="$(cat "${dir}/child.pid" 2>/dev/null || true)"
check "a gh that leaves a child holding stdout: the shim exits with gh, its code and output, the child still asleep" \
  "${rc}|$(cat "${dir}/child.out")|$(ps -p "${child:-0}" > /dev/null 2>&1 && echo asleep || echo gone)" "4|done|asleep"
[[ -z "${child}" ]] || kill "${child}" 2>/dev/null || true

# Trimming: past SWARM_GH_LOG_KEEP lines, a call (here every one: SWARM_GH_TRIM_EVERY=1) keeps the newest.
T="${dir}/trim.tsv"; for i in 1 2 3 4 5 6 7 8 9; do printf 'old %s\n' "${i}" >> "${T}"; done
PATH="${REPO}/bin/gh-shim:${dir}/stub:${PATH}" SWARM_GH_LOG="${T}" SWARM_GH_LOG_KEEP=3 SWARM_GH_TRIM_EVERY=1 gh pr list < /dev/null > /dev/null
check "a log past its size keeps its newest lines, this call's last" "$(head -2 "${T}" | tr '\n' ' ')$(wc -l < "${T}" | tr -d ' ')|$(tail -1 "${T}" | cut -f4)" "old 8 old 9 3|pr list"

# Recursion guard. A copy of the shim in a folder not named gh-shim, twice on PATH, finds itself as the
# next gh: it must fail at once with exit 1 and name that folder, not start itself over and over.
# If someone drops the identity check, this goes red (the depth cap then stops the recursion at 4
# deep, so a red run ends fast, but with the wrong message).
mkdir -p "${dir}/copy"; cp "${REPO}/bin/gh-shim/gh" "${dir}/copy/gh"
rc=0; out="$(PATH="${dir}/copy:${dir}/copy:${dir}/stub:${PATH}" timeout -k 1 5 "${dir}/copy/gh" pr view 1 < /dev/null 2>&1)" || rc=$?
check "a shim that finds itself on PATH exits 1 naming the folder, not recursing" "${rc}|${out%%;*}" "1|gh: the next gh on PATH, ${dir}/copy, is this shim itself (${dir}/copy/gh)"
# A shim running inside others past the cap refuses; the cap is what stops one shim finding another.
rc=0; out="$(SWARM_GH_SHIM_DEPTH=4 PATH="${REPO}/bin/gh-shim:${dir}/stub:${PATH}" timeout -k 1 5 gh pr view 1 < /dev/null 2>&1)" || rc=$?
check "a shim run 4 shims deep exits 1 and says so" "${rc}|${out%%;*}" "1|gh: shims are running inside one another 4 deep"
# Below the cap the call goes through, and the stub sees the raised count.
mkdir -p "${dir}/stub2"
# shellcheck disable=SC2016 # the stub expands it
printf '#!/bin/sh\necho "depth: ${SWARM_GH_SHIM_DEPTH}"\n' > "${dir}/stub2/gh"; chmod +x "${dir}/stub2/gh"
out="$(SWARM_GH_SHIM_DEPTH=2 PATH="${REPO}/bin/gh-shim:${dir}/stub2:${PATH}" timeout -k 1 5 gh pr view 1 < /dev/null 2>&1)"
check "a shim below the cap runs gh with the depth raised by one" "${out}" "depth: 3"

# With no binary the wrapper runs the real gh alone: no log line, no conditional read, no download and
# no build. The real gh here logs each call's args to NB_CALLS and says so on stderr, and go logs any
# build, so a wrapper that fetched (its gh release download) or built shows. Each case checks that
# stderr is the stub's line alone, so no binary_find line or other leaks into a caller's answer.
NB="${dir}/nobin"; NB_CALLS="${NB}/calls"; mkdir -p "${NB}/stub" "${NB}/tools"
# shellcheck disable=SC2016 # the stubs expand them
printf '#!/bin/sh\necho "$*" >> "${NB_CALLS}"\necho "args: $*"\ncat\necho "stub stderr" >&2\nexit "${STUB_RC:-0}"\n' > "${NB}/stub/gh"
printf '#!/bin/sh\necho "go $*" >> "%s"\nexit 1\n' "${NB_CALLS}" > "${NB}/tools/go"; chmod +x "${NB}/stub/gh" "${NB}/tools/go"
# nobin <shim folder> [env argument...] — echo hello | the shim at <folder> running `pr view 7` with the
# stubs first on PATH, the log named and STUB_RC=5. Sets rc, out and err, and calls to NB_CALLS' lines.
nobin() {
  local s="$1"; shift
  rm -f "${NB_CALLS}" "${NB}/log" "${NB}/err"; rc=0
  out="$(echo hello | env "$@" PATH="${s}:${NB}/stub:${NB}/tools:${PATH}" SWARM_GH_LOG="${NB}/log" STUB_RC=5 NB_CALLS="${NB_CALLS}" \
    gh pr view 7 2> "${NB}/err")" || rc=$?
  err="$(cat "${NB}/err")"; calls="$(cat "${NB_CALLS}" 2>/dev/null || true)"
}
nobin "${REPO}/bin/gh-shim" SWARMDEV_BIN="${NB}/no-such-binary"
check "no binary (SWARMDEV_BIN names no file): the real gh runs with the args, stdin and exit code, its stderr alone, no download or build, no log line" \
  "${rc}|${out}|${err}|${calls}|$([[ -e "${NB}/log" ]] && echo logged || echo "no log")" "5|$(printf 'args: pr view 7\nhello')|stub stderr|pr view 7|no log"
# An installed copy before its first fetch: no .git, no <root>/swarm, SWARMDEV_BIN unset.
mkdir -p "${NB}/copy"; cp -R "${REPO}/bin" "${NB}/copy/"
nobin "${NB}/copy/bin/gh-shim" -u SWARMDEV_BIN
check "no binary (an installed copy before its fetch): the same, with no download or build" \
  "${rc}|${out}|${err}|${calls}|$([[ -e "${NB}/log" ]] && echo logged || echo "no log")" "5|$(printf 'args: pr view 7\nhello')|stub stderr|pr view 7|no log"
# A binary at <root>/swarm older than bin/ported/_gh-shim, built before the entry existed: it would say
# it has no such command and exit 2 on every call, so it is never run. The control: the same stub newer
# than the marker is run, so the layout reaches the binary.
printf '#!/bin/sh\necho "binary ran" >> "%s"\necho "swarm: the binary has no command '"'"'_gh-shim'"'"'" >&2\nexit 2\n' "${NB_CALLS}" > "${NB}/copy/swarm"
chmod +x "${NB}/copy/swarm"; touch -t 200001010000 "${NB}/copy/swarm"
nobin "${NB}/copy/bin/gh-shim" -u SWARMDEV_BIN
check "a binary older than bin/ported/_gh-shim is never run: the real gh runs, as with none" \
  "${rc}|${out}|${err}|${calls}|$([[ -e "${NB}/log" ]] && echo logged || echo "no log")" "5|$(printf 'args: pr view 7\nhello')|stub stderr|pr view 7|no log"
touch "${NB}/copy/swarm"; touch -t 200001010000 "${NB}/copy/bin/ported/_gh-shim"
nobin "${NB}/copy/bin/gh-shim" -u SWARMDEV_BIN
check "the control: that binary newer than the marker is run" "${rc}|${calls}" "2|binary ran"
# The lean ghshim binary beside the swarm binary runs in its entry's place, given the shim's path and gh's
# args; one older than bin/ported/_gh-shim is never run, and the swarm binary's entry runs instead. Each
# stub logs which ran and with what.
printf '#!/bin/sh\necho "ghshim $*" >> "%s"\n' "${NB_CALLS}" > "${NB}/copy/ghshim"
printf '#!/bin/sh\necho "swarm $*" >> "%s"\n' "${NB_CALLS}" > "${NB}/copy/swarm"
chmod +x "${NB}/copy/ghshim" "${NB}/copy/swarm"; touch "${NB}/copy/bin/ported/_gh-shim"; touch -t 203001010000 "${NB}/copy/swarm" "${NB}/copy/ghshim"
nobin "${NB}/copy/bin/gh-shim" -u SWARMDEV_BIN
check "the ghshim beside the swarm binary runs, given the shim's path and gh's args" "${calls}" "ghshim ${NB}/copy/bin/gh-shim/gh pr view 7"
touch -t 200001010000 "${NB}/copy/ghshim"
nobin "${NB}/copy/bin/gh-shim" -u SWARMDEV_BIN
check "a ghshim older than bin/ported/_gh-shim is never run: the swarm binary's entry runs" "${calls}" "swarm _gh-shim ${NB}/copy/bin/gh-shim/gh pr view 7"
rm -f "${NB}/copy/ghshim" "${NB}/copy/swarm"
# A bare SWARMDEV_BIN names the file binary_find checked in the cwd, never a PATH lookup: a namesake
# first on PATH is never run.
mkdir -p "${NB}/cwd" "${NB}/namesake"
# shellcheck disable=SC2016 # the stub expands it
printf '#!/bin/sh\necho "cwd binary: $1"\n' > "${NB}/cwd/swarmbin"; printf '#!/bin/sh\necho "namesake ran"\n' > "${NB}/namesake/swarmbin"
chmod +x "${NB}/cwd/swarmbin" "${NB}/namesake/swarmbin"
out="$(cd "${NB}/cwd" && SWARMDEV_BIN=swarmbin PATH="${NB}/namesake:${REPO}/bin/gh-shim:${NB}/stub:${PATH}" gh pr view 1 < /dev/null 2>&1)"
check "a bare SWARMDEV_BIN runs the file in the cwd binary_find checked, never a namesake on PATH" "${out}" "cwd binary: _gh-shim"
# The rules the shim keeps with no binary: the agent variables unset and the depth raised by one ...
out="$(env PATH="${REPO}/bin/gh-shim:${dir}/envstub:${PATH}" SWARMDEV_BIN="${NB}/no-such-binary" CLAUDECODE=1 CLAUDE_CODE_ENTRYPOINT=cli AI_AGENT=claude gh api user < /dev/null)"
check "no binary: the real gh runs with CLAUDECODE, CLAUDE_CODE_ENTRYPOINT and AI_AGENT unset" "${out}" "CLAUDECODE=unset CLAUDE_CODE_ENTRYPOINT=unset AI_AGENT=unset"
out="$(SWARMDEV_BIN="${NB}/no-such-binary" SWARM_GH_SHIM_DEPTH=2 PATH="${REPO}/bin/gh-shim:${dir}/stub2:${PATH}" timeout -k 1 5 gh pr view 1 < /dev/null 2>&1)"
check "no binary: gh runs with the depth raised by one" "${out}" "depth: 3"
# ... and its refusals. A copy of the shim beside the tree's bin/lib, in a folder not named gh-shim and
# twice on PATH, finds itself: with no binary the wrapper refuses, and with the binary the entry does,
# each naming the folder. Under SWARM_GH_SHIM_DEPTH=4 with no binary it refuses too.
L="${NB}/lone"; mkdir -p "${L}/bin/copy" "${L}/bin/lib"; cp "${REPO}/bin/gh-shim/gh" "${L}/bin/copy/gh"; cp "${REPO}/bin/lib/binary.sh" "${L}/bin/lib/"
lone_line="gh: the next gh on PATH, ${L}/bin/copy, is this shim itself (${L}/bin/copy/gh)"
rc=0; out="$(SWARMDEV_BIN="${NB}/no-such-binary" PATH="${L}/bin/copy:${L}/bin/copy:${NB}/stub:${PATH}" NB_CALLS="${NB_CALLS}" timeout -k 1 5 "${L}/bin/copy/gh" pr view 1 < /dev/null 2>&1)" || rc=$?
check "no binary: a copy of the shim that finds itself on PATH exits 1 naming the folder" "${rc}|${out%%;*}" "1|${lone_line}"
if [[ -n "${SWARMDEV_BIN:-}" ]]; then
  rc=0; out="$(PATH="${L}/bin/copy:${L}/bin/copy:${NB}/stub:${PATH}" NB_CALLS="${NB_CALLS}" timeout -k 1 5 "${L}/bin/copy/gh" pr view 1 < /dev/null 2>&1)" || rc=$?
  check "with the binary: a copy of the shim that finds itself on PATH exits 1 naming the folder" "${rc}|${out%%;*}" "1|${lone_line}"
fi
rc=0; out="$(SWARMDEV_BIN="${NB}/no-such-binary" SWARM_GH_SHIM_DEPTH=4 PATH="${REPO}/bin/gh-shim:${dir}/stub:${PATH}" timeout -k 1 5 gh pr view 1 < /dev/null 2>&1)" || rc=$?
check "no binary: a shim run 4 shims deep exits 1 and says so" "${rc}|${out%%;*}" "1|gh: shims are running inside one another 4 deep"

# A shim killed outright (a Python caller's timeout sends KILL) takes gh with it: gh never finishes.
# A simple command, not the shim function, so $! is the shim's own PID.
# Where a pipe to a process cannot open (a sandbox that refuses /dev/fd), the shim runs without its
# watcher by design (checked below), so this is skipped there.
if bash -c 'exec 3> >(cat > /dev/null)' 2>/dev/null; then
  PATH="${REPO}/bin/gh-shim:${dir}/stub:${PATH}" STUB_SLEEP=3 STUB_MARK="${dir}/late" STUB_STARTED="${dir}/kill.started" gh pr view 13 < /dev/null > /dev/null 2>&1 &
  killed=$!
  started "${dir}/kill.started"; kill -KILL "${killed}"; wait "${killed}" 2>/dev/null || true; sleep 4
  check "a shim killed outright ends gh too" "$([[ -e "${dir}/late" ]] && echo "gh finished" || echo "gh ended")" "gh ended"
else
  echo "ok   a shim killed outright ends gh too (skipped: no pipe to a process here)"
fi

# A watcher pipe that cannot open (codex's macOS sandbox refuses /dev/fd) leaves gh running: its
# watcher never gets the shim's go. sandbox-exec stands in for that sandbox; where it cannot run
# (Linux, or inside another sandbox) the check is skipped.
NOFD='(version 1)(allow default)(deny file-write* (regex #"^/dev/fd/"))'
if sandbox-exec -p '(version 1)(allow default)' /usr/bin/true 2>/dev/null; then
  # fd 3 open in the caller, as it stays in the shim when the pipe cannot open: the shim's ok must not land there.
  rc=0; out="$(sandbox-exec -p "${NOFD}" env PATH="${REPO}/bin/gh-shim:${dir}/stub:${PATH}" SWARM_GH_LOG="${LOG}" STUB_SLEEP=1 STUB_MARK="${dir}/slow" \
    gh pr view 14 < /dev/null 3> "${dir}/fd3" 2>&1)" || rc=$?
  check "a watcher pipe that cannot open leaves gh running, quietly" "${rc} ${out}" "0 args: pr view 14"
  check "and writes nothing into the caller's fd 3" "$(cat "${dir}/fd3")" ""
else
  echo "ok   a watcher pipe that cannot open leaves gh running, quietly (skipped: no sandbox-exec here)"
fi

# A second shim folder (an older version's) is skipped too, so two shims never call each other.
# The older one is a stand-in that says so, so a shim that ran it fails here rather than looping.
mkdir -p "${dir}/old/gh-shim"; printf '#!/bin/sh\necho "an older shim ran"\n' > "${dir}/old/gh-shim/gh"; chmod +x "${dir}/old/gh-shim/gh"
out="$(PATH="${REPO}/bin/gh-shim:${dir}/old/gh-shim:${dir}/stub:${PATH}" gh pr list < /dev/null)"
check "another gh-shim folder on PATH is skipped" "${out}" "args: pr list"

# flow's gh_calls over a fixture: b1 is a builder (code), c1 a conductor. Hour 10's GraphQL: b1's
# own 6 and its swarm.sh wait-pr's 4 (code, 10), c1's 4 watched pr checks (conduct); its REST: the
# lead's swarm.sh merge, paginated. Hour 11: c1's 8. Read from the end, the 09-20 line (more than two
# days before --since) stops the reading, so the 10-01 line written before it is never counted.
P="${dir}/repo"; mkdir -p "${P}/.swarm"; git -C "${P}" init -q; P="$(cd "${P}" && pwd -P)"   # as swarm.sh resolves it
# Outside any agent (this test may itself run in one): no SWARM_AGENT or SWARM_GH_CALLER.
flow() { (cd "${P}" && PATH="${dir}/stub:${PATH}" env -u HERDR_ENV -u SWARM_GH_VIA -u SWARM_PROJECT -u SWARM_AGENT -u SWARM_GH_CALLER SWARM_FLOW_SECTIONS=gh_calls "$@" bash "${REPO}/bin/swarm.sh" flow --since 2026-10-01 --until 2026-10-01); }
# With no agents.tsv yet, flow itself runs no gh, so there is no log.
check "with no log yet, gh_calls says so" "$(flow | tail -1)" "no gh calls logged: no ${P}/.swarm/gh-calls.tsv yet (bin/gh-shim writes it once swarm.sh or an agent it started runs gh)"
printf '%s\n' $'2026-10-01\tcode\tb1\tclaude\topus\thigh\ts1' $'2026-10-01\tconduct\tc1\tclaude\topus\thigh\ts2' > "${P}/.swarm/agents.tsv"
{
  printf '2026-10-01T10:30:00Z\tb1\t-\tpr list\tgraphql\t-\t0\n'   # before the stop line: never read
  printf '2026-09-20T10:00:00Z\tb1\t-\tpr view\tgraphql\t-\t0\n'
  printf '2026-09-30T10:00:00Z\tb1\t-\tpr view\tgraphql\t-\t0\n'   # before --since
  for _ in 1 2 3 4 5 6; do printf '2026-10-01T10:05:00Z\tb1\t-\tpr view\tgraphql\t-\t0\n'; done
  for _ in 1 2 3 4; do printf '2026-10-01T10:06:00Z\tb1\tswarm.sh wait-pr\tapi graphql\tgraphql\t-\t0\n'; done
  for _ in 1 2 3 4; do printf '2026-10-01T10:10:00Z\tc1\t-\tpr checks\tgraphql\twatch\t0\n'; done
  printf '2026-10-01T10:20:00Z\t-\tswarm.sh merge\tapi repos/o/r/pulls/:id/files\trest\tpaginate\t0\n'
  printf '2026-10-01T10:25:00Z\tall\t-\trun list\trest\t-\t0\n'   # an agent named all, apart from the (all) row
  printf '2026-10-01T10:26:00Z\tb1\t-\tconfig get\tnone\t-\t0\n'   # no API call: no share
  printf -- '-\tb1\t-\tpr view\tgraphql\t-\t0\n'   # a torn line: skipped, never taken for the stop
  for _ in 1 2 3 4 5 6 7 8; do printf '2026-10-01T11:00:00Z\tc1\t-\tpr view\tgraphql\t-\t1\n'; done
  printf 'garbage\n'
} > "${P}/.swarm/gh-calls.tsv"
# --until keeps out flow's own gh calls (outcomes' pr list, to the stub).
check "flow's gh_calls: by role, then by subcommand, each hour's budget under its (all) row, most first, shares under 0.1% as <0.1%" "$(flow)" "$(printf '%s\n' "## gh_calls" \
  "# gh runs, not API requests: a run with many > 0 (--paginate, --watch) spends several, and GraphQL counts points; role - is a call outside any agent, and share - a none or 304 run, which spends neither budget" \
  $'hour\tapi\trole\truns\tmany\tshare' \
  $'2026-10-01 10:00\tgraphql\t(all)\t14\t4\t0.3%' \
  $'2026-10-01 10:00\tgraphql\tcode\t10\t0\t0.2%' \
  $'2026-10-01 10:00\tgraphql\tconduct\t4\t4\t0.1%' \
  $'2026-10-01 10:00\tnone\t(all)\t1\t0\t-' \
  $'2026-10-01 10:00\tnone\tcode\t1\t0\t-' \
  $'2026-10-01 10:00\trest\t(all)\t2\t1\t<0.1%' \
  $'2026-10-01 10:00\trest\t-\t1\t1\t<0.1%' \
  $'2026-10-01 10:00\trest\tall\t1\t0\t<0.1%' \
  $'2026-10-01 11:00\tgraphql\t(all)\t8\t0\t0.2%' \
  $'2026-10-01 11:00\tgraphql\tconduct\t8\t0\t0.2%' \
  '' \
  $'hour\tapi\tsubcommand\truns\tmany\tshare' \
  $'2026-10-01 10:00\tgraphql\t(all)\t14\t4\t0.3%' \
  $'2026-10-01 10:00\tgraphql\tpr view\t6\t0\t0.1%' \
  $'2026-10-01 10:00\tgraphql\tapi graphql via swarm.sh wait-pr\t4\t0\t0.1%' \
  $'2026-10-01 10:00\tgraphql\tpr checks\t4\t4\t0.1%' \
  $'2026-10-01 10:00\tnone\t(all)\t1\t0\t-' \
  $'2026-10-01 10:00\tnone\tconfig get\t1\t0\t-' \
  $'2026-10-01 10:00\trest\t(all)\t2\t1\t<0.1%' \
  $'2026-10-01 10:00\trest\tapi repos/o/r/pulls/:id/files via swarm.sh merge\t1\t1\t<0.1%' \
  $'2026-10-01 10:00\trest\trun list\t1\t0\t<0.1%' \
  $'2026-10-01 11:00\tgraphql\t(all)\t8\t0\t0.2%' \
  $'2026-10-01 11:00\tgraphql\tpr view\t8\t0\t0.2%')"
check "a window with no lines says so" "$(cd "${P}" && PATH="${dir}/stub:${PATH}" env -u HERDR_ENV -u SWARM_GH_VIA -u SWARM_PROJECT -u SWARM_AGENT -u SWARM_GH_CALLER SWARM_FLOW_SECTIONS=gh_calls bash "${REPO}/bin/swarm.sh" flow --since 2026-10-05 --until 2026-10-05 | tail -1)" \
  "no gh calls logged in the window (2026-10-05 to 2026-10-05)"
check "swarm.sh's own gh calls log with its command as via, outside any agent" "$(tail -1 "${P}/.swarm/gh-calls.tsv" | cut -f2,3,5)" $'-\tswarm.sh flow\tgraphql'
flow SWARM_GH_CALLER=b1 > /dev/null
check "a builder's swarm.sh keeps the builder as the agent, so its calls count under its role" "$(tail -1 "${P}/.swarm/gh-calls.tsv" | cut -f2,3)" $'b1\tswarm.sh flow'
# A swarm.sh started by another (merge's wait) keeps the outer command's via.
flow SWARM_GH_VIA="swarm.sh merge" > /dev/null
check "a swarm.sh run by another keeps the outer command as its via" "$(tail -1 "${P}/.swarm/gh-calls.tsv" | cut -f3)" "swarm.sh merge"
# The shim on PATH but behind a folder with a gh: swarm.sh puts it first, so its calls still log.
before="$(wc -l < "${P}/.swarm/gh-calls.tsv")"
(cd "${P}" && PATH="${dir}/stub:${REPO}/bin/gh-shim:${PATH}" env -u HERDR_ENV -u SWARM_GH_VIA -u SWARM_PROJECT SWARM_FLOW_SECTIONS=gh_calls bash "${REPO}/bin/swarm.sh" flow --since 2026-10-01 > /dev/null)
check "swarm.sh puts the shim first when it is on PATH behind another gh" "$(( $(wc -l < "${P}/.swarm/gh-calls.tsv") > before ))" 1

# A command run for another project (as a release runs swarm.sh upgrade for each) logs in that project's log.
Q="${dir}/other"; mkdir -p "${Q}/.swarm" "${Q}/.claude/swarm"; : > "${Q}/.claude/swarm/config"; git -C "${Q}" init -q
cp "${P}/.swarm/agents.tsv" "${Q}/.swarm/"   # so its flow runs gh (outcomes)
before="$(wc -l < "${P}/.swarm/gh-calls.tsv")"
(cd "${P}" && PATH="${dir}/stub:${PATH}" env -u HERDR_ENV -u SWARM_GH_VIA SWARM_PROJECT="${Q}" SWARM_FLOW_SECTIONS=gh_calls bash "${REPO}/bin/swarm.sh" flow --since 2026-10-01 > /dev/null)
check "a command for another project logs its gh calls there, not in the cwd's" "$(wc -l < "${P}/.swarm/gh-calls.tsv")|$(cut -f3 "${Q}/.swarm/gh-calls.tsv" | sort -u)" "${before}|swarm.sh flow"

# The stop day and a role named twice. --since 2026-10-01 stops the walk at a line before 2026-09-29;
# one on 2026-09-29 is read on past, so the in-window line written before it counts, and the walk
# stops at the 09-28 line. b1 is named twice in agents.tsv, and the last line's role counts.
R="${dir}/stop"; mkdir -p "${R}/.swarm"; git -C "${R}" init -q; R="$(cd "${R}" && pwd -P)"
printf '%s\n' $'2026-10-01\tcode\tb1\tclaude\topus\thigh\ts1' $'2026-10-01\tconduct\tb1\tclaude\topus\thigh\ts2' > "${R}/.swarm/agents.tsv"
printf '%s\n' $'2026-10-01T09:00:00Z\tb1\t-\tpr list\tgraphql\t-\t0' $'2026-09-28T10:00:00Z\tb1\t-\tpr view\tgraphql\t-\t0' \
  $'2026-10-01T10:00:00Z\tb1\t-\tpr view\tgraphql\t-\t0' $'2026-09-29T10:00:00Z\tb1\t-\tpr view\tgraphql\t-\t0' > "${R}/.swarm/gh-calls.tsv"
check "a line on the stop day never ends the walk, and an agent named twice takes its last line's role" \
  "$(cd "${R}" && PATH="${dir}/stub:${PATH}" env -u HERDR_ENV -u SWARM_GH_VIA -u SWARM_PROJECT -u SWARM_AGENT -u SWARM_GH_CALLER SWARM_FLOW_SECTIONS=gh_calls bash "${REPO}/bin/swarm.sh" flow --since 2026-10-01 --until 2026-10-01 | grep -v '^# ')" \
  "$(printf '%s\n' "## gh_calls" $'hour\tapi\trole\truns\tmany\tshare' \
  $'2026-10-01 10:00\tgraphql\t(all)\t1\t0\t<0.1%' $'2026-10-01 10:00\tgraphql\tconduct\t1\t0\t<0.1%' '' \
  $'hour\tapi\tsubcommand\truns\tmany\tshare' $'2026-10-01 10:00\tgraphql\t(all)\t1\t0\t<0.1%' $'2026-10-01 10:00\tgraphql\tpr view\t1\t0\t<0.1%')"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
