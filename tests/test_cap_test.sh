#!/usr/bin/env bash
# test_cap_test.sh — ~/.swarm/test-cap caps the top-level make test runs that go at once on a
# machine, HOME here being a temp dir. With no cap file a run passes and makes nothing under
# ~/.swarm; an empty file or 0 is no cap either, and anything else, a number too big for bash
# included, stops the run before any test, as does a cap file that is a directory or unreadable.
# With a cap of 1, two runs started together from two projects never overlap. A run that finds the
# slot held by a live run says it waits, naming that run's PID and slot, starts no perl while it is
# blocked, and starts its test only once that run has ended, though its TZ is not the holder's; so
# does a top-level run with TEST_RUNS_LOG set empty, and one whose TEST_SH_RUN names a gone run or a
# zombie. A run that took a slot logs how long it waited, beside its runs log. A slot whose PID is dead, a zombie or taken by another process since, an empty one and one
# holding only a hidden file are taken at once; one that is a file, or that the run cannot read or
# clear, stops the run, naming it, as does a take with no perl, or no ps to read start times with,
# while a live holder ps cannot describe, or whose file cannot be read, still holds. A run that
# loses the take twice runs all the same, saying nothing; one that loses it once and then finds the
# slot held names the real holder; one whose take keeps failing with a slot free says once which
# slot and why, and keeps trying. A live run whose path holds " --one " still holds its slot. A gone
# run's .new.<pid> is removed, and an interrupted run frees its slot. Under a cap, a run whose
# checkout sets max_load also waits, taking no slot, while the stub load per core is over it, checks it
# on every pass, and logs only its wait for a slot; max_load off or unset, no cap, a nested run, a run
# in make test-docker and a max_load that is no positive number (named once) hold nothing. And every tests/*_test.sh that
# starts a top-level run (TEST_RUNS_LOG unset or set to a file, or TEST_SH_RUN unset) exports HOME
# under its own mktemp root, so a cap in the real HOME never gates it.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${ROOT}" ] || { echo "mktemp -d failed" >&2; exit 1; }
pids=()
trap 'for p in "${pids[@]+"${pids[@]}"}"; do kill "${p}" 2>/dev/null || true; done; { wait; } 2>/dev/null; stop_test_group; chmod -R u+rwx "${ROOT}" 2>/dev/null; rm -rf "${ROOT}"' EXIT
# The runs build with go's cache under the real HOME, as tests/runner_binary_test.sh does. A run
# whose ps cannot say the outer run is going builds ./cmd/swarm itself, and from an empty cache under
# the HOME below that build alone can take most of the 30 s finish allows.
GOCACHE="$(go env GOCACHE)"; export GOCACHE
export HOME="${ROOT}/home"
mkdir -p "${HOME}"
fails=0 fin=""
check() { # <name> <output> <exact expected output>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}

# start <project> <out> <file>... — scripts/test.sh on the files from <project>, a top-level run (no
# TEST_SH_RUN, or RUNMARK's when set) that logs to that project's own .swarm/test-runs.tsv, or to
# RUNLOG when set, even empty; in the background, its output in <out>; $! is its PID.
start() {
  local p="${ROOT}/$1" out="$2"
  local -a mark=()
  shift 2
  mkdir -p "${p}"
  [[ -z "${RUNMARK+x}" ]] || mark=(TEST_SH_RUN="${RUNMARK}")
  (cd "${p}" && exec env -u TEST_SH_RUN "${mark[@]+"${mark[@]}"}" TEST_RUNS_LOG="${RUNLOG-${p}/.swarm/test-runs.tsv}" JOBS=2 bash "${REPO}/scripts/test.sh" "$@" > "${out}" 2>&1) &
}
# lstart <pid> — that process's start time as test.sh records it: ps's, in UTC, one space between words.
lstart() { local -a w; read -r -a w <<< "$(TZ=UTC LC_ALL=C ps -ww -o lstart= -p "$1")"; echo "${w[*]}"; }
# as_root — 0 when this runs as root, whom no file mode keeps out.
as_root() { [[ "$(id -u)" -eq 0 ]]; }
# finish <pid> — set fin to that run's exit status, or to "hung" (and stop it) when it runs past 30 s.
# Not in a $(...): only the shell that started the run can wait for it.
finish() {
  local i
  for ((i = 0; i < 300; i++)); do
    kill -0 "$1" 2>/dev/null || { wait "$1" && fin=0 || fin=$?; return 0; }
    sleep 0.1
  done
  kill "$1" 2>/dev/null; wait "$1" 2>/dev/null || true; fin=hung
}
# until_there <grep -E pattern> <file> — wait for a line that matches, 30 s at most. soon — the same,
# failing quietly, where the check after it says what went wrong.
until_there() { for _ in $(seq 300); do grep -qE "$1" "$2" 2>/dev/null && return 0; sleep 0.1; done; echo "FAIL no '$1' in $2"; exit 1; }
soon() { for _ in $(seq 300); do grep -qE "$1" "$2" 2>/dev/null && return 0; sleep 0.1; done; return 1; }
slots="${HOME}/.swarm/test-slots"
# plant [pid] — slot 1 naming that PID (a directory with a file named by it, holding a start time
# long past), or empty with none, over whatever an earlier case that failed left.
plant() { rm -rf "${slots}/1"; mkdir -p "${slots}/1"; [[ -z "${1:-}" ]] || echo "Thu Jan  1 00:00:00 1970" > "${slots}/1/$1"; }
# hold <name> <go> — a test that writes "start <name>", holds until <go> is there (30 s at most), then
# writes "end <name>". mark <name> — one that writes <name>.
# shellcheck disable=SC2016 # the stubs' own shell expands these
hold() { printf '#!/usr/bin/env bash\necho "start %s" >> "%s/order"\nfor _ in $(seq 300); do [ -e "%s" ] && break; sleep 0.1; done\necho "end %s" >> "%s/order"\n' "$1" "${ROOT}" "$2" "$1" "${ROOT}" > "${ROOT}/$1_test.sh"; }
mark() { printf '#!/usr/bin/env bash\necho "%s" >> "%s/order"\n' "$1" "${ROOT}" > "${ROOT}/$1_test.sh"; }
# A ps first on a run's PATH (the same dir): with NO_PS set it fails, as a ps that cannot read
# processes does; with NO_PS_STAT set only when asked for a process's state, as test.sh's holder
# check does; else it is the real ps.
REAL_PS="$(command -v ps)"; export REAL_PS
mkdir -p "${ROOT}/fakeperl"
cat > "${ROOT}/fakeperl/ps" <<'STUB'
#!/usr/bin/env bash
[ -z "${NO_PS:-}" ] || exit 1
case " $* " in *stat=*) [ -z "${NO_PS_STAT:-}" ] || exit 1 ;; esac
exec "${REAL_PS}" "$@"
STUB
chmod +x "${ROOT}/fakeperl/ps"
# A perl first on a run's PATH: it logs each call to PERL_LOG; while LOSE_FILE counts above 0 it
# counts down and fails saying so, as a take that lost a race does, first writing LOSE_MARK and
# waiting for LOSE_UNTIL to hold something (30 s at most) when they are set; with NO_PERL set it
# fails as a missing perl does (127); else it is the real perl.
REAL_PERL="$(command -v perl)"; export REAL_PERL
mkdir -p "${ROOT}/fakeperl"
cat > "${ROOT}/fakeperl/perl" <<'STUB'
#!/usr/bin/env bash
[ -z "${PERL_LOG:-}" ] || echo call >> "${PERL_LOG}"
[ -z "${NO_PERL:-}" ] || { echo "perl: command not found" >&2; exit 127; }
n="$(cat "${LOSE_FILE:-/dev/null}" 2>/dev/null)"
if [ "${n:-0}" -gt 0 ]; then
  echo $((n - 1)) > "${LOSE_FILE}"
  if [ -n "${LOSE_MARK:-}" ]; then
    echo lost > "${LOSE_MARK}"
    for _ in $(seq 300); do [ -n "$(ls -A "${LOSE_UNTIL}" 2>/dev/null)" ] && break; sleep 0.1; done
  fi
  echo "rename refused by the test's perl" >&2
  exit 1
fi
exec "${REAL_PERL}" "$@"
STUB
chmod +x "${ROOT}/fakeperl/perl"
FAKE_PATH="${ROOT}/fakeperl:${PATH}"
# left — what is left in the slots dir, hidden entries too, or empty.
left() {
  local f out=""
  [[ -d "${slots}" ]] || { echo "no slots dir"; return 0; }
  for f in "${slots}"/* "${slots}"/.[!.]*; do [[ -e "${f}" ]] && out+="${f##*/} "; done
  echo "${out:-empty}"
}

printf '#!/usr/bin/env bash\nexit 0\n' > "${ROOT}/pass_test.sh"
start p0 "${ROOT}/p0.out" "${ROOT}/pass_test.sh"; finish $!
check "with no cap file a run passes and makes nothing under ~/.swarm" "${fin}|$(ls -A "${HOME}")" "0|"

# capped <value> — with the cap file holding <value> (none at all for ''): "no cap" when a run passes
# and makes no slots dir, "refused" when it exits 1 saying why before its test runs.
capped() {
  mkdir -p "${HOME}/.swarm"
  if [[ -z "$1" ]]; then : > "${HOME}/.swarm/test-cap"; else printf '%s\n' "$1" > "${HOME}/.swarm/test-cap"; fi
  start p0 "${ROOT}/p0.out" "${ROOT}/pass_test.sh"; finish $!
  if [[ "${fin}" == 0 && ! -e "${slots}" ]]; then echo "no cap"
  elif [[ "${fin}" == 1 ]] && grep -qF "test-cap holds '$1', not a whole number" "${ROOT}/p0.out" && ! grep -q '^run ' "${ROOT}/p0.out"; then echo refused
  else echo "${fin}: $(cat "${ROOT}/p0.out")"; fi
}
check "an empty cap file and 0 are no cap; x, -1, 01, 1.5, 1 2 and 2^63 are refused before any test runs" \
  "$(capped '')|$(capped 0)|$(capped x)|$(capped -1)|$(capped 01)|$(capped 1.5)|$(capped '1 2')|$(capped 9223372036854775808)" \
  "no cap|no cap|refused|refused|refused|refused|refused|refused"
# A cap file that is a directory, or one it cannot read (mode 000), stops the run, naming it.
unread="test.sh: cannot read ${HOME}/.swarm/test-cap, which must be a file holding a whole number of runs; fix it or remove it"
rm -f "${HOME}/.swarm/test-cap"; mkdir "${HOME}/.swarm/test-cap"
start p0 "${ROOT}/p0.out" "${ROOT}/pass_test.sh"; finish $!
check "a cap file that is a directory stops the run with an error naming it" "${fin}|$(cat "${ROOT}/p0.out")" "1|${unread}"
rmdir "${HOME}/.swarm/test-cap"; echo 1 > "${HOME}/.swarm/test-cap"
if as_root; then echo "skip a cap file it cannot read: as root, mode 000 keeps nothing out"; else
  chmod 000 "${HOME}/.swarm/test-cap"
  start p0 "${ROOT}/p0.out" "${ROOT}/pass_test.sh"; finish $!
  check "a cap file it cannot read stops the run with an error naming it" "${fin}|$(cat "${ROOT}/p0.out")" "1|${unread}"
  chmod 600 "${HOME}/.swarm/test-cap"
fi

echo 1 > "${HOME}/.swarm/test-cap"
# Two runs started together from two projects: whichever starts its test first writes start, holds
# until the other run says it waits (20 s at most), then writes end.
# shellcheck disable=SC2016 # the stub's own shell expands it
printf '#!/usr/bin/env bash\necho start >> "%s/order"\nfor _ in $(seq 200); do grep -qs waiting "%s/p1.out" "%s/p2.out" && break; sleep 0.1; done\necho end >> "%s/order"\n' \
  "${ROOT}" "${ROOT}" "${ROOT}" "${ROOT}" > "${ROOT}/turn_test.sh"
start p1 "${ROOT}/p1.out" "${ROOT}/turn_test.sh"; r1=$!; pids+=("${r1}")
start p2 "${ROOT}/p2.out" "${ROOT}/turn_test.sh"; r2=$!; pids+=("${r2}")
finish "${r1}"; f1="${fin}"; finish "${r2}"; f2="${fin}"
check "with a cap of 1, two runs started together from two projects never overlap, one waiting, and leave no slot" \
  "$(tr '\n' ' ' < "${ROOT}/order")|${f1} ${f2}|$(cat "${ROOT}/p1.out" "${ROOT}/p2.out" | grep -c '^test.sh: waiting for a slot')|$(left)" \
  "start end start end |0 0|1|empty"

# A slot held by a live run H: W says it waits, naming H's PID and slot, starts no perl while it is
# blocked, and starts its test only after H has ended, though its TZ is not H's. W2, a top-level run
# with TEST_RUNS_LOG set empty, waits the same.
: > "${ROOT}/order"
hold H "${ROOT}/goH"; mark W; mark W2
TZ=UTC start p3 "${ROOT}/h.out" "${ROOT}/H_test.sh"; rh=$!; pids+=("${rh}")
until_there '^start H$' "${ROOT}/order"
# W's COLUMNS is narrow: procps' ps cuts a command line there unless told not to.
TZ=Asia/Tokyo COLUMNS=20 PATH="${FAKE_PATH}" PERL_LOG="${ROOT}/w.perl" start p4 "${ROOT}/w.out" "${ROOT}/W_test.sh"; rw=$!; pids+=("${rw}")
RUNLOG='' start p5 "${ROOT}/w2.out" "${ROOT}/W2_test.sh"; rw2=$!; pids+=("${rw2}")
soon '^test.sh: waiting' "${ROOT}/w.out" || true
soon '^test.sh: waiting' "${ROOT}/w2.out" || true
sleep 2   # two polls, so a run that only said it waits would have started its test by now
before="$(tr '\n' ' ' < "${ROOT}/order")|$(if [[ -e "${ROOT}/w.perl" ]]; then wc -l < "${ROOT}/w.perl" | tr -d ' '; else echo 0; fi)"
waits="test.sh: waiting for a slot, as ${HOME}/.swarm/test-cap allows 1 run(s) at once: PID ${rh} holds ${slots}/1. A slot frees when its run ends; the wait has no time limit, so to free one by hand, rm -r it."
touch "${ROOT}/goH"
finish "${rh}"; fh="${fin}"; finish "${rw}"; fw="${fin}"; finish "${rw2}"; fw2="${fin}"
# after <name> — yes when <name>'s line comes after "end H".
after() { awk -v n="$1" '$0 == "end H" { e = NR } $0 == n { w = NR } END { print (e && w > e) ? "yes" : "no" }' "${ROOT}/order"; }
check "a slot held by a live run: the run says it waits, naming the run and its slot, starts no perl while blocked, and runs its test only after that run ends" \
  "$(head -1 "${ROOT}/w.out")|${before}|${fh} ${fw}|$(after W)" "${waits}|start H |0|0 0|yes"
check "a top-level run with TEST_RUNS_LOG set empty waits on the cap too" "$(head -1 "${ROOT}/w2.out")|${fw2}|$(after W2)|$(left)" "${waits}|0|yes|empty"
# W, which waited at least the 2 s above for H's slot, logs that wait, the cap and its branch in the
# test-waits.tsv beside its runs log; H, which took the slot at once, logs a wait under 2 s. W2, with
# no runs log, logs none.
# waited <log> <pid> — that run's line in <log>: long for a wait of 2 s or more, else short, then its cap and branch.
waited() { awk -F'\t' -v OFS=, -v pid="$2" 'NF == 5 && $5 == pid { print ($2 >= 2 ? "long" : "short"), $3, $4 }' "$1" 2>/dev/null || echo none; }
check "a run that waited for a slot logs the wait beside its runs log, and a run with no runs log logs none" \
  "$(waited "${ROOT}/p4/.swarm/test-waits.tsv" "${rw}")|$(waited "${ROOT}/p3/.swarm/test-waits.tsv" "${rh}")|$(ls -A "${ROOT}/p5")" "long,1,-|short,1,-|"

# A slot whose PID is dead is taken back at once: no wait, and nothing left behind, not even aside.
sleep 0 & dead=$!; wait "${dead}"
plant "${dead}"
start p6 "${ROOT}/p6.out" "${ROOT}/pass_test.sh"; finish $!
check "a slot whose PID is dead is taken back: the run passes without waiting and leaves no slot" \
  "${fin}|$(grep -c waiting "${ROOT}/p6.out")|$(left)" "0|0|empty"
# So is one whose PID another process has taken since (here a sleep), which started later.
sleep 60 & other=$!; pids+=("${other}")
plant "${other}"
start p6 "${ROOT}/p6.out" "${ROOT}/pass_test.sh"; finish $!
check "a slot whose PID another process has taken since is taken: the run passes without waiting" \
  "${fin}|$(grep -c waiting "${ROOT}/p6.out")|$(left)|$(kill -0 "${other}" 2>/dev/null && echo "sleep alive")" "0|0|empty|sleep alive"
# So is one whose run has died and not been reaped: a zombie, its PID and start time still there.
perl -e '$| = 1; my $p = fork(); if (!$p) { exit 0 } print "$p\n"; sleep 60' > "${ROOT}/zpid" & zparent=$!; pids+=("${zparent}")
until_there '^[0-9]+$' "${ROOT}/zpid"
zpid="$(cat "${ROOT}/zpid")"
for _ in $(seq 50); do [[ "$(ps -o stat= -p "${zpid}" 2>/dev/null)" == Z* ]] && break; sleep 0.1; done
plant "${zpid}"; read -r -a w <<< "$(TZ=UTC LC_ALL=C ps -ww -o lstart= -p "${zpid}")"; echo "${w[*]}" > "${slots}/1/${zpid}"
start p6 "${ROOT}/p6.out" "${ROOT}/pass_test.sh"; finish $!
check "a slot whose run died unreaped (a zombie, PID and start time matching) is taken: the run passes without waiting" \
  "$([[ "$(ps -o stat= -p "${zpid}")" == Z* ]] && echo zombie)|${fin}|$(grep -c waiting "${ROOT}/p6.out")|$(left)" "zombie|0|0|empty"
# A run whose TEST_SH_RUN names a run no longer going is no nested run: with the slot held (here by
# a live sleep, its start time recorded), one naming a PID another process has taken since (a
# start time long past) and one naming the zombie both wait on it.
sleep 120 & lh=$!; pids+=("${lh}")
plant; lstart "${lh}" > "${slots}/1/${lh}"
RUNMARK="${other} Thu Jan 1 00:00:00 1970" start p18 "${ROOT}/p18.out" "${ROOT}/pass_test.sh"; r18=$!; pids+=("${r18}")
RUNMARK="${zpid} $(lstart "${zpid}")" start p19 "${ROOT}/p19.out" "${ROOT}/pass_test.sh"; r19=$!; pids+=("${r19}")
soon '^test.sh: waiting' "${ROOT}/p18.out" || true
soon '^test.sh: waiting' "${ROOT}/p19.out" || true
o="$(grep -c "^test.sh: waiting .*PID ${lh} holds" "${ROOT}/p18.out" || true) $(grep -c "^test.sh: waiting .*PID ${lh} holds" "${ROOT}/p19.out" || true)"
kill "${lh}" 2>/dev/null || true; finish "${r18}"; f18="${fin}"; finish "${r19}"
check "a run whose TEST_SH_RUN names a gone run (a PID taken since, or a zombie) waits on the cap like any top-level run" \
  "${o}|${f18} ${fin}|$(left)" "1 1|0 0|empty"
kill "${zparent}" 2>/dev/null || true
# An empty slot (a run killed while freeing its slot leaves one), and one holding only a hidden file.
plant
start p6 "${ROOT}/p6.out" "${ROOT}/pass_test.sh"; finish $!
o="${fin}|$(grep -c waiting "${ROOT}/p6.out")|$(left)"
plant; : > "${slots}/1/.DS_Store"
start p6 "${ROOT}/p6.out" "${ROOT}/pass_test.sh"; finish $!
check "an empty slot, and one holding only a hidden file, are taken: each run passes without waiting and leaves no slot" \
  "${o} ${fin}|$(grep -c waiting "${ROOT}/p6.out")|$(left)" "0|0|empty 0|0|empty"

# A slot that is no directory (here a file) cannot be taken: the run stops, naming it and its removal.
rm -rf "${slots}/1"; : > "${slots}/1"
start p7 "${ROOT}/p7.out" "${ROOT}/pass_test.sh"; finish $!
check "a slot that is a file stops the run with an error naming the slot and how to remove it, and runs no test" \
  "${fin}|$(cat "${ROOT}/p7.out")" "1|test.sh: ${slots}/1 is no slot this run can use (a directory it can read and write); remove it by hand: rm -r '${slots}/1'"
rm -f "${slots}/1"
# So does one it cannot read (mode 0300, a dead PID inside), and one holding what it cannot remove.
if as_root; then echo "skip a slot it cannot read or clear: as root, file modes keep nothing out"; else
plant "${dead}"; chmod 0300 "${slots}/1"
start p7 "${ROOT}/p7.out" "${ROOT}/pass_test.sh"; finish $!
o="${fin}|$(cat "${ROOT}/p7.out")"
chmod 0700 "${slots}/1"; plant; mkdir "${slots}/1/junk"; : > "${slots}/1/junk/f"; chmod 0500 "${slots}/1/junk"
start p7 "${ROOT}/p7.out" "${ROOT}/pass_test.sh"; finish $!
check "a slot it cannot read, or cannot clear, stops the run with an error naming the slot" "${o} ${fin}|$(cat "${ROOT}/p7.out")" \
  "1|test.sh: ${slots}/1 is no slot this run can use (a directory it can read and write); remove it by hand: rm -r '${slots}/1' 1|test.sh: cannot clear ${slots}/1 of what a gone run left there; remove it by hand: rm -r '${slots}/1'"
chmod 0700 "${slots}/1/junk"; rm -rf "${slots}/1"
fi

# A run that loses the take twice (a run took or freed the slot between its look and its rename)
# looks again and runs, saying nothing of waiting.
echo 2 > "${ROOT}/lose"
PATH="${FAKE_PATH}" LOSE_FILE="${ROOT}/lose" start p8 "${ROOT}/p8.out" "${ROOT}/pass_test.sh"; finish $!
check "a run that loses the take twice in a row still runs, and prints no waiting line" \
  "${fin}|$(cat "${ROOT}/lose")|$(grep -c waiting "${ROOT}/p8.out")|$(left)" "0|0|0|empty"
# One that loses it once, H2 taking the slot meanwhile, then finds it held: one waiting line, naming H2.
echo 1 > "${ROOT}/lose"; : > "${ROOT}/order"; hold H2 "${ROOT}/goH2"
PATH="${FAKE_PATH}" LOSE_FILE="${ROOT}/lose" LOSE_MARK="${ROOT}/lost" LOSE_UNTIL="${slots}/1" start p9 "${ROOT}/p9.out" "${ROOT}/pass_test.sh"; rl=$!; pids+=("${rl}")
until_there '^lost$' "${ROOT}/lost"
start p10 "${ROOT}/h2.out" "${ROOT}/H2_test.sh"; rh2=$!; pids+=("${rh2}")
until_there '^test.sh: waiting' "${ROOT}/p9.out"
said="$(cat "${ROOT}/p9.out")"
touch "${ROOT}/goH2"; finish "${rh2}"; finish "${rl}"
check "a run that loses the take once and then finds the slot held says it waits once, naming the real holder" \
  "${said}|${fin}" "test.sh: waiting for a slot, as ${HOME}/.swarm/test-cap allows 1 run(s) at once: PID ${rh2} holds ${slots}/1. A slot frees when its run ends; the wait has no time limit, so to free one by hand, rm -r it.|0"

# A take that keeps failing with the slot free (here 7 times) says once, after 5, which slot and why,
# and keeps trying; one with no perl to run stops the run, saying so.
echo 7 > "${ROOT}/lose"
PATH="${FAKE_PATH}" LOSE_FILE="${ROOT}/lose" start p15 "${ROOT}/p15.out" "${ROOT}/pass_test.sh"; finish $!
check "a take that keeps failing with a slot free says once which slot and why, keeps trying, and runs" \
  "${fin}|$(grep -c '^test.sh: cannot take' "${ROOT}/p15.out" || true)|$(grep '^test.sh: cannot take' "${ROOT}/p15.out" || true)|$(left)" \
  "0|1|test.sh: cannot take a slot though live runs hold only 0 of 1: ${slots}/1: rename refused by the test's perl. Still trying; if it does not clear, remove that slot by hand: rm -r it.|empty"
PATH="${FAKE_PATH}" NO_PERL=1 start p16 "${ROOT}/p16.out" "${ROOT}/pass_test.sh"; finish $!
check "a take with no perl to run stops the run, saying so, and runs no test" "${fin}|$(cat "${ROOT}/p16.out")|$(left)" \
  "1|test.sh: the cap needs perl to take a slot: perl: command not found|empty"

# A ps that cannot read processes: with no start time for itself a run stops, saying so; one that
# cannot read only the holder's counts the slot held while its PID lives, then takes it.
PATH="${FAKE_PATH}" NO_PS=1 start p20 "${ROOT}/p20.out" "${ROOT}/pass_test.sh"; finish $!
check "a run whose ps gives no start time stops, saying the cap needs ps, and runs no test" "${fin}|$(cat "${ROOT}/p20.out")|$(left)" \
  "1|test.sh: the cap needs ps to tell runs apart, and ps gave no start time for this run|empty"
sleep 120 & lh=$!; pids+=("${lh}")
plant; lstart "${lh}" > "${slots}/1/${lh}"
PATH="${FAKE_PATH}" NO_PS_STAT=1 start p21 "${ROOT}/p21.out" "${ROOT}/pass_test.sh"; r21=$!; pids+=("${r21}")
soon '^test.sh: waiting' "${ROOT}/p21.out" || true
o="$(grep -c "^test.sh: waiting .*PID ${lh} holds" "${ROOT}/p21.out" || true)|$(grep -c '^run ' "${ROOT}/p21.out" || true)"
kill "${lh}" 2>/dev/null || true; finish "${r21}"
check "a live holder that ps cannot describe still holds its slot until it is gone" "${o}|${fin}|$(left)" "1|0|0|empty"
# So does a live holder whose file it cannot read (mode 000; root reads it, and finds it held anyway).
sleep 120 & lh=$!; pids+=("${lh}")
plant; lstart "${lh}" > "${slots}/1/${lh}"; chmod 000 "${slots}/1/${lh}"
start p22 "${ROOT}/p22.out" "${ROOT}/pass_test.sh"; r22=$!; pids+=("${r22}")
soon '^test.sh: waiting' "${ROOT}/p22.out" || true
o="$(grep -c "^test.sh: waiting .*PID ${lh} holds" "${ROOT}/p22.out" || true)|$(grep -c '^run ' "${ROOT}/p22.out" || true)"
kill "${lh}" 2>/dev/null || true; finish "${r22}"
check "a live holder whose slot file cannot be read still holds its slot until it is gone" "${o}|${fin}|$(left)" "1|0|0|empty"

# A live run whose test path holds " --one ", as its jobs' command lines do, still holds its slot.
mkdir -p "${ROOT}/a --one b"; : > "${ROOT}/order"
# shellcheck disable=SC2016 # the stub's own shell expands it
printf '#!/usr/bin/env bash\necho "start H3" >> "%s/order"\nfor _ in $(seq 300); do [ -e "%s/goH3" ] && break; sleep 0.1; done\n' "${ROOT}" "${ROOT}" > "${ROOT}/a --one b/h3_test.sh"
start p13 "${ROOT}/h3.out" "${ROOT}/a --one b/h3_test.sh"; rh3=$!; pids+=("${rh3}")
until_there '^start H3$' "${ROOT}/order"
start p14 "${ROOT}/w3.out" "${ROOT}/pass_test.sh"; rw3=$!; pids+=("${rw3}")
soon '^test.sh: waiting' "${ROOT}/w3.out" || true
o="$(grep -c "PID ${rh3} holds ${slots}/1" "${ROOT}/w3.out" || true)|$(grep -c '^run ' "${ROOT}/w3.out" || true)"
touch "${ROOT}/goH3"; finish "${rh3}"; finish "${rw3}"
check "a live run whose path holds ' --one ' still holds its slot: the next run waits on it" "${o}|${fin}|$(left)" "1|0|0|empty"

# A run killed while it waited left its .new.<pid>: the next run removes it.
sleep 0 & dead=$!; wait "${dead}"
mkdir -p "${slots}/.new.${dead}"; : > "${slots}/.new.${dead}/${dead}"
start p11 "${ROOT}/p11.out" "${ROOT}/pass_test.sh"; finish $!
check "a gone run's .new.<pid> is removed by the next run" "${fin}|$(left)" "0|empty"

# An interrupted run (TERM: a background run ignores INT) frees the slot it held.
printf '#!/usr/bin/env bash\necho start >> "%s/order"\nsleep 30\n' "${ROOT}" > "${ROOT}/long_test.sh"
: > "${ROOT}/order"
start p12 "${ROOT}/p12.out" "${ROOT}/long_test.sh"; r5=$!; pids+=("${r5}")
until_there '^start$' "${ROOT}/order"
held="$(cd "${slots}/1" && echo *)"
kill -TERM "${r5}"; finish "${r5}"
check "an interrupted run frees the slot it held" "${held}|${fin}|$(left)" "${r5}|143|empty"

# The load gate. uptime and getconf first on a run's PATH: uptime gives the load in LOAD as the
# 1-minute average, and getconf gives 2 CPUs, so no case makes real load.
mkdir -p "${ROOT}/loadbin"
LOAD="${ROOT}/load"
REAL_GETCONF="$(command -v getconf)"; export REAL_GETCONF
# shellcheck disable=SC2016 # the stub's own shell expands it
printf '#!/usr/bin/env bash\necho "10:00  up 1 day, 2 users, load averages: $(cat "%s") 0.00 0.00"\n' "${LOAD}" > "${ROOT}/loadbin/uptime"
# shellcheck disable=SC2016 # the stub's own shell expands it
printf '#!/usr/bin/env bash\n[ "$1" != _NPROCESSORS_ONLN ] || { echo 2; exit 0; }\nexec "${REAL_GETCONF}" "$@"\n' > "${ROOT}/loadbin/getconf"
chmod +x "${ROOT}/loadbin/uptime" "${ROOT}/loadbin/getconf"
LPATH="${ROOT}/loadbin:${PATH}"
# gitproj <name> [max_load] — a git checkout under ROOT whose .claude/swarm/config sets max_load, or
# has no max_load line with none; cfg <name> — that config's path, as the run's git names it.
gitproj() {
  local p="${ROOT}/$1"
  mkdir -p "${p}/.claude/swarm"
  [[ -d "${p}/.git" ]] || git -C "${p}" -c init.defaultBranch=main init -q
  if [[ $# -gt 1 ]]; then printf '# the board\nmax_load = 9\nmax_load = %s   # the last line wins\n' "$2" > "${p}/.claude/swarm/config"; else : > "${p}/.claude/swarm/config"; fi
}
cfg() { echo "$(cd "${ROOT}/$1" && pwd -P)/.claude/swarm/config"; }
# loadline <per core> <load> <cfg> — the line a run prints while the load holds it, max_load being 1.
loadline() { echo "test.sh: waiting for the load to drop before taking a slot: the load per core is $1 ($2 over 2 CPUs), over max_load 1 in $3. The wait has no time limit; to stop it, lower the load or set max_load = off there."; }

# Cap 2, the load at 5.00 per core over max_load 1: the run takes no slot (only its .new.<pid> is
# there), prints the load and max_load, again when the load changes, and runs its test only once the
# load drops.
echo 2 > "${HOME}/.swarm/test-cap"; echo 10.00 > "${LOAD}"; : > "${ROOT}/order"
gitproj l1 1; mark L1
PATH="${LPATH}" start l1 "${ROOT}/l1.out" "${ROOT}/L1_test.sh"; rl1=$!; pids+=("${rl1}")
soon '^test.sh: waiting for the load' "${ROOT}/l1.out" || true
sleep 2   # two polls, so a run the load did not hold would have taken a slot and run its test
o="$(left)|$(tr '\n' ' ' < "${ROOT}/order")"
echo 12.00 > "${LOAD}"
soon 'per core is 6.00' "${ROOT}/l1.out" || true
echo 1.00 > "${LOAD}"
finish "${rl1}"
check "cap 2, load over max_load: the run takes no slot, names the load and max_load each time they change, and runs only once the load drops" \
  "${o}|$(grep '^test.sh:' "${ROOT}/l1.out" || true)|${fin}|$(tr '\n' ' ' < "${ROOT}/order")|$(left)" \
  ".new.${rl1} ||$(loadline 5.00 10.00 "$(cfg l1)")
$(loadline 6.00 12.00 "$(cfg l1)")|0|L1 |empty"

# Cap 1, a live run H4 holding the slot, the load low: W4 waits for the slot. Then the load rises
# over max_load and H4 ends: W4 takes no slot and runs no test until the load drops again, as it
# checks the load on every pass, not once before its wait.
echo 1 > "${HOME}/.swarm/test-cap"; echo 1.00 > "${LOAD}"; : > "${ROOT}/order"
hold H4 "${ROOT}/goH4"; gitproj w4 1; mark W4
start h4 "${ROOT}/h4.out" "${ROOT}/H4_test.sh"; rh4=$!; pids+=("${rh4}")
until_there '^start H4$' "${ROOT}/order"
PATH="${LPATH}" start w4 "${ROOT}/w4.out" "${ROOT}/W4_test.sh"; rw4=$!; pids+=("${rw4}")
soon '^test.sh: waiting for a slot' "${ROOT}/w4.out" || true
o="$(grep -c '^test.sh: waiting for the load' "${ROOT}/w4.out" || true)"
echo 10.00 > "${LOAD}"
soon '^test.sh: waiting for the load' "${ROOT}/w4.out" || true
touch "${ROOT}/goH4"; finish "${rh4}"
sleep 2   # two polls with the slot free
o+="|$(left)|$(tr '\n' ' ' < "${ROOT}/order")"
echo 1.00 > "${LOAD}"
finish "${rw4}"
check "a run that waits for a slot at low load takes none when it frees while the load is high, and runs once the load drops" \
  "${o}|$(grep -c '^test.sh: waiting for the load' "${ROOT}/w4.out" || true)|${fin}|$(tr '\n' ' ' < "${ROOT}/order")|$(left)" \
  "0|.new.${rw4} |start H4 end H4 |1|0|start H4 end H4 W4 |empty"

# With the load low and a cap of 1, two runs of checkouts that set max_load still never overlap.
: > "${ROOT}/order"; rm -f "${ROOT}/p1.out" "${ROOT}/p2.out"; gitproj c1 1; gitproj c2 1
PATH="${LPATH}" start c1 "${ROOT}/p1.out" "${ROOT}/turn_test.sh"; r1=$!; pids+=("${r1}")
PATH="${LPATH}" start c2 "${ROOT}/p2.out" "${ROOT}/turn_test.sh"; r2=$!; pids+=("${r2}")
finish "${r1}"; f1="${fin}"; finish "${r2}"; f2="${fin}"
check "with the load low and a cap of 1, two runs that set max_load never overlap, one waiting for the slot" \
  "$(tr '\n' ' ' < "${ROOT}/order")|${f1} ${f2}|$(cat "${ROOT}/p1.out" "${ROOT}/p2.out" | grep -c '^test.sh: waiting for a slot')|$(left)" \
  "start end start end |0 0|1|empty"

# A high load holds nothing with max_load = off, with no max_load line, with no cap file, for a nested
# run (TEST_SH_RUN names this test, a run going) and inside make test-docker's container.
# unheld <name> — 0, no line, and an empty slots dir when that run passed with no load line.
unheld() { echo "${fin}|$(grep -c '^test.sh: waiting for the load' "${ROOT}/$1.out" || true)|$(left)"; }
echo 10.00 > "${LOAD}"
gitproj off off; PATH="${LPATH}" start off "${ROOT}/off.out" "${ROOT}/pass_test.sh"; finish $!; o="$(unheld off)"
gitproj none; PATH="${LPATH}" start none "${ROOT}/none.out" "${ROOT}/pass_test.sh"; finish $!; o+=" $(unheld none)"
gitproj dock 1; PATH="${LPATH}" SWARM_IN_DOCKER=1 start dock "${ROOT}/dock.out" "${ROOT}/pass_test.sh"; finish $!; o+=" $(unheld dock)"
gitproj nest 1; PATH="${LPATH}" RUNMARK="$$ $(lstart $$)" start nest "${ROOT}/nest.out" "${ROOT}/pass_test.sh"; finish $!; o+=" $(unheld nest)"
rm -f "${HOME}/.swarm/test-cap"
gitproj nocap 1; PATH="${LPATH}" start nocap "${ROOT}/nocap.out" "${ROOT}/pass_test.sh"; finish $!; o+=" $(unheld nocap)"
echo 1 > "${HOME}/.swarm/test-cap"
check "a high load holds no run with max_load off or unset, in make test-docker, for a nested run, or with no cap file" \
  "${o}" "0|0|empty 0|0|empty 0|0|empty 0|0|empty 0|0|empty"
# A max_load that is no positive number holds nothing, and the run names it once, though it polls
# many times while a live sleep holds the slot.
sleep 120 & lh=$!; pids+=("${lh}")
plant; lstart "${lh}" > "${slots}/1/${lh}"
gitproj bad 0; PATH="${LPATH}" start bad "${ROOT}/bad.out" "${ROOT}/pass_test.sh"; rb=$!; pids+=("${rb}")
soon '^test.sh: waiting for a slot' "${ROOT}/bad.out" || true
sleep 2   # two more polls
kill "${lh}" 2>/dev/null || true; finish "${rb}"
named() { echo "test.sh: max_load in $(cfg "$1") is '$2', not off or a positive number, so the load holds no run"; }
o="${fin}|$(grep -cxF "$(named bad 0)" "${ROOT}/bad.out" || true)|$(grep -c '^test.sh: waiting for the load' "${ROOT}/bad.out" || true)"
for v in x -1 0.0 ''; do
  gitproj bad "${v}"; PATH="${LPATH}" start bad "${ROOT}/bad.out" "${ROOT}/pass_test.sh"; finish $!
  o+=" ${fin}|$(grep -cxF "$(named bad "${v}")" "${ROOT}/bad.out" || true)|$(grep -c '^test.sh: waiting for the load' "${ROOT}/bad.out" || true)"
done
check "a max_load of 0, x, -1, 0.0 or empty holds no run, and the run names it once" "${o}|$(left)" "0|1|0 0|1|0 0|1|0 0|1|0 0|1|0|empty"

# A run the load held for 4 s or more, then a slot for 3 s: its test-waits.tsv line gives the slot's
# seconds alone, at least 2 and at most the seconds from the load's drop to the run's end (1 more for
# the clock's steps), never the 7 or more of the two waits together.
sleep 120 & lh=$!; pids+=("${lh}")
plant; lstart "${lh}" > "${slots}/1/${lh}"; echo 10.00 > "${LOAD}"
gitproj tw 1; PATH="${LPATH}" start tw "${ROOT}/tw.out" "${ROOT}/pass_test.sh"; rtw=$!; pids+=("${rtw}")
soon '^test.sh: waiting for the load' "${ROOT}/tw.out" || true
sleep 4
echo 1.00 > "${LOAD}"; t_drop=${SECONDS}
soon '^test.sh: waiting for a slot' "${ROOT}/tw.out" || true
sleep 3
kill "${lh}" 2>/dev/null || true; finish "${rtw}"; t_end=${SECONDS}
check "a run held by the load and then by a slot logs only the slot's seconds in test-waits.tsv" \
  "${fin}|$(awk -F'\t' -v pid="${rtw}" -v most=$((t_end - t_drop + 1)) 'NF == 5 && $5 == pid { print ($2 >= 2 && $2 <= most) ? "slot only" : $2 " s, not 2 to " most }' "${ROOT}/tw/.swarm/test-waits.tsv" 2>/dev/null)|$(left)" \
  "0|slot only|empty"

# A run interrupted while the load holds it leaves no .new.<pid> and no slot.
echo 10.00 > "${LOAD}"
gitproj int 1; PATH="${LPATH}" start int "${ROOT}/int.out" "${ROOT}/pass_test.sh"; ri=$!; pids+=("${ri}")
soon '^test.sh: waiting for the load' "${ROOT}/int.out" || true
o="$(left)"
kill -TERM "${ri}" 2>/dev/null || true; finish "${ri}"
check "a run interrupted while the load holds it leaves no .new.<pid> and no slot" "${o}|${fin}|$(left)" ".new.${ri} |143|empty"

# rooted <file> <var> — 0 when <file> sets <var> from mktemp, or from a variable it sets so (as
# sleep_scale_test.sh's).
rooted() {
  local from
  grep -qE "^$2=\"\\\$\(mktemp " "$1" && return 0
  from="$(sed -nE "s/^$2=\"\\\$\(cd \"\\\$\{([A-Za-z_]+)\}\".*/\1/p" "$1" | head -1)"
  [[ -n "${from}" ]] && grep -qE "^${from}=\"\\\$\(mktemp " "$1"
}
starters="" unhomed=""
for t in "${REPO}"/tests/*_test.sh; do
  grep -qE -- '-u TEST_RUNS_LOG|unset TEST_RUNS_LOG|TEST_RUNS_LOG="[^"]|-u TEST_SH_RUN|unset TEST_SH_RUN' "${t}" || continue
  starters+=" ${t##*/} "
  v="$(sed -nE 's/^export HOME="\$\{([A-Za-z_]+)\}.*/\1/p' "${t}" | head -1)"
  [[ -n "${v}" ]] && rooted "${t}" "${v}" || unhomed+="${t##*/} "
done
check "the tests that start a top-level run include flow_test_runs_test.sh, sleep_scale_test.sh and this one" \
  "$(for t in flow_test_runs_test.sh sleep_scale_test.sh test_cap_test.sh; do [[ "${starters}" == *" ${t} "* ]] && printf 'yes ' || printf '%s no ' "${t}"; done)" "yes yes yes "
check "every test that starts a top-level run exports HOME under its own mktemp root" "${unhomed}" ""

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
