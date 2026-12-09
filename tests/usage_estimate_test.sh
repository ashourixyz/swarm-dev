#!/usr/bin/env bash
# usage_estimate_test.sh — the usage estimate wait --lead warns on, over fixture session logs under a
# stand-in projects directory (never the real ~/.claude/projects): the week's share and Fable's, calibrated
# against a /usage reading, with Fable weighted apart from Opus. A turn before the week's start is left out
# and a turn logged on two lines counts once. Without a reading, or with a malformed one (which warns),
# every model counts at its price alone; a 0% Fable reading keeps Fable's guess, and a reading of this week
# with no logs before it is the base the later spend adds to.
# What a person sees is read from one `swarm.sh wait --lead 0` poll at a time, with usage_warn_percent set:
# its usage: line, its warning, and the lead's usage-at, usage-pending and usage-warned files. Those polls run
# on the real clock, so each case keeps clear of the week's edge. The cases that need a fixed clock are in
# one block at the end.
# herdr is a stub that lists no agent; gh is a stub that fails, and the project has no origin to read.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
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

# --- The cases that need a fixed clock: usage_estimate.py run directly with --now. The Go port moves them
# into Go tests, and the block goes with the Python.
EST="${REPO}/bin/lib/usage_estimate.py"
C="${ROOT}/projects"; mkdir -p "${C}/-proj/s1/subagents"
{
  turn 2026-11-09T12:00:00.000Z old claude-opus-5-5 10000000          # before the week (from 2026-11-10 09:00)
  turn 2026-11-11T10:00:00.000Z o1 claude-opus-5-5 1000000            # 4 USD before the reading
  turn 2026-11-11T10:00:00.500Z o1 claude-opus-5-5 1000000            # the same turn's second line
  printf '{"timestamp":"2026-11-11T10:30:00.000Z","type":"user","message":{"content":"no usage here"}}\n'
  turn 2026-11-11T11:00:00.000Z f1 claude-fable-5-2 1000000           # 10 USD before the reading
  turn 2026-11-13T10:00:00.000Z o2 claude-opus-5-5 1000000            # 4 USD after it
} > "${C}/-proj/s1.jsonl"
{
  turn 2026-11-13T11:00:00.000Z f2 claude-fable-5-2 1000000                # 10 USD after it, in a subagent's log
  turn 2026-11-13T12:00:00.000Z f3 claude-fable-5-2 1000000                # and 10 more: the mix moves to Fable
} > "${C}/-proj/s1/subagents/a.jsonl"
R="${ROOT}/reading"
printf '# /usage on 2026-11-12\n2026-11-12T12:00Z 2026-11-17T09:00Z 30 20\n' > "${R}"
est() { python3 "${EST}" "${C}" --now 2026-11-14T12:00Z "$@"; }
field() { python3 -c 'import json,sys; d=json.load(sys.stdin); print(eval(sys.argv[1], {"d": d}))' "$1"; }

# The JSON form's exact figures, on the calibrated case's sums: 68% and 60%.
out="$(est --reading "${R}")"
check "the calibrated week's share" "68.0" "$(field 'd["week"]' <<< "${out}")"
check "the calibrated Fable share" "60.0" "$(field 'd["fable"]' <<< "${out}")"
check "Fable's weight in the week is fitted apart from Opus's" "0.8 5.5" "$(field '"%g %g" % (d["weight"]["fable"], d["weight"]["other"])' <<< "${out}")"
check "Fable's weight differs from Opus's" "True" "$(field 'd["weight"]["fable"] != d["weight"]["other"]' <<< "${out}")"
check "the week starts a week before the reading's reset" "2026-11-10T09:00+00:00" "$(field 'd["week_start"]' <<< "${out}")"
check "it names the reading it is calibrated on" "2026-11-12T12:00+00:00" "$(field 'd["calibrated"]' <<< "${out}")"

# Without a reading: the week from Monday 00:00 UTC (2026-11-09), so the first Opus turn counts too, and
# every model at its price against 2000 USD and 800 USD: (40 + 8 + 30) / 20 and 30 / 8.
out="$(est)"
check "uncalibrated, the week's share counts every model at its price" "3.9" "$(field 'd["week"]' <<< "${out}")"
check "uncalibrated, Fable's share" "3.8" "$(field 'd["fable"]' <<< "${out}")"
check "uncalibrated, Fable weighs as Opus does" "True" "$(field 'd["weight"]["fable"] == d["weight"]["other"]' <<< "${out}")"
check "uncalibrated, it says so" "None" "$(field 'd["calibrated"]' <<< "${out}")"

# A 0% reading for Fable fits it no weight, so Fable keeps its guessed limit (800 USD) rather than counting
# for nothing: the 20 USD on Fable since the reading add 20 / 8 = 2.5% of its limit to the 0%, and it weighs
# 0.4 x 100 / 800 = 0.05 of the week per USD.
printf '2026-11-12T12:00Z 2026-11-17T09:00Z 30 0\n' > "${R}.zero"
out="$(est --reading "${R}.zero")"
check "a 0% Fable reading keeps Fable counting" "2.5 0.05" "$(field '"%g %g" % (d["fable"], d["weight"]["fable"])' <<< "${out}")"

# A reading of this week with no logs before it (a new machine, pruned logs) is still the base: 90% and 20%,
# plus every turn since at the guessed weights, 38 / 20 and 30 / 8.
printf '2026-11-11T09:30Z 2026-11-17T09:00Z 90 20\n' > "${R}.early"
check "a reading with no logs before it is the base the spend adds to" "91.9 23.8" "$(est --reading "${R}.early" | field '"%g %g" % (d["week"], d["fable"])')"

printf '2026-11-12T12:00Z 30 20\n' > "${R}.bad"
check "a malformed reading leaves the estimate uncalibrated" "3.9" "$(est --reading "${R}.bad" 2>/dev/null | field 'd["week"]')"

# --warn: a line leaves the time of its estimate (--now) for wait --lead to record once the line has printed,
# so a read that runs past the reset holds only the week it estimated.
S="${ROOT}/state"
check "--warn: a share past the percent prints the line" "usage: estimate 68% of the week from 2026-11-10 and 60% of Fable's own limit" \
  "$(est --warn 60 --state "${S}" --reading "${R}" | cut -d, -f1)"
check "--warn: and leaves its estimate's time pending" "$(python3 -c 'import datetime; print(datetime.datetime(2026, 11, 14, 12, tzinfo=datetime.timezone.utc).timestamp())')" "$(cat "${S}/usage-pending" 2>/dev/null)"
# At the reset (2026-11-17 09:00 UTC): a line estimated a quarter second before it holds only that week, so
# once wait --lead records it, the first read after the reset prints the new week's line.
rm -rf "${S}"
turn 2026-11-17T09:00:00.050Z f4 claude-fable-5-2 1000000 > "${C}/-proj/s2.jsonl"   # the new week's first turn
est --warn 1 --state "${S}" --reading "${R}" --now 2026-11-17T08:59:59.750Z > /dev/null
mv "${S}/usage-pending" "${S}/usage-warned"
check "--warn: a line a quarter second before the reset holds that week" "" "$(est --warn 1 --state "${S}" --reading "${R}" --now 2026-11-17T08:59:59.900Z)"
check "--warn: and not the next" "usage: estimate" "$(est --warn 1 --state "${S}" --reading "${R}" --now 2026-11-17T09:00:00.100Z | cut -c1-15)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
