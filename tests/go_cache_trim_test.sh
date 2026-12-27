#!/usr/bin/env bash
# go_cache_trim_test.sh — scripts/test.sh trims Go's build cache before a run's first test file. The
# cache is a stand-in GOCACHE of 1200 entries of 1 MB, which are hard links to two files so it takes 2 MB
# of disk: 600 last used ten days ago and 600 used now. With go_cache_gb = 1 in the checkout's config a run
# removes old entries only, prints a line that says what it freed, adds that line to the events.tsv beside
# its runs log, and still runs its file. With go_cache_gb = 0, inside another run, or under a run's tests
# (TEST_SH_SLOW_CHECK) nothing goes and nothing is said. A config it cannot read removes nothing, says why,
# and the run goes on. Which old entries go depends on the free disk, so the checks ask only that some do:
# internal/gocache's Go tests hold the order and the amount.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
export HOME="${ROOT}/home"   # its runs are top-level: a cap in the real ~/.swarm/test-cap would gate them
export TEST_RUNS_LOG="${ROOT}/log/test-runs.tsv"
EVENTS="${ROOT}/log/events.tsv"
fails=0
check() { # <name> <output> <exact expected output>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}

C="${ROOT}/checkout" CACHE="${ROOT}/cache"
mkdir -p "${HOME}" "${ROOT}/log" "${C}/.claude/swarm" "${CACHE}/0a" "${CACHE}/ff"
git init -q -b main "${C}"
printf '#!/usr/bin/env bash\necho fine\n' > "${ROOT}/quick_test.sh"
# fill — the cache, whole again: old entries in 0a, ones used now in ff.
fill() {
  rm -rf "${CACHE:?}/0a" "${CACHE:?}/ff"; mkdir -p "${CACHE}/0a" "${CACHE}/ff"
  perl -e 'my ($root, $cache) = @ARGV;
    for my $d (["0a", time - 864000], ["ff", time]) {
      my $f = "$root/$d->[0].mb";
      unlink $f; open(my $h, ">", $f) or die "$f: $!"; print $h "\1" x 1048576; close $h or die "$f: $!";
      utime $d->[1], $d->[1], $f or die "$f: $!";
      for (1 .. 600) { link $f, "$cache/$d->[0]/$_-d" or die "link: $!" }
    }' "${ROOT}" "${CACHE}"
}
count() { find "${CACHE}/$1" -name '*-d' | wc -l | tr -d ' '; }
# trim_run <config line> [NAME=value...] — a top-level run of the quick file from the checkout, on that
# config and a whole cache, its output in out and its exit code in rc.
trim_run() {
  printf '%s\n' "$1" > "${C}/.claude/swarm/config"; shift
  rm -f "${EVENTS}"; fill
  out="$(cd "${C}" && env -u TEST_SH_RUN -u TEST_SH_SLOW_CHECK SWARM_SLOW_CHECK=off GOCACHE="${CACHE}" HERDR_PANE_ID=w1:p7 "$@" \
    bash "${REPO}/scripts/test.sh" "${ROOT}/quick_test.sh" 2>&1)" && rc=0 || rc=$?
}
# went — what a run did: its exit code, whether its file passed, the trim's lines in its output and in
# events.tsv, and how many old entries and entries in use are left.
went() { echo "rc ${rc}, $(grep -c '^ok   .*quick_test.sh' <<< "${out}") passed, $(grep -c '^go cache: ' <<< "${out}") said, $(cat "${EVENTS}" 2>/dev/null | grep -c 'go-cache-trim' || true) logged, $(count 0a) old, $(count ff) in use"; }

trim_run "go_cache_gb = 1"
old="$(count 0a)"
check "over go_cache_gb, a run trims old entries, keeps those in use, says so and runs its file" "$(went)" "rc 0, 1 passed, 1 said, 1 logged, ${old} old, 600 in use"
check "and some old entries went" "$([[ ${old} -lt 600 ]] && echo yes)" yes
line="$(grep '^go cache: ' <<< "${out}" || true)"
check "the line says how much it freed, and from which cache" \
  "$([[ "${line}" == "go cache: 1.2 GB in ${CACHE}, "*": freed $((600 - old)) MB ($((600 - old)) entries, the longest unused first), leaving "* ]] && echo yes || echo "${line}")" yes
check "it is said before the first test file runs" "$(grep -E '^(go cache: |run  )' <<< "${out}" | head -1)" "${line}"
version="$(python3 -c 'import json, sys; print(json.load(open(sys.argv[1]))["version"])' "${REPO}/.claude-plugin/plugin.json")"
check "events.tsv has it as a five-field go-cache-trim line with the version" \
  "$(awk -F'\t' '$1 ~ /^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:]{8}Z$/ { print NF "|" $2 "|" $3 "|" $4 "|" $5 }' "${EVENTS}" 2>/dev/null)" \
  "5|go-cache-trim|-|w1:p7|${line} ~~ version=${version}"

none="rc 0, 1 passed, 0 said, 0 logged, 600 old, 600 in use"
trim_run "go_cache_gb = 0"
check "with go_cache_gb = 0 a run trims nothing" "$(went)" "${none}"
trim_run "go_cache_gb = 1" TEST_SH_SLOW_CHECK=1
check "a run started under a run's tests trims nothing" "$(went)" "${none}"
trim_run "go_cache_gb = 1" "TEST_SH_RUN=${TEST_SH_RUN:-}"
check "a nested run trims nothing" "$(went)" "${none}"
trim_run "go_cache_gb = lots"
check "with a config it cannot read a run trims nothing and goes on" "$(went)" "${none}"
check "and says why" "$(grep -c "go_cache_gb must be a non-negative whole number, not 'lots'" <<< "${out}")/$(grep -c "the Go build cache's trim failed" <<< "${out}")" "1/1"

[ "${fails}" -eq 0 ] || { echo "${fails} failed"; exit 1; }
echo "all passed"
