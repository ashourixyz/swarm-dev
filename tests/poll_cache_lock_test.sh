#!/usr/bin/env bash
# poll_cache_lock_test.sh — the binary's _poll-cache entry ($SWARMDEV_BIN, which make test builds) beside
# bin/lib/poll_cache.py's command form, on one stub gh, while the Python is left.
#
# The lock, both ways: one side's read takes a key's lock, and its gh blocks until the test opens a gate.
# The other side then makes the same read. It must wait on the lock, running no gh of its own, and then
# take the holder's entry: the holder's stdout, none of its stderr, and the entry's age in the file
# SWARM_POLL_CACHE_AGE names. The lock must hold the holder's pid, and be gone once both end. A waiter
# that reads for itself shows in gh's log within WAITER_LOOK seconds of its exec and fails. Each side
# runs once first, with bad usage, so the waiter's exec is no first exec of a fresh binary, which a virus
# scanner can hold for seconds: a waiter that first looked after the holder's entry was written would
# take it, and pass either way.
#
# The command form, side by side: each case runs on python3 and on the binary, each side in a cache
# folder of its own, and each side's stdout, stderr and exit code must be the case's wants, so a change
# to either side alone goes red. Where a case writes on both streams, a second run with them on one pipe
# checks their order. The cases: a kept read (and a max age of 0, which keeps nothing), a run with
# stderr, a failure, bad UTF-8 on stdout (read fresh, kept, and from the other side's entry), no gh on
# PATH, and a gh that TERM kills. Only no gh on PATH has a want for each side: Python's line ends with
# its errno's text, and the Go's with its own reason.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
POLL_PY="${REPO}/bin/lib/poll_cache.py"
PY3="$(command -v python3)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, as every test file
fails=0
fail() { echo "FAIL $*"; fails=$((fails + 1)); }
if [[ ! -x "${SWARMDEV_BIN:-}" ]]; then
  echo "FAIL SWARMDEV_BIN names no binary: run this through make test, which builds one"
  exit 1
fi

BIN="${ROOT}/bin"; FX="${ROOT}/fx"; NOBIN="${ROOT}/nobin"
mkdir -p "${BIN}" "${FX}" "${NOBIN}"
ON_PATH="${BIN}:/usr/bin:/bin"   # the stub first: CI's runners have a real gh in /usr/bin
MAX_AGE=300                      # far past every case's runs, so no entry a case keeps ages out
WAITER_LOOK=3                    # seconds a waiter has to show a gh call of its own
GATE_WAIT=30                     # seconds the holder's gh has to start

# The stub gh logs "<WHO> <args>" to ${FX}/gh.log, then answers by its first argument.
printf '#!/usr/bin/env bash\nFX="%s"\n' "${FX}" > "${BIN}/gh"
cat >> "${BIN}/gh" <<'STUB'
echo "${WHO:--} $*" >> "${FX}/gh.log"
case "$1" in
  hold) : > "${FX}/held-$2"
        while [ ! -e "${FX}/open-$2" ]; do sleep 0.05; done
        echo "answer for $2 from ${WHO}"; echo "note from ${WHO}" >&2 ;;
  count) f="${FX}/count-${WHO}"; n=$(( $(cat "${f}" 2>/dev/null || echo 0) + 1 )); echo "${n}" > "${f}"; echo "read ${n}" ;;
  note) echo out; echo note >&2 ;;
  fail) echo '{"message":"Forbidden"}'; echo "gh: Forbidden (HTTP 403)" >&2; exit 3 ;;
  bytes) printf '\377ok\355\262\200\303(\n' ;;
  term) echo partial; echo dying >&2; kill -TERM $$ ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
STUB
chmod +x "${BIN}/gh"
: > "${FX}/gh.log"

# form <py|go> — the side's command form, before its arguments, in the array FORM.
form() {
  case "$1" in
    py) FORM=("${PY3}" -I "${POLL_PY}") ;;
    go) FORM=("${SWARMDEV_BIN}" _poll-cache) ;;
  esac
}

# run <side> <prefix> <path> <arg...> — one run of the side's form on <arg...>, with PATH <path> and gh's
# log naming the side: its stdout, stderr and exit code in <prefix>.out, .err and .code.
run() {
  local side="$1" pre="$2" path="$3" rc=0
  shift 3
  form "${side}"
  PATH="${path}" WHO="${side}" "${FORM[@]}" "$@" > "${pre}.out" 2> "${pre}.err" < /dev/null || rc=$?
  echo "${rc}" > "${pre}.code"
}

# run_joined <side> <prefix> <path> <arg...> — as run, with stderr on stdout's pipe, into <prefix>.all.
run_joined() {
  local side="$1" pre="$2" path="$3"
  shift 3
  form "${side}"
  PATH="${path}" WHO="${side}" "${FORM[@]}" "$@" > "${pre}.all" 2>&1 < /dev/null || true
}

# shown <file> — the file's bytes on one line, as od -c gives them.
shown() { od -An -c "$1" | tr -s ' \n' '  '; }

# holds <what> <file> <format> — fails unless <file> holds exactly what printf <format> writes.
holds() {
  # shellcheck disable=SC2059 # the format is the want
  printf "$3" > "${2}.want"
  if cmp -s "${2}.want" "$2"; then echo "ok   $1"
  else fail "$1: [$(shown "$2")], want [$(shown "${2}.want")]"; fi
}

# expect <what> <prefix> <code> <stdout format> <stderr format> — the run's exit code, stdout and stderr.
expect() {
  local code
  code="$(cat "${2}.code")"
  if [[ "${code}" == "$3" ]]; then echo "ok   $1: exit $3"; else fail "$1: exit ${code}, want $3"; fi
  holds "$1: stdout" "${2}.out" "$4"
  holds "$1: stderr" "${2}.err" "$5"
}

# calls <line> — how many times gh's log holds <line>.
calls() { grep -cxF -- "$1" "${FX}/gh.log" || true; }

# logged <line> — true when gh's log holds <line>, read with no process start, for a loop that polls it.
logged() {
  local log
  log="$(< "${FX}/gh.log")"
  [[ $'\n'"${log}"$'\n' == *$'\n'"$1"$'\n'* ]]
}

# is <what> <want> <got>
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else fail "$1: got [$3], want [$2]"; fi; }

# wait_file <file> — true once <file> is there, false after GATE_WAIT seconds without it.
wait_file() {
  local end=$((SECONDS + GATE_WAIT))
  while (( SECONDS < end )); do
    [[ ! -e "$1" ]] || return 0
    sleep 0.1
  done
  [[ -e "$1" ]]
}

# lock_case <holder> <waiter> — the holder's read takes the lock and blocks in gh; the waiter's read of
# the same key must wait for it, run no gh, and take its entry.
lock_case() {
  local h="$1" w="$2" k="$1-holds" d="${ROOT}/lock-$1" hpid wpid hrc=0 wrc=0 end
  local name="the lock, ${h} holding and ${w} waiting"
  mkdir -p "${d}"
  form "${h}"
  PATH="${ON_PATH}" WHO="${h}" "${FORM[@]}" "${d}/cache" "${MAX_AGE}" -- gh hold "${k}" \
    > "${d}/h.out" 2> "${d}/h.err" < /dev/null &
  hpid=$!
  if ! wait_file "${FX}/held-${k}"; then
    fail "${name}: the holder's gh never started"
    : > "${FX}/open-${k}"
    return
  fi
  # The holder's gh runs only once it holds the lock, so the lock is there now.
  local locks=("${d}/cache"/*.lock)
  is "${name}: the one lock holds the holder's pid" "1 ${hpid}" "${#locks[@]} $(cat "${locks[@]}" 2>/dev/null)"
  form "${w}"
  # shellcheck disable=SC2016 # sh expands $0 and $@: the ready file, then the waiter's command
  PATH="${ON_PATH}" WHO="${w}" SWARM_POLL_CACHE_AGE="${d}/age" /bin/sh -c ': > "$0" && exec "$@"' "${d}/ready" \
    "${FORM[@]}" "${d}/cache" "${MAX_AGE}" -- gh hold "${k}" > "${d}/w.out" 2> "${d}/w.err" < /dev/null &
  wpid=$!
  wait_file "${d}/ready" || fail "${name}: the waiter never started"
  end=$((SECONDS + WAITER_LOOK + 1))   # SECONDS counts whole seconds: at least WAITER_LOOK of them
  while (( SECONDS < end )) && ! logged "${w} hold ${k}"; do sleep 0.1; done
  kill -0 "${wpid}" 2> /dev/null || fail "${name}: the waiter ended before the holder's gh answered"
  : > "${FX}/open-${k}"
  wait "${hpid}" || hrc=$?
  wait "${wpid}" || wrc=$?
  is "${name}: both exit 0" "0 0" "${hrc} ${wrc}"
  is "${name}: gh ran once, for the holder" "1 0" "$(calls "${h} hold ${k}") $(calls "${w} hold ${k}")"
  holds "${name}: the waiter prints the holder's answer" "${d}/w.out" "answer for ${k} from ${h}\n"
  holds "${name}: the waiter writes none of the holder's stderr" "${d}/w.err" ''
  holds "${name}: the holder writes its gh's stderr" "${d}/h.err" "note from ${h}\n"
  is "${name}: the waiter notes the age of the entry it took" 1 "$(grep -cE '^[0-9]+$' "${d}/age" 2> /dev/null || true)"
  locks=("${d}/cache"/*.lock)   # with no lock, the pattern itself, which is no file
  is "${name}: no lock is left" no "$([[ -e "${locks[0]}" ]] && echo yes || echo no)"
}

# Bad usage: exit 2 and the side's own usage line, before any gh runs. It is each side's first run too.
run py "${ROOT}/usage-py" "${ON_PATH}"
run go "${ROOT}/usage-go" "${ON_PATH}"
expect "py bad usage" "${ROOT}/usage-py" 2 '' 'usage: poll_cache.py <dir> <max-age seconds> -- <command...>\n'
expect "go bad usage" "${ROOT}/usage-go" 2 '' 'usage: _poll-cache <dir> <max-age seconds> -- gh <args...>\n'

lock_case py go
lock_case go py

for side in py go; do
  d="${ROOT}/cmp-${side}"; c="${d}/cache"
  mkdir -p "${d}"
  # A kept read: a second read within the max age takes the first's entry. A max age of 0 reads gh
  # again, keeps nothing and makes no folder.
  run "${side}" "${d}/kept1" "${ON_PATH}" "${c}" "${MAX_AGE}" -- gh count
  run "${side}" "${d}/kept2" "${ON_PATH}" "${c}" "${MAX_AGE}" -- gh count
  run "${side}" "${d}/off" "${ON_PATH}" "${d}/off-cache" 0 -- gh count
  expect "${side} kept read, fresh" "${d}/kept1" 0 'read 1\n' ''
  expect "${side} kept read, kept" "${d}/kept2" 0 'read 1\n' ''
  expect "${side} max age 0" "${d}/off" 0 'read 2\n' ''
  is "${side} kept read: gh ran for the fresh read and the max age 0 one" 2 "$(calls "${side} count")"
  is "${side} max age 0: no folder" no "$([[ -e "${d}/off-cache" ]] && echo yes || echo no)"
  # A run with stderr: stderr first, then stdout. A kept read of it writes no stderr.
  run "${side}" "${d}/note" "${ON_PATH}" "${c}" "${MAX_AGE}" -- gh note
  run_joined "${side}" "${d}/note-one-pipe" "${ON_PATH}" "${d}/note-cache" "${MAX_AGE}" -- gh note
  run "${side}" "${d}/note-kept" "${ON_PATH}" "${c}" "${MAX_AGE}" -- gh note
  expect "${side} stderr" "${d}/note" 0 'out\n' 'note\n'
  holds "${side} stderr, on one pipe" "${d}/note-one-pipe.all" 'note\nout\n'
  expect "${side} stderr, kept" "${d}/note-kept" 0 'out\n' ''
  # A failure: stdout, then stderr, and gh's exit code. Nothing is kept, so the next read runs gh again.
  run "${side}" "${d}/fail1" "${ON_PATH}" "${c}" "${MAX_AGE}" -- gh fail
  run "${side}" "${d}/fail2" "${ON_PATH}" "${c}" "${MAX_AGE}" -- gh fail
  run_joined "${side}" "${d}/fail-one-pipe" "${ON_PATH}" "${c}" "${MAX_AGE}" -- gh fail
  expect "${side} failure" "${d}/fail1" 3 '{"message":"Forbidden"}\n' 'gh: Forbidden (HTTP 403)\n'   # vacuous-test: ok, a printf format, its \n a newline
  expect "${side} failure, again" "${d}/fail2" 3 '{"message":"Forbidden"}\n' 'gh: Forbidden (HTTP 403)\n'   # vacuous-test: ok, a printf format, its \n a newline
  holds "${side} failure, on one pipe" "${d}/fail-one-pipe.all" '{"message":"Forbidden"}\ngh: Forbidden (HTTP 403)\n'   # vacuous-test: ok, a printf format, its \n a newline
  is "${side} failure: gh ran for each read" 3 "$(calls "${side} fail")"
  # Bad UTF-8 on stdout, an encoded surrogate among it: every byte, fresh and kept.
  run "${side}" "${d}/bytes1" "${ON_PATH}" "${c}" "${MAX_AGE}" -- gh bytes
  run "${side}" "${d}/bytes2" "${ON_PATH}" "${c}" "${MAX_AGE}" -- gh bytes
  expect "${side} bad UTF-8" "${d}/bytes1" 0 '\377ok\355\262\200\303(\n' ''
  expect "${side} bad UTF-8, kept" "${d}/bytes2" 0 '\377ok\355\262\200\303(\n' ''
  # No gh on PATH, and a gh that TERM kills: stdout, then stderr, and 128 + 15.
  run "${side}" "${d}/nogh" "${NOBIN}" "${c}" "${MAX_AGE}" -- gh nogh
  run "${side}" "${d}/term" "${ON_PATH}" "${c}" "${MAX_AGE}" -- gh term
  run_joined "${side}" "${d}/term-one-pipe" "${ON_PATH}" "${c}" "${MAX_AGE}" -- gh term
  expect "${side} killed by TERM" "${d}/term" 143 'partial\n' 'dying\n'
  holds "${side} killed by TERM, on one pipe" "${d}/term-one-pipe.all" 'partial\ndying\n'
done
expect "py no gh on PATH" "${ROOT}/cmp-py/nogh" 127 '' 'poll_cache: gh: No such file or directory\n'
# shellcheck disable=SC2016 # $PATH is the Go's own text, not a variable
expect "go no gh on PATH" "${ROOT}/cmp-go/nogh" 127 '' 'poll_cache: gh: executable file not found in $PATH\n'
# Each side takes the bad UTF-8 entry the other kept, so the surrogates round-trip between them.
run go "${ROOT}/cmp-go/bytes-of-py" "${ON_PATH}" "${ROOT}/cmp-py/cache" "${MAX_AGE}" -- gh bytes
run py "${ROOT}/cmp-py/bytes-of-go" "${ON_PATH}" "${ROOT}/cmp-go/cache" "${MAX_AGE}" -- gh bytes
expect "go bad UTF-8, from py's entry" "${ROOT}/cmp-go/bytes-of-py" 0 '\377ok\355\262\200\303(\n' ''
expect "py bad UTF-8, from go's entry" "${ROOT}/cmp-py/bytes-of-go" 0 '\377ok\355\262\200\303(\n' ''
is "bad UTF-8: gh ran once on each side, for its fresh read" "1 1" "$(calls "py bytes") $(calls "go bytes")"

if [[ ${fails} -eq 0 ]]; then echo "all poll cache lock and command form tests passed"
else echo "${fails} poll cache lock or command form test(s) failed"; exit 1; fi
