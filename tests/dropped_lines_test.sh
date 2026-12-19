#!/usr/bin/env bash
# dropped_lines_test.sh — the dropped-lines check, swarm.sh _dropped-lines, on real repos with real
# conflicting merges (no gh, no network). Each case starts from f's BASE0 lines on main and a branch pr
# off it. Most have main replace line three with three-main and main-added, pr replace it with
# three-pr, and pr merge main, resolving f to the lines the case gives. A base line the resolution
# dropped prints as `<merge sha7> f: <text>` with exit 1, until a later commit puts it back in the PR's
# head; the PR's own lines, its own removals, conflict markers and whitespace-only lines never print; a
# merge it cannot check exits 2 with one line saying why.
# A base line the PR's own commits edited, and the head holds with that edit, never prints either.
# Nor does one inside code a commit of the PR's own deleted.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${tmp}"' EXIT
# The stand-in project scan() names in SWARM_PROJECT: _dropped-lines reads only the repo it is given.
STANDIN="${tmp}/standin"; mkdir -p "${STANDIN}/.claude/swarm"; : > "${STANDIN}/.claude/swarm/config"
export CLAUDE_CONFIG_DIR="${tmp}/claude-config"   # under its own root, so parallel runs share no ~/.claude
# No user or system git config: no signing, and git's default conflict style whatever the machine sets.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t
# '=======' is a markdown underline, so a line with a conflict marker's text is in every parent's f;
# '}' stands for a line a PR-side conflict section shares with the rest of the base file.
BASE0=(one two three four five six seven eight '-- nine' ten '=======' '}' eleven)
fails=0

check() { # <name> <want> <got>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else printf 'FAIL %s:\n want: %s\n got:  %s\n' "$1" "$2" "$3"; fails=$((fails + 1)); fi
}

# scan <args...> — the check's output (swarm.sh _dropped-lines <args...>), then `exit <code>` on a line of its own
scan() {
  local out rc=0
  out="$(SWARM_PROJECT="${STANDIN}" bash "${SWARM}" _dropped-lines "$@")" || rc=$?
  printf '%sexit %s' "${out:+${out}$'\n'}" "${rc}"
}

# lines [<line>...] — BASE0 with line three replaced by these lines (dropped when none are given)
lines() { printf '%s\n' one two "$@" "${BASE0[@]:3}"; }

# put <repo> <file> — the file holds stdin, committed on the checked-out branch
put() { cat > "$1/$2"; git -C "$1" add -A; git -C "$1" commit -qm "$2"; }

on() { git -C "$1" checkout -q "$2"; }

# new_repo <name> — a repo with BASE0 in f on main, branch pr off it, main checked out; prints its path
new_repo() {
  local d="${tmp}/$1"
  git init -q -b main "${d}"; printf '%s\n' "${BASE0[@]}" | put "${d}" f; git -C "${d}" branch pr
  echo "${d}"
}

# conflict <repo> [<pr's lines for three>...] — main replaces three with three-main and main-added,
# pr with three-pr (or the lines given); leaves pr checked out
conflict() {
  local d="$1"; shift
  lines three-main main-added | put "${d}" f; on "${d}" pr
  if [[ $# -eq 0 ]]; then lines three-pr | put "${d}" f; else lines "$@" | put "${d}" f; fi
}

# merge <repo> <branch> [-] — merge <branch> into the checked-out branch, with f resolved to stdin
# when - is given (else the auto-merge's result), and commit; prints the merge's SHA
merge() {
  git -C "$1" merge -q --no-ff --no-commit "$2" >/dev/null 2>&1 || true
  [[ "${3:-}" != - ]] || cat > "$1/f"
  git -C "$1" add -A; git -C "$1" commit -q --no-edit; git -C "$1" rev-parse HEAD
}

# Two builder merges: the older drops main-added (a line the base added), the newer is clean.
R="$(new_repo two)"; conflict "${R}"
M1="$(lines three-pr three-main | merge "${R}" main -)"
on "${R}" main; echo g1 | put "${R}" g; on "${R}" pr
M2="$(merge "${R}" main)"
check "the older of two merges dropped a base line: it prints with that merge's SHA and file" \
  "${M1:0:7} f: main-added"$'\n'"exit 1" "$(scan "${R}" main pr)"
check "with SHAs given, a merge not among them is not scanned" "exit 0" "$(scan "${R}" main pr "${M2}")"
check "with SHAs given, a merge among them is scanned" \
  "${M1:0:7} f: main-added"$'\n'"exit 1" "$(scan "${R}" main pr "${M1}" "${M2}")"

# A clean merge (each side changed a file of its own), then a conflict resolved by keeping both sides,
# which removes only the markers, '=======' among them.
R="$(new_repo clean)"; on "${R}" pr; echo g-pr | put "${R}" g; on "${R}" main; echo h1 | put "${R}" h
on "${R}" pr; merge "${R}" main >/dev/null
check "a clean merge: nothing, exit 0" "exit 0" "$(scan "${R}" main pr)"
on "${R}" main; conflict "${R}"
lines three-pr three-main main-added | merge "${R}" main - >/dev/null
check "a conflict resolved by keeping both sides drops only its markers: nothing, exit 0" "exit 0" "$(scan "${R}" main pr)"

# The same, with the base file's own '=======' dropped as well: that line prints once, and the
# conflict's '=======' marker, the same text, is not a second.
R="$(new_repo markers)"; conflict "${R}"
M="$(lines three-pr three-main main-added | grep -vx '=======' | merge "${R}" main -)"
check "a dropped '=======' line prints once; the conflict marker of that text does not" \
  "${M:0:7} f: ======="$'\n'"exit 1" "$(scan "${R}" main pr)"

# The PR-side drop: the resolution keeps the base's side and drops three-pr.
R="$(new_repo prside)"; conflict "${R}"
lines three-main main-added | merge "${R}" main - >/dev/null
check "the resolution dropped the PR's line, not the base's: nothing" "exit 0" "$(scan "${R}" main pr)"

# The PR's own removal inside the conflict hunk: pr removed four and main edited five, so four is in the
# base's conflict section; the resolution follows the PR. Then a PR commit after the merge removes seven.
R="$(new_repo own)"
printf '%s\n' one two three four five-main "${BASE0[@]:5}" | put "${R}" f; on "${R}" pr
printf '%s\n' one two three five "${BASE0[@]:5}" | put "${R}" f
printf '%s\n' one two three five-main "${BASE0[@]:5}" | merge "${R}" main - >/dev/null
check "a line the PR removed before the merge, inside the conflict hunk: nothing" "exit 0" "$(scan "${R}" main pr)"
grep -vx seven "${R}/f" > "${tmp}/f.own"; put "${R}" f < "${tmp}/f.own"
check "a line a PR commit removed after the merge: nothing" "exit 0" "$(scan "${R}" main pr)"

# Whitespace and a line both parents had: main's side of the conflict ends in a whitespace-only line,
# and the resolution drops it and '-- nine', which every side has (a removed line starting with '--').
R="$(new_repo both)"; lines three-main '   ' | put "${R}" f; on "${R}" pr; lines three-pr | put "${R}" f
M="$(lines three-pr three-main | grep -vx -- '-- nine' | merge "${R}" main -)"
check "a whitespace-only line is not printed; a line both parents had is" \
  "${M:0:7} f: -- nine"$'\n'"exit 1" "$(scan "${R}" main pr)"

# The first case's drop, made from the base side: main's tip is the merge's first parent.
R="$(new_repo swapped)"; conflict "${R}"
git -C "${R}" checkout -q -b sw main
M="$(lines three-main three-pr | merge "${R}" pr -)"
check "a merge whose parents are in swapped order: the same dropped line is found" \
  "${M:0:7} f: main-added"$'\n'"exit 1" "$(scan "${R}" main sw)"

# A PR-side line in a conflict section whose text is elsewhere in the base file ('}'): the line's side
# is its section's, so it is not a base line.
R="$(new_repo loose)"; conflict "${R}" three-pr '}'
lines three-main main-added | merge "${R}" main - >/dev/null
check "a PR-side conflict line whose text is elsewhere in the base file: nothing" "exit 0" "$(scan "${R}" main pr)"

# The same, with the PR's section long enough that the remerge diff splits it into two hunks: the
# second, which drops '}', does not hold the <<<<<<< marker, and the section still holds there.
R="$(new_repo split)"; conflict "${R}" three-pr p1 p2 p3 p4 p5 p6 p7 p8 '}'
lines three-pr p1 p2 p3 p4 p5 p6 p7 p8 three-main main-added | merge "${R}" main - >/dev/null
check "a PR-side '}' dropped in a conflict split over two hunks: nothing" "exit 0" "$(scan "${R}" main pr)"

# A one-line file git merges cleanly and the resolution rewrites: main changes one's only line, and pr's
# merge of main replaces it. Each side of the remerge diff's hunk is one line, so its header gives no
# count (@@ -1 +1 @@), which stands for one line, not none.
R="$(new_repo oneline)"; echo a | put "${R}" one; git -C "${R}" branch -f pr main
echo a-main | put "${R}" one; on "${R}" pr; lines three-pr | put "${R}" f
M="$(git -C "${R}" merge -q --no-ff --no-commit main >/dev/null 2>&1 || true; echo a-pr | put "${R}" one; git -C "${R}" rev-parse HEAD)"
check "a one-line file the resolution rewrote, its hunk header with no counts: the base line prints" \
  "${M:0:7} one: a-main"$'\n'"exit 1" "$(scan "${R}" main pr)"

# A duplicated line the PR removed: d's merge base has '}' twice, pr removed the second and main
# edited the line after it, so that '}' is in the base's conflict section while pr keeps the first.
# The resolution follows the PR.
R="$(new_repo dup)"; printf '%s\n' x '}' y '}' z | put "${R}" d; git -C "${R}" branch -f pr main
printf '%s\n' x '}' y '}' z-main | put "${R}" d; on "${R}" pr; printf '%s\n' x '}' y z | put "${R}" d
git -C "${R}" merge -q --no-commit main >/dev/null 2>&1 || true
printf '%s\n' x '}' y z-main | put "${R}" d
check "a copy of a duplicated line that the PR removed, which the resolution follows: nothing" \
  "exit 0" "$(scan "${R}" main pr)"

# A file the PR renamed: pr moves f to g and edits three, main edits three in f, and the resolution
# in g keeps only three-pr. main's lines are read from its f, not from a g it does not have.
R="$(new_repo rename)"; lines three-main main-added | put "${R}" f; on "${R}" pr
git -C "${R}" mv f g; lines three-pr | put "${R}" g
M="$(git -C "${R}" merge -q --no-commit main >/dev/null 2>&1 || true; lines three-pr | put "${R}" g; git -C "${R}" rev-parse HEAD)"
check "a file the PR renamed: the base lines the resolution dropped there print under its new name" \
  "${M:0:7} g: three-main"$'\n'"${M:0:7} g: main-added"$'\n'"exit 1" "$(scan "${R}" main pr)"

# The PR removed the merge base's one 'return nil'; main added a second copy in a hunk that conflicts,
# and the resolution drops main's copy. The base side's copy is still owed, though the PR's removal
# leaves no copy on the PR side.
R="$(new_repo prremoved)"; printf '%s\n' a 'return nil' b c d e | put "${R}" d; git -C "${R}" branch -f pr main
printf '%s\n' a 'return nil' b c-main 'return nil' d e | put "${R}" d; on "${R}" pr
printf '%s\n' a b c-pr d e | put "${R}" d
M="$(git -C "${R}" merge -q --no-commit main >/dev/null 2>&1 || true; printf '%s\n' a b c-pr d e | put "${R}" d; git -C "${R}" rev-parse HEAD)"
check "a base copy of a line the PR removed another copy of, which the resolution dropped, prints" \
  "${M:0:7} d: c-main"$'\n'"${M:0:7} d: return nil"$'\n'"exit 1" "$(scan "${R}" main pr)"
# A PR commit then puts both back: the head holds one 'return nil' to main's two, the PR having removed the
# other on purpose. The head owes the one the merge dropped, and main's two less the one the PR removed.
printf '%s\n' a b c-pr c-main 'return nil' d e | put "${R}" d
check "the same once a PR commit puts both back, one 'return nil' to main's two: nothing" "exit 0" "$(scan "${R}" main pr)"

# The merge base has '}' twice; the PR removes the first and the resolution drops the second as well,
# which both parents had.
R="$(new_repo twobraces)"; printf '%s\n' x '}' y '}' z | put "${R}" d; git -C "${R}" branch -f pr main
printf '%s\n' x '}' y '}' z-main | put "${R}" d; on "${R}" pr; printf '%s\n' x y '}' z | put "${R}" d
M="$(git -C "${R}" merge -q --no-commit main >/dev/null 2>&1 || true; printf '%s\n' x y z-main | put "${R}" d; git -C "${R}" rev-parse HEAD)"
check "the other copy of a duplicated line the PR removed one of, dropped by the resolution, prints" \
  "${M:0:7} d: }"$'\n'"exit 1" "$(scan "${R}" main pr)"

# main's conflict section adds a second '}' and the resolution drops it, and moves the base file's own
# '}' to the top: two removed '}' lines and one added back, with the file short of one copy.
R="$(new_repo moved)"; lines three-main '}' | put "${R}" f; on "${R}" pr; lines three-pr | put "${R}" f
M="$({ echo '}'; lines three-pr three-main | grep -vx '}'; } | merge "${R}" main -)"
check "two copies of a line removed and one added back, the file short of one: it prints once" \
  "${M:0:7} f: }"$'\n'"exit 1" "$(scan "${R}" main pr)"

# Both sides add file n: the merge base has no n, so main's line, which the resolution drops, is new.
R="$(new_repo addadd)"; echo n-main | put "${R}" n; on "${R}" pr; echo n-pr | put "${R}" n
git -C "${R}" merge -q --no-commit main >/dev/null 2>&1 || true
echo n-pr | put "${R}" n; M="$(git -C "${R}" rev-parse HEAD)"
check "a base line of a file the merge base lacks, which the resolution dropped, prints" \
  "${M:0:7} n: n-main"$'\n'"exit 1" "$(scan "${R}" main pr)"

# at_seven [<line>...] — BASE0 with these lines after seven
at_seven() { printf '%s\n' "${BASE0[@]:0:7}" "$@" "${BASE0[@]:7}"; }

# A line both sides added, new to f: pr commits added-line after two, and main gets the same change as
# its squash merge, a commit of its own (the same tree, parent and message in the same second would be
# pr's commit). pr then replaces three and moves added-line after seven, so main's copy sits in main's
# conflict section; the resolution follows the PR and keeps one copy.
R="$(new_repo bothadded)"; on "${R}" pr; lines added-line three | put "${R}" f
on "${R}" main; lines added-line three > "${R}/f"; git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; printf '%s\n' one two three-pr "${BASE0[@]:3:4}" added-line "${BASE0[@]:7}" | put "${R}" f
printf '%s\n' one two three-pr "${BASE0[@]:3:4}" added-line "${BASE0[@]:7}" | merge "${R}" main - >/dev/null
check "a line both sides added, new to the file (main's squash, the PR's own commit), kept once: nothing" \
  "exit 0" "$(scan "${R}" main pr)"

# The same with no conflict: main has added-line after two and pr after seven, so git's own merge keeps
# both, outside any conflict section, and the resolution drops main's by hand.
R="$(new_repo bothclean)"; lines added-line three | put "${R}" f; on "${R}" pr; at_seven added-line | put "${R}" f
at_seven added-line | merge "${R}" main - >/dev/null
check "a line both sides added in two places, which git's merge keeps twice, kept once: nothing" \
  "exit 0" "$(scan "${R}" main pr)"

# main adds added-line after two and pr does not; the resolution drops it.
R="$(new_repo mainadded)"; lines added-line three | put "${R}" f
on "${R}" pr; printf '%s\n' "${BASE0[@]:0:6}" seven-pr "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' "${BASE0[@]:0:6}" seven-pr "${BASE0[@]:7}" | merge "${R}" main -)"
check "a line main added and the PR did not, dropped by the resolution, prints" \
  "${M:0:7} f: added-line"$'\n'"exit 1" "$(scan "${R}" main pr)"

# main adds added-line twice (after two and after five), pr once (after seven), and the resolution keeps
# pr's copy alone: one short of main's two.
R="$(new_repo addedtwice)"; printf '%s\n' one two added-line three four five added-line "${BASE0[@]:5}" | put "${R}" f
on "${R}" pr; at_seven added-line | put "${R}" f
M="$(at_seven added-line | merge "${R}" main -)"
check "a line main added twice and the PR once, kept once: it prints once" \
  "${M:0:7} f: added-line"$'\n'"exit 1" "$(scan "${R}" main pr)"

# '}', which the merge base's f has once: main adds a copy after two, pr one after seven, and the
# resolution drops main's. With a copy in the merge base, the two can be separate additions.
R="$(new_repo bracebothadded)"; lines '}' three | put "${R}" f; on "${R}" pr; at_seven '}' | put "${R}" f
M="$(at_seven '}' | merge "${R}" main -)"
check "a line the merge base had, a copy each side added, main's dropped by the resolution: it prints" \
  "${M:0:7} f: }"$'\n'"exit 1" "$(scan "${R}" main pr)"
# The head holds two '}', as many as main, yet main's is not back: the merge kept two and dropped one, so the
# head owes three. A PR commit then puts main's back after two.
printf '%s\n' one two '}' "${BASE0[@]:2:5}" '}' "${BASE0[@]:7}" | put "${R}" f
check "the same once a PR commit puts main's '}' back, three in the head: nothing" "exit 0" "$(scan "${R}" main pr)"

# An octopus merge on the PR branch.
R="$(new_repo octopus)"; git -C "${R}" branch b1; git -C "${R}" branch b2
on "${R}" b1; echo g1 | put "${R}" g; on "${R}" b2; echo h1 | put "${R}" h; on "${R}" pr; echo p1 | put "${R}" p
git -C "${R}" merge -q --no-edit b1 b2 >/dev/null 2>&1
M="$(git -C "${R}" rev-parse HEAD)"
check "an octopus merge exits 2 naming it" \
  "merge ${M:0:7} has 3 parents: an octopus merge is not remerged, so it is not checked"$'\n'"exit 2" \
  "$(scan "${R}" main pr)"

# A stacked build: b, built on a, merges a's newer commit after a squash-merged into main.
R="$(new_repo stacked)"
git -C "${R}" checkout -q -b a main; echo a1 | put "${R}" a.txt
git -C "${R}" checkout -q -b b a; echo b1 | put "${R}" b.txt
on "${R}" a; echo a2 | put "${R}" a.txt
on "${R}" main; echo a2 | put "${R}" a.txt
on "${R}" b; M="$(merge "${R}" a)"
check "a merge of a stacked parent branch is unchecked, with its reason, not dropped lines" \
  "merge ${M:0:7} is unchecked: neither parent is on main, so it is not a merge of main (a stacked build's merge of its parent branch?)"$'\n'"exit 2" \
  "$(scan "${R}" main b)"

check "a range git cannot read exits 2 saying so" \
  "cannot list the merges in main..nope: fatal: bad revision 'main..nope'"$'\n'"exit 2" "$(scan "${R}" main nope)"

# parent_merged <name> [-] — a stacked build's merge of its parent's branch, once the parent merged (#879,
# #909, #956, #905): pr replaces three with three-pr; child, stacked on pr, adds c; pr then replaces ten
# with ten-pr, and child merges pr, with f resolved to stdin when - is given (else git's own merge). pr
# then squash-merges into main and child merges main. Leaves child checked out, whose first parent is
# the merge of pr; prints the repo's path.
parent_merged() {
  local d; d="$(new_repo "$1")"
  on "${d}" pr; lines three-pr | put "${d}" f
  git -C "${d}" checkout -q -b child pr; echo c1 | put "${d}" c
  on "${d}" pr; lines three-pr | sed 's/^ten$/ten-pr/' | put "${d}" f
  on "${d}" child; merge "${d}" pr "${2:-}" >/dev/null
  on "${d}" main; git -C "${d}" merge -q --squash pr >/dev/null; git -C "${d}" commit -qm 'the parent (#1)'
  on "${d}" child; merge "${d}" main >/dev/null; echo "${d}"
}

# pair <repo> [<squash>] — `<pr's SHA>:<squash's SHA>`, a --merged naming pr's branch merged as <squash>
# (main by default, the parent's squash when main has nothing after it)
pair() { echo "$(git -C "$1" rev-parse pr):$(git -C "$1" rev-parse "${2:-main}")"; }

R="$(parent_merged parentmerged)"; M="$(git -C "${R}" rev-parse child^1)"
check "a merge of a merged parent's branch, its second parent --merged, no line lost: nothing, exit 0" \
  "exit 0" "$(scan "${R}" main child --merged "$(pair "${R}")")"
check "the same merge with no --merged: still unchecked, with today's reason" \
  "merge ${M:0:7} is unchecked: neither parent is on main, so it is not a merge of main (a stacked build's merge of its parent branch?)"$'\n'"exit 2" \
  "$(scan "${R}" main child)"
check "the same merge with --merged naming another commit of the parent's branch: still unchecked" \
  "merge ${M:0:7} is unchecked: neither parent is on main, so it is not a merge of main (a stacked build's merge of its parent branch?)"$'\n'"exit 2" \
  "$(scan "${R}" main child --merged "$(git -C "${R}" rev-parse pr^):$(git -C "${R}" rev-parse main)")"
check "the same merge with --merged naming a squash that is not on main: unchecked, naming the squash" \
  "merge ${M:0:7} is unchecked: $(git -C "${R}" rev-parse child^1^1 | cut -c1-7), the squash of its second parent's PR, is not on main"$'\n'"exit 2" \
  "$(scan "${R}" main child --merged "$(pair "${R}" child^1^1)")"
for bad in "" "$(git -C "${R}" rev-parse pr)" "$(git -C "${R}" rev-parse pr):"; do
  check "a --merged of '${bad:0:7}${bad:40}', not <sha>:<squash>: the usage line, exit 2" \
    "usage: swarm.sh _dropped-lines <repo-dir> <base> <head> [--own <path>] [--merged <sha>:<squash>]... [--pr <PR URL>] [<merge sha>...]"$'\n'"exit 2" \
    "$(scan "${R}" main child --merged ${bad:+"${bad}"})"
done
# The merge of pr drops six, which main and pr's branch both still hold, and child's clean merge of main
# keeps it out.
R="$(lines three-pr | sed 's/^ten$/ten-pr/' | grep -vx six | parent_merged parentdrop -)"; M="$(git -C "${R}" rev-parse child^1)"
check "a merge of a merged parent's branch that drops a line main and that branch still hold: it prints, exit 1" \
  "${M:0:7} f: six"$'\n'"exit 1" "$(scan "${R}" main child --merged "$(pair "${R}")")"

# Stacked PRs share commits, so gh can list two merged PRs that hold the merge's second parent. pr adds
# g, child (stacked on pr) replaces g2 with g2-kid and pr with g2-pr, and child's merge of pr keeps
# g2-kid, dropping g2-pr from pr's part of the conflict; pr then squash-merges (SQ). Main's first commit,
# which has no g, stands in for another PR's squash: named alone, the merge is unchecked, and named first
# with SQ after it, g2-pr prints, as a line counts when any of the squashes has it.
R="$(new_repo twosquash)"; INIT="$(git -C "${R}" rev-parse main)"
on "${R}" pr; printf '%s\n' g1 g2 g3 | put "${R}" g
git -C "${R}" checkout -q -b child pr; printf '%s\n' g1 g2-kid g3 | put "${R}" g
on "${R}" pr; printf '%s\n' g1 g2-pr g3 | put "${R}" g
on "${R}" child; git -C "${R}" merge -q --no-ff --no-commit pr >/dev/null 2>&1 || true
printf '%s\n' g1 g2-kid g3 > "${R}/g"; git -C "${R}" add -A; git -C "${R}" commit -q --no-edit; M="$(git -C "${R}" rev-parse HEAD)"
on "${R}" main; git -C "${R}" merge -q --squash pr >/dev/null; git -C "${R}" commit -qm 'the parent (#1)'
on "${R}" child
check "a merge of a parent's branch with --merged naming only a squash that lacks the file: unchecked, exit 2" \
  "merge ${M:0:7} is unchecked: g, in a conflict, is not on its base side under that name or a rename git finds"$'\n'"exit 2" \
  "$(scan "${R}" main child --merged "$(git -C "${R}" rev-parse pr):${INIT}")"
check "the same with a second --merged, the parent's own squash: the line it dropped prints, exit 1" \
  "${M:0:7} g: g2-pr"$'\n'"exit 1" \
  "$(scan "${R}" main child --merged "$(git -C "${R}" rev-parse pr):${INIT}" --merged "$(pair "${R}")")"

# child can hold a commit of main that pr's branch lacks, as a build does that started on another parent's
# branch or merged main itself (#879's and #909's merge): main appends main-added and child merges main
# before pr replaces ten with ten-pr. A line of that commit the merge of pr dropped is not in pr's file,
# so it is read from the commit of main child holds; this merge is git's own and drops none.
R="$(new_repo aheadown)"
on "${R}" pr; lines three-pr | put "${R}" f
git -C "${R}" checkout -q -b child pr; echo c1 | put "${R}" c
on "${R}" main; printf '%s\n' "${BASE0[@]}" main-added | put "${R}" f
on "${R}" child; merge "${R}" main >/dev/null
on "${R}" pr; lines three-pr | sed 's/^ten$/ten-pr/' | put "${R}" f
on "${R}" child; merge "${R}" pr >/dev/null
on "${R}" main; git -C "${R}" merge -q --squash pr >/dev/null; git -C "${R}" commit -qm 'the parent (#1)'
on "${R}" child; merge "${R}" main >/dev/null
check "a merge of a merged parent's branch, its first parent ahead on main, that is git's own merge: nothing, exit 0" \
  "exit 0" "$(scan "${R}" main child --merged "$(pair "${R}")")"
# The same resolved by hand. main adds a second } at the top, which child merges and pr's branch lacks;
# pr then removes the } it had, and child's merge of pr drops main's new copy as well. pr squash-merges,
# main adds a third } after five, and child's clean merge of main holds that newest copy alone, so main's
# second copy is missing. pr's file has no }, but the commit of main child holds has two, and the head
# holds one of the two main has now: it prints.
R="$(new_repo aheadhand)"
on "${R}" pr; lines three-pr | put "${R}" f
git -C "${R}" checkout -q -b child pr; echo c1 | put "${R}" c
on "${R}" main; printf '%s\n' '}' "${BASE0[@]}" | put "${R}" f
on "${R}" child; merge "${R}" main >/dev/null
on "${R}" pr; lines three-pr | grep -vx '}' | put "${R}" f
on "${R}" child; M="$(lines three-pr | grep -vx '}' | merge "${R}" pr -)"
on "${R}" main; git -C "${R}" merge -q --squash pr >/dev/null; git -C "${R}" commit -qm 'the parent (#1)'
printf '%s\n' '}' one two three-pr four five '}' "${BASE0[@]:5:6}" eleven | put "${R}" f
on "${R}" child; merge "${R}" main >/dev/null
check "a merge of a merged parent's branch, its first parent ahead on main, resolved by hand and dropping a line of main: it prints, exit 1" \
  "${M:0:7} f: }"$'\n'"exit 1" "$(scan "${R}" main child --merged "$(pair "${R}" main^)")"

# pr squash-merges before child merges main, as when a build merges main after its parent merged and
# then the parent's branch: main then appends main-added, which child merges, and child's merge of pr,
# resolved by hand, drops it. The squash lacks main-added; the commit of main child holds has it.
# ahead_squash <name> — that history up to child's merge of main, which leaves child checked out; prints
# the squash's SHA
ahead_squash() {
  local d; d="$(new_repo "$1")"
  on "${d}" pr; lines three-pr | put "${d}" f
  git -C "${d}" checkout -q -b child pr; echo c1 | put "${d}" c
  on "${d}" pr; lines three-pr | sed 's/^ten$/ten-pr/' | put "${d}" f
  on "${d}" main; git -C "${d}" merge -q --squash pr >/dev/null; git -C "${d}" commit -qm 'the parent (#1)'
  git -C "${d}" rev-parse HEAD
  { printf '%s\n' "${BASE0[@]}" | sed 's/^three$/three-pr/; s/^ten$/ten-pr/'; echo main-added; } | put "${d}" f
  on "${d}" child; merge "${d}" main >/dev/null
}
SQ="$(ahead_squash aheadsquash)"; R="${tmp}/aheadsquash"
M="$(lines three-pr | sed 's/^ten$/ten-pr/' | merge "${R}" pr -)"
check "a merge of a merged parent's branch, the squash older than the main child holds, dropping main's newer line: it prints, exit 1" \
  "${M:0:7} f: main-added"$'\n'"exit 1" "$(scan "${R}" main child --merged "$(pair "${R}" "${SQ}")")"
# The same with child's merge of pr deleting f, so the head has no f: only the copies the base holds
# beyond the merge base of the merge's parents print. ten-pr is the parent's own change, which its squash
# put on main. main-added is in no commit of pr's branch, only in the main commit child holds, and prints too.
SQ="$(ahead_squash aheadgone)"; R="${tmp}/aheadgone"
git -C "${R}" merge -q --no-ff --no-commit pr >/dev/null 2>&1 || true
git -C "${R}" rm -q f; git -C "${R}" commit -q --no-edit; M="$(git -C "${R}" rev-parse HEAD)"
check "a merge of a merged parent's branch that deletes f, the squash older than the main child holds: the base's changes print, main's newer line too, exit 1" \
  "${M:0:7} f: ten-pr"$'\n'"${M:0:7} f: main-added"$'\n'"exit 1" "$(scan "${R}" main child --merged "$(pair "${R}" "${SQ}")")"
# In child's part of a conflict, a copy of } that child's own commit added, which the resolution drops. The
# base has its own }, and a count cannot tell child's copy from a base copy child merged, so the merge is
# unchecked rather than clean or a drop. child's last commit keeps its f from being main's, which would
# leave nothing to drop.
R="$(new_repo aheadmine)"
on "${R}" pr; lines three-pr | put "${R}" f
git -C "${R}" checkout -q -b child pr; echo c1 | put "${R}" c
on "${R}" main; printf '%s\n' "${BASE0[@]}" main-added | put "${R}" f
on "${R}" child; merge "${R}" main >/dev/null
printf '%s\n' one two three-pr "${BASE0[@]:3:6}" '}' "${BASE0[@]:10}" main-added | put "${R}" f
on "${R}" pr; lines three-pr | sed 's/^ten$/ten-pr/' | put "${R}" f
on "${R}" child; M="$(printf '%s\n' one two three-pr "${BASE0[@]:3:6}" ten-pr "${BASE0[@]:10}" main-added | merge "${R}" pr -)"
on "${R}" main; git -C "${R}" merge -q --squash pr >/dev/null; git -C "${R}" commit -qm 'the parent (#1)'
on "${R}" child; merge "${R}" main >/dev/null
{ git -C "${R}" show HEAD:f; echo child-added; } | put "${R}" f
check "a merge of a merged parent's branch dropping, from child's part of a conflict, a } child added: unchecked, exit 2" \
  "merge ${M:0:7} is unchecked: f: }, dropped from its first parent's part of a conflict, has copies the build's own commits added, so a count cannot tell whose copy it dropped"$'\n'"exit 2" \
  "$(scan "${R}" main child --merged "$(pair "${R}")")"
check "the same merge's remerge diff drops that } from child's part of the conflict (the case's own premise)" \
  "-}" "$(git -C "${R}" show --remerge-diff --format= "${M}" | grep -x -- '-}' | head -1)"

# squashed_parent <name> — new_repo <name> with pr as a stacked build's parent: pr's merge of main keeps
# three-pr and three-main, dropping main-added on purpose; child, stacked on pr, adds c; then pr
# squash-merges into main, so main's f no longer has main-added, and pr's merge, still in child's
# history, is not on main. Leaves child checked out; prints the repo's path.
squashed_parent() {
  local d; d="$(new_repo "$1")"; conflict "${d}"
  lines three-pr three-main | merge "${d}" main - >/dev/null
  git -C "${d}" checkout -q -b child pr; echo c1 | put "${d}" c
  on "${d}" main; git -C "${d}" merge -q --squash pr >/dev/null; git -C "${d}" commit -qm 'the parent (#1)'
  on "${d}" child; echo "${d}"
}

# A line the base itself no longer has does not count: at main's tip, then also at child's merge base
# with main, then only there.
R="$(squashed_parent inherited)"
check "a stacked child's parent's merge dropped a line main's squash took off, child not merged with main since: nothing" \
  "exit 0" "$(scan "${R}" main child)"
merge "${R}" main >/dev/null
check "the same once child has merged main: nothing" "exit 0" "$(scan "${R}" main child)"
on "${R}" main; { cat "${R}/f"; echo main-added; } > "${tmp}/f.again"; put "${R}" f < "${tmp}/f.again"; on "${R}" child
check "the same once main has the line again, after child's merge of main: nothing" "exit 0" "$(scan "${R}" main child)"

# squashed_f [<line>...] — main's f after squashed_parent's squash, with seven replaced by these lines
squashed_f() { printf '%s\n' one two three-pr three-main "${BASE0[@]:3:3}" "$@" "${BASE0[@]:7}"; }

# child's own merge of main drops a line main still has: main replaces seven with seven-main and
# seven-added, child with seven-child, and the resolution keeps seven-child and seven-main.
R="$(squashed_parent owndrop)"
on "${R}" main; squashed_f seven-main seven-added | put "${R}" f; on "${R}" child; squashed_f seven-child | put "${R}" f
M="$(squashed_f seven-child seven-main | merge "${R}" main -)"
check "a stacked child's own merge drops a line main still has: it prints; its parent's merge prints nothing" \
  "${M:0:7} f: seven-added"$'\n'"exit 1" "$(scan "${R}" main child)"

# main deletes f after pr's merge dropped main-added from it: main's tip has no such file under any name git
# finds, so it no longer has the line, and nothing is lost.
R="$(new_repo deleted)"; conflict "${R}"
lines three-pr three-main | merge "${R}" main - >/dev/null
on "${R}" main; git -C "${R}" rm -q f; git -C "${R}" commit -qm 'delete f'; on "${R}" pr
check "a dropped line of a file main has since deleted: nothing, exit 0" \
  "exit 0" "$(scan "${R}" main pr)"

# A line the PR's head holds again is no drop: pr's merge of main drops main-added, and a later pr commit
# puts it back, so the head and main each hold one copy. Read merge by merge, it would still print.
R="$(new_repo restored)"; conflict "${R}"
lines three-pr three-main | merge "${R}" main - >/dev/null
lines three-pr three-main main-added | put "${R}" f
check "a line the merge dropped and a later PR commit put back, one copy in the head as in main: nothing, exit 0" \
  "exit 0" "$(scan "${R}" main pr)"

# The same drop, with a later pr commit that edits f elsewhere and leaves main-added out.
R="$(new_repo unrestored)"; conflict "${R}"
M="$(lines three-pr three-main | merge "${R}" main -)"
lines three-pr three-main | sed 's/^ten$/ten-pr/' | put "${R}" f
check "a line the merge dropped that a later PR commit did not put back: it prints, exit 1" \
  "${M:0:7} f: main-added"$'\n'"exit 1" "$(scan "${R}" main pr)"

# main's f holds main-added twice, the merge drops both, and a later pr commit puts one back.
R="$(new_repo restoredone)"; lines three-main main-added main-added | put "${R}" f; on "${R}" pr; lines three-pr | put "${R}" f
M="$(lines three-pr three-main | merge "${R}" main -)"
check "two copies of a line the merge dropped: both print" \
  "${M:0:7} f: main-added"$'\n'"${M:0:7} f: main-added"$'\n'"exit 1" "$(scan "${R}" main pr)"
lines three-pr three-main main-added | put "${R}" f
check "the same once a later PR commit puts one of the two back: it prints once" \
  "${M:0:7} f: main-added"$'\n'"exit 1" "$(scan "${R}" main pr)"

# main adds main-added again, after eleven, once pr's merge has dropped its first copy, and pr's second
# merge of main brings that copy in cleanly: the head holds one copy to main's two, and the dropped one is
# still missing. The head owes as many copies as main has at its merge base with it, so main's later copy
# does not stand in for the dropped one.
R="$(new_repo readded)"; conflict "${R}"
M="$(lines three-pr three-main | merge "${R}" main -)"
on "${R}" main; { lines three-main main-added; echo main-added; } | put "${R}" f; on "${R}" pr
merge "${R}" main >/dev/null
check "a dropped line main added again since, brought in by a clean merge: the head holds one of two, it prints" \
  "${M:0:7} f: main-added"$'\n'"exit 1" "$(scan "${R}" main pr)"
{ lines three-pr three-main main-added; echo main-added; } | put "${R}" f
check "the same once a PR commit puts the dropped copy back: nothing" "exit 0" "$(scan "${R}" main pr)"

# The head's copies are read under the head's own name for the file: a later pr commit moves f to g, where
# the merge's name for it finds nothing, and the next puts main-added back in g.
R="$(new_repo restoredrenamed)"; conflict "${R}"
M="$(lines three-pr three-main | merge "${R}" main -)"
git -C "${R}" mv f g; git -C "${R}" commit -qm 'move f to g'
check "a dropped line of a file a later PR commit renamed, not put back: it prints under the merge's name" \
  "${M:0:7} f: main-added"$'\n'"exit 1" "$(scan "${R}" main pr)"
lines three-pr three-main main-added | put "${R}" g
check "the same once a PR commit puts it back in the renamed file: nothing" "exit 0" "$(scan "${R}" main pr)"

# Two merges drop the same line, and the one that owes the most counts. main's f holds main-added twice:
# pr's first merge drops both, a pr commit puts one back, main changes three-main, and pr's second merge
# drops that one again. The head holds neither of main's two, so two lines print, not three. The two kept
# are the newest, the second merge's and one of the first's, and they print in merge order, the first
# merge's line first.
R="$(new_repo twice)"; lines three-main main-added main-added | put "${R}" f; on "${R}" pr; lines three-pr | put "${R}" f
M1="$(lines three-pr three-main | merge "${R}" main -)"
lines three-pr three-main main-added | put "${R}" f
on "${R}" main; lines three-main-2 main-added main-added | put "${R}" f; on "${R}" pr
M2="$(lines three-pr three-main-2 | merge "${R}" main -)"
check "two copies of a line, both dropped, one put back, then dropped by a second merge: it prints twice" \
  "${M1:0:7} f: main-added"$'\n'"${M2:0:7} f: main-added"$'\n'"exit 1" "$(scan "${R}" main pr)"
# The second merge alone owes the head one copy and the first owes two, so one copy back leaves one line.
lines three-pr three-main-2 main-added | put "${R}" f
check "the same once a PR commit puts one back: it prints once, under the newer merge" \
  "${M2:0:7} f: main-added"$'\n'"exit 1" "$(scan "${R}" main pr)"

# A stacked build whose parent put its dropped line back: pr adds a '}' after seven, its merge of main
# drops the '}' main added after two, and a pr commit puts that one back. child is stacked on pr, pr
# squash-merges into main and child merges main, so the head and main hold three '}' each. main's third
# is pr's own, which pr's merge already owed, so it is not owed a second time.
R="$(new_repo stackedrestored)"; lines '}' three | put "${R}" f; on "${R}" pr; at_seven '}' | put "${R}" f
at_seven '}' | merge "${R}" main - >/dev/null
printf '%s\n' one two '}' "${BASE0[@]:2:5}" '}' "${BASE0[@]:7}" | put "${R}" f
git -C "${R}" checkout -q -b child pr; echo c1 | put "${R}" c
on "${R}" main; git -C "${R}" merge -q --squash pr >/dev/null; git -C "${R}" commit -qm 'the parent (#1)'
on "${R}" child; merge "${R}" main >/dev/null
check "a stacked child whose parent put its dropped line back, after the parent's squash and child's merge of main: nothing" \
  "exit 0" "$(scan "${R}" main child)"

# extend <name> <main's line>... -- <resolution's line>... — main replaces three with three-main and its
# lines, pr with three-pr, and pr's merge of main resolves f to three-pr, three-main and the resolution's
# lines; prints the merge's SHA, the repo being ${tmp}/<name>
extend() {
  local d main=(); d="$(new_repo "$1")"; shift
  while [[ "$1" != -- ]]; do main+=("$1"); shift; done; shift
  lines three-main "${main[@]}" | put "${d}" f; on "${d}" pr; lines three-pr | put "${d}" f
  lines three-pr three-main "$@" | merge "${d}" main -
}

# A line the head extends is no drop (#937's table row, which the PR gave a section of its own), nor one it
# re-indents; one whose words the head changed, took out or reordered still is.
ROW='flow prints cost then features'
M="$(extend extended "${ROW}" -- 'flow prints cost then panes then features')"
check "a base line the resolution kept with words inserted: nothing, exit 0" "exit 0" "$(scan "${tmp}/extended" main pr)"
M="$(extend extendspaced "${ROW}" -- "    ${ROW}")"
check "a base line the resolution kept re-indented: nothing" "exit 0" "$(scan "${tmp}/extendspaced" main pr)"
M="$(extend extendcut "${ROW}" -- 'flow prints cost then panes')"
check "a base line the resolution kept with a word inserted and one taken out: it prints, exit 1" \
  "${M:0:7} f: ${ROW}"$'\n'"exit 1" "$(scan "${tmp}/extendcut" main pr)"
M="$(extend extendchanged "${ROW}" -- 'flow prints cost then panes then feature')"
check "a base line the resolution kept with a word inserted and one changed: it prints" \
  "${M:0:7} f: ${ROW}"$'\n'"exit 1" "$(scan "${tmp}/extendchanged" main pr)"
M="$(extend extendreordered "${ROW}" -- 'flow prints features then panes then cost')"
check "a base line the resolution kept with a word inserted and its words reordered: it prints" \
  "${M:0:7} f: ${ROW}"$'\n'"exit 1" "$(scan "${tmp}/extendreordered" main pr)"
M="$(extend extendtwo 'flow prints cost and features' 'flow prints cost and panes' -- 'flow prints cost and features and panes')"
check "two base lines extended into one head line: the second prints" \
  "${M:0:7} f: flow prints cost and panes"$'\n'"exit 1" "$(scan "${tmp}/extendtwo" main pr)"
# Short lines: a dropped `exit 1` beside an added `|| exit 1`, and a three-word line inside an added line of
# eleven words. Neither added line is the dropped one with words added.
M="$(extend extendexit 'exit 1' -- '|| exit 1')"
check "a dropped two-word line that an added three-word line holds: it prints" \
  "${M:0:7} f: exit 1"$'\n'"exit 1" "$(scan "${tmp}/extendexit" main pr)"
M="$(extend extendlong 'echo failed >&2' -- '[ -n "x" ] && echo failed >&2 || exit 1')"
check "a dropped three-word line that an added line of eleven words holds: it prints" \
  "${M:0:7} f: echo failed >&2"$'\n'"exit 1" "$(scan "${tmp}/extendlong" main pr)"
# The head line that extends the dropped one is a base line of its own, which the resolution kept.
M="$(extend extendbase "${ROW}" "${ROW} and panes" -- "${ROW} and panes")"
check "a dropped line that a base line the resolution kept extends: it prints" \
  "${M:0:7} f: ${ROW}"$'\n'"exit 1" "$(scan "${tmp}/extendbase" main pr)"
# The same, after main deletes f and pr merges that in keeping f: main's tip lacks f, so it no longer has
# the dropped line, and nothing prints.
extend extendgone "${ROW}" "${ROW} and panes" -- "${ROW} and panes" >/dev/null
R="${tmp}/extendgone"; on "${R}" main; git -C "${R}" rm -q f; git -C "${R}" commit -qm 'delete f'; on "${R}" pr
git -C "${R}" merge -q --no-commit main >/dev/null 2>&1 || true; git -C "${R}" add f; git -C "${R}" commit -q --no-edit
check "a dropped line of a file main has since deleted, which pr's later merge of main keeps: nothing, exit 0" \
  "exit 0" "$(scan "${R}" main pr)"
# OWN, three words, is in the merge base's f once: main adds a second copy after it and pr two after seven,
# and the resolution drops main's. The head holds three, one more than main and one short of the four
# owed, and its spare copy is the dropped line's own text, which never stands for it.
OWN='local rc i'
R="$(new_repo extendown)"; lines "${OWN}" three | put "${R}" f; git -C "${R}" branch -f pr main
lines "${OWN}" "${OWN}" three | put "${R}" f; on "${R}" pr
printf '%s\n' one two "${OWN}" three "${BASE0[@]:3:4}" "${OWN}" "${OWN}" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two "${OWN}" three "${BASE0[@]:3:4}" "${OWN}" "${OWN}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a dropped line the head holds more copies of than the base, short of what it owes: it prints" \
  "${M:0:7} f: ${OWN}"$'\n'"exit 1" "$(scan "${R}" main pr)"

# The bytes a dropped line and its file's name print as. git hands over bytes; the scan reads them as
# bytes and decodes only what it prints.
# dropin <name> <file> <line> — new_repo <name>, with BASE0 in <file> as well when it is not f: main
# replaces its three with three-main and <line>, pr with three-pr, and pr's merge of main keeps three-pr
# and three-main, dropping <line>; prints the merge's SHA, the repo being ${tmp}/<name>
dropin() {
  local d; d="$(new_repo "$1")"
  if [[ "$2" != f ]]; then printf '%s\n' "${BASE0[@]}" | put "${d}" "$2"; git -C "${d}" branch -f pr main; fi
  lines three-main "$3" | put "${d}" "$2"; on "${d}" pr; lines three-pr | put "${d}" "$2"
  git -C "${d}" merge -q --no-ff --no-commit main >/dev/null 2>&1 || true
  lines three-pr three-main > "${d}/$2"; git -C "${d}" add -A; git -C "${d}" commit -q --no-edit; git -C "${d}" rev-parse HEAD
}
FFFD=$'\xef\xbf\xbd' NBSP=$'\xc2\xa0' EACUTE=$'\xc3\xa9'   # U+FFFD, U+00A0 and é in UTF-8
M="$(dropin bytectl f $'a\x01b\x7fc')"
check "a dropped line holding bytes 01 and 7f: it prints with both taken off" \
  "${M:0:7} f: abc"$'\n'"exit 1" "$(scan "${tmp}/bytectl" main pr)"
# 299 ASCII characters, two é (two bytes each) and nine more: the cut keeps 300 characters, one é whole.
A299="$(printf 'a%.0s' $(seq 299))"
M="$(dropin bytelong f "${A299}${EACUTE}${EACUTE}bbbbbbbbb")"
check "a dropped line of 310 characters: it prints cut to 300 characters, not bytes, one é kept whole" \
  "${M:0:7} f: ${A299}${EACUTE}"$'\n'"exit 1" "$(scan "${tmp}/bytelong" main pr)"
# Invalid UTF-8 prints one U+FFFD per maximal invalid subpart, as Python's utf-8 'replace' gives.
M="$(dropin bytee282 f $'\xe2\x82A')"
check "a dropped line of bytes e2 82 then A: it prints one U+FFFD then A" \
  "${M:0:7} f: ${FFFD}A"$'\n'"exit 1" "$(scan "${tmp}/bytee282" main pr)"
M="$(dropin byteff f $'\xff\xfeA')"
check "a dropped line of bytes ff fe then A: it prints two U+FFFD then A" \
  "${M:0:7} f: ${FFFD}${FFFD}A"$'\n'"exit 1" "$(scan "${tmp}/byteff" main pr)"
M="$(dropin byteed f $'\xed\xa0\x80A')"
check "a dropped line of bytes ed a0 80 (a surrogate) then A: it prints three U+FFFD then A" \
  "${M:0:7} f: ${FFFD}${FFFD}${FFFD}A"$'\n'"exit 1" "$(scan "${tmp}/byteed" main pr)"
# A name git quotes in the diff's header (`"a/q\"t\tx"`) prints unquoted, its tab taken off as a control
# character; a name with a space, after which git's header puts a tab, prints with no tab; and with
# core.quotePath=false a name with é is in the header as is, and prints so.
M="$(dropin bytequoted $'q"t\tx' main-added)"
check "a dropped line of a file whose name git quotes (a double quote and a tab): the name prints unquoted" \
  "${M:0:7} q\"tx: main-added"$'\n'"exit 1" "$(scan "${tmp}/bytequoted" main pr)"
M="$(dropin bytespace 'a b.md' main-added)"
check "a dropped line of a file whose name holds a space: the name prints with no trailing tab" \
  "${M:0:7} a b.md: main-added"$'\n'"exit 1" "$(scan "${tmp}/bytespace" main pr)"
M="$(dropin byteeacute "${EACUTE}.md" main-added)"
check "a dropped line of a file whose name holds é: the name prints as is" \
  "${M:0:7} ${EACUTE}.md: main-added"$'\n'"exit 1" "$(scan "${tmp}/byteeacute" main pr)"
# Only ASCII whitespace is blank, and only ASCII whitespace splits words, as on bytes.
M="$(dropin bytenbsp f "${NBSP}")"
check "a dropped line of only U+00A0: it is not blank, and prints" \
  "${M:0:7} f: ${NBSP}"$'\n'"exit 1" "$(scan "${tmp}/bytenbsp" main pr)"
M="$(extend bytenbspjoin "${ROW}" -- "${ROW// /${NBSP}}")"
check "a dropped line whose words a head line joins with U+00A0: that line does not extend it, and it prints" \
  "${M:0:7} f: ${ROW}"$'\n'"exit 1" "$(scan "${tmp}/bytenbspjoin" main pr)"
# A dropped last line with no newline at the end of the file: main appends last-main with none. Each side's
# file counts its last line though no newline ends it. The diff's `\ No newline` line after it can be
# followed only by + lines, which the scan never prints, so how the scan counts that line changes nothing.
R="$(new_repo bytenoeol)"; { lines three-main; printf last-main; } | put "${R}" f
on "${R}" pr; lines three-pr | put "${R}" f
M="$(lines three-pr three-main | merge "${R}" main -)"
check "a dropped last line with no newline at the end of the file: it prints" \
  "${M:0:7} f: last-main"$'\n'"exit 1" "$(scan "${R}" main pr)"
check "the same merge's remerge diff ends f on that line with no newline (the case's own premise)" \
  "-last-main"$'\n'"\\ No newline at end of file" \
  "$(git -C "${R}" show --remerge-diff --format= "${M}" | grep -A1 -x -- '-last-main')"
# Two spare head lines extend the first dropped line, and only the first of them, in the head file's order,
# extends the second: the first dropped line takes it, so the second prints. The other spare line sorts
# before it, so taking the lines in sorted order would clear both.
M="$(extend byteorder 'flow prints cost' 'flow prints panes' -- 'then flow prints cost panes' 'flow prints cost and time')"
check "two spare head lines extend a dropped line: it takes the first in the head file's order, and the next dropped line prints" \
  "${M:0:7} f: flow prints panes"$'\n'"exit 1" "$(scan "${tmp}/byteorder" main pr)"
# A line the PR's own commit edited is no drop (#1169, #1042); one a merge alone dropped still is.
# Both sides add WORDED after two (pr by its own commit, main by a squash of the same change), then a pr
# commit rewords it, and the merge keeps the reword (#1169's comments): the merge base lacks the line, so
# main's copy is owed.
WORDED='the helper reads the file' REWORDED='the binary reads the file'
R="$(new_repo ownreword)"; on "${R}" pr; lines "${WORDED}" three | put "${R}" f
on "${R}" main; lines "${WORDED}" three > "${R}/f"; git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; lines "${REWORDED}" three | put "${R}" f
lines "${REWORDED}" three | merge "${R}" main - >/dev/null
check "a line both sides added that the PR's own commit reworded, the reword kept: nothing" "exit 0" "$(scan "${R}" main pr)"
# Both sides add WORDED twice, a pr commit rewords the first copy, and the merge alone rewords the second:
# the PR made its edit once, so it stands for one of the two dropped copies, and the other prints.
R="$(new_repo owncopies)"; on "${R}" pr
printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" | put "${R}" f
on "${R}" main; printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" > "${R}/f"
git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; printf '%s\n' one two "${REWORDED}" three four five "${WORDED}" "${BASE0[@]:5}" | put "${R}" f
M="$(printf '%s\n' one two "${REWORDED}" three four five "${REWORDED}" "${BASE0[@]:5}" | merge "${R}" main -)"
check "two copies both sides added, one reworded by the PR's own commit and one by the merge alone: one prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# Both sides add WORDED twice; a pr commit rewords both, the next puts the first back, and the merge keeps that
# WORDED and pr's second reword. The put-back undid one reword only, so the other stands for main's second
# WORDED: nothing.
R="$(new_repo ownrestoreone)"; on "${R}" pr
printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" | put "${R}" f
on "${R}" main; printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" > "${R}/f"
git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; printf '%s\n' one two "${REWORDED}" three four five "${REWORDED}" "${BASE0[@]:5}" | put "${R}" f
printf '%s\n' one two "${WORDED}" three four five "${REWORDED}" "${BASE0[@]:5}" | put "${R}" f
printf '%s\n' one two "${WORDED}" three four five "${REWORDED}" "${BASE0[@]:5}" | merge "${R}" main - >/dev/null
check "two copies the PR's own commit reworded, one put back, the merge keeping it and the other reword: nothing" \
  "exit 0" "$(scan "${R}" main pr)"
# The same with pr's commit making two lines of the first copy, and the merge alone deleting the second: one
# copy edited stands for one dropped copy, however many lines the edit made, so the other prints.
R="$(new_repo ownsplit)"; on "${R}" pr
printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" | put "${R}" f
on "${R}" main; printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" > "${R}/f"
git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; printf '%s\n' one two "${REWORDED}" 'the binary reads the files' three four five "${WORDED}" "${BASE0[@]:5}" | put "${R}" f
M="$(printf '%s\n' one two "${REWORDED}" 'the binary reads the files' three four five "${BASE0[@]:5}" | merge "${R}" main -)"
check "a copy the PR's own commit made two lines of, and one the merge alone deleted: one prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# The same with one of the two lines the first copy with a word added: that copy clears by extension, which
# uses up pr's edit of it, so the reword the same hunk made stands for no other copy, and one prints.
R="$(new_repo ownsplitext)"; on "${R}" pr
printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" | put "${R}" f
on "${R}" main; printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" > "${R}/f"
git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; printf '%s\n' one two "${WORDED} extra" "${REWORDED}" three four five "${WORDED}" "${BASE0[@]:5}" | put "${R}" f
M="$(printf '%s\n' one two "${WORDED} extra" "${REWORDED}" three four five "${BASE0[@]:5}" | merge "${R}" main -)"
check "a copy the PR's own commit made an extension and a reword of, and one the merge alone deleted: one prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# The same with the merge extending the extension further: that copy still uses up pr's edit of it, and one
# prints.
R="$(new_repo ownsplitext2)"; on "${R}" pr
printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" | put "${R}" f
on "${R}" main; printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" > "${R}/f"
git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; printf '%s\n' one two "${WORDED} extra" "${REWORDED}" three four five "${WORDED}" "${BASE0[@]:5}" | put "${R}" f
M="$(printf '%s\n' one two "${WORDED} extra tail" "${REWORDED}" three four five "${BASE0[@]:5}" | merge "${R}" main -)"
check "a copy the PR's own commit made an extension and a reword of, the merge extending it further, and one the merge alone deleted: one prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# The ownsplit case with pr's commits splitting the first copy, putting it back and splitting it again: one
# copy edited in the end, so one prints.
R="$(new_repo ownresplit)"; on "${R}" pr
printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" | put "${R}" f
on "${R}" main; printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" > "${R}/f"
git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr
for x in split back split; do
  if [[ "${x}" == split ]]; then printf '%s\n' one two "${REWORDED}" 'the binary reads the files' three four five "${WORDED}" "${BASE0[@]:5}"
  else printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}"; fi | put "${R}" f
done
M="$(printf '%s\n' one two "${REWORDED}" 'the binary reads the files' three four five "${BASE0[@]:5}" | merge "${R}" main -)"
check "a copy the PR's own commits split, put back and split again, and one the merge alone deleted: one prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# Both sides add WORDED twice; pr splits the first into two lines, deletes both, then splits the second, and the
# merge drops main's two WORDED, keeping the second split. One edited copy still stands, so one prints.
R="$(new_repo ownsplitdead)"; on "${R}" pr
printf '%s\n' one two "${WORDED}" three four "${WORDED}" "${BASE0[@]:4}" | put "${R}" f
on "${R}" main; printf '%s\n' one two "${WORDED}" three four "${WORDED}" "${BASE0[@]:4}" > "${R}/f"
git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; printf '%s\n' one two "${REWORDED}" 'the binary reads the files' three four "${WORDED}" "${BASE0[@]:4}" | put "${R}" f
printf '%s\n' one two three four "${WORDED}" "${BASE0[@]:4}" | put "${R}" f
printf '%s\n' one two three four 'the binary reads one file' 'the binary reads two files' "${BASE0[@]:4}" | put "${R}" f
M="$(printf '%s\n' one two three four 'the binary reads one file' 'the binary reads two files' "${BASE0[@]:4}" | merge "${R}" main -)"
check "a copy the PR's own commits split and then deleted, the other copy split, the merge dropping both of main's: one prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# main adds WORDED twice and pr adds REWORDED after seven; pr's merge of main keeps one WORDED and drops the
# other, and a later pr commit rewords the kept one. That reword came after the merge, so it stands for none
# of the merge's dropped lines, and one prints.
R="$(new_repo ownlater)"; printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" | put "${R}" f
on "${R}" pr; at_seven "${REWORDED}" | put "${R}" f
M="$(printf '%s\n' one two "${WORDED}" "${BASE0[@]:2:5}" "${REWORDED}" "${BASE0[@]:7}" | merge "${R}" main -)"
printf '%s\n' one two "${REWORDED}" "${BASE0[@]:2:5}" "${REWORDED}" "${BASE0[@]:7}" | put "${R}" f
check "a copy the merge alone dropped, a PR commit after the merge rewording the copy it kept: it prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# Both sides add WORDED twice; a pr commit rewords the first and adds REWORDED after seven, and the merge
# deletes the second WORDED. After the merge, pr adds WORDED after eight and rewords it: the same edit, made
# after the merge, so it stands for none of the merge's dropped lines, and one prints.
R="$(new_repo ownafter)"; on "${R}" pr
printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" | put "${R}" f
on "${R}" main; printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" > "${R}/f"
git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; printf '%s\n' one two "${REWORDED}" three four five "${WORDED}" six seven "${REWORDED}" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two "${REWORDED}" three four five six seven "${REWORDED}" "${BASE0[@]:7}" | merge "${R}" main -)"
for x in "${WORDED}" "${REWORDED}"; do
  printf '%s\n' one two "${REWORDED}" three four five six seven "${REWORDED}" eight "${x}" "${BASE0[@]:8}" | put "${R}" f
done
check "two copies dropped, one by the PR's reword before the merge and one by the merge, the same reword made after: one prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# The owncopies case with pr's reword of the first copy undone and made again: two reword edits, one copy
# reworded on pr's side, so they stand for one dropped copy, and the one the merge alone reworded prints.
R="$(new_repo ownredo)"; on "${R}" pr
printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" | put "${R}" f
on "${R}" main; printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" > "${R}/f"
git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr
for x in "${REWORDED}" "${WORDED}" "${REWORDED}"; do printf '%s\n' one two "${x}" three four five "${WORDED}" "${BASE0[@]:5}" | put "${R}" f; done
M="$(printf '%s\n' one two "${REWORDED}" three four five "${REWORDED}" "${BASE0[@]:5}" | merge "${R}" main -)"
check "a copy the PR's own commits reworded, put back and reworded again, and one the merge alone reworded: one prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# WORDED twice in the merge base: a pr commit rewords one copy, and the merge alone deletes the other. The
# count already lets the PR's reword remove one copy, so that edit stands for no other, and it prints.
R="$(new_repo ownowed)"; printf '%s\n' one two "${WORDED}" "${BASE0[@]:2:5}" "${WORDED}" "${BASE0[@]:7}" | put "${R}" f
git -C "${R}" branch -f pr main; echo g1 | put "${R}" g
on "${R}" pr; printf '%s\n' one two "${REWORDED}" "${BASE0[@]:2:5}" "${WORDED}" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two "${REWORDED}" "${BASE0[@]:2:5}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a copy the merge base had, the PR's own commit rewording another: it prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# The same line once, its reword undone by a later pr commit, and the merge alone making the reword again:
# an edit the PR's own commits undid stands for nothing, so it prints.
R="$(new_repo ownundone)"; on "${R}" pr; lines "${WORDED}" three | put "${R}" f
on "${R}" main; lines "${WORDED}" three > "${R}/f"; git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; lines "${REWORDED}" three | put "${R}" f; lines "${WORDED}" three | put "${R}" f
M="$(lines "${REWORDED}" three | merge "${R}" main -)"
check "a line the PR's own commit reworded and a later one put back, the merge alone rewording it again: it prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# The same undone in two steps, the reword reworded again and then put back: the merge's pr side no longer
# holds the PR's reword, so it stands for nothing, and it prints.
R="$(new_repo ownchain)"; on "${R}" pr; lines "${WORDED}" three | put "${R}" f
on "${R}" main; lines "${WORDED}" three > "${R}/f"; git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; lines "${REWORDED}" three | put "${R}" f; lines 'the binary reads one file' three | put "${R}" f
lines "${WORDED}" three | put "${R}" f
M="$(lines "${REWORDED}" three | merge "${R}" main -)"
check "a line the PR's own commits reworded twice and put back, the merge alone rewording it again: it prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# Both sides add WORDED; pr adds REWORDED after seven, rewords WORDED and puts it back, and the merge alone
# deletes WORDED. pr's side holds a REWORDED, but the reword was undone, so it stands for nothing: it prints.
R="$(new_repo ownelse)"; on "${R}" pr; lines "${WORDED}" three | put "${R}" f
on "${R}" main; lines "${WORDED}" three > "${R}/f"; git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; printf '%s\n' one two "${WORDED}" "${BASE0[@]:3:4}" "${REWORDED}" "${BASE0[@]:7}" | put "${R}" f
printf '%s\n' one two "${REWORDED}" "${BASE0[@]:3:4}" "${REWORDED}" "${BASE0[@]:7}" | put "${R}" f
printf '%s\n' one two "${WORDED}" "${BASE0[@]:3:4}" "${REWORDED}" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two "${BASE0[@]:3:4}" "${REWORDED}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a reword the PR's own commits undid, its new line also added elsewhere, the merge alone deleting the line: it prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# The same undone in two hunks of one pr commit: REWORDED deleted after two and WORDED added after five. The
# added WORDED gives back the copy the reword cut, so the reword stands for nothing, and it prints.
R="$(new_repo ownputback)"; on "${R}" pr; lines "${WORDED}" three | put "${R}" f
on "${R}" main; lines "${WORDED}" three > "${R}/f"; git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; printf '%s\n' one two "${REWORDED}" "${BASE0[@]:2:5}" "${REWORDED}" "${BASE0[@]:7}" | put "${R}" f
printf '%s\n' one two three four five "${WORDED}" six seven "${REWORDED}" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two "${BASE0[@]:2:5}" "${REWORDED}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a reword the PR's own commit undid in two hunks, its new line also elsewhere, the merge alone deleting the line: it prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# Both sides add WORDED; pr rewords it, rewords the reword again and adds REWORDED after seven, and the merge
# drops WORDED and pr's newer line, keeping only the REWORDED after seven. The first reword's line was edited
# away, so that reword stands for nothing, but its commit removed WORDED from a side holding main's copy: the
# PR's own removal, so nothing prints.
R="$(new_repo ownretired)"; on "${R}" pr; lines "${WORDED}" three | put "${R}" f
on "${R}" main; lines "${WORDED}" three > "${R}/f"; git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; lines "${REWORDED}" three | put "${R}" f
printf '%s\n' one two 'the binary reads one file' three "${BASE0[@]:3:4}" "${REWORDED}" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two three "${BASE0[@]:3:4}" "${REWORDED}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a reword the PR's own commit edited again, the merge dropping the line and keeping another copy of the reword: nothing" \
  "exit 0" "$(scan "${R}" main pr)"
# Both sides add WORDED; pr rewords it, deletes f, and makes f again with REWORDED after seven, and the merge
# drops WORDED. The deletion took the reword's line, so the reword stands for nothing, and the deletion of f
# ends the reword's removal of WORDED with the file it was made in, so it prints.
R="$(new_repo owngone)"; on "${R}" pr; lines "${WORDED}" three | put "${R}" f
on "${R}" main; lines "${WORDED}" three > "${R}/f"; git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; lines "${REWORDED}" three | put "${R}" f; git -C "${R}" rm -q f; git -C "${R}" commit -qm 'delete f'
printf '%s\n' "${BASE0[@]:0:7}" "${REWORDED}" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' "${BASE0[@]:0:7}" "${REWORDED}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a reword in a file the PR's own commits deleted and made again with the reword's line elsewhere, the merge dropping the line: it prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# Both sides add WORDED; one pr commit rewords it after two and adds WORDED again after seven, and the merge
# drops WORDED. The commit put back the line it reworded, so the reword stands for nothing, and it prints.
R="$(new_repo ownmoved)"; on "${R}" pr; lines "${WORDED}" three | put "${R}" f
on "${R}" main; lines "${WORDED}" three > "${R}/f"; git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; printf '%s\n' one two "${REWORDED}" three "${BASE0[@]:3:4}" "${WORDED}" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two "${REWORDED}" three "${BASE0[@]:3:4}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a line the PR's own commit reworded and added back lower in the same commit, the merge dropping it: it prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# Both sides add WORDED; pr rewords it, a later pr commit moves REWORDED below seven, and the merge keeps the
# moved reword. A move takes the line out and puts it back in one commit, so the reword stands: nothing.
R="$(new_repo ownmovedlater)"; on "${R}" pr; lines "${WORDED}" three | put "${R}" f
on "${R}" main; lines "${WORDED}" three > "${R}/f"; git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; lines "${REWORDED}" three | put "${R}" f
printf '%s\n' one two three "${BASE0[@]:3:4}" "${REWORDED}" "${BASE0[@]:7}" | put "${R}" f
printf '%s\n' one two three "${BASE0[@]:3:4}" "${REWORDED}" "${BASE0[@]:7}" | merge "${R}" main - >/dev/null
check "a line the PR's own commit reworded and a later one moved, the merge keeping the moved reword: nothing" \
  "exit 0" "$(scan "${R}" main pr)"
# The same with main adding a second WORDED after eight, which no pr commit touched, and the merge dropping
# both of main's. The moved reword stands for one; the other prints.
R="$(new_repo ownmovedheld)"; on "${R}" pr; lines "${WORDED}" three | put "${R}" f
on "${R}" main; printf '%s\n' one two "${WORDED}" "${BASE0[@]:2:6}" "${WORDED}" "${BASE0[@]:8}" > "${R}/f"
git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; lines "${REWORDED}" three | put "${R}" f
printf '%s\n' one two three "${BASE0[@]:3:4}" "${REWORDED}" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two three "${BASE0[@]:3:4}" "${REWORDED}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a moved reword of the PR's own, the merge also dropping a copy main added that no PR commit touched: it prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# Both sides add WORDED; pr rewords it, adds WORDED back after seven, then rewords that copy into another line,
# and the merge drops main's WORDED and pr's newer line, keeping the first reword. Adding WORDED back undid the
# first reword, so it stands for nothing, but the second reword removed WORDED from a side holding main's copy:
# the PR's own removal, so nothing prints.
R="$(new_repo ownreedit)"; on "${R}" pr; lines "${WORDED}" three | put "${R}" f
on "${R}" main; lines "${WORDED}" three > "${R}/f"; git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; lines "${REWORDED}" three | put "${R}" f
printf '%s\n' one two "${REWORDED}" three "${BASE0[@]:3:4}" "${WORDED}" "${BASE0[@]:7}" | put "${R}" f
printf '%s\n' one two "${REWORDED}" three "${BASE0[@]:3:4}" 'the binary reads one file' "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two "${REWORDED}" three "${BASE0[@]:3:4}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a reword the PR undid by adding the line back, that copy then reworded again, the merge keeping only the first reword: nothing" \
  "exit 0" "$(scan "${R}" main pr)"
# pr adds WORDED and rewords it, its first merge of main puts WORDED back, a pr commit adds REWORDED after seven,
# main then adds WORDED, and pr's second merge drops it. pr's side holds as many WORDED as main's, so the
# reword stands for none of them, and it prints.
R="$(new_repo ownrestored)"; on "${R}" pr; lines "${WORDED}" three | put "${R}" f; lines "${REWORDED}" three | put "${R}" f
on "${R}" main; echo g1 | put "${R}" g; on "${R}" pr
lines "${WORDED}" three | merge "${R}" main - >/dev/null
printf '%s\n' one two "${WORDED}" three "${BASE0[@]:3:4}" "${REWORDED}" "${BASE0[@]:7}" | put "${R}" f
on "${R}" main; lines "${WORDED}" three | put "${R}" f; on "${R}" pr
M="$(printf '%s\n' one two three "${BASE0[@]:3:4}" "${REWORDED}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a reword an earlier merge put back, its new line added again, a later merge dropping the line main then added: it prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# The same with a pr commit then deleting the WORDED the first merge put back: the first merge undid the reword,
# so it stands for nothing, but that pr commit removed WORDED from a side holding as many as main's: the PR's own
# removal, so nothing prints.
R="$(new_repo ownrestored2)"; on "${R}" pr; lines "${WORDED}" three | put "${R}" f; lines "${REWORDED}" three | put "${R}" f
on "${R}" main; echo g1 | put "${R}" g; on "${R}" pr
lines "${WORDED}" three | merge "${R}" main - >/dev/null
printf '%s\n' one two "${WORDED}" three "${BASE0[@]:3:4}" "${REWORDED}" "${BASE0[@]:7}" | put "${R}" f
printf '%s\n' one two three "${BASE0[@]:3:4}" "${REWORDED}" "${BASE0[@]:7}" | put "${R}" f
on "${R}" main; lines "${WORDED}" three | put "${R}" f; on "${R}" pr
M="$(printf '%s\n' one two three "${BASE0[@]:3:4}" "${REWORDED}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a reword an earlier merge put back, then deleted by a PR commit, a later merge dropping the line main then added: nothing" \
  "exit 0" "$(scan "${R}" main pr)"
# pr adds WORDED twice and a later pr commit rewords the first; main adds WORDED once, and the merge drops
# both sides' WORDED. pr's side holds as many WORDED as main's, so the reword stands for none, and it prints.
R="$(new_repo ownkepttwice)"; on "${R}" pr
printf '%s\n' one two "${WORDED}" "${BASE0[@]:2:5}" "${WORDED}" "${BASE0[@]:7}" | put "${R}" f
printf '%s\n' one two "${REWORDED}" "${BASE0[@]:2:5}" "${WORDED}" "${BASE0[@]:7}" | put "${R}" f
on "${R}" main; lines "${WORDED}" three > "${R}/f"; git -C "${R}" commit -qam 'the story (#1)'; on "${R}" pr
M="$(printf '%s\n' one two "${REWORDED}" "${BASE0[@]:2:5}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a line the PR added twice, its own commit rewording one copy, main adding one, the merge dropping both sides': it prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# pr adds WORDED three times and a later pr commit rewords two; main adds WORDED twice, and the merge drops
# every WORDED. pr's side holds one fewer than main's, so the two rewords stand for one of main's, and one prints.
R="$(new_repo ownkeptcount)"; on "${R}" pr
printf '%s\n' one two "${WORDED}" three four five "${WORDED}" six seven eight "${WORDED}" "${BASE0[@]:8}" | put "${R}" f
printf '%s\n' one two "${REWORDED}" three four five "${REWORDED}" six seven eight "${WORDED}" "${BASE0[@]:8}" | put "${R}" f
on "${R}" main; printf '%s\n' one two "${WORDED}" three four five "${WORDED}" "${BASE0[@]:5}" > "${R}/f"
git -C "${R}" commit -qam 'the story (#1)'; on "${R}" pr
M="$(printf '%s\n' one two "${REWORDED}" three four five "${REWORDED}" six seven eight "${BASE0[@]:8}" | merge "${R}" main -)"
check "a line the PR added three times, its own commit rewording two, main adding two, the merge dropping every one: one prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# Both sides add WORDED and WRITES; pr rewords WORDED into REWORDED, then WRITES into REWORDED, then puts WRITES
# back. The last commit undid the second edit, not the first, so the first stands for the WORDED the merge
# drops while keeping pr's REWORDED: nothing.
WRITES='the helper writes the file'
R="$(new_repo ownshared)"; on "${R}" pr; lines "${WORDED}" three "${WRITES}" | put "${R}" f
on "${R}" main; lines "${WORDED}" three "${WRITES}" > "${R}/f"; git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; lines "${REWORDED}" three "${WRITES}" | put "${R}" f; lines "${REWORDED}" three "${REWORDED}" | put "${R}" f
lines "${REWORDED}" three "${WRITES}" | put "${R}" f
lines "${REWORDED}" three "${WRITES}" | merge "${R}" main - >/dev/null
check "two lines the PR's own commits reworded into one line, one put back, the merge keeping the other's reword: nothing" \
  "exit 0" "$(scan "${R}" main pr)"
# Both sides add WORDED twice and WRITES once; a pr commit rewords all three into REWORDED, the next puts the first
# WORDED back and deletes the REWORDED that was WRITES, and the merge drops WRITES and main's second WORDED.
# One removed REWORDED came from WORDED, the one put back; which of the two edits made the other is not known,
# so neither stands. But pr's commits removed one WORDED and WRITES from a side holding main's copies: the PR's own
# removals, so nothing prints.
R="$(new_repo ownambig)"; on "${R}" pr
printf '%s\n' one two "${WORDED}" three four "${WORDED}" five six "${WRITES}" "${BASE0[@]:6}" | put "${R}" f
on "${R}" main; printf '%s\n' one two "${WORDED}" three four "${WORDED}" five six "${WRITES}" "${BASE0[@]:6}" > "${R}/f"
git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; printf '%s\n' one two "${REWORDED}" three four "${REWORDED}" five six "${REWORDED}" "${BASE0[@]:6}" | put "${R}" f
printf '%s\n' one two "${WORDED}" three four "${REWORDED}" five six "${BASE0[@]:6}" | put "${R}" f
M="$(printf '%s\n' one two "${WORDED}" three four "${REWORDED}" five six "${BASE0[@]:6}" | merge "${R}" main -)"
check "rewords of two lines into one, one put back and one of their new lines deleted, the merge dropping both: nothing" \
  "exit 0" "$(scan "${R}" main pr)"
# The same with pr's commit deleting the line and, in the same hunk, editing the next one: the edit pairs
# with the line it is most like, three, so no edit of the PR's own stands for the deleted line. But that
# commit removed WORDED from a side holding main's copy: the PR's own removal, so nothing prints.
R="$(new_repo owndelete)"; on "${R}" pr; lines "${WORDED}" three | put "${R}" f
on "${R}" main; lines "${WORDED}" three > "${R}/f"; git -C "${R}" commit -qam 'the story (#1)'
on "${R}" pr; lines 'three now changed' | put "${R}" f
M="$(lines 'three now changed' | merge "${R}" main -)"
check "a line both sides added that the PR's own commit deleted beside a line it edited, dropped: nothing" \
  "exit 0" "$(scan "${R}" main pr)"
# Each side adds a test to one list line (#1042): main's word carries the `;`, so the head's line, both
# added, does not hold main's words, and only pr's own edit made in main's line accounts for it.
LIST='for t in a_test b_test; do echo floor; done'
LIST_MAIN='for t in a_test b_test main_test; do echo floor; done'
LIST_PR='for t in a_test b_test pr_test; do echo floor; done'
LIST_BOTH='for t in a_test b_test main_test pr_test; do echo floor; done'
# own_list <name> <resolution's line> — f holds LIST after two on main and pr; main edits it to LIST_MAIN,
# a pr commit to LIST_PR, and pr's merge of main resolves it to the line given; prints the merge's SHA
own_list() {
  local d; d="$(new_repo "$1")"; lines "${LIST}" three | put "${d}" f; git -C "${d}" branch -f pr main
  lines "${LIST_MAIN}" three | put "${d}" f; on "${d}" pr; lines "${LIST_PR}" three | put "${d}" f
  lines "$2" three | merge "${d}" main -
}
M="$(own_list ownlist "${LIST_BOTH}")"
check "a base line the PR's own commit also edited, kept with both edits: nothing" "exit 0" "$(scan "${tmp}/ownlist" main pr)"
M="$(own_list ownlistlost "${LIST_PR}")"
check "the same resolved to the PR's line alone, main's edit lost: it prints" \
  "${M:0:7} f: ${LIST_MAIN}"$'\n'"exit 1" "$(scan "${tmp}/ownlistlost" main pr)"
# main keeps LIST and adds LIST_MAIN after it, and the merge alone makes pr's edit in main's new line: LIST_MAIN
# starts and ends as LIST does, but main never changed LIST into it, so it prints.
R="$(new_repo ownbeside)"; lines "${LIST}" three | put "${R}" f; git -C "${R}" branch -f pr main
lines "${LIST}" "${LIST_MAIN}" three | put "${R}" f; on "${R}" pr; lines "${LIST_PR}" three | put "${R}" f
M="$(lines "${LIST_PR}" "${LIST_BOTH}" three | merge "${R}" main -)"
check "a line main added beside the line the PR's own commit edited, the merge alone making that edit in it: it prints" \
  "${M:0:7} f: ${LIST_MAIN}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# main replaces LIST with another line and adds LIST_MAIN after seven, a hunk of its own: main did not change
# LIST into LIST_MAIN, so the merge alone making pr's edit in it still prints.
R="$(new_repo ownelsewhere)"; lines "${LIST}" three | put "${R}" f; git -C "${R}" branch -f pr main
printf '%s\n' one two 'the list moved below' "${BASE0[@]:2:5}" "${LIST_MAIN}" "${BASE0[@]:7}" | put "${R}" f
on "${R}" pr; lines "${LIST_PR}" three | put "${R}" f
M="$(printf '%s\n' one two "${LIST_PR}" 'the list moved below' "${BASE0[@]:2:5}" "${LIST_BOTH}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a line main added in a hunk of its own after removing the line the PR's own commit edited: it prints" \
  "${M:0:7} f: ${LIST_MAIN}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# f holds LIST twice; main edits the first copy into LIST_MAIN, a pr commit the second into LIST_PR, and the
# merge alone makes pr's edit in main's line. The two sides changed different copies, so it prints.
R="$(new_repo owntwo)"; printf '%s\n' one two "${LIST}" "${BASE0[@]:2:5}" "${LIST}" "${BASE0[@]:7}" | put "${R}" f
git -C "${R}" branch -f pr main
printf '%s\n' one two "${LIST_MAIN}" "${BASE0[@]:2:5}" "${LIST}" "${BASE0[@]:7}" | put "${R}" f
on "${R}" pr; printf '%s\n' one two "${LIST}" "${BASE0[@]:2:5}" "${LIST_PR}" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two "${LIST_BOTH}" "${BASE0[@]:2:5}" "${LIST_PR}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a copy main edited while the PR's own commit edited another copy, the merge alone making the PR's edit in it: it prints" \
  "${M:0:7} f: ${LIST_MAIN}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# The same with main deleting its second copy, which pr edited: main's deletion is no edit of that copy, so
# pr's edit is still not main's, and it prints.
R="$(new_repo owntwodel)"; printf '%s\n' one two "${LIST}" "${BASE0[@]:2:5}" "${LIST}" "${BASE0[@]:7}" | put "${R}" f
git -C "${R}" branch -f pr main
printf '%s\n' one two "${LIST_MAIN}" "${BASE0[@]:2:5}" "${BASE0[@]:7}" | put "${R}" f
on "${R}" pr; printf '%s\n' one two "${LIST}" "${BASE0[@]:2:5}" "${LIST_PR}" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two "${LIST_BOTH}" "${BASE0[@]:2:5}" "${LIST_PR}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a copy main edited and one it deleted, the PR's own commit editing the deleted one, the merge making the PR's edit in main's: it prints" \
  "${M:0:7} f: ${LIST_MAIN}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# The same in one hunk: f holds LIST twice in a row, main makes one LIST_MAIN of both, a pr commit edits the
# second. main's hunk edited one copy and deleted the other, so pr's edit may not be main's, and it prints.
R="$(new_repo ownmainjoin)"; printf '%s\n' one two "${LIST}" "${LIST}" "${BASE0[@]:2}" | put "${R}" f
git -C "${R}" branch -f pr main
printf '%s\n' one two "${LIST_MAIN}" "${BASE0[@]:2}" | put "${R}" f
on "${R}" pr; printf '%s\n' one two "${LIST}" "${LIST_PR}" "${BASE0[@]:2}" | put "${R}" f
M="$(printf '%s\n' one two "${LIST_BOTH}" "${BASE0[@]:2}" | merge "${R}" main -)"
check "two copies main made one line of in one hunk, the PR's own commit editing one, the merge making that edit in main's: it prints" \
  "${M:0:7} f: ${LIST_MAIN}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# f holds LIST once and main edits it into LIST_MAIN; a pr commit adds a LIST of its own after seven, the next
# edits that copy into LIST_PR. pr edited no copy the merge base had, so it prints.
R="$(new_repo ownowncopy)"; printf '%s\n' one two "${LIST}" "${BASE0[@]:2}" | put "${R}" f
git -C "${R}" branch -f pr main
printf '%s\n' one two "${LIST_MAIN}" "${BASE0[@]:2}" | put "${R}" f
on "${R}" pr; printf '%s\n' one two "${LIST}" "${BASE0[@]:2:5}" "${LIST}" "${BASE0[@]:7}" | put "${R}" f
printf '%s\n' one two "${LIST}" "${BASE0[@]:2:5}" "${LIST_PR}" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two "${LIST_BOTH}" "${BASE0[@]:2:5}" "${LIST_PR}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a copy main edited, the PR's own commits adding a copy of their own and editing it, the merge making that edit in main's: it prints" \
  "${M:0:7} f: ${LIST_MAIN}"$'\n'"exit 1" "$(scan "${R}" main pr)"
RUN='run the old checks' RUN_SLOW='run the old slow checks' RUN_FAST='run the old fast checks' RUN_NEW='run the new checks'
# The mirror: f holds RUN twice; main edits the first into RUN_SLOW, pr deletes the first and rewords the second
# into RUN_NEW, and the merge makes pr's edit in RUN_SLOW. pr's deletion is no edit of that copy, so it prints.
R="$(new_repo ownprdel)"; printf '%s\n' one two "${RUN}" "${BASE0[@]:2:5}" "${RUN}" "${BASE0[@]:7}" | put "${R}" f
git -C "${R}" branch -f pr main
printf '%s\n' one two "${RUN_SLOW}" "${BASE0[@]:2:5}" "${RUN}" "${BASE0[@]:7}" | put "${R}" f
on "${R}" pr; printf '%s\n' one two "${BASE0[@]:2:5}" "${RUN_NEW}" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two 'run the new slow checks' "${BASE0[@]:2:5}" "${RUN_NEW}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a copy main edited that the PR's own commit deleted, the PR rewording another, the merge making that reword in main's: it prints" \
  "${M:0:7} f: ${RUN_SLOW}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# The same with pr editing the first copy, then deleting that edit, before rewording the second: the deleted
# edit no longer stands, so pr edited one copy, the second, and RUN_SLOW prints.
R="$(new_repo ownedithdel)"; printf '%s\n' one two "${RUN}" "${BASE0[@]:2:5}" "${RUN}" "${BASE0[@]:7}" | put "${R}" f
git -C "${R}" branch -f pr main
printf '%s\n' one two "${RUN_SLOW}" "${BASE0[@]:2:5}" "${RUN}" "${BASE0[@]:7}" | put "${R}" f
on "${R}" pr; printf '%s\n' one two 'run the cheap checks' "${BASE0[@]:2:5}" "${RUN}" "${BASE0[@]:7}" | put "${R}" f
printf '%s\n' one two "${BASE0[@]:2:5}" "${RUN}" "${BASE0[@]:7}" | put "${R}" f
printf '%s\n' one two "${BASE0[@]:2:5}" "${RUN_NEW}" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two 'run the new slow checks' "${BASE0[@]:2:5}" "${RUN_NEW}" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a copy main edited that the PR's own commits edited and then deleted, the PR rewording another, the merge making that reword in main's: it prints" \
  "${M:0:7} f: ${RUN_SLOW}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# f holds LIST three times; main edits copies 1 and 2 into LIST_MAIN, a pr commit copies 2 and 3 into LIST_PR,
# and the merge makes both of main's LIST_BOTH. The sides share one edited copy, so pr's edits stand for one
# of main's two lines, and copy 1's prints.
R="$(new_repo ownthree)"
printf '%s\n' one two "${LIST}" three four five "${LIST}" six seven eight "${LIST}" "${BASE0[@]:8}" | put "${R}" f
git -C "${R}" branch -f pr main
printf '%s\n' one two "${LIST_MAIN}" three four five "${LIST_MAIN}" six seven eight "${LIST}" "${BASE0[@]:8}" | put "${R}" f
on "${R}" pr; printf '%s\n' one two "${LIST}" three four five "${LIST_PR}" six seven eight "${LIST_PR}" "${BASE0[@]:8}" | put "${R}" f
M="$(printf '%s\n' one two "${LIST_BOTH}" three four five "${LIST_BOTH}" six seven eight "${LIST_PR}" "${BASE0[@]:8}" | merge "${R}" main -)"
check "three copies, main editing two and the PR's own commit two, sharing one, the merge making the PR's edit in both of main's: one prints" \
  "${M:0:7} f: ${LIST_MAIN}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# f holds RUN twice; main edits them into RUN_SLOW and RUN_FAST, a pr commit edits the first into RUN_NEW,
# and the merge writes a line that extends both RUN_SLOW and RUN_NEW, and makes pr's edit in RUN_FAST. The
# extended RUN_SLOW uses up pr's one edit, so RUN_FAST prints.
R="$(new_repo ownextrebased)"; printf '%s\n' one two "${RUN}" "${BASE0[@]:2:5}" "${RUN}" "${BASE0[@]:7}" | put "${R}" f
git -C "${R}" branch -f pr main
printf '%s\n' one two "${RUN_SLOW}" "${BASE0[@]:2:5}" "${RUN_FAST}" "${BASE0[@]:7}" | put "${R}" f
on "${R}" pr; printf '%s\n' one two "${RUN_NEW}" "${BASE0[@]:2:5}" "${RUN}" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two 'run the old new slow checks' "${BASE0[@]:2:5}" 'run the new fast checks' "${BASE0[@]:7}" | merge "${R}" main -)"
check "two copies main edited, one also by the PR's own commit, the merge extending that one and making the PR's edit in the other: it prints" \
  "${M:0:7} f: ${RUN_FAST}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# The merge alone rewords a line main added (#1068's "four tests"), and a pr commit edits another line of f:
# no commit of the PR's own changed main's line, so it prints.
R="$(new_repo ownmerge)"; lines three "${WORDED}" | put "${R}" f
on "${R}" pr; printf '%s\n' "${BASE0[@]:0:6}" "${REWORDED} too" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two three "${REWORDED}" "${BASE0[@]:3:3}" "${REWORDED} too" "${BASE0[@]:7}" | merge "${R}" main -)"
check "a base line a merge alone reworded, the PR's own commit editing another line: it prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# The same with pr's own commit editing a line that starts as main's does, the helper to the binary in
# 'the helper reads another file': that edit made in main's line is the merge's reword, but main's line
# does not end as the edited one does, so it is not that line, and it prints.
R="$(new_repo ownprefix)"; at_seven 'the helper reads another file' | put "${R}" f; git -C "${R}" branch -f pr main
printf '%s\n' one two three "${WORDED}" "${BASE0[@]:3:4}" 'the helper reads another file' "${BASE0[@]:7}" | put "${R}" f
on "${R}" pr; at_seven 'the binary reads another file' | put "${R}" f
M="$(printf '%s\n' one two three "${REWORDED}" "${BASE0[@]:3:4}" 'the binary reads another file' "${BASE0[@]:7}" | merge "${R}" main -)"
check "a base line a merge alone reworded as the PR's own commit edited another line: it prints" \
  "${M:0:7} f: ${WORDED}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# f has CHECKS after two and CHECKS_TOO after seven; main deletes CHECKS, a pr commit rewords it, and the merge
# alone makes the same reword in CHECKS_TOO, which starts and ends as CHECKS does around it. f had CHECKS_TOO
# when pr made its edit and pr left it alone, so it prints.
CHECKS='run old checks here' CHECKS_TOO='run old expensive checks here'
R="$(new_repo ownleft)"; printf '%s\n' one two "${CHECKS}" "${BASE0[@]:2:5}" "${CHECKS_TOO}" "${BASE0[@]:7}" | put "${R}" f
git -C "${R}" branch -f pr main
printf '%s\n' one two "${BASE0[@]:2:5}" "${CHECKS_TOO}" "${BASE0[@]:7}" | put "${R}" f
on "${R}" pr; printf '%s\n' one two 'run fast checks here' "${BASE0[@]:2:5}" "${CHECKS_TOO}" "${BASE0[@]:7}" | put "${R}" f
M="$(printf '%s\n' one two 'run fast checks here' "${BASE0[@]:2:5}" 'run fast expensive checks here' "${BASE0[@]:7}" | merge "${R}" main -)"
check "a base line f had when the PR's own commit edited another, the merge alone making that edit in it: it prints" \
  "${M:0:7} f: ${CHECKS_TOO}"$'\n'"exit 1" "$(scan "${R}" main pr)"
# One hunk of main's replaces CHECKS with an unrelated line and rewords the next, CHECK_ONE, into CHECKS_TOO; a
# pr commit rewords CHECKS, and the merge alone makes that reword in CHECKS_TOO. Main's CHECKS_TOO replaced
# CHECK_ONE, the line of that hunk's most like it, not CHECKS, so it prints.
CHECK_ONE='run old expensive check here'
R="$(new_repo ownnext)"; lines "${CHECKS}" "${CHECK_ONE}" | put "${R}" f; git -C "${R}" branch -f pr main
lines 'nothing to run' "${CHECKS_TOO}" | put "${R}" f
on "${R}" pr; lines 'run fast checks here' "${CHECK_ONE}" | put "${R}" f
M="$(lines 'run fast checks here' 'nothing to run' 'run fast expensive checks here' | merge "${R}" main -)"
check "a line main's hunk made of the line next to the one the PR's own commit edited, the merge alone making that edit in it: it prints" \
  "${M:0:7} f: ${CHECKS_TOO}"$'\n'"exit 1" "$(scan "${R}" main pr)"

# --own <path>, the PR's own story file: a story PR deletes it, and a line the base added to it after the
# branch was cut (#1002's `fix: true`, which held #1003, #1006 and #1008) goes with the file. Here pr's merge of
# main deletes it: where a commit of the PR's own does, the line clears with no --own too.
# story_repo <name> — new_repo <name> with board/stories/s.md and t.md on main before pr branches off; pr
# replaces f's three with three-pr, main adds `fix: true` to s.md and t.md and replaces
# three with three-main and main-added. Leaves pr checked out; prints the repo's path.
story_repo() {
  local d; d="$(new_repo "$1")"; mkdir -p "${d}/board/stories"
  printf '%s\n' 'status: ready' x > "${d}/board/stories/s.md"; printf '%s\n' 'status: ready' y > "${d}/board/stories/t.md"
  git -C "${d}" add -A; git -C "${d}" commit -qm stories; git -C "${d}" branch -f pr main
  printf '%s\n' 'status: ready' 'fix: true' x > "${d}/board/stories/s.md"; printf '%s\n' 'status: ready' 'fix: true' y > "${d}/board/stories/t.md"
  conflict "${d}" three-pr
  echo "${d}"
}
# own_merge <repo> [<file to delete>...] — pr merges main, f resolved to stdin, deleting s.md and each file
# given; prints the merge's SHA
own_merge() {
  local d="$1" x; shift
  git -C "${d}" merge -q --no-ff --no-commit main >/dev/null 2>&1 || true
  cat > "${d}/f"; for x in board/stories/s.md "$@"; do rm -f "${d}/${x}"; done
  git -C "${d}" add -A; git -C "${d}" commit -q --no-edit; git -C "${d}" rev-parse HEAD
}
R="$(story_repo ownstory)"; M="$(lines three-pr three-main main-added | own_merge "${R}")"
check "own story file: the head deletes it, a line main added to it is no drop with --own: exit 0" \
  "exit 0" "$(scan "${R}" main pr --own board/stories/s.md)"
check "own story file: the same with no --own (a PR with no story): the line prints, exit 1" \
  "${M:0:7} board/stories/s.md: fix: true"$'\n'"exit 1" "$(scan "${R}" main pr)"
check "own story file: --own naming another story's file: the line prints, exit 1" \
  "${M:0:7} board/stories/s.md: fix: true"$'\n'"exit 1" "$(scan "${R}" main pr --own board/stories/t.md)"
R="$(story_repo owncommit)"; git -C "${R}" rm -q board/stories/s.md; git -C "${R}" commit -qm 'the story is done'
lines three-pr three-main main-added | own_merge "${R}" > /dev/null
check "a file the PR's own commit deleted, a line main added to it: nothing with no --own, exit 0" \
  "exit 0" "$(scan "${R}" main pr)"
R="$(story_repo ownother)"; M="$(lines three-pr three-main | own_merge "${R}")"
check "own story file deleted, and the merge drops a base line of another file: that line prints, exit 1" \
  "${M:0:7} f: main-added"$'\n'"exit 1" "$(scan "${R}" main pr --own board/stories/s.md)"
R="$(story_repo ownt)"; M="$(lines three-pr three-main main-added | own_merge "${R}" board/stories/t.md)"
check "own story file deleted, and the merge deletes another story's file: only the line main added to it prints, exit 1" \
  "${M:0:7} board/stories/t.md: fix: true"$'\n'"exit 1" \
  "$(scan "${R}" main pr --own board/stories/s.md)"
# The head keeps its own story file: pr changes s.md's status, main adds `fix: true` below it, and the
# resolution keeps pr's status alone.
R="$(new_repo ownkept)"; mkdir -p "${R}/board/stories"; printf '%s\n' 'status: ready' x | put "${R}" board/stories/s.md
git -C "${R}" branch -f pr main; printf '%s\n' 'status: ready' 'fix: true' x | put "${R}" board/stories/s.md
on "${R}" pr; printf '%s\n' 'status: review' x | put "${R}" board/stories/s.md
git -C "${R}" merge -q --no-ff --no-commit main >/dev/null 2>&1 || true
printf '%s\n' 'status: review' x > "${R}/board/stories/s.md"; git -C "${R}" add -A; git -C "${R}" commit -q --no-edit
M="$(git -C "${R}" rev-parse HEAD)"
check "own story file kept by the head, a base line of it dropped: it prints with --own, exit 1" \
  "${M:0:7} board/stories/s.md: fix: true"$'\n'"exit 1" "$(scan "${R}" main pr --own board/stories/s.md)"
check "an --own with no path after it: the usage line, exit 2" \
  "usage: swarm.sh _dropped-lines <repo-dir> <base> <head> [--own <path>] [--merged <sha>:<squash>]... [--pr <PR URL>] [<merge sha>...]"$'\n'"exit 2" \
  "$(scan "${R}" main pr --own)"

# --- swarm.sh dropped-lines <owner/repo> <n> <head> <base>: the project P is a clone of the bare origin
# acme/widget.git, where W, a work repo, pushes main and refs/pull/7/head. gh is a stub that serves PR 7's
# commits (${tmp}/commits.json), the PRs that hold a commit (${tmp}/pulls.json), repo view's name for P's
# origin (${tmp}/origin.json) and pr view of PR <n> (${tmp}/view-<n>.json), each a 404 while its file is
# absent, honouring --jq, and logs each call. Its repos/old/widget answers acme/widget, as GitHub's
# redirect of a moved repo's old name does, and repos/other/widget names that other repo.
ROOT="$(cd "${tmp}" && pwd -P)"; O="${ROOT}/acme/widget.git"; P="${ROOT}/widget"; URL7=https://github.com/acme/widget/pull/7
mkdir -p "${ROOT}/acme" "${ROOT}/bin" "${ROOT}/oldgit"; git init -q --bare "${O}"
# shellcheck disable=SC2016 # the stub's own variables
printf '#!/bin/sh\necho "$*" >> "%s/gh.log"\nFX="%s"\n' "${ROOT}" "${ROOT}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
q="."; prev=""; for a in "$@"; do [ "${prev}" != --jq ] || q="${a}"; prev="${a}"; done
case "$*" in
  *"/pulls/7/commits"*) jq -r "${q}" "${FX}/commits.json" ;;
  "api repos/old/widget "*) echo '{"full_name":"acme/widget"}' | jq -r "${q}" ;;
  "api repos/other/widget "*) echo '{"full_name":"other/widget"}' | jq -r "${q}" ;;
  "repo view"*) [ -f "${FX}/origin.json" ] || { echo "gh: Not Found (HTTP 404)" >&2; exit 1; }; cat "${FX}/origin.json" ;;
  "pr view "*) f="${FX}/view-${3##*/}.json"; [ -f "${f}" ] || { echo "gh: Not Found (HTTP 404)" >&2; exit 1; }; jq -r "${q}" "${f}" ;;
  *"/commits/"*"/pulls"*) [ -f "${FX}/pulls.json" ] || { echo "gh: Not Found (HTTP 404)" >&2; exit 1; }
                          jq -r "${q}" "${FX}/pulls.json" ;;
  *) echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
esac
STUB
# A git that says it is 2.35.0 and is the real git for anything else.
# shellcheck disable=SC2016 # the stub's own arguments
printf '#!/bin/sh\ncase "$1" in version|--version) echo "git version 2.35.0" ;; *) exec "%s" "$@" ;; esac\n' "$(command -v git)" > "${ROOT}/oldgit/git"
chmod +x "${ROOT}/bin/gh" "${ROOT}/oldgit/git"

# W: main replaces three with three-main and main-added, pr with three-pr, and pr's merge of main drops
# main-added (DROP). PLAIN, on branch plain off main, has no merge.
W="$(new_repo work)"; conflict "${W}"
DROP="$(lines three-pr three-main | merge "${W}" main -)"
git -C "${W}" checkout -q -b plain main; echo p | put "${W}" p; PLAIN="$(git -C "${W}" rev-parse HEAD)"
git -C "${W}" push -q "${O}" main
git clone -q "${O}" "${P}"; mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.swarm"; : > "${P}/.claude/swarm/config"

# pull <ref commit> [<listed commit>] — origin's refs/pull/7/head is <ref commit>, and gh lists main..<listed
# commit> (by default <ref commit>), each as GitHub's own commit: committer web-flow, signature verified.
pull() {
  local c ps sep="" json="["
  git -C "${W}" push -q -f "${O}" "$1:refs/pull/7/head"
  for c in $(git -C "${W}" rev-list --reverse "main..${2:-$1}"); do
    ps="$(git -C "${W}" rev-list --parents -n 1 "${c}" | cut -d' ' -f2- | sed -E 's/([0-9a-f]+)/{"sha":"\1"}/g; s/ /,/g')"
    json+="${sep}{\"sha\":\"${c}\",\"committer\":{\"login\":\"web-flow\"},\"commit\":{\"verification\":{\"verified\":true}},\"parents\":[${ps}]}"
    sep=","
  done
  echo "${json}]" > "${ROOT}/commits.json"
}

# dl <head> [<owner/repo>] — swarm.sh dropped-lines <owner/repo> (acme/widget) 7 <head> main, its stdout
# and stderr, then `exit <code>`; GITPATH, when set, goes first on PATH, and DL_STORY, when set, is passed
# as --story <DL_STORY>.
dl() {
  local out rc=0
  out="$(cd "${P}" && env -u HERDR_ENV SWARM_PROJECT="${P}" PATH="${GITPATH:+${GITPATH}:}${ROOT}/bin:${PATH}" \
    bash "${SWARM}" dropped-lines ${DL_STORY:+--story "${DL_STORY}"} "${2:-acme/widget}" 7 "$1" main 2>&1)" || rc=$?
  printf '%sexit %s' "${out:+${out}$'\n'}" "${rc}"
}

# events.tsv before any run: one line, written by hand below.
pull "${DROP}"
check "dropped-lines: a builder's merge (web-flow, verified) that dropped a base line prints it, exit 1" \
  "${DROP:0:7} f: main-added"$'\n'"exit 1" "$(dl "${DROP}")"
check "dropped-lines: git 2.35 on a PR with a builder merge: exit 2 naming 2.36" \
  "swarm: dropped-lines: git 2.35.0 is below 2.36, the first with git show --remerge-diff, which the scan of ${URL7}'s merges reads: update git"$'\n'"exit 2" \
  "$(GITPATH="${ROOT}/oldgit" dl "${DROP}")"
pull "${PLAIN}"
check "dropped-lines: no merge commit, refs/pull/7/head fetched and equal to the head: exit 0 (owner/repo compared lower case)" \
  "exit 0" "$(dl "${PLAIN}" ACME/widget)"
check "dropped-lines: a PR URL under the repo's old name, which GitHub redirects to origin's: exit 0" \
  "exit 0" "$(dl "${PLAIN}" old/widget)"
check "dropped-lines: a PR URL of another repo, which GitHub names as itself: exit 2 naming both" \
  "swarm: dropped-lines: ${P}'s origin is ${O} (acme/widget), not other/widget"$'\n'"exit 2" "$(dl "${PLAIN}" other/widget)"
pull "${DROP}" "${PLAIN}"
check "dropped-lines: no merge commit, refs/pull/7/head another commit (a stale fetch): exit 2 naming both" \
  "swarm: dropped-lines: ${URL7}'s head on ${O} (refs/pull/7/head) is ${DROP}, not ${PLAIN}: the PR moved, or GitHub has not updated the ref yet; run it on the head the PR has"$'\n'"exit 2" \
  "$(dl "${PLAIN}")"
pull "${DROP}" "${PLAIN}"
check "dropped-lines: the head absent from gh's list of the PR's commits: exit 2" \
  "swarm: dropped-lines: ${DROP} is not among ${URL7}'s commits as gh lists them: the PR's head moved"$'\n'"exit 2" "$(dl "${DROP}")"

# DROP recorded as GitHub's merge of the base (merge_base_update's line): skipped, though it drops a line.
printf '2026-10-29T00:00:00Z\tmerge\ts\t-\tbase-merged %s from %s\n' "${DROP}" "${PLAIN}" > "${P}/.swarm/events.tsv"
cp "${P}/.swarm/events.tsv" "${ROOT}/events.before"
pull "${DROP}"
check "dropped-lines: the only merge is a recorded base-merged update: exit 0" "exit 0" "$(dl "${DROP}")"
pull "${PLAIN}" "${DROP}"
check "dropped-lines: a recorded base-merged update, refs/pull/7/head another commit: exit 2" \
  "swarm: dropped-lines: ${URL7}'s head on ${O} (refs/pull/7/head) is ${PLAIN}, not ${DROP}: the PR moved, or GitHub has not updated the ref yet; run it on the head the PR has"$'\n'"exit 2" \
  "$(dl "${DROP}")"
check "dropped-lines: a repo whose origin is not <owner/repo>: exit 2 naming both" \
  "swarm: dropped-lines: ${P}'s origin is ${O} (acme/widget), not elsewhere/widget"$'\n'"exit 2" "$(dl "${DROP}" elsewhere/widget)"
check "dropped-lines: a die (a head that is no SHA) exits 2, not 1" \
  "swarm: dropped-lines: usage: swarm.sh dropped-lines [--story <slug>] <owner/repo> <n> <40-character head SHA> <base>"$'\n'"exit 2" "$(dl nothex)"
check "dropped-lines: a --story that is no slug: the usage line, exit 2" \
  "swarm: dropped-lines: usage: swarm.sh dropped-lines [--story <slug>] <owner/repo> <n> <40-character head SHA> <base>"$'\n'"exit 2" \
  "$(DL_STORY=../s dl "${DROP}")"
# A stop before the binary runs: outside any swarm project, swarm.sh's EXIT trap makes it exit 2.
check "dropped-lines: outside a swarm project, a stop at startup exits 2 with only its own line" \
  "swarm: not in a swarm project: no .claude/swarm/config above here and not in a git repo"$'\n'"exit 2" \
  "$(rc=0; out="$(cd "${ROOT}" && env -u HERDR_ENV -u SWARM_PROJECT bash "${SWARM}" dropped-lines acme/widget 7 "${DROP}" main 2>&1)" || rc=$?
     printf '%s\nexit %s' "${out}" "${rc}")"
check "dropped-lines: no run added a line to events.tsv" "" "$(diff "${ROOT}/events.before" "${P}/.swarm/events.tsv" 2>&1)"
check "dropped-lines: no run left its fetch's ref, or a FETCH_HEAD" "none" \
  "$(git -C "${P}" for-each-ref refs/swarm; [[ ! -e "${P}/.git/FETCH_HEAD" ]] && echo none)"

# The clone's origin/main behind origin's main: the run fetches main into its own ref and leaves
# origin/main where it was.
on "${W}" main; echo m2 | put "${W}" m2; git -C "${W}" push -q "${O}" main
was="$(git -C "${P}" rev-parse origin/main)"; pull "${PLAIN}"
check "dropped-lines: a run with origin/main behind origin's main exits 0" "exit 0" "$(dl "${PLAIN}")"
check "dropped-lines: the run did not move the clone's origin/main" "${was}" "$(git -C "${P}" rev-parse origin/main)"

# A stacked build's merge of its parent's branch (parent_merged's shape, in W, on s): par replaces s3,
# kid, stacked on par, adds k, par replaces s5, and kid merges par (PM) with git's own merge. par then
# squash-merges into main (SQ), and kid merges main. gh's list of the PRs that hold PM's second parent
# (commits/<sha>/pulls) is ${ROOT}/pulls.json, one PR, #6: pulls <merged_at> <merge commit> writes it.
on "${W}" main; printf '%s\n' s1 s2 s3 s4 s5 s6 | put "${W}" s
git -C "${W}" checkout -q -b par main; printf '%s\n' s1 s2 s3-par s4 s5 s6 | put "${W}" s
git -C "${W}" checkout -q -b kid par; echo k1 | put "${W}" k
on "${W}" par; printf '%s\n' s1 s2 s3-par s4 s5-par s6 | put "${W}" s; PAR="$(git -C "${W}" rev-parse HEAD)"
on "${W}" kid; PM="$(merge "${W}" par)"
on "${W}" main; git -C "${W}" merge -q --squash par >/dev/null; git -C "${W}" commit -qm 'the parent (#6)'
SQ="$(git -C "${W}" rev-parse HEAD)"; git -C "${W}" push -q "${O}" main
on "${W}" kid; KID="$(merge "${W}" main)"; pull "${KID}"
pulls() { printf '[{"number":6,"merged_at":%s,"merge_commit_sha":"%s"}]\n' "$1" "$2" > "${ROOT}/pulls.json"; }
pulls '"2026-11-16T00:00:00Z"' "${SQ}"
check "dropped-lines: a stacked merge of a parent's branch whose PR merged, its squash on main, no line lost: exit 0" \
  "exit 0" "$(dl "${KID}")"
# unchecked <listed> — the stop for PM while gh has no body for PR 7: PM's second parent, gh's <listed> PRs.
unchecked() {
  echo "merge ${PM:0:7} is unchecked: neither parent is on ${SQ}, and gh lists $1 for its second parent ${PAR:0:7};" \
    "gh cannot read the body of ${URL7}: gh: Not Found (HTTP 404)"$'\n'"exit 2"
}
pulls null "${SQ}"
check "dropped-lines: the same, gh listing the parent's PR as not merged: exit 2, naming the second parent and that PR" \
  "$(unchecked "https://github.com/acme/widget/pull/6 (not merged)")" "$(dl "${KID}")"
pulls '"2026-11-16T00:00:00Z"' "${PAR}"
check "dropped-lines: the same, the merged PR's merge commit not on the fetched main: exit 2, naming that commit" \
  "$(unchecked "https://github.com/acme/widget/pull/6 (merged as ${PAR:0:7})")" "$(dl "${KID}")"
echo '[]' > "${ROOT}/pulls.json"
check "dropped-lines: the same, gh listing no PR that holds the second parent: exit 2, saying so" \
  "$(unchecked "no PR")" "$(dl "${KID}")"
# PR 7's body says it is stacked on #6, whose squash SQ holds s as PM brought it in, as after the parent's
# branch was rewritten: PM is checked against SQ. Through --pr, which the dropped-lines command passes.
printf '{"body":"Merge after https://github.com/acme/widget/pull/6"}\n' > "${ROOT}/view-7.json"
printf '{"state":"MERGED","mergeCommit":{"oid":"%s"}}\n' "${SQ}" > "${ROOT}/view-6.json"
check "dropped-lines: the same, PR 7 stacked on #6, whose squash holds what PM brought in: exit 0" \
  "exit 0" "$(dl "${KID}")"
printf '{"state":"OPEN","mergeCommit":null}\n' > "${ROOT}/view-6.json"
want="merge ${PM:0:7} is unchecked: neither parent is on ${SQ}, and gh lists no PR for its second parent ${PAR:0:7};"
want+=" of the PRs it is stacked on, https://github.com/acme/widget/pull/6 has not merged (gh says open)"
check "dropped-lines: the same, #6 still open: exit 2, saying so" "${want}"$'\n'"exit 2" "$(dl "${KID}")"
rm -f "${ROOT}/view-7.json" "${ROOT}/view-6.json"
rm -f "${ROOT}/pulls.json"
check "dropped-lines: the same, gh failing on that list: exit 2 naming the merge" \
  "swarm: dropped-lines: gh cannot list the PRs that hold ${PAR:0:7}, merge ${PM:0:7}'s second parent: gh: Not Found (HTTP 404)"$'\n'"exit 2" \
  "$(dl "${KID}")"

# A stacked build that merged main before it merged its parent's branch, by hand, as fetch-ensure did
# (#1126), in W on t. par2 replaces t2 with t2-par; kid2, stacked on par2, adds k2; main appends t-main,
# which kid2 merges and par2 lacks; par2 appends t-par, so kid2's merge of par2 conflicts, t-main on
# kid2's side and t-par on par2's. The keep resolution holds both lines (PMK), the drop one t-par alone
# (PMD), dropping main's line from kid2's side of the conflict. par2 then merges main, keeping both, and
# squash-merges into main (SQ2), and gh lists #6, which holds each merge's second parent, as merged with
# SQ2.
on "${W}" main; printf '%s\n' t1 t2 t3 | put "${W}" t
git -C "${W}" checkout -q -b par2 main; printf '%s\n' t1 t2-par t3 | put "${W}" t
git -C "${W}" checkout -q -b kid2 par2; echo k2 | put "${W}" k2
on "${W}" main; printf '%s\n' t1 t2 t3 t-main | put "${W}" t
on "${W}" kid2; merge "${W}" main >/dev/null
on "${W}" par2; printf '%s\n' t1 t2-par t3 t-par | put "${W}" t
on "${W}" kid2; git -C "${W}" branch kid2-drop
git -C "${W}" merge -q --no-ff --no-commit par2 >/dev/null 2>&1 || true
printf '%s\n' t1 t2-par t3 t-main t-par > "${W}/t"; git -C "${W}" add -A; git -C "${W}" commit -q --no-edit
PMK="$(git -C "${W}" rev-parse HEAD)"
on "${W}" kid2-drop; git -C "${W}" merge -q --no-ff --no-commit par2 >/dev/null 2>&1 || true
printf '%s\n' t1 t2-par t3 t-par > "${W}/t"; git -C "${W}" add -A; git -C "${W}" commit -q --no-edit
PMD="$(git -C "${W}" rev-parse HEAD)"
on "${W}" par2; git -C "${W}" merge -q --no-ff --no-commit main >/dev/null 2>&1 || true
printf '%s\n' t1 t2-par t3 t-main t-par > "${W}/t"; git -C "${W}" add -A; git -C "${W}" commit -q --no-edit
on "${W}" main; git -C "${W}" merge -q --squash par2 >/dev/null; git -C "${W}" commit -qm 'the parent (#6)'
SQ2="$(git -C "${W}" rev-parse HEAD)"; git -C "${W}" push -q "${O}" main
pulls '"2026-11-22T00:00:00Z"' "${SQ2}"
pull "${PMK}"
check "dropped-lines: kid ahead on main, its hand-resolved merge of a merged parent keeps every base line: exit 0" \
  "exit 0" "$(dl "${PMK}")"
pull "${PMD}"
check "dropped-lines: kid ahead on main, its hand-resolved merge of a merged parent drops main's line: it prints, exit 1" \
  "${PMD:0:7} t: t-main"$'\n'"exit 1" "$(dl "${PMD}")"
pulls null "${SQ2}"; PMD2="$(git -C "${W}" rev-parse "${PMD}^2")"
want="merge ${PMD:0:7} is unchecked: neither parent is on ${SQ2}, and gh lists https://github.com/acme/widget/pull/6"
want+=" (not merged) for its second parent ${PMD2:0:7};"
check "dropped-lines: the same, the parent's PR still open: exit 2, naming the second parent and that PR" \
  "${want} gh cannot read the body of ${URL7}: gh: Not Found (HTTP 404)"$'\n'"exit 2" "$(dl "${PMD}")"
# PR 7 stacked on #6, merged as SQ2, which holds t with t-main, a line par2 took from main after PMD
# merged it: SQ2 does not hold t as PMD brought it in, so the stop stays.
printf '{"body":"Merge after https://github.com/acme/widget/pull/6"}\n' > "${ROOT}/view-7.json"
printf '{"state":"MERGED","mergeCommit":{"oid":"%s"}}\n' "${SQ2}" > "${ROOT}/view-6.json"
want+=" of the PRs it is stacked on, https://github.com/acme/widget/pull/6's squash ${SQ2:0:7} does not hold t"
check "dropped-lines: the same, #6's squash differs from what PMD brought in: exit 2, naming the file" \
  "${want} as the merge brought it in"$'\n'"exit 2" "$(dl "${PMD}")"
rm -f "${ROOT}/view-7.json" "${ROOT}/view-6.json"

# --story <slug>: P's board is docs/ (the default), in P's own repo. On W, main gains docs/stories/s.md,
# story branch own (off main) adds a file, main adds `fix: true` to s.md, and own's merge of main deletes
# s.md (OWNM).
on "${W}" main; mkdir -p "${W}/docs/stories"; printf '%s\n' 'status: ready' x | put "${W}" docs/stories/s.md
git -C "${W}" checkout -q -b own main; echo w | put "${W}" ownwork
on "${W}" main; printf '%s\n' 'status: ready' 'fix: true' x | put "${W}" docs/stories/s.md; git -C "${W}" push -q "${O}" main
on "${W}" own; git -C "${W}" merge -q --no-ff --no-commit main >/dev/null 2>&1 || true
rm -f "${W}/docs/stories/s.md"; git -C "${W}" add -A; git -C "${W}" commit -q --no-edit; OWNM="$(git -C "${W}" rev-parse HEAD)"
# gh names P's origin Acme/Widget, in its own case, and its calls are counted from here.
pull "${OWNM}"; echo '{"nameWithOwner":"Acme/Widget"}' > "${ROOT}/origin.json"; : > "${ROOT}/gh.log"
check "dropped-lines --story s: the head deletes docs/stories/s.md, main's new line in it is no drop: exit 0" \
  "exit 0" "$(DL_STORY=s dl "${OWNM}")"
check "dropped-lines with no --story (a board or lead PR): the same line prints, exit 1" \
  "${OWNM:0:7} docs/stories/s.md: fix: true"$'\n'"exit 1" "$(dl "${OWNM}")"
check "dropped-lines --story t, another story: the same line prints, exit 1" \
  "${OWNM:0:7} docs/stories/s.md: fix: true"$'\n'"exit 1" "$(DL_STORY=t dl "${OWNM}")"
# origin_repo keeps gh's name for P's origin (.swarm/repo-names) as gh gave it, and prints it in lower
# case from there as it does from gh. If someone prints the kept name as it is kept, the first check goes
# red: the story's own file is not known as the PR's. If someone drops the read of the kept name, the
# second does.
check "dropped-lines --story s again, P's name read as kept (Acme/Widget): still the PR's own story, exit 0" \
  "exit 0" "$(DL_STORY=s dl "${OWNM}")"
check "dropped-lines --story three times, P's origin unchanged: one gh repo view" 1 "$(grep -c '^repo view' "${ROOT}/gh.log")"
# gh names P's origin anew from here: drop the name origin_repo kept for that URL (.swarm/repo-names).
echo '{"nameWithOwner":"acme/board"}' > "${ROOT}/origin.json"; rm -f "${P}/.swarm/repo-names"
check "dropped-lines --story s, the PR's repo not the board's (gh names P's origin acme/board): the line prints, exit 1" \
  "${OWNM:0:7} docs/stories/s.md: fix: true"$'\n'"exit 1" "$(DL_STORY=s dl "${OWNM}")"
rm -f "${ROOT}/origin.json" "${P}/.swarm/repo-names"
check "dropped-lines --story s, gh unable to name P's repo: the line prints, exit 1" \
  "${OWNM:0:7} docs/stories/s.md: fix: true"$'\n'"exit 1" "$(DL_STORY=s dl "${OWNM}")"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
