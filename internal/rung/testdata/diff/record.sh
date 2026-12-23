# shellcheck shell=bash disable=SC2016,SC2028,SC2034 # the pipeline is written out quoted, for diff_of to run
# record.sh — rewrites the <case>.txt and <case>.git files here from the diff pipeline in
# bin/lib/lifecycle.sh's handover_brief at v0.48.7 (the last tag with it), the bash diff.go ports. Run
# it from anywhere, with no argument: `/bin/bash internal/rung/testdata/diff/record.sh`.
#
# It cuts the pipeline (from its `diff="$( {` line to the fence loop) out of that lifecycle.sh, and runs it
# in a fresh worktree for each case, with a git on PATH that logs each call and then runs the real git.
# Each <case>.txt is the from and tree the pipeline got, then the fence and the diff it gave. Each
# <case>.git is one line per git call, `<exit>\t<args after -C <dir>>\t<stdout, base64>`, each with its
# whole output, even where head stopped reading: diff_test.go's fake Repo cuts it as the adapter does.
#
# The recorded files came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff.
set -euo pipefail
export LC_ALL=C GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t
export GIT_AUTHOR_DATE='2026-01-01T00:00:00Z' GIT_COMMITTER_DATE='2026-01-01T00:00:00Z'

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
real_git="$(command -v git)"
# The tag whose lifecycle.sh still has handover_brief's bash, and that file.
from_tag=v0.48.7
"${real_git}" -C "${repo}" show "${from_tag}:bin/lib/lifecycle.sh" > "${tmp}/lifecycle.sh"

# The logging git: the whole output to a file, a line in GIT_LOG, then the output to the pipeline,
# dying as git would when head has stopped reading.
mkdir "${tmp}/bin"
cat > "${tmp}/bin/git" <<SH
#!/bin/bash
out="\$(mktemp)"
"${real_git}" "\$@" > "\${out}" && rc=0 || rc=\$?
if [[ "\$1" == -C ]]; then shift 2; fi
printf '%s\t%s\t%s\n' "\${rc}" "\$*" "\$(base64 < "\${out}" | tr -d '\n')" >> "\${GIT_LOG}"
cat "\${out}" || { c=\$?; rm -f "\${out}"; exit "\${c}"; }
rm -f "\${out}"
exit "\${rc}"
SH
chmod +x "${tmp}/bin/git"

# The pipeline as handover_brief runs it, in a function of its own.
{
  echo 'diff_of() {'
  echo '  local wt="$1" from="$2" tree="$3" p diff fence='"'\`\`\`'"
  awk '/^  diff="\$\( \{ / { on = 1 } on { print } on && /^  while \[\[ "\$\{diff\}" == / { exit }' "${tmp}/lifecycle.sh"
  echo '  printf "fence %s\n== diff\n%s\n" "${fence}" "${diff}"'
  echo '}'
} > "${tmp}/diff_of.sh"
grep -q 'fence+=' "${tmp}/diff_of.sh" || { echo "record.sh: the pipeline is not in ${from_tag}'s lifecycle.sh as it was" >&2; exit 1; }
HANDOVER_DIFF_LINES="$(sed -n 's/^HANDOVER_DIFF_LINES=//p' "${tmp}/lifecycle.sh")"
# shellcheck source=/dev/null
source "${tmp}/diff_of.sh"

# lines <n> <word> — n numbered lines.
lines() { local i; for ((i = 1; i <= $1; i++)); do echo "$2 ${i}"; done; }

# fresh <case> — a repo on main with one commit, story branched off it, and cd into it.
fresh() {
  rm -rf "${tmp:?}/$1"
  "${real_git}" -c init.defaultBranch=main init -q "${tmp}/$1"
  cd "${tmp}/$1" || exit 1
  lines 5 base > a.txt
  "${real_git}" add a.txt && "${real_git}" commit -qm base
  "${real_git}" checkout -qb story
}

# commit <msg> — commit every change.
commit() { "${real_git}" add -A && "${real_git}" commit -qm "$1"; }

# record <case> <from> [tree] — run the pipeline in the case's repo and write its two files.
record() {
  : > "${here}/$1.git"
  { echo "from $2"; echo "tree ${3:-}"
    GIT_LOG="${here}/$1.git" PATH="${tmp}/bin:${PATH}" diff_of "${tmp}/$1" "$2" "${3:-}"
  } > "${here}/$1.txt"
}

# plain: no tree; a commit, an uncommitted change, and two untracked files, one with a space.
fresh plain
lines 3 story > b.txt; commit story
echo edited >> a.txt
lines 2 new > c.txt; lines 2 new > 'd e.txt'
record plain main

# tree: a merged parent's tree. The parent's work is on main squashed, and in story's history too.
fresh tree
lines 3 parent > p.txt; commit parent
"${real_git}" checkout -q main; lines 3 parent > p.txt; commit 'parent, squashed'
"${real_git}" checkout -q story; lines 3 story > s.txt; commit story
echo uncommitted >> s.txt
lines 2 new > u.txt
record tree main "$("${real_git}" merge-tree --write-tree main HEAD | head -n 1)"

# untracked-cut: the cut lands in the third of five untracked files, so the last two run no git.
fresh untracked-cut
lines 3 story > b.txt; commit story
for f in u1 u2 u3 u4 u5; do lines 150 "${f}" > "${f}.txt"; done
record untracked-cut main

# first-cut: the first diff spends the budget, so neither ls-files nor an untracked file runs.
fresh first-cut
lines 500 story > b.txt; commit story
lines 2 new > u.txt
record first-cut main

# backticks: runs of 3, 4 and 5 backticks in the diff, so the fence is 6.
fresh backticks
printf '%s\n' '```' '````go' '`````' > b.md; commit story
record backticks main

# bad-from: git diff fails on stderr, exit 128, and the untracked files still come.
fresh bad-from
lines 2 new > u.txt
record bad-from nosuch

# none: nothing changed.
fresh none
record none main
