#!/usr/bin/env bash
# merge_guard_test.sh — hooks/merge-guard.sh, the plugin's PreToolUse hook on Bash and Monitor: inside a swarm
# project it exits 2 on the raw merges it knows (gh pr merge, gh api, graphql, through a shell, eval,
# an interpreter, a pipe or a file, spelled through quotes or not) and on swarm.sh merge joined to
# another command, and lets a lone swarm.sh merge and plain mentions through; outside one it allows
# everything. When the guard cannot run (no binary, one that cannot run, exits other than 0 or with its
# answer, or cannot judge), a call that says merge is refused, and so, by word, is a command that loses
# work in a swarm project, each in one line naming the cause and the fix. It also blocks a cd before
# ;, git checkout over uncommitted changes, git reset --hard, restore or clean dropping work in a swarm
# project's main checkout and, for a swarm agent, git moving the main checkout, a kill by pattern or
# of every process, a make test with no TESTS= where scripts/select-tests.sh runs and a merge of another
# story's branch that its .swarm/stack/<slug> record does not name, in every session a kill, pkill
# or killall that sends a stop signal, and for a swarm agent, in a project or out of one, any command that
# holds the word --asked. A block writes
# one incident line to the project's .swarm/events.tsv, with slug= and role= for an agent's call and
# version= plugin.json's, each left out when it cannot be read, and hooks.json runs the script on Bash
# and Monitor calls.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
unset SWARM_AGENT  # the lead's session unless a case sets it

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
HOOK="${REPO}/hooks/merge-guard.sh"
# Under /tmp, not ${TMPDIR}: no path in a call may say merge, or every case would be a call that says
# merge, which the guard fails closed on and the wrapper refuses when the guard cannot run.
tmp="$(mktemp -d /tmp/guard.XXXXXX)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
case "${ROOT}" in *[Mm][Ee][Rr][Gg][Ee]*) echo "the test dir ${ROOT} says merge" >&2; rm -rf "${ROOT}"; exit 1 ;; esac
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
P="${ROOT}/proj"; OUT="${ROOT}/elsewhere"; LOG="${P}/.swarm/events.tsv"
mkdir -p "${P}/.claude/swarm" "${OUT}"
echo "merge = agent" > "${P}/.claude/swarm/config"
echo f > "${P}/f"; echo g > "${P}/g"; echo s > "${P}/s"
git -C "${P}" init -q
git -C "${P}" add .claude f g s && git -C "${P}" -c user.name=t -c user.email=t@t commit -qm init
W="${ROOT}/wt"
git -C "${P}" worktree add -q "${W}" -b story/x
echo changed >> "${W}/f"  # f has unstaged changes in the worktree, s staged ones; g has none
echo changed >> "${W}/s" && git -C "${W}" add s
fails=0
U="https://github.com/o/r/pull/7"

check() { # <name> <test...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi
}

# payload <cwd> <command> — the hook's JSON input for a call of <command> from <cwd>, by TOOL (Bash when unset).
payload() {
  python3 -c 'import json, sys; print(json.dumps({"hook_event_name": "PreToolUse", "tool_name": sys.argv[3],
    "cwd": sys.argv[1], "tool_input": {"command": sys.argv[2]}}))' "$1" "$2" "${TOOL:-Bash}"
}
# call <cwd> <command> [hook command] — the hook's exit code on a call of <command> from <cwd>, by TOOL.
call() {
  local json rc=0 run="${3:-}"
  [[ -n "${run}" ]] || run="bash '${HOOK}'"
  json="$(payload "$1" "$2")"
  (cd "$1" && printf '%s' "${json}" | CLAUDE_PLUGIN_ROOT="${REPO}" bash -c "${run}" >/dev/null 2>&1) || rc=$?
  echo "${rc}"
}
lines() { if [[ -f "${LOG}" ]]; then wc -l < "${LOG}" | tr -d ' '; else echo 0; fi; }
# last <log> <outcome|fields> — <log>'s last line, read as text: its outcome, the fifth column up to
# the first " ~~ " (agents.sh's EVENT_SEP), or the key=value fields after it, sorted and space-separated.
last() {
  local col rest=""
  col="$(tail -n 1 "$1" | cut -f5)"
  if [[ "$2" == outcome ]]; then echo "${col%% ~~ *}"; return; fi
  if [[ "${col}" == *" ~~ "* ]]; then rest="${col#* ~~ }"; fi
  if [[ -z "${rest}" ]]; then echo; return; fi
  tr ' ' '\n' <<< "${rest}" | LC_ALL=C sort | paste -sd ' ' -
}
VERSION="$(python3 -c 'import json, sys; print(json.load(open(sys.argv[1]))["version"])' "${REPO}/.claude-plugin/plugin.json")"
exits() { [[ "$(call "$1" "$3")" == "$2" ]]; } # <cwd> <code> <command>

blocks() { # <name> <command>: 2 in the project, 0 outside it
  check "blocks ${1}" exits "${P}" 2 "$2"
  check "outside a project allows ${1}" exits "${OUT}" 0 "$2"
}
passes() { # <name> <command>
  check "allows ${1}" exits "${P}" 0 "$2"
  check "outside a project allows ${1}" exits "${OUT}" 0 "$2"
}

blocks "gh pr merge" "gh pr merge 7 --squash"
blocks "gh api .../pulls/<n>/merge" "gh api -X PUT repos/o/r/pulls/7/merge"
blocks "graphql mergePullRequest" "gh api graphql -f query='mutation{mergePullRequest(input:{pullRequestId:\"x\"}){clientMutationId}}'"
blocks "bash -c" 'bash -c "gh pr merge 1"'
blocks "eval" 'eval "gh pr merge 1"'
blocks "python3 -c" "python3 -c \"import os; os.system('gh pr merge 1')\""
blocks "a heredoc written to m.sh and run" "$(printf '%s\n' "cat > m.sh <<'EOF'" 'gh pr merge 1' EOF 'bash m.sh')"
blocks "a pipe into a shell" "echo 'gh pr merge 1' | sh"
# shellcheck disable=SC2016 # the substitution is the hook's to see
blocks "a substitution" 'echo "$(gh pr merge 1)"'
blocks "swarm.sh merge after &&" "cd x && swarm.sh merge ${U}"
blocks "swarm.sh merge before ;" "swarm.sh merge ${U}; echo"
blocks "swarm.sh merge before &" "swarm.sh merge ${U} & echo"
passes "a lone swarm.sh merge" "SWARM_PROJECT=/p /x/bin/swarm.sh merge --head abc ${U} > /tmp/m.log 2>&1"
passes "echo of gh pr merge" 'echo "gh pr merge"'
passes "grep for swarm.sh merge" "grep 'swarm.sh merge' f"
passes "a PR body that mentions gh pr merge" "$(printf '%s\n' "gh pr create --title t --body \"\$(cat <<'EOF'" "it's gh pr merge (no)" EOF ')"')"
passes "gh pr view mergeable" "gh pr view 7 --json mergeable"
blocks "a ( ) group piped into a shell" "(echo 'gh pr merge 1') | sh"
blocks "a { } group piped into a shell" "{ echo 'gh pr merge 1'; } | sh"
# shellcheck disable=SC2016 # the heredoc's substitution is the hook's to see
blocks "a substitution in an unquoted heredoc" "$(printf '%s\n' 'cat <<EOF' '$(gh pr merge 7)' EOF)"
# shellcheck disable=SC2016 # the heredoc's substitution is the hook's to see
passes "a substitution in a quoted heredoc" "$(printf '%s\n' "cat <<'EOF'" '$(gh pr merge 7)' EOF)"
# shellcheck disable=SC2016 # the substitution is the hook's to see
blocks "a heredoc into sh -c" "$(printf '%s\n' 'sh -c "$(cat)" <<EOF' 'gh pr merge 1' EOF)"
blocks "a here-string into python3 -c" "python3 -c \"import os, sys; os.system(sys.stdin.read())\" <<< 'gh pr merge 1'"
blocks "a pipe into gh api graphql --input -" "echo '{\"query\":\"mutation{mergePullRequest(input:{}){clientMutationId}}\"}' | gh api graphql --input -"
blocks "gh -Ro/r pr merge" "gh -Ro/r pr merge 7"
blocks "gh -R=o/r pr merge" "gh -R=o/r pr merge 7"
blocks "gh pr -Ro/r merge" "gh pr -Ro/r merge 7"
passes "a python3 script's argument" "python3 tools/notes.py 'gh pr merge'"
blocks 'gh pr "mer"ge' 'gh pr "mer"ge 7'
blocks "gh pr me''rge" "gh pr me''rge 7"
blocks 'gh pr mer\ge' 'gh pr mer\ge 7'
blocks "a quoted spelling piped into a shell" "echo 'gh pr mer\"\"ge 1' | sh"

was="$(lines)"
call "${P}" "gh pr merge 7" >/dev/null
check "a block writes one incident line" test "$(lines)" -eq $((was + 1))
# shellcheck disable=SC2016 # awk's fields
check "the line has record_event's five fields" awk -F'\t' 'END { exit !(NF == 5 && $1 ~ /^20..-..-..T..:..:..Z$/ && $2 == "incident") }' "${LOG}"
check "  ... its outcome() is merge-blocked: gh pr merge" test "$(last "${LOG}" outcome)" == "merge-blocked: gh pr merge"
check "  ... and from the lead's session its fields() are version= alone, plugin.json's" test "$(last "${LOG}" fields)" == "version=${VERSION}"
call "${P}" "swarm.sh merge ${U}" >/dev/null
check "a pass writes nothing" test "$(lines)" -eq $((was + 1))
check "a worktree's block logs to its main checkout" test "$(call "${W}" "gh pr merge 7")/$(lines)" == "2/$((was + 2))"

# An agent's call adds slug= and role= (agents.tsv's column 2 for the name). The slug reads the role
# first: a builder keeps its whole name, review- and conduct- come off only for a review or conduct
# agent, and the backlog's conductor and any other agent get none. A name swarm.sh's agent_name cut
# gives no slug=: CUT is its own cut of a long review name, so the hook's NAME_MAX cannot drift from
# AGENT_NAME_MAX unseen, and BACKLOG is swarm.sh's own name for the backlog's conductor.
CUT="$(SWARM_PROJECT="${P}" "${REPO}/bin/swarm.sh" _name "review-a-story-slug-well-past-thirty-two-characters")"
BACKLOG="$(SWARM_PROJECT="${P}" "${REPO}/bin/swarm.sh" _conductor backlog)"
mkdir -p "${P}/.swarm"
printf '2026-10-31\t%s\t%s\tclaude\topus\thigh\ts\n' review review-abc review "${CUT}" code review-tuning \
  conduct "${BACKLOG}" conduct conduct-e1 review-fallback fallback-abc code s1abc > "${P}/.swarm/agents.tsv"
# logged <hook command> <command> — the call from ${P} through <hook command> (the hook itself when
# empty): its exit code, the lines it added, and the last line's outcome() and fields(), slash-separated.
logged() {
  local was rc
  was="$(lines)"; rc="$(call "${P}" "$2" "$1")"
  echo "${rc}/$(($(lines) - was))/$(last "${LOG}" outcome)/$(last "${LOG}" fields)"
}
check "an agent's blocked merge logs slug=, role= and version=, plugin.json's" \
  test "$(SWARM_AGENT=review-abc logged "" "gh pr merge 7")" == "2/1/merge-blocked: gh pr merge/role=review slug=abc version=${VERSION}"
check "  ... and one whose name is ${#CUT} characters logs role= and no slug=" \
  test "$(SWARM_AGENT="${CUT}" logged "" "gh pr merge 7")" == "2/1/merge-blocked: gh pr merge/role=review version=${VERSION}"
check "  ... a builder named review-tuning (role code) logs its whole name as slug=" \
  test "$(SWARM_AGENT=review-tuning logged "" "gh pr merge 7")" == "2/1/merge-blocked: gh pr merge/role=code slug=review-tuning version=${VERSION}"
check "  ... a conductor logs its epic as slug=" \
  test "$(SWARM_AGENT=conduct-e1 logged "" "gh pr merge 7")" == "2/1/merge-blocked: gh pr merge/role=conduct slug=e1 version=${VERSION}"
check "  ... the backlog's conductor, ${BACKLOG} (role conduct), logs no slug=" \
  test "$(SWARM_AGENT="${BACKLOG}" logged "" "gh pr merge 7")" == "2/1/merge-blocked: gh pr merge/role=conduct version=${VERSION}"
check "  ... a fallback reviewer (role review-fallback) logs no slug=" \
  test "$(SWARM_AGENT=fallback-abc logged "" "gh pr merge 7")" == "2/1/merge-blocked: gh pr merge/role=review-fallback version=${VERSION}"
check "  ... a builder named s1abc, story s1abc or 1abc, logs no slug=" \
  test "$(SWARM_AGENT=s1abc logged "" "gh pr merge 7")" == "2/1/merge-blocked: gh pr merge/role=code version=${VERSION}"
# A field the guard cannot read is left out, and the block still exits 2 and logs: were the reads to fail
# the guard, the wrapper would let through a call that does not say merge. plugin <dir> [<plugin.json
# text>] copies the hook into <dir>/hooks and bin/lib/binary.sh into <dir>/bin/lib, beside a plugin.json
# holding the text, or none, and prints the command that runs it.
plugin() {
  mkdir -p "$1/hooks" "$1/bin/lib" "$1/.claude-plugin" && cp "${HOOK}" "$1/hooks/" && cp "${REPO}/bin/lib/binary.sh" "$1/bin/lib/"
  [[ $# -lt 2 ]] || printf '%s' "$2" > "$1/.claude-plugin/plugin.json"
  echo "bash '$1/hooks/merge-guard.sh'"
}
chmod 000 "${P}/.swarm/agents.tsv"
none="$(plugin "${ROOT}/plug-none")"
check "with agents.tsv unreadable and no plugin.json, an agent's merge still blocks and logs, with slug= alone" \
  test "$(SWARM_AGENT=review-abc logged "${none}" "gh pr merge 7")" == "2/1/merge-blocked: gh pr merge/slug=abc"
check "  ... and so does its git clean in the main checkout" \
  test "$(SWARM_AGENT=review-abc logged "${none}" "git clean -fd")" == "2/1/guard-blocked: git clean in the main checkout/slug=abc"
chmod 644 "${P}/.swarm/agents.tsv"
check "with plugin.json not JSON, a merge still blocks and logs, with no version=" \
  test "$(logged "$(plugin "${ROOT}/plug-bad" '{"version": ')" "gh pr merge 7")" == "2/1/merge-blocked: gh pr merge/" # vacuous-test: ok, a plugin.json that is not JSON on purpose
check "with plugin.json holding no version, a merge still blocks and logs, with no version=" \
  test "$(logged "$(plugin "${ROOT}/plug-nover" '{"name": "swarm-dev"}')" "gh pr merge 7")" == "2/1/merge-blocked: gh pr merge/"
printf 'x\t\377\376\treview-abc\n' >> "${P}/.swarm/agents.tsv"
check "with agents.tsv holding bytes that are not UTF-8, an agent's merge still blocks and logs, with no role=" \
  test "$(SWARM_AGENT=review-abc logged "" "gh pr merge 7")" == "2/1/merge-blocked: gh pr merge/slug=abc version=${VERSION}"
rm "${P}/.swarm/agents.tsv"

# swarm.sh init makes a .claude/swarm/ and no config. Left untracked, a story worktree beside the
# repo has no .claude at all, so the guard looks from its main checkout too.
Q="${ROOT}/plain"; mkdir -p "${Q}/.claude/swarm"
git -C "${Q}" init -q && git -C "${Q}" -c user.name=t -c user.email=t@t commit -q --allow-empty -m init
git -C "${Q}" worktree add -q "${ROOT}/plain-wt/s" -b story/s
check "a .claude/swarm/ with no config is a project" exits "${Q}" 2 "gh pr merge 7"
check "its story worktree, with no .claude, is guarded" exits "${ROOT}/plain-wt/s" 2 "gh pr merge 7"
check "  ... and logs to the main checkout" test "$(wc -l < "${Q}/.swarm/events.tsv" | tr -d ' ')" -eq 2

# Once a call says merge the guard fails closed: input it cannot read, a call too big for an environment
# variable. When the guard cannot run, the wrapper refuses by word a call that says merge and, in a swarm
# project, the commands that lose work; tests/guard_lose_forms_test.sh has each of them.
feed() { local rc=0; "${BASH}" "${HOOK}" < "$1" >/dev/null 2>&1 || rc=$?; echo "${rc}"; } # <file>
# feed_err <file> — what the hook prints on stderr, fed <file>.
feed_err() { "${BASH}" "${HOOK}" < "$1" 2>&1 >/dev/null || true; }
printf '{"cwd": "%s", "tool_input": {"command": "git merge x"}}' "${OUT}" > "${ROOT}/says-merge.json"
printf '{"cwd": "%s", "tool_input": {"command": "gh pr merge 7"}}' "${P}" > "${ROOT}/raw.json"
printf '{"tool_input": {"command": "ls"}}' > "${ROOT}/ls.json"
printf '{"cwd": "%s", "tool_input": {"command": "git checkout -- f"}}' "${W}" > "${ROOT}/says-git.json"
printf '{"cwd": "%s", "tool_input": {"command": "git checkout -- f"}}' "${OUT}" > "${ROOT}/says-git-out.json"
printf '{"tool_input": {"command": "merge' > "${ROOT}/bad.json" # vacuous-test: ok, bad JSON on purpose
python3 -c 'import json, sys
for c in ("gh pr merge 7 # ", "echo \"gh pr merge 7\" # "):
    print(json.dumps({"cwd": sys.argv[1], "tool_input": {"command": c + "x" * 3000000}}))' "${P}" > "${ROOT}/big.jsonl"
head -1 "${ROOT}/big.jsonl" > "${ROOT}/big-merge.json"; tail -1 "${ROOT}/big.jsonl" > "${ROOT}/big-echo.json"
check "input it cannot read that says merge is refused" test "$(feed "${ROOT}/bad.json")" == 2
check "a 3 MB raw merge is refused" test "$(feed "${ROOT}/big-merge.json")" == 2
check "a 3 MB mention reaches the guard and passes" test "$(feed "${ROOT}/big-echo.json")" == 0

# The routes where the guard cannot run. On each, ls passes and a raw merge is refused in one line that
# names the cause and the fix. NOB is an installed copy with no binary (no .git), NOG a git checkout with
# none, and NOQ an installed copy whose binary_present answers 2 with its line, as it does on macOS for a
# binary that carries the quarantine mark; the rest are SWARMDEV_BIN stubs.
NOB="${ROOT}/nobin"; NOG="${ROOT}/nogit"; NOQ="${ROOT}/quarantine"
for d in "${NOB}" "${NOG}" "${NOQ}"; do plugin "${d}" '{"version": "1.2.3"}' > /dev/null; done
git -C "${NOG}" init -q
printf '#!/bin/sh\nexit 0\n' > "${NOQ}/swarm" && chmod +x "${NOQ}/swarm"
QLINE="${NOQ}/swarm carries macOS's quarantine mark (com.apple.quarantine), so swarm.sh did not run it: delete it"
printf 'binary_present() { echo "binary: %s" >&2; return 2; }\n' "${QLINE}" >> "${NOQ}/bin/lib/binary.sh"
# stub <name> <sh body> — ${ROOT}/stub-<name>, a binary that runs <body>.
stub() { printf '#!/bin/sh\n%s\n' "$2" > "${ROOT}/stub-$1" && chmod +x "${ROOT}/stub-$1"; }
stub exit1 'exit 1'
stub panic 'echo "panic: runtime error: index out of range" >&2; exit 2'
stub nocmd "echo \"swarm: the binary has no command '_guard'\" >&2; exit 2"
JUDGE="cannot judge: git ran past the guard's bound of 10s"
stub judge "echo \"merge-guard: ${JUDGE}\" >&2; exit 3"
FIX_BIN="set SWARMDEV_BIN to a swarm binary that runs, or unset it"
# on <hook> <file> [env word...] — <hook>'s stderr, fed <file>, then its exit code on a line of its own, run
# under env with the words (-u NAME, NAME=value).
on() {
  local hook="$1" file="$2" err rc=0; shift 2
  err="$(env "$@" "${BASH}" "${hook}" < "${file}" 2>&1 >/dev/null)" || rc=$?
  printf '%s\nexit %s\n' "${err}" "${rc}"
}
# cannot <route> <hook> <cause> <fix> [env word...] — on that route ls passes, and a raw merge is refused in
# the cannot-run line.
cannot() {
  local route="$1" hook="$2" cause="$3" fix="$4"; shift 4
  check "${route}: ls passes" test "$(on "${hook}" "${ROOT}/ls.json" "$@")" == $'\nexit 0'
  check "${route}: a raw merge is refused in one line, naming the cause and the fix" test "$(on "${hook}" "${ROOT}/raw.json" "$@")" \
    == "merge-guard: the guard cannot run (${cause}), so a call that says merge is refused: ${fix}"$'\nexit 2'
}
cannot "an installed copy with no binary" "${NOB}/hooks/merge-guard.sh" \
  "no swarm binary: SWARMDEV_BIN is unset and ${NOB} is not a git checkout" "run swarm.sh version, which fetches it" -u SWARMDEV_BIN
cannot "a git checkout with no binary" "${NOG}/hooks/merge-guard.sh" \
  "no swarm binary: SWARMDEV_BIN is unset and ${NOG}/swarm is not an executable file" "run go build ./cmd/swarm in ${NOG}" -u SWARMDEV_BIN
cannot "an installed copy whose binary_present answers 2" "${NOQ}/hooks/merge-guard.sh" "${QLINE}" \
  "delete ${NOQ}/swarm, then run swarm.sh version" -u SWARMDEV_BIN
cannot "a binary that exits 1" "${HOOK}" "the swarm binary exited 1" "${FIX_BIN}" "SWARMDEV_BIN=${ROOT}/stub-exit1"
cannot "a binary that panics and exits 2" "${HOOK}" "the swarm binary exited 2" "${FIX_BIN}" "SWARMDEV_BIN=${ROOT}/stub-panic"
cannot "an older binary with no _guard, which exits 2" "${HOOK}" "the swarm binary exited 2" "${FIX_BIN}" "SWARMDEV_BIN=${ROOT}/stub-nocmd"
cannot "a binary that cannot judge the call, exit 3" "${HOOK}" "${JUDGE}" "${FIX_BIN}" "SWARMDEV_BIN=${ROOT}/stub-judge"
check "  ... which counts it as inside a swarm project, with no git of the wrapper's own: git checkout -- f from outside one is refused" \
  test "$(on "${HOOK}" "${ROOT}/says-git-out.json" "SWARMDEV_BIN=${ROOT}/stub-judge")" \
  == "merge-guard: the guard cannot run (${JUDGE}), so git checkout is refused: ${FIX_BIN}"$'\nexit 2'
# With no binary, the lose-work words are refused in a swarm project alone.
NOB_LINE="merge-guard: the guard cannot run (no swarm binary: SWARMDEV_BIN is unset and ${NOB} is not a git checkout), so"
check "with no binary a call that says merge is refused" \
  test "$(on "${NOB}/hooks/merge-guard.sh" "${ROOT}/says-merge.json" -u SWARMDEV_BIN)" == "${NOB_LINE} a call that says merge is refused: run swarm.sh version, which fetches it"$'\nexit 2'
check "  ... and git checkout -- f in a swarm project is refused, by word, in one line that names the cause, the word and the fix" \
  test "$(on "${NOB}/hooks/merge-guard.sh" "${ROOT}/says-git.json" -u SWARMDEV_BIN)" == "${NOB_LINE} git checkout is refused: run swarm.sh version, which fetches it"$'\nexit 2'
check "  ... and outside a swarm project it passes" test "$(on "${NOB}/hooks/merge-guard.sh" "${ROOT}/says-git-out.json" -u SWARMDEV_BIN)" == $'\nexit 0'

# The rules read the command alone, never the cwd or description. A binary that exits 1 refuses any call
# that says merge and, in a swarm project, one that says a word that loses work.
printf '{"cwd": "%s/github.com/merge-cd", "tool_input": {"command": "ls github.com/abcd", "description": "merge, then cd and git"}}' "${ROOT}" > "${ROOT}/says-none.json"
printf '{"cwd": "%s", "tool_input": {"command": "git status", "description": "before the merge"}}' "${W}" > "${ROOT}/desc-merge.json"
EXIT1="SWARMDEV_BIN=${ROOT}/stub-exit1"
check "a call that says merge, git and cd only in its cwd and description passes a binary that exits 1" test "$(on "${HOOK}" "${ROOT}/says-none.json" "${EXIT1}")" == $'\nexit 0'
check "a git status whose description says merge passes a binary that exits 1" test "$(on "${HOOK}" "${ROOT}/desc-merge.json" "${EXIT1}")" == $'\nexit 0'
check "a binary that exits 1 refuses git checkout -- f in a swarm project, by word, in one line that names the exit and the word" \
  test "$(on "${HOOK}" "${ROOT}/says-git.json" "${EXIT1}")" == "merge-guard: the guard cannot run (the swarm binary exited 1), so git checkout is refused: ${FIX_BIN}"$'\nexit 2'
check "  ... but not outside a swarm project" test "$(on "${HOOK}" "${ROOT}/says-git-out.json" "${EXIT1}")" == $'\nexit 0'
# The merge word gives the says the wrapper hands the guard. SAYS is a binary that records the says it is
# handed and exits 1, so the wrapper then refuses the call as one that says merge exactly when it handed it
# merge. Each case is a command as the call's JSON holds it, after git: merge and MERGE with, in one gap
# between two letters, the quotes and backslashes the word is read through or parted at. plain_says is the
# reading the merge word keeps: JSON's \n, \r, \t, \v and \f and env -S's \_ part words, and the quotes and
# backslashes go.
SAYS="${ROOT}/says-bin"
# shellcheck disable=SC2016 # $2 is the stub's own
printf '#!/bin/sh\necho "$2" > "%s/says"\nexit 1\n' "${ROOT}" > "${SAYS}" && chmod +x "${SAYS}"
# plain_says <command, as JSON holds it> — merge when that reading of it says merge, in either case, else other.
plain_says() {
  local plain
  plain="$(printf '%s' "$1" | sed 's/\\[nrtvf_]/ /g' | tr -d "\"'\\\\")"
  if [[ ${plain} == *[Mm][Ee][Rr][Gg][Ee]* ]]; then echo merge; else echo other; fi
}
# agrees <command, as JSON holds it> — the wrapper hands the guard plain_says' answer for git <command>, and
# refuses it as a call that says merge for merge and passes it for other, outside every swarm project.
agrees() {
  local err says=""
  rm -f "${ROOT}/says"
  printf '{"cwd": "%s", "tool_input": {"command": "git %s"}}' "${OUT}" "$1" > "${ROOT}/agree.json"
  err="$(SWARMDEV_BIN="${SAYS}" feed_err "${ROOT}/agree.json")"
  [[ ! -f "${ROOT}/says" ]] || says="$(cat "${ROOT}/says")"
  [[ "${says}" == "$(plain_says "git $1")" ]] || return 1
  case "${says}" in
    merge) [[ "${err}" == "merge-guard: the guard cannot run (the swarm binary exited 1), so a call that says merge is refused: ${FIX_BIN}" ]] ;;
    other) [[ -z "${err}" ]] ;;
  esac
}
for letters in "m e r g e" "M E R G E"; do
  read -r l1 l2 l3 l4 l5 <<< "${letters}"
  # shellcheck disable=SC1003 # each word is the JSON's own text, a lone backslash among them
  for j in '\"' "''" '\\' '\' '\\\"' '\"\\' '\n' '\\t' '\\_'; do
    for c in "${l1}${j}${l2}${l3}${l4}${l5}" "${l1}${l2}${j}${l3}${l4}${l5}" "${l1}${l2}${l3}${j}${l4}${l5}" "${l1}${l2}${l3}${l4}${j}${l5}"; do
      check "the merge word and the quote-dropping reading agree on git ${c}" agrees "${c}"
    done
  done
done
# The words are matched in the C locale, and the binary gets back the LC_ALL the hook was given, set or not.
# shellcheck disable=SC2016 # the stub's own LC_ALL
printf '#!/bin/sh\necho "${LC_ALL-unset}" > "%s/lc"\nexit 0\n' "${ROOT}" > "${ROOT}/lc-bin" && chmod +x "${ROOT}/lc-bin"
# lc_seen [env word...] — the LC_ALL the binary sees when the hook runs ls under env with the words.
lc_seen() { rm -f "${ROOT}/lc"; env "$@" SWARMDEV_BIN="${ROOT}/lc-bin" "${BASH}" "${HOOK}" < "${ROOT}/ls.json" > /dev/null 2>&1; cat "${ROOT}/lc" 2>/dev/null || true; }
check "the binary gets the hook's LC_ALL, en_US.UTF-8, though the words are matched in the C locale" test "$(lc_seen LC_ALL=en_US.UTF-8)" == en_US.UTF-8
check "  ... and no LC_ALL when the hook has none" test "$(lc_seen -u LC_ALL)" == unset
# An error in the lose-work rules lets the call through, even one that says merge: status output
# that is not UTF-8 makes the dirty-file check raise.
mkdir -p "${ROOT}/oddgit" && printf '#!/bin/sh\ncase " $* " in *" status "*) printf "\\377\\n"; exit 0 ;; esac\nexec "%s" "$@"\n' "$(command -v git)" > "${ROOT}/oddgit/git" && chmod +x "${ROOT}/oddgit/git"
check "an error in the lose-work rules fails open, even in a call that says merge" test "$(PATH="${ROOT}/oddgit:${PATH}" call "${W}" "git checkout -- f # before the merge")" == 0

# hook_for <tool> — the command hooks.json's PreToolUse runs for <tool>, its matcher read as names
# parted by |: nothing when none names the tool. Claude Code before 2.1.314 ran no Bash hook on Monitor.
hook_for() {
  python3 -c 'import json, sys
h = json.load(open(sys.argv[1]))["hooks"]["PreToolUse"]
print("\n".join(e["hooks"][0]["command"] for e in h if sys.argv[2] in e["matcher"].split("|")))' "${REPO}/hooks/hooks.json" "$1"
}
hook_cmd="$(hook_for Bash)"
# shellcheck disable=SC2016 # the literal hooks.json holds
check "hooks.json runs the guard under CLAUDE_PLUGIN_ROOT on Bash" test "${hook_cmd}" == '"${CLAUDE_PLUGIN_ROOT}/hooks/merge-guard.sh"'
check "hooks.json's command blocks a raw gh pr merge" test "$(call "${P}" "gh pr merge 7" "${hook_cmd}")" == 2

# as <agent|lead> <cwd> <code> <command> — hooks.json's command exits <code>, in a swarm agent's
# session (SWARM_AGENT set) or the lead's.
as() {
  local rc
  if [[ "$1" == agent ]]; then rc="$(SWARM_AGENT=b1 call "$2" "$4" "${hook_cmd}")"; else rc="$(call "$2" "$4" "${hook_cmd}")"; fi
  [[ "${rc}" == "$3" ]]
}
check "an agent's git checkout main in the main checkout blocks" as agent "${P}" 2 "git checkout main"
for c in "switch main" "restore x" "reset --hard" "stash" "clean -fd"; do
  check "an agent's git ${c} in the main checkout blocks" as agent "${P}" 2 "git ${c}"
done
check "an agent's git -C <main checkout> restore x blocks" as agent "${W}" 2 "git -C ${P} restore x"
check "an agent's cd <main checkout> && git stash blocks" as agent "${W}" 2 "cd ${P} && git stash"
check "git checkout -- f on a dirty f blocks" as lead "${W}" 2 "git checkout -- f"
check "git checkout f on a dirty f blocks" as lead "${W}" 2 "git checkout f"
check "cd /nope; cp a b blocks" as lead "${W}" 2 "cd /nope; cp a b"
# The cd rule reads a command's own cd, never one in a while, until or if condition, and such a cd
# never moves where later git commands run: the git rule still checks them where the call runs.
# shellcheck disable=SC2016 # the $( ) is the hook's to see
for c in "while cd /nope; do sleep 1; done" "until cd /nope; do sleep 1; done" "while ! cd /nope; do sleep 1; done" \
         "if cd /nope; then cp a b; fi" "if ! cd /nope; then exit 1; fi" 'if cd "$(mktemp -d)"; then ls; fi'; do
  check "${c} passes" as lead "${W}" 0 "${c}"
done
check "an agent's until cd /nope; do git reset --hard; done in the main checkout blocks" as agent "${P}" 2 "until cd /nope; do git reset --hard; done"
check "an agent's if cd /nope; then :; fi; git reset --hard in the main checkout blocks" as agent "${P}" 2 "if cd /nope; then :; fi; git reset --hard"
check "  ... but a cd before ; in its body still blocks" as lead "${W}" 2 "while true; do cd /nope; cp a b; done"
check "read x; cd /nope; cp a b blocks" as lead "${W}" 2 "read x; cd /nope; cp a b"
check "  ... and logs guard-blocked to the main checkout" test "$(last "${LOG}" outcome)" == "guard-blocked: cd before ;"
# said <agent|lead> <cwd> <command> — what the hook prints on stderr for <command>, then its exit code
# on a line of its own.
said() {
  local err rc=0 who=""
  [[ "$1" == lead ]] || who=b1
  err="$(cd "$2" && payload "$2" "$3" | SWARM_AGENT="${who}" bash "${HOOK}" 2>&1 >/dev/null)" || rc=$?
  printf '%s\nexit %s\n' "${err}" "${rc}"
}
# last_line <said output> — the stderr's last line, before the exit line.
last_line() { sed -n 'x;$p' <<< "$1"; }
# shellcheck disable=SC2016 # the backticks are the message's
CD_PLAIN='merge-guard: blocked (cd before ;). If the cd fails, the rest runs where you were: use `cd <dir> || exit 1 &&`.'
# A refused lone `cd <dir>; <rest>` ends with the command rewritten for the agent to run; anything
# more complex keeps the plain refusal, with no rewrite line.
out="$(said lead "${W}" "cd /tmp/x; make test TESTS=a")"
check "cd /tmp/x; make test TESTS=a is refused, ending on the rewritten command" \
  test "$(tail -1 <<< "${out}")|$(last_line "${out}")" == "exit 2|cd /tmp/x || exit 1 && make test TESTS=a"
# shellcheck disable=SC2016 # the quoted cd is the hook's to see
out="$(said lead "${W}" 'cd "$WT" ; ls -l 2>&1')"
# shellcheck disable=SC2016 # the rewrite keeps the quotes
check "cd \"\$WT\" ; ls -l 2>&1 keeps its quotes and its 2>&1 in the rewrite" test "$(last_line "${out}")" == 'cd "$WT" || exit 1 && ls -l 2>&1'
for c in "cd a; b; c" "cd a b; c" "cd a; printf x\\ " "cd a; sleep 9 &" "cd a; # x" "X=1 cd a; b" "cd a; b
c" "while true; do cd /nope; cp a b; done"; do
  out="$(said lead "${W}" "${c}")"
  check "${c//$'\n'/\\n} is refused with today's message and no rewrite line" test "${out}" == "${CD_PLAIN}
exit 2"
done
check "an agent's git checkout main in a story worktree passes" as agent "${W}" 0 "git checkout main"
check "an agent's git -C <story worktree> restore x passes" as agent "${P}" 0 "git -C ${W} restore x"
for c in "stash list" "stash show" "clean -n" "clean --dry-run" "clean -nd"; do
  check "an agent's git ${c} in the main checkout passes" as agent "${P}" 0 "git ${c}"
done
check "the lead's git checkout main in the main checkout passes" as lead "${P}" 0 "git checkout main"
check "git checkout -- g on a clean g passes" as lead "${W}" 0 "git checkout -- g"
check "git checkout -- s on a staged-only s passes" as lead "${W}" 0 "git checkout -- s"
check "git checkout HEAD -- s on a staged-only s blocks" as lead "${W}" 2 "git checkout HEAD -- s"
check "git checkout -q HEAD s on a staged-only s blocks" as lead "${W}" 2 "git checkout -q HEAD s"
# The hook's git status only reads: it leaves a stale index as it is, so it never takes index.lock.
idx="$(git -C "${W}" rev-parse --path-format=absolute --git-path index)"
touch -t 202001010000 "${W}/g"; was_idx="$(cksum < "${idx}")"
check "the hook's git status leaves a stale index alone" test "$(call "${W}" "git checkout -- g")/$(cksum < "${idx}")" == "0/${was_idx}"
# shellcheck disable=SC2016 # the substitution is the hook's to see
check 'DIR=$(cd "$(dirname x)"; pwd) passes' as lead "${W}" 0 'DIR=$(cd "$(dirname x)"; pwd)'
check "cd d || exit 1 && cp a b passes" as lead "${W}" 0 "cd d || exit 1 && cp a b"
# A conflict in g: checking out a side resolves it and drops no work.
C="${ROOT}/conflict"; G=(git -c user.name=t -c user.email=t@t -C "${C}")
git -C "${P}" worktree add -q "${C}" -b story/c
echo d > "${C}/g"; "${G[@]}" commit -qam d; "${G[@]}" branch -q story/d; "${G[@]}" reset -q --hard HEAD~1
echo c > "${C}/g"; "${G[@]}" commit -qam c; "${G[@]}" merge -q story/d >/dev/null 2>&1 || true
check "git checkout --theirs g on a conflicted g passes" as lead "${C}" 0 "git checkout --theirs g"
check "outside a project, cd /nope; cp a b passes" as lead "${OUT}" 0 "cd /nope; cp a b"
# In a swarm project's main checkout, any session's git reset --hard, restore or clean that would drop
# work there is refused, naming the files; a clean main checkout and a worktree pass. M is a project
# as init leaves it: .claude/swarm/config, and .swarm/ ignored, which only clean -x or -X reaches.
M="${ROOT}/main"; MW="${ROOT}/main-wt"; A="board/stories/a.md"; N="board/stories/new.md"
mkdir -p "${M}/.claude/swarm" "${M}/board/stories" "${M}/.swarm"
echo "merge = human" > "${M}/.claude/swarm/config"; echo .swarm/ > "${M}/.gitignore"; echo a > "${M}/${A}"
git -C "${M}" init -q && git -C "${M}" add . && git -C "${M}" -c user.name=t -c user.email=t@t commit -qm init
git -C "${M}" worktree add -q "${MW}" -b story/m
git -C "${M}" worktree add -q "${ROOT}/main-n" -b story/n   # story/n has ${N} as "other", files board/x and board/l.md and a folder board/d
mkdir -p "${ROOT}/main-n/board/d" && echo other > "${ROOT}/main-n/${N}" && echo x > "${ROOT}/main-n/board/x" && echo f > "${ROOT}/main-n/board/d/f"
echo l > "${ROOT}/main-n/board/l.md"
git -C "${ROOT}/main-n" add . && git -C "${ROOT}/main-n" -c user.name=t -c user.email=t@t commit -qm n
echo x > "${M}/.swarm/events.tsv"
# names <cwd> <path> <command> — the lead's call of <command> from <cwd> is refused, naming <path>.
names() {
  local err rc=0
  err="$(cd "$1" && payload "$1" "$3" | bash "${HOOK}" 2>&1 >/dev/null)" || rc=$?
  [[ "${rc}" == 2 && "${err}" == *"$2"* ]]
}
for c in "reset --hard" "restore ${A}" "restore ." "clean -fd"; do
  check "git ${c} in a clean main checkout passes" as lead "${M}" 0 "git ${c}"
done
check "an agent's git reset --hard in a clean main checkout still blocks" as agent "${M}" 2 "git reset --hard"
check "git clean -fdx with only an ignored .swarm/ file blocks, naming it" names "${M}" ".swarm/" "git clean -fdx"
echo new > "${M}/${N}"   # untracked only
check "git clean -fd with an untracked story file blocks, naming it" names "${M}" "${N}" "git clean -fd"
check "  ... and logs guard-blocked: git clean" test "$(last "${M}/.swarm/events.tsv" outcome)" == "guard-blocked: git clean would drop work in the main checkout"
check "  ... git clean -n passes" as lead "${M}" 0 "git clean -n"
check "  ... git reset --hard, which keeps untracked files, passes" as lead "${M}" 0 "git reset --hard"
check "  ... git reset --hard story/n, which has it with other content, blocks, naming it" names "${M}" "${N}" "git reset --hard story/n"
echo other > "${M}/${N}"
check "  ... and with the same content passes" as lead "${M}" 0 "git reset --hard story/n"
mkdir -p "${M}/board/x" && echo y > "${M}/board/x/y"
check "  ... an untracked board/x/y where story/n has a file board/x blocks, naming board/x" names "${M}" "It drops board/x:" "git reset --hard story/n"
rm -r "${M}/board/x"; echo y > "${M}/board/d"
check "  ... an untracked file board/d where story/n has a folder board/d blocks, naming it" names "${M}" "board/d" "git reset --hard story/n"
rm "${M}/board/d"; echo board/x > "${M}/.git/info/exclude"; echo mine > "${M}/board/x"
check "  ... an ignored board/x with other content than story/n's blocks, naming it" names "${M}" "board/x" "git reset --hard story/n"
rm "${M}/board/x"; : > "${M}/.git/info/exclude"
echo new > "${M}/${N}"; ln -s stories "${M}/board/l.md"   # a link to a folder, which hash-object cannot read
check "  ... ${N} with other content beside a board/l.md that cannot be hashed blocks, naming it" names "${M}" "${N}" "git reset --hard story/n"
rm "${M}/board/l.md"
check "  ... git restore --source=story/n ${N} over the untracked file blocks, naming it" names "${M}" "${N}" "git restore --source=story/n ${N}"
check "  ... and so does git restore -s story/n ${N}" names "${M}" "${N}" "git restore -s story/n ${N}"
echo new > "${M}/${N}"; : > "${M}/-n"
check "  ... git clean -fd -- -n, of a file named -n, blocks" names "${M}" "It drops -n" "git clean -fd -- -n"
rm "${M}/-n"
check "  ... git clean -fd --no-dry-run blocks, naming it" names "${M}" "${N}" "git clean -fd --no-dry-run"
check "  ... and the hook's own dry run leaves it there" test -f "${M}/${N}"
check "  ... git clean -n --no-dry-run blocks" names "${M}" "${N}" "git clean -n --no-dry-run"
check "  ... git clean -fd -e -n, whose -n is a pattern, blocks" names "${M}" "${N}" "git clean -fd -e -n"
echo edit >> "${M}/${A}" && git -C "${M}" add "${A}"   # a staged-only change, and the untracked file
check "git reset --hard with a staged-only change blocks, naming it" names "${M}" "${A}" "git reset --hard"
check "  ... git restore ${A}, which restores from the index, passes" as lead "${M}" 0 "git restore ${A}"
check "  ... git restore --staged --worktree ${A} blocks" names "${M}" "${A}" "git restore --staged --worktree ${A}"
check "  ... git restore -SW ${A} blocks" names "${M}" "${A}" "git restore -SW ${A}"
git -C "${M}" reset -q -- "${A}"   # an unstaged change
for c in "reset --hard" "restore ${A}" "restore ."; do
  check "git ${c} with an unstaged change blocks, naming it" names "${M}" "${A}" "git ${c}"
done
check "  ... git restore --staged ${A} passes" as lead "${M}" 0 "git restore --staged ${A}"
printf '%s\n' "${A}" > "${ROOT}/paths"
check "  ... git restore --pathspec-from-file blocks" names "${M}" "${A}" "git restore --pathspec-from-file=${ROOT}/paths"
check "  ... git -C <main checkout> reset --hard from a worktree blocks" as lead "${MW}" 2 "git -C ${M} reset --hard"
# From a cwd in no project (a lead whose session sits above its repos), a cd into the main checkout
# counts as being there: the hook reads the project where the cd goes, not the call's cwd alone.
was="$(wc -l < "${M}/.swarm/events.tsv")"
check "  ... from outside every project, cd <main checkout> || exit 1 && git reset --hard blocks, naming it" names "${OUT}" "${A}" "cd ${M} || exit 1 && git reset --hard"
check "  ... and logs guard-blocked to the main checkout" \
  test "$(($(wc -l < "${M}/.swarm/events.tsv") - was))/$(last "${M}/.swarm/events.tsv" outcome)" == "1/guard-blocked: git reset --hard would drop work in the main checkout"
check "  ... so does cd <main checkout> || exit 1 && git checkout -- ${A}" as lead "${OUT}" 2 "cd ${M} || exit 1 && git checkout -- ${A}"
check "  ... and cd <main checkout> || exit 1 && git clean -fd, naming ${N}" names "${OUT}" "${N}" "cd ${M} || exit 1 && git clean -fd"
echo edit >> "${MW}/${A}"; echo new > "${MW}/${N}"
for c in "reset --hard" "restore ${A}" "restore ." "clean -fd"; do
  check "git ${c} in a worktree with the same changes passes" as lead "${MW}" 0 "git ${c}"
done
check "  ... and from outside every project, cd <worktree> && git reset --hard passes" as lead "${OUT}" 0 "cd ${MW} && git reset --hard"
# A kill by name or pattern, or of PID 0 or -1 (every process the user owns), can hit another
# session's process; a kill of a PID the agent holds cannot.
# shellcheck disable=SC2016 # the substitution is the hook's to see
for c in "pkill -f sleep" "killall sleep" 'kill $(pgrep sleep)' "kill -9 -1" "kill -- -1" "kill 0"; do
  was="$(lines)"
  check "an agent's ${c} blocks" as agent "${W}" 2 "${c}"
  check "  ... and logs guard-blocked: pattern-kill" test "$(lines)/$(last "${LOG}" outcome)" == "$((was + 1))/guard-blocked: pattern-kill"
  check "the lead's ${c} passes" as lead "${W}" 0 "${c}"
done
out="$(said agent "${W}" "pkill -f foo")"
check "an agent's pkill -f foo is refused, saying to kill by PID or with stop_test_group" \
  test "$(tail -1 <<< "${out}")|$(grep -c "kill by PID, the one you started (\$!), or with stop_test_group" <<< "${out}")" == "exit 2|1"
# shellcheck disable=SC2016 # $! is the hook's to see
for c in 'kill $!' "kill 1234" "kill -9 1234" "kill -s TERM 1234" "echo pkill"; do
  check "an agent's ${c} passes" as agent "${W}" 0 "${c}"
  check "the lead's ${c} passes" as lead "${W}" 0 "${c}"
done
# A stop signal freezes the process it reaches, and a frozen agent breaks its pane's terminal: the
# guard refuses one in every session, the lead's too, through the swarm binary's _kill-check
# (SWARMDEV_BIN, which make test builds). STOPNUM is this machine's number for STOP, as its own shell
# gives it. If the hook stops asking the binary, or asks it only in an agent's session, or stops reading
# past a pipe, a wrapper, a runner or an if, the refusals go red; if it refuses a CONT, the passes do.
STOPNUM="$(bash -c 'kill -l STOP')"
for c in "kill -STOP 1234" "kill -TSTP 1234" "kill -s STOP 1234" "kill -s TSTP 1234" "kill -${STOPNUM} 1234" \
  "pkill -STOP -f claude" "killall -s TSTP claude" "pgrep -f claude | xargs kill -STOP" "timeout 5 kill -STOP 1234" \
  "if kill -STOP 1234; then :; fi" "sudo env FOO=1 /bin/kill -STOP 1234" "killall -qs STOP claude" \
  "timeout .5 /bin/kill -STOP 1234" "/usr/bin/time -f %E /bin/kill -STOP 1234" "env -S 'kill -STOP 1234'" \
  "env -S \"'kill' -STOP 1234\"" "env -Skill -STOP 1234" "env -S 'kill\_-STOP\_1234'" "env -S 'kill\cignored' -STOP 1234" "env -S \"ki''ll\cignored\" -STOP 1234" \
  "kill -s \$'STOP' 1234"; do
  was="$(lines)"
  check "the lead's ${c} blocks" as lead "${W}" 2 "${c}"
  check "  ... and logs guard-blocked: stop signal" test "$(lines)/$(last "${LOG}" outcome)" == "$((was + 1))/guard-blocked: stop signal"
  check "an agent's ${c} blocks" as agent "${W}" 2 "${c}"
done
out="$(said lead "${W}" "kill -STOP 1234")"
check "the lead's kill -STOP 1234 is refused, naming swarm.sh hold --lead and swarm.sh close" \
  test "$(tail -1 <<< "${out}")|$(grep -c 'swarm.sh hold --lead <slug> <why>.*swarm.sh close <agent>' <<< "${out}")" == "exit 2|1"
for c in "kill -CONT 1234" "kill -s CONT 1234"; do
  check "the lead's ${c} passes" as lead "${W}" 0 "${c}"
  check "an agent's ${c} passes" as agent "${W}" 0 "${c}"
done
# With no binary the wrapper refuses by word: an agent's kill by name, and no stop signal, which no word names.
NO_BIN="merge-guard: the guard cannot run (SWARMDEV_BIN names '${ROOT}/no-binary', which is not a file), so"
check "with no binary, the lead's kill -STOP 1234 passes" \
  test "$(SWARMDEV_BIN="${ROOT}/no-binary" call "${W}" "kill -STOP 1234")" == 0
check "with no binary, an agent's pkill -f x is refused, with the cannot-run line and its fix" \
  test "$(SWARMDEV_BIN="${ROOT}/no-binary" said agent "${W}" "pkill -f x")" == "${NO_BIN} an agent's pkill is refused: ${FIX_BIN}"$'\nexit 2'
# An agent outside every swarm project, whose SWARM_PROJECT names a board (a story in another repo), gets
# only the story-branch rule and the one on --asked: the kill rules stay inside a swarm project, as the other lose-work rules do.
check "an agent outside every swarm project, whose SWARM_PROJECT is P, passes kill -STOP 1234: the kill rules do not read it there" \
  test "$(SWARM_PROJECT="${P}" SWARM_AGENT=b1 call "${OUT}" "kill -STOP 1234")" == 0
# An agent waits on CI with swarm.sh wait-pr, never a watch or a loop of its own; one read passes.
for c in "gh pr checks 271 --watch" "until gh pr checks 271; do sleep 30; done" "while ! gh -R o/r pr checks 271; do sleep 30; done"; do
  was="$(lines)"
  check "an agent's ${c} blocks" as agent "${W}" 2 "${c}"
  check "  ... and logs guard-blocked: gh pr checks loop" test "$(lines)/$(last "${LOG}" outcome)" == "$((was + 1))/guard-blocked: gh pr checks loop"
  check "the lead's ${c} passes" as lead "${W}" 0 "${c}"
done
# Each tool that runs a shell command gets the rule, through the hook hooks.json names for it.
watch="gh pr checks ${U} --watch --interval 30"
# by_tool <tool> <agent|lead> — the exit code of <tool>'s ${watch} through its hook, then its stderr.
# With no hook for the tool, the call runs: 0.
by_tool() {
  local cmd rc=0 out=""
  cmd="$(hook_for "$1")"
  [[ "$2" == agent ]] && local -x SWARM_AGENT=b1
  [[ -z "${cmd}" ]] || out="$(cd "${W}" && TOOL="$1" payload "${W}" "${watch}" | CLAUDE_PLUGIN_ROOT="${REPO}" bash -c "${cmd}" 2>&1)" || rc=$?
  echo "${rc} ${out}"
}
for tool in Bash Monitor; do
  check "an agent's gh pr checks --watch through ${tool} blocks as a gh pr checks loop" \
    grep -q '^2 merge-guard: blocked (gh pr checks loop)' <<< "$(by_tool "${tool}" agent)"
  check "the lead's gh pr checks --watch through ${tool} passes" test "$(by_tool "${tool}" lead)" == "0 "
done
for c in "timeout 1200 gh pr checks 271 --watch" "env -u GITHUB_TOKEN gh pr checks 271 --watch" "nohup gh pr checks 271 --watch" "until timeout 60 gh pr checks 271; do sleep 30; done"; do
  check "an agent's ${c} blocks" as agent "${W}" 2 "${c}"
  check "the lead's ${c} passes" as lead "${W}" 0 "${c}"
done
check "an agent's timeout 60 gh pr checks 271 passes" as agent "${W}" 0 "timeout 60 gh pr checks 271"
check "an agent's gh pr checks 271 passes" as agent "${W}" 0 "gh pr checks 271"
check "the lead's gh pr checks 271 passes" as lead "${W}" 0 "gh pr checks 271"
check "an agent's until gh pr checks inside a for loop blocks" as agent "${W}" 2 "for i in 1 2; do until gh pr checks 271; do sleep 30; done; done"
check "an agent's gh pr checks after a for loop inside a while loop blocks" as agent "${W}" 2 "while true; do for i in 1; do :; done; gh pr checks 271; done"
check "an agent's gh pr checks inside a while loop's body blocks" as agent "${W}" 2 "while true; do gh pr checks 271; sleep 30; done"
check "an agent's gh pr checks behind an if in a while loop blocks" as agent "${W}" 2 "while true; do if gh pr checks 271; then break; fi; sleep 30; done"
check "an agent's gh pr checks in a { } group in a while loop blocks" as agent "${W}" 2 "while true; do { gh pr checks 271; }; sleep 30; done"
check "an agent's gh pr -R o/r checks 271 --watch blocks" as agent "${W}" 2 "gh pr -R o/r checks 271 --watch"
# shellcheck disable=SC2016 # $pr is the loop's own
check "an agent's while read loop over PRs passes" as agent "${W}" 0 'while read pr; do gh pr checks "$pr"; done < prs.txt'
# shellcheck disable=SC2016 # $pr is the loop's own
check "an agent's while IFS= read -r loop over PRs passes" as agent "${W}" 0 'while IFS= read -r pr; do gh pr checks "$pr"; done < prs.txt'
# shellcheck disable=SC2016 # $l is the loop's own
check "an agent's single gh pr checks piped into a while loop passes" as agent "${W}" 0 'gh pr checks 271 | while read -r l; do echo "$l"; done'
check "an agent's gh pr checks after a finished while loop passes" as agent "${W}" 0 "while false; do :; done; gh pr checks 271"
# An agent's make test with no TESTS= runs the whole suite: refused where scripts/select-tests.sh
# runs a change's tests, in a swarm project of its own, outside git, so P's checkout stays as it was.
MK="${ROOT}/mk"; MK_LOG="${MK}/.swarm/events.tsv"
mkdir -p "${MK}/.claude/swarm" "${MK}/scripts" && touch "${MK}/scripts/select-tests.sh"
mk_lines() { if [[ -f "${MK_LOG}" ]]; then wc -l < "${MK_LOG}" | tr -d ' '; else echo 0; fi; }
refused() { # <command>: an agent's call exits 2, logs one line and says to run select-tests.sh
  local was out rc=0
  was="$(mk_lines)"
  out="$(cd "${MK}" && payload "${MK}" "$1" | SWARM_AGENT=b1 bash "${HOOK}" 2>&1)" || rc=$?
  [[ "${rc}/$(mk_lines)/$(last "${MK_LOG}" outcome)" == "2/$((was + 1))/guard-blocked: make test with no TESTS" ]] &&
    [[ "${out}" == *"scripts/select-tests.sh --run"* && "${out}" == *"CI's sharded run is the full suite"* ]]
}
for c in "make test" "make test JOBS=4" "make -C . test" "make --directory=${MK} test" "timeout 600 make test" "env -u SWARM_PROJECT make test" "timeout -k 10 600 make test" "nohup timeout 600 make test" "env -C ${MK} make test" "TESTS= make test" "make test TESTS=a TESTS=" "make check test"; do
  check "an agent's ${c} is refused with the select-tests pointer" refused "${c}"
  check "the lead's ${c} passes" as lead "${MK}" 0 "${c}"
done
for c in "make test TESTS=tests/x_test.sh" "TESTS=tests/x_test.sh make test" "env -u SWARM_PROJECT make test TESTS=tests/x_test.sh" "env -u SWARM_PROJECT echo make test" "nohup printf make test" "scripts/select-tests.sh --run" "make check" "echo make test"; do
  check "an agent's ${c} passes" as agent "${MK}" 0 "${c}"
done
check "an agent's make -C <a checkout with no select-tests.sh> test passes" as agent "${MK}" 0 "make -C ${P} test"
check "an agent's make test in a project with no select-tests.sh passes" as agent "${W}" 0 "make test"
check "an agent's env -C <a checkout with no select-tests.sh> make test passes" as agent "${MK}" 0 "env -C ${P} make test"

# An agent's git merge or pull of another story's branch: W is on story/x, so the record the guard
# reads is P's .swarm/stack/x, and the swarm binary (SWARMDEV_BIN, which make test builds) decides.
# If the hook stops asking the binary, or the binary stops refusing, the refusals go red; if it stops
# reading the record, or refuses the base or the builder's own branch, the passes do.
check "an agent's git merge origin/story/p on story/x, with no record at all (a build from before the guard), passes" as agent "${W}" 0 "git merge origin/story/p"
mkdir -p "${P}/.swarm/stack" && : > "${P}/.swarm/stack/x"   # a build's record with no branch in it
out="$(said agent "${W}" "git merge origin/story/p")"
check "an agent's git merge origin/story/p on story/x, with no branch recorded, is refused naming the Stacked line and the nudge" \
  test "$(tail -1 <<< "${out}")|$(grep -c 'story/p is another story.s branch, and neither a Stacked line in swarm.sh status nor a restack nudge named it for story/x' <<< "${out}")" == "exit 2|1"
check "  ... and logs guard-blocked: merge of another story's branch" test "$(last "${LOG}" outcome)" == "guard-blocked: merge of another story's branch"
check "an agent's git pull origin story/p on story/x, with no branch recorded, blocks" as agent "${W}" 2 "git pull origin story/p"
# Read past an if or loop condition and a wrapper too, as the make test rule reads past them.
for c in "if git merge origin/story/p; then :; fi" "! git merge origin/story/p" "env GIT_MERGE_AUTOEDIT=no git merge origin/story/p" "timeout 60 git pull origin story/p"; do
  check "an agent's ${c} on story/x, with no branch recorded, blocks" as agent "${W}" 2 "${c}"
done
check "an agent's git -C <story/x's worktree> merge origin/story/p, from the main checkout, blocks" as agent "${P}" 2 "git -C ${W} merge origin/story/p"
WGIT="$(git -C "${W}" rev-parse --absolute-git-dir)"
check "an agent's git --git-dir <story/x's git dir> merge origin/story/p, from the main checkout, blocks" as agent "${P}" 2 "git --git-dir ${WGIT} --work-tree ${W} merge origin/story/p"
# With a binary that cannot run the wrapper refuses by word, and no word it refuses by is in a git pull of
# a story's branch or a gh pr checks loop: the call passes.
printf 'not a program\n' > "${ROOT}/bad-binary" && chmod +x "${ROOT}/bad-binary"
check "with a binary that cannot run, git pull origin story/p; gh pr checks 271 --watch passes" \
  test "$(SWARMDEV_BIN="${ROOT}/bad-binary" SWARM_AGENT=b1 call "${W}" "git pull origin story/p; gh pr checks 271 --watch")" == 0
check "an agent's git pull --ff-only origin story/x, its own branch, passes" as agent "${W}" 0 "git pull --ff-only origin story/x"
check "an agent's git merge origin/main, the restack merge, passes" as agent "${W}" 0 "git merge origin/main"
check "the lead's git merge origin/story/p passes" as lead "${W}" 0 "git merge origin/story/p"
mkdir -p "${P}/.swarm/stack" && echo story/p > "${P}/.swarm/stack/x"
check "an agent's git merge origin/story/p that x's record names (a Stacked line or the nudge) passes" as agent "${W}" 0 "git merge origin/story/p"
check "  ... but git merge origin/story/q, which it does not name, blocks" as agent "${W}" 2 "git merge origin/story/q"
check "with no binary, an agent's git merge origin/story/q is refused by the merge word, with the cannot-run line and its fix" \
  test "$(SWARMDEV_BIN="${ROOT}/no-binary" said agent "${W}" "git merge origin/story/q")" == "${NO_BIN} a call that says merge is refused: ${FIX_BIN}"$'\nexit 2'
check "  ... and its git pull origin story/p passes" \
  test "$(SWARMDEV_BIN="${ROOT}/no-binary" SWARM_AGENT=b1 call "${W}" "git pull origin story/p")" == 0
# The record is the one of the project the merge runs in, not the call's: P2's worktree W2 is on
# story/x too, and only P2's record names story/p.
P2="${ROOT}/proj2"; W2="${ROOT}/wt2"
mkdir -p "${P2}/.claude/swarm" && echo "merge = agent" > "${P2}/.claude/swarm/config"
git -C "${P2}" init -q && git -C "${P2}" add .claude && git -C "${P2}" -c user.name=t -c user.email=t@t commit -qm init
git -C "${P2}" worktree add -q "${W2}" -b story/x
: > "${P}/.swarm/stack/x"; mkdir -p "${P2}/.swarm/stack" && echo story/p > "${P2}/.swarm/stack/x"
check "an agent's git -C <P2's worktree> merge origin/story/p reads P2's record, which names it, and passes" as agent "${W}" 0 "git -C ${W2} merge origin/story/p"
check "an agent's git -C <P's worktree> merge origin/story/p, from P2's worktree, reads P's record, which does not, and blocks" as agent "${W2}" 2 "git -C ${W} merge origin/story/p"
check "an agent's git --git-dir <P's worktree's git dir> --work-tree <it> merge origin/story/p, from P2's worktree, reads P's record and blocks" \
  as agent "${W2}" 2 "git --git-dir ${WGIT} --work-tree ${W} merge origin/story/p"
# The board that started the agent (SWARM_PROJECT, as swarm.sh sets it) comes first: a story built in
# another repo has its record on the board.
check "an agent whose SWARM_PROJECT is P2 reads P2's record for a merge in P's worktree, and passes" \
  test "$(SWARM_PROJECT="${P2}" SWARM_AGENT=b1 call "${W}" "git merge origin/story/p")" == 0
# A story whose repo: is another repo builds in a worktree outside every swarm project: SEP has no
# .claude/swarm, and its worktree SW is on story/x. The rule reads the call through the agent's board.
SEP="${ROOT}/sep"; SW="${ROOT}/sep-wt"
git -C "${ROOT}" init -q sep && git -C "${SEP}" -c user.name=t -c user.email=t@t commit -q --allow-empty -m init
git -C "${SEP}" worktree add -q "${SW}" -b story/x
check "an agent outside every swarm project, whose SWARM_PROJECT is P, with no branch recorded, blocks git merge origin/story/p, logging to P" \
  test "$(SWARM_PROJECT="${P}" SWARM_AGENT=b1 call "${SW}" "git merge origin/story/p")|$(last "${LOG}" outcome)" == "2|guard-blocked: merge of another story's branch"
check "  ... and with SWARM_PROJECT P2, whose record names story/p, passes" \
  test "$(SWARM_PROJECT="${P2}" SWARM_AGENT=b1 call "${SW}" "git merge origin/story/p")" == 0
rm -rf "${P}/.swarm/stack" "${P2}/.swarm/stack"
# The word --asked in an agent's command is refused, whatever program it goes to and however it is quoted, in
# a swarm project and from SW, outside every one, where the board that started the agent takes the line. The
# lead's commands meet the merge rule alone. If the rule read only commands that run swarm.sh, or the words
# rather than the text, or did not run outside a project, or refused the lead, a case goes red.
ASKED_LINE="merge-guard: --asked merges past the user's holds, and only the lead runs it; to write the word, put it in a file (the Write tool, git commit -F, gh --body-file)"
# shellcheck disable=SC2016 # the variable is the hook's to see
ASKED_LONE=("swarm.sh merge --asked-file f ${U}" "HERDR_ENV= swarm.sh merge --asked-file f ${U}" "env -u HERDR_ENV swarm.sh merge --asked-file f ${U}"
  '"$SWARMDEV_BIN" merge --asked-file f '"${U}" "grep -rn -- --asked docs/")
# shellcheck disable=SC2016 # the substitution is the hook's to see
ASKED_NESTED=("bash -c 'swarm.sh merge --asked-file f ${U}'" "bash -c \"swarm.sh merge --as''ked-file f ${U}\"" "eval 'swarm.sh merge --as\\ked-file f ${U}'"
  'echo $(swarm.sh merge --as'"''ked-file f ${U})")
for c in "${ASKED_LONE[@]}" "${ASKED_NESTED[@]}"; do
  was="$(lines)"
  check "an agent's ${c} is refused with the --asked line" test "$(said agent "${W}" "${c}")" == "${ASKED_LINE}"$'\nexit 2'
  check "  ... and logs merge-blocked: --asked" test "$(($(lines) - was))/$(last "${LOG}" outcome)" == "1/merge-blocked: --asked"
  was="$(lines)"
  check "  ... and so it is outside every swarm project, for an agent whose SWARM_PROJECT is P" \
    test "$(SWARM_PROJECT="${P}" said agent "${SW}" "${c}")" == "${ASKED_LINE}"$'\nexit 2'
  check "  ... which logs it to P" test "$(($(lines) - was))/$(last "${LOG}" outcome)" == "1/merge-blocked: --asked"
done
for c in "${ASKED_LONE[@]}"; do
  check "the lead's ${c} passes the guard" test "$(said lead "${W}" "${c}")" == $'\nexit 0'
done
for c in "${ASKED_NESTED[@]}"; do
  out="$(said lead "${W}" "${c}")"
  check "the lead's ${c} is refused by the merge rule's own line" \
    test "$(tail -1 <<< "${out}")|$(grep -c '^merge-guard: blocked (swarm.sh merge joined to another command' <<< "${out}")|$(grep -c -e '--asked' <<< "${out}")" == "exit 2|1|0"
done
check "an agent's lone swarm.sh merge with no --asked passes the guard" as agent "${W}" 0 "swarm.sh merge ${U}"

# A builder's brief tells it to kill by PID, since the guard refuses its pkill and killall. BR is a
# project with one story, s1, whose brief swarm.sh writes.
BR="${ROOT}/brief"
mkdir -p "${BR}/.claude/swarm" "${BR}/docs/stories"
echo "merge = agent" > "${BR}/.claude/swarm/config"
printf -- '---\nstatus: ready\nkind: code\ntouches: [x.sh]\n---\n\n# s1\n\n**Done when:**\n- it holds\n' > "${BR}/docs/stories/s1.md"
git -C "${BR}" init -q && git -C "${BR}" add . && git -C "${BR}" -c user.name=t -c user.email=t@t commit -qm init
brief="$(cd "${BR}" && env -u SWARM_PROJECT bash "${REPO}/bin/swarm.sh" _brief s1 2>&1 | tr -s '[:space:]' ' ')"
# shellcheck disable=SC2016 # $! is the brief's text
check "a builder's brief says never pkill or killall, and to kill by PID" test "$(grep -cF 'Never run pkill or killall, which can hit another session'"'"'s process; kill by PID, the one you started ($!).' <<< "${brief}")" == 1

[[ "${fails}" -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
