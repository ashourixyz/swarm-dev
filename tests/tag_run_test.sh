#!/usr/bin/env bash
# tag_run_test.sh — scripts/tag-run.sh, the tag run, on stand-in trees: a tag, a since tree (the
# change's base) and a head.
# (1) The run, through copies of tests/diff_run.sh and tests/diff_allow.py, with a stage-3 entry of a
# merged story, greet-change, whose change (bin/greet says hi, not hello) the tag lacks: a fixture the
# head adds is green when that entry has a hunk for it, and red (DIFF) with no entry; a fixture the
# head edits, whose hunk in that entry no longer applies, is red (ALLOW-FAIL), and green once the hunk
# is edited to match. A fixture the head adds whose swarm.sh command the tag's swarm.sh lacks is on the
# run's skipped (no such command in tree a) line, and the run is green.
# (2) The pick, through a stub diff_run.sh that records its calls. A fixture whose file did not change
# and names no changed helper is neither run nor listed, nor is one whose file names the changed
# helper only in a comment. These are run and listed: one in an unchanged file that sources a changed
# helper by its path, as tests/diff_fixtures_merge.sh sources tests/merge_fixture.sh; one that calls a
# function a changed fixture file defines, and one that calls a function of that caller's file in
# turn; one that reads a top-level variable a changed fixture file sets, and one that reads a variable
# an unchanged file sets first and a changed file sets again; one that sources an unchanged helper
# which calls a function of a changed fixture file; one that calls a function of a fixture file the head
# deleted; one whose fixture file is a link to a file the head edits; and one that reads a file through
# a link to a folder, where the file in the link's target changed.
# (3) With nothing changed, the stub records no call, the no-fixture line prints and the exit is 0;
# with --list the line goes to stderr and stdout is empty. A fixture file that fails to source exits 2
# naming its tree, on the head and on the since tree, and so does one that exits at its top level, which
# ends the sourcing early with exit 0; none of them records a call.
# (4) The PR wrapper, scripts/tag-run-pr.sh, on a stand-in repo with tags, a base commit and a head
# commit on it that adds a fixture. It reads the base's tag when the head changes
# scripts/stage-from.txt, runs the base's picker when the head changes scripts/tag-run.sh to pick
# nothing, and takes the head's copies when the base has none; the picked fixture runs with --moved.
# A bad stage-from line, a tag the checkout cannot read and a base tree that is not there each exit 2
# naming it, and run nothing.
# shellcheck disable=SC2016 # the trees' scripts, expanded when a run runs them
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${ROOT}" ] || { echo "mktemp -d failed" >&2; exit 1; }
# A tag run still going gets a TERM and is waited on first: past its exec it is diff_run.sh, whose own
# EXIT trap kills the fixture commands' groups, which stop_test_group, holding only this test's group,
# never reaches.
TR_PID=""
trap '[[ -z "${TR_PID}" ]] || { kill -TERM "${TR_PID}" 2>/dev/null; wait "${TR_PID}" 2>/dev/null; }; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
export HOME="${ROOT}/home"; mkdir -p "${HOME}"
TAG_RUN="${REPO}/scripts/tag-run.sh"
fails=0
ok() { echo "ok   $1"; }
bad() { echo "FAIL $1: $2"; sed 's/^/  out | /' "${ROOT}/out"; sed 's/^/  err | /' "${ROOT}/err"; fails=$((fails + 1)); }

# tag_run <args...> — scripts/tag-run.sh with <args>, its stdout in ${ROOT}/out, its stderr in
# ${ROOT}/err and its exit in RC.
tag_run() {
  RC=0
  bash "${TAG_RUN}" "$@" > "${ROOT}/out" 2> "${ROOT}/err" &
  TR_PID=$!; wait "${TR_PID}" || RC=$?; TR_PID=""
}
# expect <what> <rc> <line>... — the last tag run exited <rc>, and its stdout or stderr holds each line.
expect() {
  local what="$1" want="$2" l; shift 2
  [[ "${RC}" == "${want}" ]] || { bad "${what}" "exit ${RC}, not ${want}"; return; }
  for l in "$@"; do
    grep -q -F -e "${l}" "${ROOT}/out" "${ROOT}/err" || { bad "${what}" "no line: ${l}"; return; }
  done
  ok "${what}"
}

# (1) The run. greet <tree> <word> — the tree's bin/greet, which says <word> to its argument (you by
# default). entry <tree> [<fixture> <from> <to>]... — greet-change's stage-3 entry in <tree>, one
# stdout hunk per fixture turning <from> into <to>.
greet() { mkdir -p "$1/bin"; printf 'echo "%s ${1-you}"\n' "$2" > "$1/bin/greet"; }
# swarm <tree> <command>... — the tree's bin/swarm.sh, a stand-in that tests/swarm_commands.sh reads:
# an early case with version, and a dispatch arm for each <command>, which says its name.
swarm() {
  local t="$1" c; shift
  mkdir -p "${t}/bin"
  { printf 'case "${1:-}" in\n  version) echo 1 ;;\nesac\ndispatch() {\n  case "${1:-}" in\n'
    for c in "$@"; do printf '    %s) echo %s ;;\n' "${c}" "${c}"; done
    printf '    *) echo "unknown command: ${1:-}" >&2; exit 1 ;;\n  esac\n}\ndispatch "$@"\n'
  } > "${t}/bin/swarm.sh"
}
entry() {
  local t="$1"; shift
  mkdir -p "${t}/scripts/allow/stage-3"
  { printf -- '---\nstory: greet-change\npr: 7\nkind: stage\n---\n\n# greet says hi, not hello\n'
    while [[ $# -gt 0 ]]; do printf '\n## %s stdout\n\n```diff\n-%s\n+%s\n```\n' "$1" "$2" "$3"; shift 3; done
  } > "${t}/scripts/allow/stage-3/greet-change.md"
}
R="${ROOT}/run"
T="${R}/tag" S="${R}/since"
for t in "${T}" "${S}"; do
  mkdir -p "${t}/tests"
  cp "${REPO}/tests/diff_run.sh" "${REPO}/tests/swarm_commands.sh" "${REPO}/tests/diff_allow.py" "${t}/tests/"
done
greet "${T}" hello
greet "${S}" hi
swarm "${T}" greet
swarm "${S}" greet wave
printf 'fx_old_greet() { FX_CMD=(bash "${TREE}/bin/greet"); }\n' > "${S}/tests/diff_fixtures_old.sh"
entry "${S}" old_greet 'hello you' 'hi you'

# A fixture the head adds: green with the merged story's hunk for it, red with no entry.
H="${R}/added"
cp -R "${S}" "${H}"
printf 'fx_new_greet() { FX_CMD=(bash "${TREE}/bin/greet" new); }\n' > "${H}/tests/diff_fixtures_new.sh"
entry "${H}" old_greet 'hello you' 'hi you' new_greet 'hello new' 'hi new'
tag_run --stage 3 "${T}" "${H}" "${S}"
expect "an added fixture whose difference a merged entry covers is green" 0 "against ${T}: new_greet" "same new_greet"
rm "${H}/scripts/allow/stage-3/greet-change.md"
tag_run --stage 3 "${T}" "${H}" "${S}"
expect "an added fixture with no entry is red" 1 "against ${T}: new_greet" "DIFF new_greet stdout"

# A fixture the head adds whose command the tag lacks: skipped, not compared, and the run green.
H="${R}/new-command"
cp -R "${S}" "${H}"
printf 'fx_wave() { FX_CMD=(bash "${TREE}/bin/swarm.sh" wave); }\n' > "${H}/tests/diff_fixtures_wave.sh"
tag_run --stage 3 "${T}" "${H}" "${S}"
expect "an added fixture whose command the tag lacks is skipped, and the run is green" 0 "against ${T}: wave" "skipped (no such command in tree a): wave"
if grep -q -F "DIFF wave" "${ROOT}/out"; then bad "the skipped fixture is not compared" "a DIFF wave line"; else ok "the skipped fixture is not compared"; fi

# A fixture the head edits, whose older hunk no longer applies: red, then green with the hunk edited.
H="${R}/edited"
cp -R "${S}" "${H}"
printf 'fx_old_greet() { FX_CMD=(bash "${TREE}/bin/greet" there); }\n' > "${H}/tests/diff_fixtures_old.sh"
tag_run --stage 3 "${T}" "${H}" "${S}"
expect "an edited fixture whose entry no longer applies is red" 1 "against ${T}: old_greet" "ALLOW-FAIL old_greet stdout"
entry "${H}" old_greet 'hello there' 'hi there'
tag_run --stage 3 "${T}" "${H}" "${S}"
expect "an edited fixture with its hunk edited to match is green" 0 "against ${T}: old_greet" "same old_greet"

# (2) The pick. stub <tree> — the tree's tests/diff_run.sh, a stub that adds its arguments to
# ${ROOT}/calls, one call a line.
stub() { mkdir -p "$1/tests"; printf 'printf "%%s\\n" "$*" >> %q\n' "${ROOT}/calls" > "$1/tests/diff_run.sh"; }
P="${ROOT}/pick"
PT="${P}/tag" PS="${P}/since"
mkdir -p "${PT}"
stub "${PS}"
cat > "${PS}/tests/diff_fixtures_still.sh" <<'FX'
fx_still() { FX_CMD=(true); }
FX
cat > "${PS}/tests/diff_fixtures_mention.sh" <<'FX'
# Like tests/greet_fixture.sh's greet_scene and diff_fixtures_lib.sh's lib_scene, but on its own.
fx_mention() { FX_CMD=(true); }
FX
printf 'greet_scene() { FX_ENV=(G=hello); }\n' > "${PS}/tests/greet_fixture.sh"
cat > "${PS}/tests/diff_fixtures_helped.sh" <<'FX'
HELPED_FIXTURE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/greet_fixture.sh"
fx_helped() { . "${HELPED_FIXTURE}"; greet_scene; FX_CMD=(true); }
FX
cat > "${PS}/tests/diff_fixtures_lib.sh" <<'FX'
LIB_WORD=hello
lib_scene() { FX_ENV=(L=1); }
fx_lib() { lib_scene; FX_CMD=(true); }
FX
cat > "${PS}/tests/diff_fixtures_caller.sh" <<'FX'
caller_scene() { lib_scene; }
fx_caller() { caller_scene; FX_CMD=(true); }
FX
printf 'fx_caller2() { caller_scene; FX_CMD=(true); }\n' > "${PS}/tests/diff_fixtures_caller2.sh"
printf 'fx_reader() { FX_ENV=("W=${LIB_WORD}"); FX_CMD=(true); }\n' > "${PS}/tests/diff_fixtures_reader.sh"
printf 'gone_scene() { FX_ENV=(G=1); }\n' > "${PS}/tests/diff_fixtures_gone.sh"
printf 'fx_orphan() { gone_scene; FX_CMD=(true); }\n' > "${PS}/tests/diff_fixtures_orphan.sh"
printf 'TONE=low\n' > "${PS}/tests/diff_fixtures_set1.sh"
printf 'TONE=mid\n' > "${PS}/tests/diff_fixtures_set2.sh"
printf 'fx_toned() { FX_ENV=("T=${TONE}"); FX_CMD=(true); }\n' > "${PS}/tests/diff_fixtures_toned.sh"
printf 'relay_scene() { lib_scene; }\n' > "${PS}/tests/relay_fixture.sh"
printf 'fx_relayed() { . "$(dirname "${BASH_SOURCE[0]}")/relay_fixture.sh"; relay_scene; FX_CMD=(true); }\n' > "${PS}/tests/diff_fixtures_relayed.sh"
mkdir -p "${PS}/tests/fixtures/scenes_real"
printf 'fx_alias() { FX_CMD=(true); }\n' > "${PS}/tests/fixtures/shared.sh"
ln -s fixtures/shared.sh "${PS}/tests/diff_fixtures_alias.sh"
printf 'a\n' > "${PS}/tests/fixtures/scenes_real/a.txt"
ln -s fixtures/scenes_real "${PS}/tests/scenes"
printf 'fx_scened() { FX_STDIN="$(dirname "${BASH_SOURCE[0]}")/scenes/a.txt"; FX_CMD=(cat); }\n' > "${PS}/tests/diff_fixtures_scened.sh"
PH="${P}/head"
cp -R "${PS}" "${PH}"
printf 'greet_scene() { FX_ENV=(G=hi); }\n' > "${PH}/tests/greet_fixture.sh"
sed 's/L=1/L=2/' "${PS}/tests/diff_fixtures_lib.sh" > "${PH}/tests/diff_fixtures_lib.sh"
printf 'TONE=high\n' > "${PH}/tests/diff_fixtures_set2.sh"
printf 'fx_alias() { FX_CMD=(false); }\n' > "${PH}/tests/fixtures/shared.sh"
printf 'b\n' > "${PH}/tests/fixtures/scenes_real/a.txt"
rm "${PH}/tests/diff_fixtures_gone.sh"
PICKED=(alias caller caller2 helped lib orphan reader relayed scened toned)

tag_run --list --stage 3 "${PT}" "${PH}" "${PS}"
if [[ "${RC}" == 0 && "$(cat "${ROOT}/out")" == "$(printf '%s\n' "${PICKED[@]}")" && ! -s "${ROOT}/calls" ]]; then
  ok "--list prints the picked fixtures alone, and runs nothing"
else bad "--list prints the picked fixtures alone, and runs nothing" "exit ${RC}, want ${PICKED[*]}"; fi
: > "${ROOT}/calls"
tag_run --stage 3 "${PT}" "${PH}" "${PS}"
if [[ "${RC}" == 0 && "$(cat "${ROOT}/calls")" == "--stage 3 --moved ${PT} ${PH} ${PICKED[*]}" ]]; then
  ok "the run passes diff_run.sh the stage, --moved, the trees and the picked fixtures alone"
else bad "the run passes diff_run.sh the stage, --moved, the trees and the picked fixtures alone" "calls: $(cat "${ROOT}/calls")"; fi

# (3) Nothing changed: no call. A file that does not source, on either tree: exit 2 naming it.
NH="${P}/same"
cp -R "${PS}" "${NH}"
: > "${ROOT}/calls"
tag_run --stage 3 "${PT}" "${NH}" "${PS}"
if [[ "${RC}" == 0 && ! -s "${ROOT}/calls" ]] && grep -q -x -F "tag run: no fixture added or edited since ${PS}" "${ROOT}/out"; then
  ok "with no fixture picked, diff_run.sh is not called and the run says so"
else bad "with no fixture picked, diff_run.sh is not called and the run says so" "exit ${RC}, calls: $(cat "${ROOT}/calls")"; fi
tag_run --list --stage 3 "${PT}" "${NH}" "${PS}"
if [[ "${RC}" == 0 && ! -s "${ROOT}/out" ]] && grep -q -x -F "tag run: no fixture added or edited since ${PS}" "${ROOT}/err"; then
  ok "--list with no fixture picked prints no name, and says so on stderr"
else bad "--list with no fixture picked prints no name, and says so on stderr" "exit ${RC}"; fi
BH="${P}/broken-head" BS="${P}/broken-since"
cp -R "${PH}" "${BH}"; cp -R "${PS}" "${BS}"
for t in "${BH}" "${BS}"; do printf 'fx_broken() {\n' > "${t}/tests/diff_fixtures_broken.sh"; done
tag_run --stage 3 "${PT}" "${BH}" "${PS}"
expect "a head fixture file that does not source exits 2, naming the head tree" 2 "tag-run: the head tree ${BH}: its fixture files do not source"
tag_run --stage 3 "${PT}" "${PH}" "${BS}"
expect "a since fixture file that does not source exits 2, naming the since tree" 2 "tag-run: the since tree ${BS}: its fixture files do not source"
QH="${P}/quits-head"
cp -R "${PH}" "${QH}"
printf 'exit 0\n' > "${QH}/tests/diff_fixtures_quits.sh"
tag_run --stage 3 "${PT}" "${QH}" "${PS}"
expect "a head fixture file that exits as it is sourced exits 2, naming the head tree" 2 "tag-run: the head tree ${QH}: its fixture files stop before the last one is sourced"
if [[ ! -s "${ROOT}/calls" ]]; then ok "a tree that does not source runs nothing"
else bad "a tree that does not source runs nothing" "calls: $(cat "${ROOT}/calls")"; fi

# (4) The PR wrapper. The repo has tags v1.0.0 and v2.0.0, each with a TAG file naming it. Its
# tests/diff_run.sh is a stub that records its call with the tag tree, its fourth argument, by that
# file. base_commit <stage-from line> — a commit on v2.0.0 with the real stage-from.sh and tag-run.sh,
# the line in scripts/stage-from.txt, and fx_old. head_commit — a commit on the checkout that adds
# fx_new. Each prints its sha.
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t
TAG_RUN_PR="${REPO}/scripts/tag-run-pr.sh"
GR="${ROOT}/wrap/repo" WB="${ROOT}/wrap/base"
g() { git -C "${GR}" "$@"; }
commit() { g add -A && g commit -q -m "$1" && g rev-parse HEAD; }
mkdir -p "${GR}"; g init -q -b main
mkdir -p "${GR}/tests"
{ printf 'calls=%q\n' "${ROOT}/calls"
  cat <<'STUB'
printf '%s %s %s tag:%s %s\n' "$1" "$2" "$3" "$(cat "$4/TAG")" "${*:5}" >> "${calls}"
STUB
} > "${GR}/tests/diff_run.sh"
printf 'fx_old() { FX_CMD=(true); }\n' > "${GR}/tests/diff_fixtures_old.sh"
echo v1.0.0 > "${GR}/TAG"; commit v1 > /dev/null; g tag v1.0.0
echo v2.0.0 > "${GR}/TAG"; B0="$(commit v2)"; g tag v2.0.0
base_commit() {
  g checkout -q --detach v2.0.0
  mkdir -p "${GR}/scripts"
  cp "${REPO}/scripts/stage-from.sh" "${TAG_RUN}" "${GR}/scripts/"
  printf '%s\n' "$1" > "${GR}/scripts/stage-from.txt"
  commit "base: $1"
}
head_commit() { printf 'fx_new() { FX_CMD=(true); }\n' > "${GR}/tests/diff_fixtures_new.sh"; commit head; }
# pr_run <base> — the wrapper with <base> checked out at ${WB} and the repo's checkout as the head,
# its output in ${ROOT}/out and ${ROOT}/err, its exit in RC and the stub's calls in ${ROOT}/calls.
pr_run() {
  rm -rf "${WB}"; g worktree prune
  g worktree add -q --detach "${WB}" "$1"
  : > "${ROOT}/calls"; RC=0
  bash "${TAG_RUN_PR}" "${WB}" "${GR}" > "${ROOT}/out" 2> "${ROOT}/err" || RC=$?
}
# expect_call <what> <tag> — the last run exited 0, and the stub's one call ran fx_new against <tag>.
expect_call() {
  local want="--stage 3 --moved tag:$2 ${GR} new"
  if [[ "${RC}" == 0 && "$(cat "${ROOT}/calls")" == "${want}" ]]; then ok "$1"
  else bad "$1" "exit ${RC}, calls: $(cat "${ROOT}/calls"), want: ${want}"; fi
}
# expect_none <what> <line> — the last run exited 2, printed <line> and ran nothing.
expect_none() {
  if [[ "${RC}" == 2 && ! -s "${ROOT}/calls" ]] && grep -q -F -e "$2" "${ROOT}/err"; then ok "$1"
  else bad "$1" "exit ${RC}, calls: $(cat "${ROOT}/calls"), want exit 2 and: $2"; fi
}

B1="$(base_commit '3 v1.0.0')"
printf '3 v2.0.0\n' > "${GR}/scripts/stage-from.txt"; head_commit > /dev/null
pr_run "${B1}"
expect_call "a head that changes scripts/stage-from.txt is run against the base's tag" v1.0.0
expect "the wrapper says it read the base's scripts/stage-from.txt" 0 "tag-run-pr: the base's scripts/stage-from.txt" "tag-run-pr: stage 3 from v1.0.0, read from ${WB}/scripts/stage-from.txt"

g checkout -q --detach "${B1}"
printf 'echo "tag run: no fixture added or edited since ${5-}"\n' > "${GR}/scripts/tag-run.sh"; head_commit > /dev/null
pr_run "${B1}"
expect_call "a head that changes scripts/tag-run.sh to pick nothing still runs the base's pick" v1.0.0

g checkout -q --detach "${B0}"
mkdir -p "${GR}/scripts"
cp "${REPO}/scripts/stage-from.sh" "${TAG_RUN}" "${GR}/scripts/"
printf '3 v2.0.0\n' > "${GR}/scripts/stage-from.txt"; head_commit > /dev/null
pr_run "${B0}"
expect_call "a base with none of the three files runs the head's, against the head's tag" v2.0.0
expect "the wrapper names each head copy it took" 0 "tag-run-pr: the head's scripts/stage-from.txt, as the base has none" "tag-run-pr: the head's scripts/stage-from.sh, as the base has none" "tag-run-pr: the head's scripts/tag-run.sh, as the base has none"

BB="$(base_commit '3 v1.0')"; head_commit > /dev/null
pr_run "${BB}"
expect_none "a bad stage-from line exits 2 naming the file, and runs nothing" "tag-run-pr: no stage and from tag in ${WB}/scripts/stage-from.txt"
BT="$(base_commit '3 v7.7.7')"; head_commit > /dev/null
pr_run "${BT}"
expect_none "a tag the checkout cannot read exits 2 naming it, and runs nothing" "tag-run-pr: the workspace ${GR} cannot check out the tag v7.7.7 (refs/tags/v7.7.7)"
: > "${ROOT}/calls"; RC=0
bash "${TAG_RUN_PR}" "${ROOT}/wrap/nobase" "${GR}" > "${ROOT}/out" 2> "${ROOT}/err" || RC=$?
expect_none "a base tree that is not there exits 2 naming it, and runs nothing" "tag-run-pr: no base tree ${ROOT}/wrap/nobase"

[[ "${fails}" -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
