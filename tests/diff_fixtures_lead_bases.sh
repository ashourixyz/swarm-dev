# shellcheck shell=bash
# diff_fixtures_lead_bases.sh — the bodies of the heads pass's open-PR and base reads, for tests/nopy_list.txt:
# the binary's _open-story-prs, _lead-bases and _lead-nwo entries (cmd/swarm/lead_bases.go), which
# bin/lib/lifecycle.sh's open_story_prs, lead_bases and lead_nwo run. Each fixture runs its entry as the
# tree's binary on work it must do (a repo to name, an open story PR to list, a red base to read and clear),
# never through swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check). The run checks
# the entry's exit and its output or the file it writes, removes that file, and prints a line naming the
# entry, which the fixture's FX_EXPECT holds, so tests/nopy_test.sh sees an entry that stops before its work.
# The real bridges keep their own cover in tests/diff_fixtures_lead_prs.sh, through wait --lead.
#
# The entry's gh is a stub of this file's, first on the run's own PATH, ahead of diff_run.sh's gh shim, so
# its calls make no calls stream: a tree with no marker for the entry runs nothing but the same last line,
# and both trees' streams match. SWARMDEV_HOME names a stub plugin root, whose swarm.sh starts no program
# and fails every call, but for the _lead-reads reads an older tree's binary asks (red-checks and clear-red),
# which this tree's makes in process. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header
# says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# LB_SHA: the base main's head, red on its one check run.
LB_SHA=abcdefabcdefabcdefabcdefabcdefabcdefabcd

# lb_project — the project at ${ROOT}/proj, a git checkout whose origin is o/r; the stub plugin root at
# ${ROOT}/stub-home; gh's stub at ${ROOT}/lb-gh/gh; and the run, ${ROOT}/lb-run.sh.
lb_project() {
  mkdir -p "${ROOT}/proj/docs/stories" "${ROOT}/proj/.swarm/lead" "${ROOT}/stub-home/bin" "${ROOT}/lb-gh"
  git -C "${ROOT}/proj" init -q
  git -C "${ROOT}/proj" remote add origin https://github.com/o/r.git
  # shellcheck disable=SC2016 # the stub's own sh expands $1, $2 and $*
  printf '%s\n' 'case "$1 $2" in' \
    '  "_lead-reads red-checks") while IFS= read -r l || [ -n "${l}" ]; do printf "red-checks\ttest (failure)\n"; done ;;' \
    '  "_lead-reads clear-red") printf "clear-red\t0\n" ;;' \
    '  *) printf "stub swarm.sh: no answer for %s\n" "$*" >&2; exit 1 ;;' \
    'esac' > "${ROOT}/stub-home/bin/swarm.sh"
  # gh's stub: sh's own case, and cat of its answers under ${ROOT}/lb-gh/answers.
  mkdir -p "${ROOT}/lb-gh/answers"
  echo o/r > "${ROOT}/lb-gh/answers/view"
  printf '[{"url":"https://github.com/o/r/pull/7","headRefName":"story/s","headRefOid":"%s","mergeable":"CONFLICTING","createdAt":"2026-11-01T00:00:00Z","isCrossRepository":false,"statusCheckRollup":[]}]\n' \
    "${LB_SHA}" > "${ROOT}/lb-gh/answers/list"
  echo main > "${ROOT}/lb-gh/answers/default"
  echo "${LB_SHA}" > "${ROOT}/lb-gh/answers/head"
  echo '{"total_count": 1, "check_runs": [{"name": "test", "status": "completed", "conclusion": "failure", "html_url": "https://github.com/o/r/runs/3", "completed_at": "2026-12-12T00:00:00Z", "app": {"id": 15368}}]}' \
    > "${ROOT}/lb-gh/answers/runs"
  echo '{"state": "pending", "statuses": [], "total_count": 0}' > "${ROOT}/lb-gh/answers/status"
  # shellcheck disable=SC2016 # the stub's own sh expands $A and $*
  printf '%s\n' '#!/bin/sh' "A='${ROOT}/lb-gh/answers'" 'case "$*" in' \
    '  "repo view https://github.com/o/r.git --json nameWithOwner -q .nameWithOwner") cat "${A}/view" ;;' \
    '  "pr list -R o/r --state open --limit 1000 "*) cat "${A}/list" ;;' \
    '  "api --jq .default_branch repos/o/r") cat "${A}/default" ;;' \
    '  "api --jq .sha repos/o/r/commits/main") cat "${A}/head" ;;' \
    "  \"api --paginate repos/o/r/commits/${LB_SHA}/check-runs?per_page=100\") cat \"\${A}/runs\" ;;" \
    "  \"api --paginate repos/o/r/commits/${LB_SHA}/status?per_page=100\") cat \"\${A}/status\" ;;" \
    '  *) printf "gh stub: no answer for %s\n" "$*" >&2; exit 1 ;;' \
    'esac' > "${ROOT}/lb-gh/gh"
  chmod +x "${ROOT}/lb-gh/gh"
  # lb-run.sh <binary> <entry> <stdin> <want exit> <want> <file or -> <line> [arg]... — run <entry> with
  # [arg]... and <stdin>, gh's stub first on PATH; print <line> when it exits <want exit> and its stdout (or
  # <file>, which it then removes) matches the pattern <want>, where ? stands for a newline or a 0x1e byte.
  # <stdin>'s 0x1e and 0x1f bytes are written as \x1e and \x1f.
  # shellcheck disable=SC2016 # the run's own bash expands every $
  printf '%s\n' 'bin="$1" entry="$2" in="$3" want_rc="$4" want="$5" file="$6" line="$7"; shift 7' \
    'PATH="'"${ROOT}"'/lb-gh:${PATH}"; export PATH' \
    'printf -v in "%b" "${in}"' \
    'rc=0; out="$("${bin}" "${entry}" "$@" <<< "${in}" 2> /dev/null)" || rc=$?' \
    'if [ "${file}" != - ]; then got="$(< "${file}")"; rm -f "${file}"; else got="${out}"; fi' \
    '[[ "${rc}" == "${want_rc}" && "${got}" == ${want} ]] || exit 1' \
    'printf "%s\n" "${line}"' > "${ROOT}/lb-run.sh"
  FX_CWD="${ROOT}/proj"
  FX_ENV=("SWARMDEV_HOME=${ROOT}/stub-home" "SWARMDEV_PROJECT=${ROOT}/proj" "SWARMDEV_BOARD=${ROOT}/proj/docs"
    "SWARMDEV_CFG_repos_dir=${ROOT}" "SWARMDEV_CFG_base_branches=" "SWARMDEV_GH_CACHE=")
  FX_CALLS=()
}

# lb_body <entry> <stdin> <want exit> <want> <file or -> [arg]... — the command: lb-run.sh on the tree's
# binary (reader_plugin_bin, in diff_fixtures_plugin.sh), or, on a tree with no marker for <entry>, its last
# line alone. FX_EXPECT is that line.
lb_body() {
  local entry="$1" line="$1 did its work"
  lb_project
  FX_EXPECT="${line}"
  # shellcheck disable=SC2016 # the inner bash expands $1
  if [[ ! -f "${TREE}/bin/ported/${entry}" ]]; then FX_CMD=(bash -c 'printf "%s\n" "$1"' _ "${line}"); return 0; fi
  FX_CMD=(bash "${ROOT}/lb-run.sh" "$(reader_plugin_bin)" "${entry}" "$2" "$3" "$4" "$5" "${line}" "${@:6}")
}

# _open-story-prs over one story on the project's repo, with an empty memory: it names the repo and lists its
# one open story PR.
fx_open_story_prs_body() {
  lb_body _open-story-prs '\x1e\x1e\x1e\x1es\x1f' 0 \
    "= . o/r?+ o/r s https://github.com/o/r/pull/7 ${LB_SHA} CONFLICTING not 1793491200??. o/r??*" - 30 3
}
# _lead-bases with an empty memory and a red main of main at its head: it names the repo, tells its base,
# reads its head red, and writes the red line with its checks, their URLs taken off.
fx_lead_bases_body() {
  lb_body _lead-bases "\\x1e\\x1e\\x1e\\x1e${LB_SHA} o/r main test" 0 "o/r main ${LB_SHA} red [0-9]* test ?failure?" \
    "${ROOT}/proj/.swarm/lead/bases" \
    30 3 30 60 "${ROOT}/proj/.swarm/lead/bases"
}
# _lead-nwo of the project's repo, with an empty memory: it names it through gh.
fx_lead_nwo_body() {
  lb_body _lead-nwo '\x1e\x1e\x1e\x1e' 0 'o/r?. o/r??*' - 30 .
}
