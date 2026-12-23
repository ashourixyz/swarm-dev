# shellcheck shell=bash
# diff_fixtures_codex.sh — tests/diff_run.sh's fixtures for swarm.sh codex-review's story prompt with
# SWARM_PR set: the findings declined on that PR before, which codexreview's Prompt lists from
# findings.tsv. Each runs codex-review main on diff_fixtures_cmds.sh's empty project with SWARM_STORY
# naming a story there, and a codex stub on PATH that writes its arguments, the prompt among them, to
# ${ROOT}/prompt, which the files stream compares. No fixture makes a gh or herdr call, so FX_CALLS
# names none. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# CODEX_PR: the PR every fixture's SWARM_PR names.
CODEX_PR=https://github.com/o/r/pull/12

# codex_project [pr] — the empty project with story s1, the codex stub, and codex-review main run with
# SWARM_STORY=s1 and, unless [pr] is -, SWARM_PR=[pr] (default CODEX_PR).
codex_project() {
  diff_empty_project
  mkdir -p "${ROOT}/proj/docs/stories" "${ROOT}/bin"
  printf '%s\n' '---' 'kind: code' 'touches: [bin/a.sh:fn_one]' '---' '' '# S1' '' \
    '**Done when:**' '- the item holds' > "${ROOT}/proj/docs/stories/s1.md"
  # shellcheck disable=SC2016 # the stub's own $0 and $@
  printf '%s\n' '#!/bin/sh' 'printf "[%s]" "$@" > "$(dirname "$0")/../prompt"' > "${ROOT}/bin/codex"
  chmod +x "${ROOT}/bin/codex"
  FX_ENV=(PATH="${ROOT}/bin:${PATH}" SWARM_STORY=s1 SWARM_CODEX_SECONDS=60)
  [[ "${1:-}" == - ]] || FX_ENV+=(SWARM_PR="${1:-${CODEX_PR}}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" codex-review main)
}

# codex_rows <row>... — write findings.tsv, each <row> a line with | between its cells.
codex_rows() {
  local r
  for r in "$@"; do printf '%s\n' "${r//|/$'\t'}"; done > "${ROOT}/proj/.swarm/findings.tsv"
}

# Rows declined on the PR as a URL and as owner/repo#N (a case change too), each with a reason, a
# round and a because or none, between rows on pull/123 and a fixed row, none of which is listed.
fx_codex_declines() {
  codex_project
  codex_rows "2026-10-01|k|${CODEX_PR}|the retry is untested|declined|codex|nit|1|covered by the retry test" \
    "2026-10-02|k|https://github.com/o/r/pull/123|another PR's decline|declined|codex|nit|1|not this PR" \
    "2026-10-02|k|O/R#12|the retry is still untested|declined|fallback|wrong|2|" \
    "2026-10-02|k|o/r#123|another PR's, as owner/repo#N|declined|codex|nit|1|" \
    "2026-10-03|k|${CODEX_PR}|a finding that was fixed|fixed|codex||2|"
}
# Empty round and reason cells, and a short row whose missing cells read as empty.
fx_codex_declines_empty() {
  codex_project
  codex_rows "2026-10-01|k|${CODEX_PR}|empty round and reason|declined|codex|||" \
    "2026-10-01|k|${CODEX_PR}|a short row|declined" "2026-10-01|k|${CODEX_PR}"
}
# Only another PR's declines: the prompt has no list, as with no SWARM_PR.
fx_codex_declines_other_pr() {
  codex_project
  codex_rows "2026-10-01|k|https://github.com/o/r/pull/1|another PR's decline|declined|codex|nit|1|x"
}
# No findings.tsv at all: no list.
fx_codex_declines_no_file() { codex_project; }
# Bytes that are not UTF-8, read with errors="replace", and a CRLF row whose \r stays in its last cell.
fx_codex_declines_bad_bytes() {
  codex_project
  printf '2026-10-01\tk\t%s\tbad \377 and \340\200 bytes\tdeclined\tcodex\tnit\t1\tcrlf\r\n' "${CODEX_PR}" \
    > "${ROOT}/proj/.swarm/findings.tsv"
}
# No SWARM_PR: no list, even with a decline on the PR.
fx_codex_declines_no_pr() {
  codex_project -
  codex_rows "2026-10-01|k|${CODEX_PR}|a decline|declined|codex|nit|1|x"
}
# The fallback reviewer's brief with a project brief (.claude/swarm/brief.md, no final newline), which
# project_rules puts after swarm-dev's own rules: diff_fixtures_start_callers.sh's fx_start_fallback,
# whose brief file .swarm/briefs/fallback/s.md the files stream compares. Codex's own prompt carries no
# project_rules, so only the fallback's reaches it.
fx_codex_fallback_project_brief() {
  fx_start_fallback
  printf 'Never run the deploy script.\nSign every commit.' > "${P}/.claude/swarm/brief.md"
}
