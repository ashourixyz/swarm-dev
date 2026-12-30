#!/usr/bin/env bash
# go_shard_test.sh — cmd/swarm's Go tests run in shards in go.yml and macos.yml (scripts/go-shard.sh).
# 1. With each workflow's N, the shards together run every test `go test -list` prints, each once; the
#    comparison itself goes red on a test left out or run twice. A shard with no test, and a shard that is
#    not i/N, fail.
# 2. The required check of each workflow (go-checks, macos-tests) needs every other job of its file and is
#    green only on the success of each, so a shard that failed, was cancelled or never ran leaves it red;
#    the reader goes red on an aggregator that misses one of those.
# shellcheck disable=SC2016 # the ${ } in the workflow text below are the workflow's, not ours
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${tmp}"' EXIT
export CLAUDE_CONFIG_DIR="${tmp}/claude-config"
fails=0
check() { # <name> <got> <want>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}

# ran <i/N>... : the test names those shards' -run patterns hold, one to a line, sorted.
ran() {
  local s
  for s in "$@"; do bash "${ROOT}/scripts/go-shard.sh" "${s}" | sed -e 's/^\^(//' -e 's/)\$$//' | tr '|' '\n'; done | LC_ALL=C sort
}
# matrix_n <file>: the N of the file's shard matrix, which must list 1 to N.
matrix_n() {
  local list n
  list="$(sed -nE 's/^ +shard: \[(.*)\]$/\1/p' "$1")"
  n="$(tr ',' '\n' <<<"${list}" | grep -c .)"
  [ "${list// /}" = "$(seq 1 "${n}" | paste -sd, -)" ] || { echo "FAIL $1's shard list is not 1 to N: ${list}" >&2; return 1; }
  echo "${n}"
}

# Part 1, on a stub go whose list is known: a header line, tests, an example, a benchmark, the ok line.
mkdir -p "${tmp}/stub"
printf '#!/bin/sh\nprintf "TestA\\nTestB\\nTestC\\nTestD\\nTestE\\nExampleF\\nBenchmarkG\\nok  \\tpkg\\t0.1s\\n"\n' >"${tmp}/stub/go"
chmod +x "${tmp}/stub/go"
want=$'ExampleF\nTestA\nTestB\nTestC\nTestD\nTestE'
check "the shards of 3 run every listed test once and no benchmark" "$(PATH="${tmp}/stub:${PATH}" ran 1/3 2/3 3/3)" "${want}"
check "a shard left out leaves a test out, which the comparison sees" \
  "$([ "$(PATH="${tmp}/stub:${PATH}" ran 1/3 2/3)" = "${want}" ] && echo same || echo differs)" differs
check "a shard run twice runs a test twice, which the comparison sees" \
  "$([ "$(PATH="${tmp}/stub:${PATH}" ran 1/3 1/3 2/3 3/3)" = "${want}" ] && echo same || echo differs)" differs
for bad in 0/3 4/3 x 1/0 3; do
  rc=0; PATH="${tmp}/stub:${PATH}" bash "${ROOT}/scripts/go-shard.sh" "${bad}" >/dev/null 2>&1 || rc=$?
  check "shard '${bad}' is refused" "${rc}" 2
done
rc=0; PATH="${tmp}/stub:${PATH}" bash "${ROOT}/scripts/go-shard.sh" 7/7 >/dev/null 2>&1 || rc=$?
check "a shard with no test fails rather than run them all" "${rc}" 1

# The real list, with each workflow's N.
for wf in go macos; do
  n="$(matrix_n "${ROOT}/.github/workflows/${wf}.yml")" || { fails=$((fails + 1)); continue; }
  shards=(); for ((i = 1; i <= n; i++)); do shards+=("${i}/${n}"); done
  got="$(ran "${shards[@]}")"
  listed="$(cd "${ROOT}" && go test -list . ./cmd/swarm | grep -E '^(Test|Example|Fuzz)[A-Za-z0-9_]*$' | LC_ALL=C sort)"
  check "${wf}.yml's ${n} shards run every test go test -list prints (${listed:+$(wc -l <<<"${listed}" | tr -d ' ')} of them), each once" "${got}" "${listed}"
done

# Part 2. agg_ok <file> <job>: why the job is no sound required check, or nothing.
agg_ok() {
  local file="$1" job="$2" others block o
  others="$(awk '/^jobs:/ { in_jobs = 1; next } in_jobs && /^  [A-Za-z0-9_-]+:[[:space:]]*$/ { sub(/^  /, ""); sub(/:.*/, ""); print }' "${file}" | grep -vx "${job}" || true)"
  block="$(awk -v j="${job}" '$0 ~ "^  " j ":" { on = 1; next } on && /^  [^ #]/ { on = 0 } on' "${file}")"
  [ -n "${others}" ] || { echo "no other job"; return; }
  [ -n "${block}" ] || { echo "no job ${job}"; return; }
  for o in ${others}; do
    grep -qE "^    needs:.*\\b${o}\\b" <<<"${block}" || echo "does not need ${o}"
    grep -qF "needs.${o}.result" <<<"${block}" || echo "reads no result of ${o}"
  done
  grep -qE '^    if: \$\{\{ !cancelled\(\) \|\| github.event_name != .pull_request. \}\}$' <<<"${block}" || echo "its if is not the cancelled-PR-run one"
  grep -q 'always()' <<<"${block}" && echo "uses always()"
  # Run its command: all results success passes, and each job's result alone at another outcome fails.
  run="$(sed -nE "s/^        run: '(.*)'\$/\1/p" <<<"${block}")"
  local vars v r
  vars="$(sed -nE 's/^          ([A-Z_]+): \$\{\{ needs\.[A-Za-z0-9_-]+\.result \}\}$/\1/p' <<<"${block}")"
  [ -n "${run}" ] && [ -n "${vars}" ] || { echo "no command or result variables"; return; }
  # shellcheck disable=SC2086 # the variable names are plain words
  (set -- ${vars}; for v in "$@"; do export "${v}=success"; done; bash -c "${run}") >/dev/null 2>&1 || echo "its command fails on all success"
  for o in ${others}; do
    v="$(sed -nE "s/^          ([A-Z_]+): \\$\\{\\{ needs\\.${o}\\.result \\}\\}\$/\\1/p" <<<"${block}")"
    [ -n "${v}" ] || continue
    for r in failure cancelled skipped; do
      # shellcheck disable=SC2086
      (for w in ${vars}; do export "${w}=success"; done; export "${v}=${r}"; bash -c "${run}") >/dev/null 2>&1 && echo "passes with ${o} ${r}"
    done
  done
  return 0
}
agg() { agg_ok "$@" | paste -sd';' -; }

good="${tmp}/good.yml"
cat >"${good}" <<'YML'
jobs:
  a:
    runs-on: x
  b:
    runs-on: x
  req:
    needs: [a, b]
    if: ${{ !cancelled() || github.event_name != 'pull_request' }}
    runs-on: x
    steps:
      - name: Every job passed
        env:
          A: ${{ needs.a.result }}
          B: ${{ needs.b.result }}
        run: '[ "${A}" = success ] && [ "${B}" = success ]'
YML
check "the reader passes a sound aggregator" "$(agg "${good}" req)" ""
mut() { sed -e "$1" "${good}" >"${tmp}/mut.yml"; agg "${tmp}/mut.yml" req; }
check "the reader fails an aggregator that does not need a job" "$(mut 's/needs: \[a, b\]/needs: [a]/')" "does not need b"
check "the reader fails an aggregator whose command tests another job's result" \
  "$(mut 's/\[ "${B}" = success \]/[ "${A}" = success ]/')" "passes with b failure;passes with b cancelled;passes with b skipped"
check "the reader fails an aggregator that reads no result of a job" "$(mut 's/needs.b.result/needs.a.result/')" "reads no result of b;passes with a failure;passes with a cancelled;passes with a skipped"
check "the reader fails an aggregator that lets a skipped job pass" \
  "$(mut 's/\[ "${B}" = success \]/[ "${B}" != failure ]/')" "passes with b cancelled;passes with b skipped"
check "the reader fails an aggregator with if: always()" "$(mut 's/if: .*/if: ${{ always() }}/')" "its if is not the cancelled-PR-run one;uses always()"
check "the reader fails an aggregator that runs on a cancelled PR run" \
  "$(mut "s/ || github.event_name != 'pull_request'//")" "its if is not the cancelled-PR-run one"

for pair in go:go-checks macos:macos-tests; do
  f="${ROOT}/.github/workflows/${pair%%:*}.yml" j="${pair#*:}"
  check "${pair%%:*}.yml: ${j} needs every other job and is green only on their success" "$(agg "${f}" "${j}")" ""
done

[ "${fails}" -eq 0 ] || exit 1
