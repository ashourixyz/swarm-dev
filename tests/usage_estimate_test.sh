#!/usr/bin/env bash
# usage_estimate_test.sh — the usage estimate wait --lead warns on, over fixture session logs under a
# stand-in projects directory (never the real ~/.claude/projects): the week's share and Fable's, calibrated
# against a /usage reading, with Fable weighted apart from Opus. A turn before the week's start is left out
# and a turn logged on two lines counts once. Without a reading, or with a malformed one (which warns),
# every model counts at its price alone, and a reading of this week is the base the later spend adds to.
# What a person sees is read from one `swarm.sh wait --lead 0` poll at a time, with usage_warn_percent set:
# its usage: line, its warning, and the lead's usage-at, usage-pending and usage-warned files. Those polls run
# on the real clock, so each case keeps clear of the week's edge. The poll runs the binary's _usage-estimate,
# and two cases run it through a wrapper: one that succeeds, and one that hangs past USAGE_WAIT. The cases
# that need a fixed clock are Go tests, in internal/usage/usage_test.go.
# herdr is a stub that lists no agent; gh is a stub that fails, and the project has no origin to read.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
# The hung case's child, should within leave it: it runs in within's process group, not the test's.
stop_child() { [[ ! -s "${ROOT}/child.pid" ]] || kill "$(cat "${ROOT}/child.pid")" 2>/dev/null || true; }
trap 'stop_child; rm -rf "${ROOT}"' EXIT
# The poll runs the binary make test built, through a wrapper in two cases.
[[ -n "${SWARMDEV_BIN:-}" ]] || { echo "SWARMDEV_BIN is unset: run this file through make test" >&2; exit 1; }
# The estimate is given its projects directory, but nothing here may reach the real Claude config.
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# turn <time> <message id> <model> <input tokens> — one assistant line of a session log. The price table
# puts 1M input tokens at 4 USD on Opus and 10 on Fable.
turn() {
  printf '{"timestamp":"%s","type":"assistant","message":{"id":"%s","model":"%s","usage":{"input_tokens":%s,"output_tokens":0}}}\n' "$@"
}

# --- What a person sees: wait --lead's polls.
P="${ROOT}/proj"; UC="${ROOT}/usage-projects"; LD="${P}/.swarm/lead"; READING="${P}/.swarm/usage-reading"
mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${ROOT}/bin"
git -C "${P}" init -q
cat > "${ROOT}/bin/herdr" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[]}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
printf '#!/bin/sh\necho "stub: unexpected gh $*" >&2\nexit 1\n' > "${ROOT}/bin/gh"
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/gh"
# ago <seconds> — that long before now, as a session log's timestamp; days ahead with a minus sign.
ago() { python3 -c 'import datetime, sys; t = datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(seconds=float(sys.argv[1]))
print(t.strftime("%Y-%m-%dT%H:%M:%S.") + "%03dZ" % (t.microsecond // 1000))' "$1"; }
# fresh <percent> — usage_warn_percent <percent>, no session logs, no reading, and no earlier poll.
fresh() {
  printf 'usage_warn_percent = %s\n' "$1" > "${P}/.claude/swarm/config"
  rm -rf "${UC}" "${LD}" "${READING}"; mkdir -p "${UC}/-proj/s1/subagents" "${P}/.swarm"
}
# poll [VAR=value]... — one wait --lead poll, which times out at once; its output and stderr in OUT, its exit
# code in RC. SWARM_USAGE_EVERY is 0 (a read on every poll) unless the case sets it.
poll() {
  RC=0
  OUT="$(cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me \
    CLAUDE_PROJECTS_DIR="${UC}" SWARM_USAGE_EVERY=0 "$@" bash "${SWARM}" wait --lead 0 2>&1)" || RC=$?
}
now() { perl -MTime::HiRes=time -e 'printf "%.3f\n", time'; }
# A line's tail, after its figures and its week.
TAIL="exit: check /usage, as nothing stops on this"

# Calibrated. A reading an hour ago, with the reset three days off: the week started four days ago. At the
# reading 4 USD on Opus and 10 on Fable gave 30% of the week and 20% of Fable's limit: Fable's limit is 2%
# per USD, Fable's weight in the week 0.4 of that (the share of the week Fable's own limit takes), 0.8, and
# Opus's the rest of the 30%, (30 - 0.8 x 10) / 4 = 5.5. Since, 4 USD on Opus and 20 on Fable: 30 + 5.5 x 4
# + 0.8 x 20 = 68% of the week, where one weighting fitted to the reading would read 30 x 38 / 14 = 81%,
# or, Fable at its price, 60.5%. Fable: 20 + 2 x 20 = 60%. The Opus turn before the reading is logged on two
# lines: counted twice, the week would read 57%. Counted, the 40 USD on Opus before the week would make it 48%.
fresh 25
{
  turn "$(ago $((5 * 86400)))" old claude-opus-5-5 10000000            # before the week
  turn "$(ago 5400)" o1 claude-opus-5-5 1000000                       # 4 USD before the reading
  turn "$(ago 5399.5)" o1 claude-opus-5-5 1000000                     # the same turn's second line
  printf '{"timestamp":"%s","type":"user","message":{"content":"no usage here"}}\n' "$(ago 5000)"
  turn "$(ago 4800)" f1 claude-fable-5-2 1000000                      # 10 USD before the reading
  turn "$(ago 1800)" o2 claude-opus-5-5 1000000                       # 4 USD after it
} > "${UC}/-proj/s1.jsonl"
{
  turn "$(ago 1200)" f2 claude-fable-5-2 1000000                      # 10 USD after it, in a subagent's log
  turn "$(ago 600)" f3 claude-fable-5-2 1000000                       # and 10 more: the mix moves to Fable
} > "${UC}/-proj/s1/subagents/a.jsonl"
python3 -c 'import datetime; n = datetime.datetime.now(datetime.timezone.utc); f = "%Y-%m-%dT%H:%M:%SZ"
print("# /usage an hour ago")
print((n - datetime.timedelta(hours=1)).strftime(f), (n + datetime.timedelta(days=3)).strftime(f), 30, 20)' > "${READING}"
read -r at resets _ <<< "$(grep -v '^#' "${READING}")"
at="${at:0:16}+00:00"
# The week's start, which the line names: the reset, less a week.
wk="$(python3 -c 'import datetime, sys; print((datetime.datetime.fromisoformat(sys.argv[1].replace("Z", "+00:00")) - datetime.timedelta(days=7)).date())' "${resets}")"
t0="$(now)"; poll; t1="$(now)"
check "calibrated: one poll prints the line, Fable weighted apart and a turn on two lines counted once" \
  "usage: estimate 68% of the week from ${wk} and 60% of Fable's own limit, at or past usage_warn_percent 25 (calibrated ${at}; /usage is the truth), ${TAIL}|0" \
  "${OUT}|${RC}"
check "calibrated: the poll records the time it read the logs" yes "$([[ -s "${LD}/usage-at" ]] && echo yes || echo no)"
# usage-warned holds the estimate's time unrounded (a float), so the check is awk's.
check "calibrated: once printed, the estimate's time moves from usage-pending to usage-warned" "no in" \
  "$([[ -e "${LD}/usage-pending" ]] && echo yes || echo no) $(awk -v a="${t0}" -v b="${t1}" '{ print (a - 1 <= $1 && $1 <= b + 1) ? "in" : "out" }' "${LD}/usage-warned")"
# More usage since: a line that is new to the queue, which a run that ignored usage-warned's week would print.
turn "$(ago 30)" o3 claude-opus-5-5 1000000 >> "${UC}/-proj/s1.jsonl"
rm -f "${LD}/usage-at"; poll
check "the warned week: a second poll prints none, though the estimate grew" "|1" "${OUT}|${RC}"
check "the warned week: and reads no log" no "$([[ -e "${LD}/usage-at" ]] && echo yes || echo no)"

# Uncalibrated, the week runs from Monday 00:00 UTC. Its turns are a minute before the poll, so a run that
# starts within 2 minutes of that edge, either side, sleeps past it first.
edge="$(python3 -c 'import time; s = (time.time() - 4 * 86400) % (7 * 86400); print(int(121 - s) if s < 120 else int(7 * 86400 - s + 121) if s > 7 * 86400 - 120 else 0)')"
(( edge == 0 )) || { echo "sleeping ${edge} s past the week's edge"; sleep "${edge}"; }
# Every model at its price against 2000 USD for the week and 800 for Fable: 400 USD on Opus, logged on two
# lines, and 80 on Fable are 24% of the week and 10% of Fable's limit. Counted twice, Opus would make it
# 44%. A turn of 200 USD eight days ago is in an earlier week: counted, 34%.
fresh 5
{
  turn "$(ago $((8 * 86400)))" old claude-opus-5-5 50000000
  turn "$(ago 60)" u1 claude-opus-5-5 100000000
  turn "$(ago 59.5)" u1 claude-opus-5-5 100000000
  turn "$(ago 55)" u2 claude-fable-5-2 8000000
} > "${UC}/-proj/s1.jsonl"
mon="$(python3 -c 'import datetime; n = datetime.datetime.now(datetime.timezone.utc); print((n - datetime.timedelta(days=n.weekday())).date())')"
poll
check "uncalibrated: one poll prints the line, every model at its price and a turn on two lines counted once" \
  "usage: estimate 24% of the week from ${mon} and 10% of Fable's own limit, at or past usage_warn_percent 5 (uncalibrated, so it counts Fable low; /usage is the truth), ${TAIL}|0" \
  "${OUT}|${RC}"

# A malformed reading warns on a read of the logs, so once per SWARM_USAGE_EVERY: below 99%, no line prints.
BAD="swarm: warning: ${READING}:1: expected '<read at> <resets at> <week %> <fable %>', so the usage estimate is uncalibrated"
fresh 99
turn "$(ago 60)" u1 claude-opus-5-5 1000000 > "${UC}/-proj/s1.jsonl"
printf '2026-11-12T12:00Z 30 20\n' > "${READING}"
poll SWARM_USAGE_EVERY=600
check "a malformed reading: the poll that reads the logs warns, naming its line" "${BAD}|1" "${OUT}|${RC}"
poll SWARM_USAGE_EVERY=600
check "a malformed reading: a second poll inside SWARM_USAGE_EVERY does not" "|1" "${OUT}|${RC}"
poll
check "a malformed reading: a poll past it warns again" "${BAD}|1" "${OUT}|${RC}"

# --- Through the binary: usage_line runs _usage-estimate from binary_exe's path under within, so
# SWARMDEV_BIN names a wrapper here. It logs each _usage-estimate call and runs the real binary, or, with
# ${ROOT}/hang there, starts a child that would outlive it and then hangs.
WRAP="${ROOT}/swarm-wrap"
{
  printf '#!/bin/sh\nR=%q; REAL=%q\n' "${ROOT}" "${SWARMDEV_BIN}"
  cat <<'STUB'
if [ "$1" = _usage-estimate ]; then
  echo "$1" >> "${R}/wrap-calls"
  if [ -f "${R}/hang" ]; then
    # The child holds none of the poll's streams, so a child within leaves fails the check below, not the file.
    sleep 600 < /dev/null > /dev/null 2>&1 &
    echo $! > "${R}/child.pid"
    exec sleep 600
  fi
fi
exec "${REAL}" "$@"
STUB
} > "${WRAP}"
chmod +x "${WRAP}"
# A reading of this week, an hour ago with the reset three days off, and turns only before it: the reading
# is the base, 30% of the week and 20% of Fable's limit, with no spend since, so the line prints at 25%
# wherever the week's edge falls.
fresh 25
{
  turn "$(ago 5400)" b1 claude-opus-5-5 1000000                       # 4 USD before the reading
  turn "$(ago 4800)" b2 claude-fable-5-2 1000000                      # 10 USD before it
} > "${UC}/-proj/s1.jsonl"
python3 -c 'import datetime; n = datetime.datetime.now(datetime.timezone.utc); f = "%Y-%m-%dT%H:%M:%SZ"
print((n - datetime.timedelta(hours=1)).strftime(f), (n + datetime.timedelta(days=3)).strftime(f), 30, 20)' > "${READING}"
read -r at resets _ < "${READING}"
at="${at:0:16}+00:00"
wk="$(python3 -c 'import datetime, sys; print((datetime.datetime.fromisoformat(sys.argv[1].replace("Z", "+00:00")) - datetime.timedelta(days=7)).date())' "${resets}")"
rm -f "${ROOT}/wrap-calls"
poll SWARMDEV_BIN="${WRAP}"
check "through the binary: the poll runs _usage-estimate once and prints its usage: line" \
  "usage: estimate 30% of the week from ${wk} and 20% of Fable's own limit, at or past usage_warn_percent 25 (calibrated ${at}; /usage is the truth), ${TAIL}|0|_usage-estimate" \
  "${OUT}|${RC}|$(cat "${ROOT}/wrap-calls" 2>/dev/null)"

# A _usage-estimate that hangs: within KILLs its process group after USAGE_WAIT (60 s), the child it left
# too, and the poll warns with exit 142 and prints no usage: line. The same reading and turns as above, so
# an estimate that did not hang would print one.
fresh 25
{
  turn "$(ago 5400)" h1 claude-opus-5-5 1000000
  turn "$(ago 4800)" h2 claude-fable-5-2 1000000
} > "${UC}/-proj/s1.jsonl"
python3 -c 'import datetime; n = datetime.datetime.now(datetime.timezone.utc); f = "%Y-%m-%dT%H:%M:%SZ"
print((n - datetime.timedelta(hours=1)).strftime(f), (n + datetime.timedelta(days=3)).strftime(f), 30, 20)' > "${READING}"
: > "${ROOT}/hang"
t0="${SECONDS}"; poll SWARMDEV_BIN="${WRAP}"; took=$((SECONDS - t0))
rm -f "${ROOT}/hang"
check "a hung estimate: the poll warns with exit 142 and prints no usage: line" \
  "warning: wait --lead could not read the usage estimate (exit 142), so this poll has no usage: line|1" "${OUT}|${RC}"
check "a hung estimate: the poll ends within USAGE_WAIT and 5 s" "yes" "$( (( took <= 65 )) && echo yes || echo "no, ${took} s")"
child="$(cat "${ROOT}/child.pid" 2>/dev/null)" || child=""
gone=no
if [[ -n "${child}" ]]; then
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    ps -p "${child}" > /dev/null 2>&1 || { gone=yes; break; }
    sleep 0.2
  done
fi
check "a hung estimate: the child it started is gone after" "yes started" "${gone} ${child:+started}"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
