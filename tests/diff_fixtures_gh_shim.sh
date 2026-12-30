# shellcheck shell=bash
# diff_fixtures_gh_shim.sh — tests/speed_run.sh's fixtures for bin/gh-shim/gh, run directly from the
# tree. speed_run.sh's own gh shim, first on PATH, is the real gh the tree's shim finds, and FX_GH (the
# stub ghshim_stub writes) answers it. Each fixture's command is ghshim_run's bash, which runs the
# shim, prints each call's exit code and then SWARM_GH_LOG's lines with builtins only, so no wc, find,
# tail or cat runs in the command itself; speed_run.sh masks each line's time. The log, the etag
# folder and the rate file are under ROOT, so they reach the files stream too.
# Cases: args, stdin and exit code 3 passed through; an API path's segments with a digit as :id;
# api graphql (budget graphql); auth token (none); -R's value skipped; run watch (many watch); a log in
# a missing folder; a trim of a 3-line log; the agent variables unset and SWARM_GH_SHIM_DEPTH raised; a
# refusal 4 shims deep. Then conditional reads: a 200 kept, a 304 served from the kept file and a 200
# with a new ETag replacing it; a paged answer run again plainly, its file marked; X-RateLimit headers
# writing the rate file's first line beside a kept graphql line; a jq filter naming now left plain.
# The shim's refusal of itself needs a copy of it first on PATH, which speed_run.sh's own shims always
# precede, so tests/gh_calls_test.sh keeps that case.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# ghshim_stub — write ${ROOT}/stub/gh and name it FX_GH. A plain call (no -i) prints its args, the
# agent variables and SWARM_GH_SHIM_DEPTH (each value, or unset), then its stdin, and exits STUB_RC.
# A call with -i answers as gh does against GitHub: a status line, header lines ending in CR (an ETag
# and X-RateLimit headers in Go's form), a CR line, then the body. repos/o/r/things is a page with a
# next Link. Any other path has ETag "e1" and body {"v":1}, or with STUB_COUNT naming a file, from the
# third call it counts there on, "e2" and {"v":2}; an If-None-Match holding the current ETag gets 304
# with no body, `gh: HTTP 304` on stderr and exit 1.
ghshim_stub() {
  mkdir -p "${ROOT}/stub"
  cat > "${ROOT}/stub/gh" <<'STUB'
#!/usr/bin/env bash
inc="" inm="" path="" prev=""
for a in "$@"; do
  case "${prev}" in -H|--header) [[ "${a}" != If-None-Match:* ]] || inm="${a#If-None-Match: }" ;; esac
  case "${a}" in -i) inc=1 ;; repos/*) path="${a}" ;; esac
  prev="${a}"
done
if [[ -z "${inc}" ]]; then
  printf 'args: %s\n' "$*"
  printf 'env: CLAUDECODE=%s CLAUDE_CODE_ENTRYPOINT=%s AI_AGENT=%s SWARM_GH_SHIM_DEPTH=%s\n' \
    "${CLAUDECODE-unset}" "${CLAUDE_CODE_ENTRYPOINT-unset}" "${AI_AGENT-unset}" "${SWARM_GH_SHIM_DEPTH-unset}"
  while IFS= read -r l; do printf 'stdin: %s\n' "${l}"; done
  exit "${STUB_RC:-0}"
fi
rate=$'X-Ratelimit-Limit: 5000\r\nX-Ratelimit-Remaining: 4999\r\nX-Ratelimit-Reset: 1700000300\r\nX-Ratelimit-Resource: core\r\n'
if [[ "${path}" == */things ]]; then
  printf 'HTTP/2.0 200 OK\r\nEtag: "p1"\r\nLink: <https://api.github.com/repos/o/r/things?page=2>; rel="next"\r\n%s\r\n[1]\n' "${rate}"
  exit 0
fi
v=1
if [[ -n "${STUB_COUNT:-}" ]]; then
  n=0; { read -r n < "${STUB_COUNT}"; } 2>/dev/null || n=0
  n=$((n + 1)); printf '%s\n' "${n}" > "${STUB_COUNT}"
  (( n < 3 )) || v=2
fi
etag="\"e${v}\""
if [[ "${inm}" == "${etag}" ]]; then
  printf 'HTTP/2.0 304 Not Modified\r\nEtag: %s\r\n%s\r\n' "${etag}" "${rate}"
  echo "gh: HTTP 304" >&2
  exit 1
fi
printf 'HTTP/2.0 200 OK\r\nEtag: %s\r\n%s\r\n{"v":%s}\n' "${etag}" "${rate}" "${v}"
STUB
  chmod +x "${ROOT}/stub/gh"
  FX_GH="${ROOT}/stub/gh"
}

# ghshim_run <times> <gh args...> — the command: run the tree's shim with <gh args> <times> times,
# printing `exit: <code>` after each, then each line of SWARM_GH_LOG (${ROOT}/gh-calls.tsv unless
# FX_ENV names another) as `log: <line>`, and exit with the last call's code. Builtins only.
ghshim_run() {
  ghshim_stub
  # shellcheck disable=SC2016 # the command's bash expands them
  FX_CMD=(bash -c 'gh="$1" n="$2" rc=0 i=0 l=""; shift 2
    for ((i = 0; i < n; i++)); do rc=0; "${gh}" "$@" || rc=$?; printf "exit: %s\n" "${rc}"; done
    [[ ! -e "${SWARM_GH_LOG}" ]] || while IFS= read -r l || [[ -n "${l}" ]]; do printf "log: %s\n" "${l}"; done < "${SWARM_GH_LOG}"
    exit "${rc}"' _ "${TREE}/bin/gh-shim/gh" "$@")
  [[ " ${FX_ENV[*]-} " == *" SWARM_GH_LOG="* ]] || FX_ENV+=(SWARM_GH_LOG="${ROOT}/gh-calls.tsv")
}

# Args, stdin and the stub's exit code 3 pass through; the line names the caller, the via and pr view's
# GraphQL budget.
fx_gh_shim_pass() {
  printf 'hello\nworld\n' > "${ROOT}/stdin"
  FX_STDIN="${ROOT}/stdin"
  FX_ENV=(STUB_RC=3 SWARM_GH_CALLER=b1 "SWARM_GH_VIA=swarm.sh wait-pr")
  ghshim_run 1 pr view 12 --json state
  FX_CALLS=("gh pr view 12 --json state")
}
