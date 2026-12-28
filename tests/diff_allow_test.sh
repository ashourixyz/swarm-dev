#!/usr/bin/env bash
# diff_allow_test.sh — tests/diff_run.sh's allow lists (--stage, --only and --draft, through
# tests/diff_allow.py), on two copies of this tree with a seeded change. (1) Each of these is red: the
# change with no entry; a hunk whose removed line is one byte off; an entry with no hunks; a heading
# with no lines, an empty fence and a heading naming only a fixture; a hunk that does not apply on a
# fixture the run ran (and the same hunk is skipped when its fixture is outside the run); a hunk whose
# lines are in the stream twice; a file:<path> hunk for a file the files list does not write. The
# entry that covers the change exits 0. (2) A calls:fg hunk for one extra gh call applies. (3) An entry
# in stage-2/ applies at --stage 2 and is red at --stage 1. (4) --only a applies a's entry and leaves
# b's out. Entries apply in the order their files reached HEAD's first-parent history, and with no
# git by PR number, never by file name; a files hunk that drops a file a file:<path> hunk before it
# changed applies. (5) Every entry file under this checkout's
# scripts/allow/ parses, and a malformed one, or a stray file, added on a copy is red. (6) --draft's
# hunks, pasted into an entry, cover every difference they print: a changed, an inserted and a
# removed line, a line that gains or keeps no newline, an exit code, a new, an empty, a changed and a deleted file,
# a gh call, and status's own run with an extra gh call that swarm.sh's gh-shim logs. (7) A --stage
# run skips an entry whose file tree a holds too: of two entries, tree a holding one, the other
# applies, the held one is neither applied nor red, and the summary's skipped (in tree a): line names
# it; with tree a holding neither, both apply. With tree a a git checkout, an entry whose PR's commit
# it has, but not its file, is skipped and named; a revert's subject and a body line that name a PR
# hold nothing, and neither does the history of a checkout tree a only sits in. (8) compare --stage --moved, on out/ dirs it writes: a
# step's three read calls moved unbroken onto b's calls:fg pass with a moved: line, and two steps of
# one label (#2) pass with two; without --moved the same move is red. Each of these is red: the run
# split, reordered, or moved with a foreground call reordered, an extra or a dropped call, or a changed
# stdout, stderr, exit or file; a call moved from a's foreground into a step on b; a step's gh pr
# merge, or a gh api -iXPOST, moved (a not moved: line names it); b keeping a step of the label with
# one call left; and checks moved behind a's foreground merge, which are not called moved. --moved
# with --base, with --only or with no --stage exits 2 naming the flag. Two entries that move a call from
# one step to another, then to the foreground, pass though neither tree has the step between. Each of
# these does not apply, as the run has no such stream: the first entry alone, which leaves that step; a
# second entry that empties the step and fills it again; one entry that makes a step and empties it itself;
# a ^ hunk with a - line on a step neither tree has; and a ^ hunk for a stream that is no step. (9) The same through
# diff_run.sh on a and b: a read a backgrounded subshell makes on a and the foreground makes on b
# passes --stage 1 --moved with its moved: line, is red under --base, and --moved with --base, with
# --only or with no --stage exits 2 naming the flag.
# shellcheck disable=SC2016 # the mutations are swarm.sh code, expanded when that copy runs it
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${ROOT}" ] || { echo "mktemp -d failed" >&2; exit 1; }
# A diff_run.sh still running gets a TERM and is waited on first: its own EXIT trap kills the fixture
# commands' groups, which stop_test_group, holding only this test's group, never reaches.
DR_PID=""
trap '[[ -z "${DR_PID}" ]] || { kill -TERM "${DR_PID}" 2>/dev/null; wait "${DR_PID}" 2>/dev/null; }; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
export HOME="${ROOT}/home"; mkdir -p "${HOME}"
fails=0
ok() { echo "ok   $1"; }
bad() { echo "FAIL $1: $2"; sed 's/^/  | /' "${ROOT}/out"; fails=$((fails + 1)); }

# Two copies of what the fixtures run (internal/agentenv/lists.txt too, which bin/lib/agents.sh reads
# when status runs swarm.sh), and a third, h, that holds the harness that runs, so its
# scripts/allow/ is the list read. a's and b's are never read, and a holds no entry until (7) puts
# one there.
A="${ROOT}/a" B="${ROOT}/b" H="${ROOT}/h"
for t in "${A}" "${B}" "${H}"; do
  mkdir -p "${t}/tests"
  (cd "${REPO}" && tar -cf - bin hooks templates .claude-plugin internal/agentenv/lists.txt tests/diff_run.sh tests/swarm_commands.sh tests/diff_allow.py tests/diff_fixtures_*.sh) | tar -C "${t}" -xf -
done
cat > "${H}/tests/diff_fixtures_probe.sh" <<'FX'
# shellcheck shell=bash disable=SC2034
fx_probe() { FX_CMD=(bash "${TREE}/probe.sh"); }
fx_probe2() { FX_CMD=(bash "${TREE}/probe2.sh"); }
FX
for t in "${A}" "${B}"; do printf 'echo same\n' > "${t}/probe2.sh"; done
# probe <a's script> <b's script> — what fx_probe runs in each tree.
probe() { printf '%s\n' "$1" > "${A}/probe.sh"; printf '%s\n' "$2" > "${B}/probe.sh"; }

# run <rc> [diff_run args...] — run h's diff_run.sh on a and b, its output in ${ROOT}/out, and check
# its exit.
run() {
  local want="$1" rc=0; shift
  bash "${H}/tests/diff_run.sh" "$@" > "${ROOT}/out" 2>&1 &
  DR_PID=$!; wait "${DR_PID}" || rc=$?; DR_PID=""
  [[ ${rc} == "${want}" ]] || { echo "exit ${rc}, not ${want}"; return 1; }
}
# expect <name> <rc> <line> [diff_run args...] — the run exits <rc> and prints a line starting with
# <line>.
expect() {
  local name="$1" want="$2" line="$3"; shift 3
  if ! run "${want}" "$@" > "${ROOT}/why"; then bad "${name}" "$(cat "${ROOT}/why")"
  elif ! grep -qF -- "${line}" "${ROOT}/out"; then bad "${name}" "no line '${line}'"
  else ok "${name}"; fi
}

# entry <stage> <slug> <pr> <body> — write h's scripts/allow/stage-<stage>/<slug>.md, kind stage.
entry() {
  mkdir -p "${H}/scripts/allow/stage-$1"
  printf -- '---\nstory: %s\npr: %s\nkind: stage\n---\n\n# %s\n\n%s\n' "$2" "$3" "$2" "$4" > "${H}/scripts/allow/stage-$1/$2.md"
}
clear_allow() { rm -rf "${H}/scripts/allow" "${A}/scripts/allow"; }
FENCE='```'
# hunk <fixture> <stream> <line>... — a ## heading and one fenced hunk of those lines.
hunk() { local h="## $1 $2"; shift 2; printf '%s\n\n%s\n' "${h}" "${FENCE}diff"; printf '%s\n' "$@"; printf '%s\n' "${FENCE}"; }

# (1) The seeded change: b prints TWO where a prints two.
probe "printf 'one\\ntwo\\n'" "printf 'one\\nTWO\\n'"
expect "the change with no entry is red" 1 "DIFF probe stdout" --stage 1 "${A}" "${B}" probe
if grep -qF "allow: no entry file in scripts/allow, stage-1, so every difference is red" "${ROOT}/out"; then ok "no entry says so"
else bad "no entry says so" "no 'allow: no entry file' line"; fi
entry 1 e 1 "$(hunk probe stdout ' one' -two +TWO)"
expect "the entry that covers it exits 0" 0 "allow e (#1, stage, stage-1): 1 of 1 hunks applied" --stage 1 "${A}" "${B}" probe
entry 1 e 1 "$(hunk probe stdout ' one' -twO +TWO)"
expect "a removed line one byte off is red" 1 "ALLOW-FAIL probe stdout: scripts/allow/stage-1/e.md:11 (e) does not apply: its - and ' ' lines are not in the stream" --stage 1 "${A}" "${B}" probe
entry 1 e 1 "The lines are left out."
expect "an entry with its lines left out is red" 2 "the entry has no hunks" --stage 1 "${A}" "${B}" probe
entry 1 e 1 "## probe stdout"
expect "a hunk naming a stream with no lines is red" 2 "## probe stdout names a stream with no lines" --stage 1 "${A}" "${B}" probe
entry 1 e 1 "$(printf '## probe stdout\n\n%s\n%s\n' "${FENCE}" "${FENCE}")"
expect "an empty fence is red" 2 "the hunk for probe stdout has no lines" --stage 1 "${A}" "${B}" probe
entry 1 e 1 "$(printf '## probe\n\n%s\n-two\n%s\n' "${FENCE}" "${FENCE}")"
expect "a hunk naming a whole fixture is red" 2 "## probe names a whole fixture" --stage 1 "${A}" "${B}" probe
entry 1 e 1 "$(hunk probe stdout ' one' -two +TWO; hunk probe2 stdout -absent +other)"
expect "a hunk that does not apply on a fixture the run ran is red" 1 "ALLOW-FAIL probe2 stdout: scripts/allow/stage-1/e.md:18 (e) does not apply" --stage 1 "${A}" "${B}" probe probe2
expect "a hunk for a fixture outside the run is skipped" 0 "allow e (#1, stage, stage-1): 1 of 2 hunks applied, 1 skipped as their fixture did not run" --stage 1 "${A}" "${B}" probe
entry 1 e 1 "$(hunk probe stdout ' one' -two +TWO; hunk probe 'file:<root>/nosuch' ^ +x)"
expect "a file:<path> hunk for a file the list does not write is red" 1 "ALLOW-FAIL probe file:<root>/nosuch" --stage 1 "${A}" "${B}" probe
probe "printf 'x\\nx\\n'" "printf 'x\\ny\\n'"
entry 1 e 1 "$(hunk probe stdout -x +y)"
expect "a hunk whose lines are in the stream twice is red" 1 "its - and ' ' lines are in the stream 2 times" --stage 1 "${A}" "${B}" probe
entry 1 e 1 "$(hunk probe stdout ' x' -x +y)"
expect "a context line makes it apply once" 0 "same probe" --stage 1 "${A}" "${B}" probe
clear_allow

# (2) One extra gh call, on the foreground's calls.
probe 'gh api first > /dev/null 2>&1 || true' 'gh api first > /dev/null 2>&1 || true; gh api extra > /dev/null 2>&1 || true'
expect "an extra gh call with no entry is red" 1 "DIFF probe calls:fg" --stage 1 "${A}" "${B}" probe
entry 1 e 1 "$(hunk probe calls:fg ' gh api first' '+gh api extra')"
expect "a calls:fg hunk for one extra gh call applies" 0 "same probe" --stage 1 "${A}" "${B}" probe
clear_allow

# (3) An entry in stage-2/.
probe "printf 'one\\ntwo\\n'" "printf 'one\\nTWO\\n'"
entry 2 e 1 "$(hunk probe stdout -two +TWO)"
expect "an entry in stage-2/ applies at --stage 2" 0 "allow e (#1, stage, stage-2): 1 of 1 hunks applied" --stage 2 "${A}" "${B}" probe
expect "an entry in stage-2/ is red at --stage 1" 1 "DIFF probe stdout" --stage 1 "${A}" "${B}" probe
clear_allow

# (4) Two stories: b holds a's change only, as a's own merge commit does.
probe "printf 'one\\ntwo\\n'" "printf 'ONE\\ntwo\\n'"
entry 1 a 1 "$(hunk probe stdout -one +ONE)"
entry 1 b 2 "$(hunk probe stdout -two +TWO)"
expect "--only a applies a's entry" 0 "allow a (#1, stage, stage-1): 1 of 1 hunks applied" --only a "${A}" "${B}" probe
if grep -qF "allow b " "${ROOT}/out"; then bad "--only a leaves b's out" "b's entry was read"; else ok "--only a leaves b's out"; fi
expect "without --only, b's entry applies too and is red there" 1 "allow b (#2, stage, stage-1): 1 of 1 hunks applied" --stage 1 "${A}" "${B}" probe
expect "--only names an entry that exists" 2 "--only c: no c.md" --only c "${A}" "${B}" probe
clear_allow
# PR 10's entry turns two into mid, then PR 20's mid into three; by file name they would go the other way.
probe "printf 'one\\ntwo\\n'" "printf 'one\\nthree\\n'"
entry 1 aa 20 "$(hunk probe stdout -mid +three)"
entry 1 zz 10 "$(hunk probe stdout -two +mid)"
expect "with no git, entries apply by PR number" 0 "same probe" --stage 1 "${A}" "${B}" probe
# In a git checkout, by the commit that added each: PR 20's entry first, then PR 10's.
clear_allow
entry 1 aa 20 "$(hunk probe stdout -two +mid)"
G=(git -C "${H}" -c user.name=t -c user.email=t@t -c commit.gpgsign=false)
"${G[@]}" init -q && "${G[@]}" add scripts/allow && "${G[@]}" commit -qm 'PR 20 merged'
entry 1 zz 10 "$(hunk probe stdout -mid +three)"
"${G[@]}" add scripts/allow && "${G[@]}" commit -qm 'PR 10 merged'
expect "in a git checkout, entries apply in the order they merged" 0 "same probe" --stage 1 "${A}" "${B}" probe
rm -rf "${H}/.git"
clear_allow
# PR 1 changes a file a's run writes; PR 2's story stops writing it.
probe 'echo a > kept' ':'
entry 1 e1 1 "$(hunk probe 'file:<root>/kept' -a +b)"
entry 1 e2 2 "$(hunk probe files '-written <root>/kept')"
expect "a files hunk drops a file an earlier hunk changed" 0 "same probe" --stage 1 "${A}" "${B}" probe
clear_allow

# (5) Every entry file on disk parses; on a copy, a malformed one and a stray file are red.
if python3 "${REPO}/tests/diff_allow.py" check "${REPO}/scripts/allow" > "${ROOT}/out" 2>&1; then ok "every entry file on disk parses"
else bad "every entry file on disk parses" "exit non-zero"; fi
C="${ROOT}/copy/scripts/allow"; mkdir -p "${C%/allow}"; cp -R "${REPO}/scripts/allow" "${C}"
mkdir -p "${C}/stage-1"; printf -- '---\nstory: good\npr: 99999\nkind: fix\n---\n\n## probe stdout\n\n```\n-a\n+b\n```\n' > "${C}/stage-1/good.md"
if python3 "${REPO}/tests/diff_allow.py" check "${C}" > "${ROOT}/out" 2>&1 && grep -qF "parsed scripts/allow/stage-1/good.md (good, #99999, fix): 1 hunks" "${ROOT}/out"; then
  ok "a well-formed entry added on a copy parses"; else bad "a well-formed entry added on a copy parses" "exit non-zero, or no parsed line"; fi
printf -- '---\nstory: broken\npr: 99998\nkind: fix\n---\n\n## probe stdout\n\n```\n*a\n```\n' > "${C}/stage-1/broken.md"
rc=0; python3 "${REPO}/tests/diff_allow.py" check "${C}" > "${ROOT}/out" 2>&1 || rc=$?
if [[ ${rc} == 2 ]] && grep -qF "stage-1/broken.md:10: a hunk line starts with" "${ROOT}/out"; then ok "a malformed entry added on a copy is red"
else bad "a malformed entry added on a copy is red" "exit ${rc}"; fi
rm "${C}/stage-1/broken.md"; : > "${C}/stage-1/notes.txt"
rc=0; python3 "${REPO}/tests/diff_allow.py" check "${C}" > "${ROOT}/out" 2>&1 || rc=$?
if [[ ${rc} == 2 ]] && grep -qF "stage-1/notes.txt: a stage directory holds <slug>.md entry files only" "${ROOT}/out"; then ok "a stray file added on a copy is red"
else bad "a stray file added on a copy is red" "exit ${rc}"; fi

# (6) --draft, then its hunks as an entry. b changes stdout (a line changed, one inserted at the
# start, one removed, the last line's newline dropped), stderr (the second of two x lines removed, which
# the hunk must name by the line before it), the exit code, the files (one new, one
# empty, one deleted, and one whose last line, with no newline on either side, changed) and the gh
# calls; and status calls gh once more (the wrapper runs the binary in a subshell for it, then calls gh).
# That call is bash's own, so no gh-calls.tsv line: only what the binary starts gets the gh shim.
probe 'printf "head\nkeep\nold\nx\nx\nend\n"; printf "a\nx\nb\nx\n" >&2; printf "k1\nk2" > kept; echo gone > gone; exit 0' \
  'printf "first\nhead\nkeep\nnew\nx\nend"; printf "a\nx\nb\n" >&2; printf "k1\nK2" > kept; echo n > made; : > empty; gh api extra > /dev/null 2>&1; exit 3'
EXEC_LINE='exec -a swarm.sh "${bin}" "$@"'
cp "${B}/bin/swarm.sh" "${ROOT}/swarm.sh.orig"
DR_OLD="${EXEC_LINE}" DR_NEW="[[ \"\${1:-}\" != status ]] || { rc=0; ( ${EXEC_LINE} ) || rc=\$?; gh api extra > /dev/null 2>&1 || true; exit \"\${rc}\"; }; ${EXEC_LINE}" perl -pi -e 's/\Q$ENV{DR_OLD}\E/$ENV{DR_NEW}/' "${B}/bin/swarm.sh"
grep -qF 'gh api extra' "${B}/bin/swarm.sh" || { echo "FAIL the exec line is not in bin/swarm.sh"; exit 1; }
if run 1 --draft "${A}" "${B}" probe status > "${ROOT}/why"; then
  awk '/^DIFF /{p=0} /^## /{p=1} p' "${ROOT}/out" > "${ROOT}/draft"
  got="$(sed -n 's/^DIFF //p' "${ROOT}/out" | LC_ALL=C sort | tr '\n' ';')"
  want="probe calls:fg;probe exit;probe file:<root>/empty;probe file:<root>/gone;probe file:<root>/kept;probe file:<root>/made;probe files;probe stderr;probe stdout;status calls:fg;"
  if [[ "${got}" == "${want}" ]]; then ok "--draft names each difference"; else bad "--draft names each difference" "DIFF lines '${got}', not '${want}'"; fi
  entry 1 drafted 7 "$(cat "${ROOT}/draft")"
  expect "--draft's hunks, as an entry, cover every difference" 0 "same status" --stage 1 "${A}" "${B}" probe status
  if grep -qxF "same probe" "${ROOT}/out"; then ok "probe compares the same once its drafted hunks apply"
  else bad "probe compares the same once its drafted hunks apply" "no 'same probe'"; fi
else bad "--draft names each difference" "$(cat "${ROOT}/why")"; fi
mv "${ROOT}/swarm.sh.orig" "${B}/bin/swarm.sh"
clear_allow

# (7) Tree a is a tag that already has e1's change, and its checkout holds e1's entry file; b has e2's too.
probe "printf 'ONE\\ntwo\\n'" "printf 'ONE\\nTWO\\n'"
entry 1 e1 1 "$(hunk probe stdout -one +ONE)"
entry 1 e2 2 "$(hunk probe stdout -two +TWO)"
mkdir -p "${A}/scripts/allow/stage-1"; cp "${H}/scripts/allow/stage-1/e1.md" "${A}/scripts/allow/stage-1/"
expect "a stage run skips the entry tree a holds and applies the other" 0 "allow e2 (#2, stage, stage-1): 1 of 1 hunks applied" --stage 1 "${A}" "${B}" probe
if grep -qxF "skipped (in tree a): e1" "${ROOT}/out"; then ok "the summary names the entry tree a holds"
else bad "the summary names the entry tree a holds" "no 'skipped (in tree a): e1' line"; fi
if grep -qF "allow e1 " "${ROOT}/out"; then bad "the entry tree a holds is neither applied nor counted" "e1 has an allow line"
else ok "the entry tree a holds is neither applied nor counted"; fi
rm -rf "${A}/scripts/allow"
probe "printf 'one\\ntwo\\n'" "printf 'ONE\\nTWO\\n'"
expect "with tree a holding neither entry, both apply" 0 "allow e1 (#1, stage, stage-1): 1 of 1 hunks applied" --stage 1 "${A}" "${B}" probe
if grep -qF "allow e2 (#2, stage, stage-1): 1 of 1 hunks applied" "${ROOT}/out" && grep -qxF "skipped (in tree a): none, as tree a holds no entry these stages have" "${ROOT}/out"; then
  ok "e2 applies too, and the summary says tree a held none"
else bad "e2 applies too, and the summary says tree a held none" "no e2 allow line, or no 'skipped (in tree a): none' line"; fi
# ROOT's history names both PRs, but tree a is no checkout of its own.
GIT_T=(git -c user.name=t -c user.email=t@t -c commit.gpgsign=false)
"${GIT_T[@]}" -C "${ROOT}" init -q
"${GIT_T[@]}" -C "${ROOT}" commit -q --allow-empty -m 'Change one (#1)'
"${GIT_T[@]}" -C "${ROOT}" commit -q --allow-empty -m 'Change two (#2)'
expect "the history of a checkout tree a sits in holds nothing" 0 "skipped (in tree a): none" --stage 1 "${A}" "${B}" probe
rm -rf "${ROOT}/.git"
# Tree a has PR 1's commit and no entry file; PR 2 is named only by a revert's subject and a body line.
probe "printf 'ONE\\ntwo\\n'" "printf 'ONE\\nTWO\\n'"
"${GIT_T[@]}" -C "${A}" init -q
"${GIT_T[@]}" -C "${A}" commit -q --allow-empty -m 'Change one (#1)'
"${GIT_T[@]}" -C "${A}" commit -q --allow-empty -m 'Revert "Change two (#2)" (#9)' -m 'It undoes the change (#2)'
expect "a stage run skips the entry whose PR tree a has without its file" 0 "skipped (in tree a): e1" --stage 1 "${A}" "${B}" probe
if grep -qF "allow e2 (#2, stage, stage-1): 1 of 1 hunks applied" "${ROOT}/out"; then ok "a revert's subject does not hold its PR"
else bad "a revert's subject does not hold its PR" "no e2 allow line"; fi
rm -rf "${A}/.git"
clear_allow

# (8) compare --stage --moved, on out/ dirs written here for one fixture, mv: W/mv.a/out and W/mv.b/out.
W="${ROOT}/mv"
# side <a|b> <fg> [<label> <calls>]... — write that side's out/: stdout out, no stderr, exit 0, one
# written file holding a, calls:fg the calls <fg> lists, and each step's label on steps and its calls
# on step.<k>. A list of calls is its lines joined by ';'.
calls() { [[ -z "$1" ]] || printf '%s\n' "$1" | tr ';' '\n'; }
side() {
  local d="${W}/mv.$1/out" k=0
  rm -rf "${d}"; mkdir -p "${d}"
  printf 'out\n' > "${d}/stdout"; : > "${d}/stderr"; printf '0\n' > "${d}/exit"
  printf 'written <root>/f\n==> <root>/f (2 bytes) <==\na\n\n' > "${d}/files"
  calls "$2" > "${d}/calls:fg"; : > "${d}/steps"; shift 2
  while [[ $# -gt 0 ]]; do k=$((k + 1)); printf '%s\n' "$1" >> "${d}/steps"; calls "$2" > "${d}/step.${k}"; shift 2; done
}
# mv_case <name> <rc> <line> [compare args...] — compare (--stage 1 --moved with no args) exits <rc>
# and prints a line holding <line>.
mv_case() {
  local name="$1" want="$2" line="$3" rc=0; shift 3
  [[ $# -gt 0 ]] || set -- --stage 1 --moved
  python3 "${H}/tests/diff_allow.py" compare "${W}/allow" "${W}" "$@" -- mv > "${ROOT}/out" 2>&1 || rc=$?
  if [[ ${rc} != "${want}" ]]; then bad "${name}" "exit ${rc}, not ${want}"
  elif ! grep -qF -- "${line}" "${ROOT}/out"; then bad "${name}" "no line '${line}'"
  else ok "${name}"; fi
}
L='[bash <tree>/bin/swarm.sh wait --lead 0] gh pr list -R o/r'
R1='gh pr list -R o/r' R2='herdr agent list' R3='gh api -X GET repos/o/r/commits/abc/check-runs'
X='gh repo view o/r' Y='gh api repos/o/r/pulls/7'
RUN="${R1};${R2};${R3}"
DIFF_L="DIFF mv calls:${L}"
side a "${X}"
side b "${X}"
mv_case "compare takes a -- before its fixtures, on Python 3.9 too" 0 "same mv" --stage 1
side a "${X};${Y}" "${L}" "${RUN}"
side b "${X};${RUN};${Y}"
mv_case "a step's three read calls moved unbroken onto b's calls:fg pass" 0 "moved: mv calls:${L} -> calls:fg (3 calls)"
mv_case "the same move without --moved is red, as on main" 1 "${DIFF_L}" --stage 1
side a "${X};${Y}" "${L}" "${R1};${R2}" "${L} #2" "${R1};${R3}"
side b "${X};${R1};${R2};${Y};${R1};${R3}"
mv_case "two steps of one label, each moved, pass" 0 "moved: mv calls:${L} -> calls:fg (2 calls)"
if grep -qxF "moved: mv calls:${L} #2 -> calls:fg (2 calls)" "${ROOT}/out"; then ok "the #2 step has its own moved: line"
else bad "the #2 step has its own moved: line" "no moved: line for ${L} #2"; fi
side a "${X};${Y}" "${L}" "${RUN}"
side b "${X};${R1};${Y};${R2};${R3}"
mv_case "a run split by another foreground call is red" 1 "${DIFF_L}"
side b "${X};${R2};${R1};${R3};${Y}"
mv_case "the moved calls reordered are red" 1 "${DIFF_L}"
side b "${RUN};${Y};${X}"
mv_case "the move plus another foreground call reordered is red" 1 "DIFF mv calls:fg"
side b "${X};${RUN};${Y};gh pr view 8"
mv_case "the move plus an extra call is red" 1 "DIFF mv calls:fg"
side b "${X};${RUN}"
mv_case "the move plus a dropped call is red" 1 "DIFF mv calls:fg"
for s in stdout stderr exit file; do
  side b "${X};${RUN};${Y}"
  case "${s}" in
    stdout) printf 'OUT\n' > "${W}/mv.b/out/stdout" ;;
    stderr) printf 'warn\n' > "${W}/mv.b/out/stderr" ;;
    exit) printf '1\n' > "${W}/mv.b/out/exit" ;;
    file) printf 'written <root>/f\n==> <root>/f (2 bytes) <==\nb\n\n' > "${W}/mv.b/out/files" ;;
  esac
  mv_case "the move plus a changed ${s} is red" 1 "DIFF mv ${s}"
done
side a "${X};${RUN};${Y}"
side b "${X};${Y}" "${L}" "${RUN}"
mv_case "a call moved from a's foreground into a step on b is red" 1 "DIFF mv calls:${L}"
LM='[bash <tree>/bin/swarm.sh merge 7] gh pr merge 7'
side a 'gh pr checks 7' "${LM}" 'gh pr merge 7'
side b 'gh pr merge 7;gh pr checks 7'
mv_case "a step's gh pr merge moved ahead of a's foreground gh pr checks is red" 1 "DIFF mv calls:${LM}"
if grep -qxF "not moved: mv calls:${LM}: gh pr merge 7 is not on the read list" "${ROOT}/out"; then ok "a line names the call off the read list"
else bad "a line names the call off the read list" "no not moved: line naming gh pr merge 7"; fi
LP='[bash <tree>/bin/swarm.sh merge 7] gh api -iXPOST repos/o/r/merges'
side a "${X};${Y}" "${LP}" 'gh api -iXPOST repos/o/r/merges'
side b "${X};gh api -iXPOST repos/o/r/merges;${Y}"
mv_case "a gh api with -X POST inside a flag cluster is no read" 1 "not moved: mv calls:${LP}: gh api -iXPOST repos/o/r/merges is not on the read list"
side a "${X};${Y}" "${L}" "${RUN}"
side b "${X};${RUN};${Y}" "${L}" "${R1}"
mv_case "b keeping a step of the same label with one call left in it is red" 1 "${DIFF_L}"
# The write-crossing case: a's checks ran in a child step, its merge on the foreground; b merges first.
LC='[bash <tree>/bin/swarm.sh wait-pr 7] gh pr checks 7'
side a 'gh pr merge 7' "${LC}" 'gh pr checks 7'
side b 'gh pr merge 7;gh pr checks 7'
mv_case "checks moved behind a foreground merge are not called moved" 1 "DIFF mv calls:${LC}"
if grep -q '^moved:' "${ROOT}/out"; then bad "the checks step has no moved: line" "a moved: line printed"
elif grep -qxF "not moved: mv calls:${LC}: on b's calls:fg its run comes after gh pr merge 7, which is not on the read list and may write" "${ROOT}/out"; then
  ok "the checks step has no moved: line"
else bad "the checks step has no moved: line" "no not moved: line naming gh pr merge 7"; fi
# 15 steps of 1 to 15 copies of one read, and b's calls in the wrong order: every subset of them is a
# place to try (2^15, past FIT_STATES), so the search stops and the fixture stays red with a line saying so.
# b's calls:fg is the 120 reads of the runs, a's own read, then a's X: the same calls as a's and the
# runs', so only the search can tell that X comes last.
mv_args=() mv_run="${R1}" mv_all="${R1}"
for k in $(seq 1 15); do
  mv_label="${L}"; [[ ${k} == 1 ]] || mv_label="${L} #${k}"
  mv_args+=("${mv_label}" "${mv_run}"); mv_all="${mv_all};${mv_run}"; mv_run="${mv_run};${R1}"
done
side a "${X};${R1}" "${mv_args[@]}"
side b "${mv_all};${X}"
mv_case "a search past its bound passes no move" 1 "not moved: mv calls:${L}: no place for the passed runs on b's calls:fg was found in 20000 tries"
# chain <slug> <n> <hunks> — the entry <slug>, PR <n>, in compare's own allow dir.
chain() {
  mkdir -p "${W}/allow/stage-1"
  printf -- '---\nstory: %s\npr: %s\nkind: stage\n---\n\n# %s\n\n%s\n' "$1" "$2" "$1" "$3" > "${W}/allow/stage-1/$1.md"
}
LT='[bash <tree>/bin/swarm.sh done x] gh pr list -R o/r'   # the step s1 makes and s2 empties
NO_STREAM="does not apply: the run has no such stream"
side a "${X}" "${L}" "${R1}"
side b "${X};${R1}"
chain s1 1 "$(hunk mv "calls:${L}" "-${R1}"; hunk mv "calls:${LT}" ^ "+${R1}")"
mv_case "a step one entry makes, and no later one empties, does not apply" 1 \
  "ALLOW-FAIL mv calls:${LT}: mv/allow/stage-1/s1.md:16 (s1) ${NO_STREAM}" --stage 1
chain s2 2 "$(hunk mv "calls:${LT}" "-${R1}"; hunk mv calls:fg " ${X}" "+${R1}")"
mv_case "a step one entry makes and the next empties passes" 0 "allow s2 (#2, stage, stage-1): 2 of 2 hunks applied" --stage 1
chain s2 2 "$(hunk mv "calls:${LT}" "-${R1}"; hunk mv "calls:${LT}" ^ "+${R1}")"
mv_case "a step the next entry empties and fills again does not apply" 1 "${NO_STREAM}" --stage 1
rm "${W}/allow/stage-1/s2.md"
side a "${X}"
side b "${X}"
chain s1 1 "$(hunk mv "calls:${LT}" ^ "+${R1}"; hunk mv "calls:${LT}" "-${R1}")"
mv_case "a step one entry makes and empties itself does not apply" 1 "${NO_STREAM}" --stage 1
chain s1 1 "$(hunk mv "calls:${LT}" ^ "-${R1}" "+${X}")"
mv_case "a ^ hunk with a - line makes no step" 1 "${NO_STREAM}" --stage 1
chain s1 1 "$(hunk mv calls:nosuch ^ "+${R1}")"
mv_case "a ^ hunk makes no stream but a step" 1 "${NO_STREAM}" --stage 1
rm -r "${W}/allow"
MV_BAD="diff_allow: --moved goes with --stage alone, never --base or --only"
mv_case "--moved with --base exits 2 naming the flag" 2 "${MV_BAD}" --base --moved
mv_case "--moved with --only exits 2 naming the flag" 2 "${MV_BAD}" --stage 1 --only e --moved
mv_case "--moved with no --stage exits 2 naming the flag" 2 "${MV_BAD}" --moved

# (9) diff_run.sh --moved on a and b: a's backgrounded subshell makes the gh pr list, unwaited, that
# b's foreground makes, each before the same foreground gh repo view.
probe '( gh pr list -R o/r 2>/dev/null ) & gh repo view o/r 2>/dev/null; exit 0' 'gh pr list -R o/r 2>/dev/null; gh repo view o/r 2>/dev/null; exit 0'
expect "diff_run.sh --stage 1 --moved passes the read the foreground now makes" 0 "moved: probe calls:" --stage 1 --moved "${A}" "${B}" probe
if grep -qE '^moved: probe calls:\[.*\] gh pr list -R o/r -> calls:fg \(1 call\)$' "${ROOT}/out"; then ok "its moved: line names the step and its one call"
else bad "its moved: line names the step and its one call" "no moved: line for the gh pr list step"; fi
expect "the same trees under --base with no entry are red" 1 "DIFF probe calls:" --base "${A}" "${B}" probe
DR_MV_BAD="diff_run: --moved goes with --stage alone, never --base or --only"
expect "diff_run.sh --base --moved exits 2 naming the flag" 2 "${DR_MV_BAD}" --base --moved "${A}" "${B}" probe
expect "diff_run.sh --only <slug> --moved exits 2 naming the flag" 2 "${DR_MV_BAD}" --only e --moved "${A}" "${B}" probe
expect "diff_run.sh --moved with no --stage exits 2 naming the flag" 2 "${DR_MV_BAD}" --moved "${A}" "${B}" probe

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
