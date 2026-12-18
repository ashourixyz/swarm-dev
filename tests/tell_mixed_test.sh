#!/usr/bin/env bash
# tell_mixed_test.sh — bash's tell and the binary's tell (cmd/swarm/tell.go) on one project share the
# queue's lock, note_lock on .swarm/tells/<name>.lock. Two tells of one kind to a busy agent each queue
# under that lock, reading the kind's .sent there (tell_newer_sent, NewerSent). Here .sent is a FIFO, so
# the sender inside the lock stalls on it until the test writes it, with no test hook added. While the
# first sender stalls, the test puts a fresh FIFO at .sent and starts the second: that one must wait on
# the lock, so it never opens the fresh FIFO until the first has queued and let the lock go. Then it
# enters, stalls in turn, and once let go, queues past the first. Both orders are run: bash then the Go,
# and the Go then bash. The Go runs through a copy of the plugin with bin/ported/tell, so main hands it
# the frame as it would on the switch. Each tell ends queued, its events.tsv line whole, and the queue
# holds the second tell, whole.
# herdr and claude are stubs on PATH: herdr lists b1 working in pane w:9, and Claude Code reads its
# session busy.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SWARM="${HERE}/../bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export HOME="${ROOT}/home" CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/claude-config/projects"
export CLAUDE_STUB_AGENTS="${ROOT}/claude.json"
mkdir -p "${HOME}" "${ROOT}/bin" "${CLAUDE_PROJECTS_DIR}"
cp "${HERE}/claude_stub.sh" "${ROOT}/bin/claude"
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

cat > "${ROOT}/bin/herdr" <<'EOF'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"b1","agent_status":"working","pane_id":"w:9"}]}}' ;;
  "agent get") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  *) exit 1 ;;
esac
EOF
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/claude"
echo '[{"sessionId": "sb", "status": "busy"}]' > "${ROOT}/claude.json"

# The Go sender: a copy of the plugin whose dispatch hands tell to the binary.
COPY="${ROOT}/plugin"; mkdir -p "${COPY}"
cp -R "${HERE}/../bin" "${HERE}/../.claude-plugin" "${COPY}/"; copy_lists "${HERE}/.." "${COPY}"
: > "${COPY}/bin/ported/tell"

p="${ROOT}/proj"
Q="${p}/.swarm/tells"
mkdir -p "${p}/.claude/swarm" "${p}/docs/epics" "${p}/docs/stories" "${p}/.swarm/state"
: > "${p}/.claude/swarm/config"
git -C "${p}" init -q
echo "w:9 b1" > "${p}/.swarm/state/b1"
printf '2026-10-27\tcode\tb1\tclaude\topus\thigh\tsb\n' > "${p}/.swarm/agents.tsv"
printf 'the bash tell\nits second line\n' > "${ROOT}/bash.md"
printf 'the go tell\nits second line\n' > "${ROOT}/go.md"

# HOLD <fifo> <ready> <go>: wait (20 s at most) until a process reads <fifo>, open it for writing then,
# touch <ready>, and once <go> is there write 0 and a newline, which the reader takes as .sent, and close.
# shellcheck disable=SC2016 # a perl program: its $ are perl variables
HOLD='use Fcntl; my ($f, $ready, $go) = @ARGV; my $end = time + 20; my $w;
  until (sysopen($w, $f, O_WRONLY | O_NONBLOCK)) { exit 1 if time > $end; select(undef, undef, undef, 0.05); }
  fcntl($w, F_SETFL, fcntl($w, F_GETFL, 0) & ~O_NONBLOCK) or exit 1;
  open(my $r, ">", $ready) or exit 1; close $r;
  until (-e $go) { exit 1 if time > $end + 20; select(undef, undef, undef, 0.05); }
  syswrite($w, "0\n"); close $w;'
# reading <fifo>: exit 0 when some process has it open for reading, or waits to.
reading() { perl -e 'use Fcntl; sysopen(my $w, $ARGV[0], O_WRONLY | O_NONBLOCK) ? exit 0 : exit 1' "$1"; }

# send <bash|go> <out>: one tell to b1 from that sender, its output in <out>; the queue checks it starts
# sleep long, so the stage ends before they look.
send() {
  local sh="${SWARM}"; [[ "$1" == bash ]] || sh="${COPY}/bin/swarm.sh"
  (cd "${p}" && env -u SWARM_PROJECT -u HERDR_PANE_ID -u SWARM_TELL_QUEUED HERDR_ENV=1 SWARM_NOTE_WAKE_SECS=600 \
    PATH="${ROOT}/bin:${PATH}" bash "${sh}" tell b1 nudge "${ROOT}/$1.md" > "$2" 2>&1)
}

# waitfor <path>: 20 s at most for <path> to be there.
waitfor() { local i; for ((i = 0; i < 200; i++)); do [[ -e "$1" ]] && return 0; sleep 0.1; done; return 1; }

# stage <first> <second>: the first sender takes the lock and stalls in it, the second must wait for it.
stage() {
  local first="$1" second="$2" a b h1 h2 i early="no" waited="no" order="" s="${ROOT}/$1-$2"
  mkdir -p "${s}"; rm -rf "${Q}" "${p}/.swarm/events.tsv"; mkdir -p "${Q}"
  mkfifo "${Q}/b1.nudge.sent"
  send "${first}" "${s}/first" & a=$!
  perl -e "${HOLD}" "${Q}/b1.nudge.sent" "${s}/ready1" "${s}/go1" & h1=$!
  waitfor "${s}/ready1" || { check "${first} then ${second}: the first takes the lock and reads .sent" yes no; kill "${a}" "${h1}" 2>/dev/null || true; return; }
  [[ -d "${Q}/b1.lock" ]] || check "${first} then ${second}: the first reads .sent under the lock" yes no
  # The first holds the old FIFO open; a fresh one at .sent is what the second would read.
  rm -f "${Q}/b1.nudge.sent"; mkfifo "${Q}/b1.nudge.sent"
  send "${second}" "${s}/second" & b=$!
  # 3 s of looks, inside the 5 s the second waits on the lock before it gives up.
  for ((i = 0; i < 15; i++)); do
    if reading "${Q}/b1.nudge.sent"; then early=yes; break; fi
    sleep 0.2
  done
  if kill -0 "${b}" 2>/dev/null; then waited=yes; fi
  check "${first} then ${second}: the ${second} sender does not enter while the ${first} holds the lock" "no|yes" "${early}|${waited}"
  # The first lets the lock go once go1 is there; the second enters (reads the fresh FIFO) after that.
  perl -e "${HOLD}" "${Q}/b1.nudge.sent" "${s}/ready2" "${s}/go2" & h2=$!
  sleep 0.5
  if [[ -e "${s}/ready2" ]]; then order=early; else order=held; fi
  : > "${s}/go1"
  if waitfor "${s}/ready2"; then order="${order}|entered"; fi
  check "${first} then ${second}: the ${second} enters only once the ${first} let the lock go" "held|entered" "${order}"
  wait "${a}" || true
  : > "${s}/go2"
  wait "${b}" || true
  wait "${h1}" "${h2}" 2>/dev/null || true
  local q="queued: b1 (busy); delivered when its turn ends, so do not tell it again"
  check "${first} then ${second}: both tells end queued" "${q}|${q}" "$(cat "${s}/first")|$(cat "${s}/second")"
  check "${first} then ${second}: both events.tsv lines are whole" "tell:nudge b1 ${q}|tell:nudge b1 ${q}" \
    "$(no_version < "${p}/.swarm/events.tsv" | awk -F'\t' '{ printf "%s%s %s %s", (NR > 1 ? "|" : ""), $2, $3, $5 }')"
  check "${first} then ${second}: the queue holds the ${second} tell, whole" "b1 w:9 conductor|the ${second} tell|its second line" \
    "$(sed -E '1s/ [0-9]+$//' "${Q}/b1.nudge" | paste -sd'|' -)"
  # The one queue check the first tell started sleeps on; end it, and its group.
  read -r _ _ pid < "${Q}/b1.later" 2>/dev/null || pid=""
  [[ ! "${pid}" =~ ^[0-9]+$ ]] || kill "${pid}" 2>/dev/null || true
}

stage bash go
stage go bash

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
