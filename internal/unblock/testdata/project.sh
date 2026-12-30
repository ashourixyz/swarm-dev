# shellcheck shell=bash
# project.sh <root> — builds the fixture unblock_test.go runs the Go over. record.sh ran bash's unblock
# over it too, before two, held-branch, open-epic, ep-on-epic and ep-on-both were added. Run it as
# `bash project.sh <root>`, with <root> an empty folder. It leaves:
#   <root>/proj        the swarm project: a git repo whose origin is <root>/origin.git, with board_dir
#                      docs, stack_on_clash = on, the board below and events.tsv's reopen and hold lines
#   <root>/origin.git  a bare repo with main, so the base read (base_for) has a branch to fetch
#   <root>/other       a second git repo, the repo: other of dep-other
#   <root>/proj-wt/    the worktrees of held-wt, built-wt and ep-started (folders, as worktree_for names them)
#   <root>/bin/gh      a gh stub: `pr list --head story/<p>` prints the URL <root>/bin/prs lists for that
#                      branch, or nothing; with <root>/bin/fail there, every call exits 1
# proj also has the branches story/built, a build already there, and story/held-branch, all that is left
# of a held one.
set -euo pipefail

root="$1"
proj="${root}/proj"

# g <dir> <git arg>... — git in <dir>, with a fixed author and no signing or hooks.
g() {
  local d="$1"; shift
  git -C "${d}" -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false -c core.hooksPath=/dev/null "$@"
}

# item <dir> <slug> <front matter line>... — a story or epic file under <dir>.
item() {
  local dir="$1" slug="$2"; shift 2
  { echo ---; printf '%s\n' "$@"; printf -- '---\n\n# %s\n' "${slug}"; } > "${dir}/${slug}.md"
}

mkdir -p "${proj}/.claude/swarm" "${proj}/.swarm" "${proj}/docs/stories" "${proj}/docs/epics" "${root}/bin" "${root}/other"
echo "stack_on_clash = on" > "${proj}/.claude/swarm/config"

s="${proj}/docs/stories"
e="${proj}/docs/epics"
printf '# the board\n' > "${s}/README.md"
item "${e}" ep "status: active"
item "${e}" open-epic "status: active"
# unblock's cases.
item "${s}" done-a "kind: code" "status: done"
item "${s}" all-done "kind: code" "status: blocked" "depends_on: [done-a, gone-dep]"
item "${s}" dep-pr "kind: code" "status: ready"
item "${s}" on-pr "kind: code" "status: blocked" "depends_on: [dep-pr]"
item "${s}" dep-nopr "kind: code" "status: ready"
item "${s}" no-pr "kind: code" "status: blocked" "depends_on: [dep-nopr]"
item "${s}" dep-other "kind: code" "status: ready" "repo: other"
item "${s}" other-repo "kind: code" "status: blocked" "depends_on: [dep-other]"
item "${s}" dep-review "kind: code" "status: review" "prs: https://github.com/o/r/pull/13"
item "${s}" on-review "kind: code" "status: blocked" "depends_on: [dep-review]"
item "${s}" built "kind: code" "status: blocked" "depends_on: [dep-pr]"
item "${s}" built-wt "kind: code" "status: blocked" "depends_on: [dep-pr]"
item "${s}" held-wt "kind: code" "status: blocked" "depends_on: [done-a]" "held_by: parent-x" "prs: https://github.com/o/r/pull/14"
item "${s}" held-gone "kind: code" "status: blocked" "depends_on: [done-a]" "held_by: parent-x" "prs: https://github.com/o/r/pull/15"
# held-branch: its build is gone but for its branch story/held-branch.
item "${s}" held-branch "kind: code" "status: blocked" "depends_on: [done-a]" "held_by: parent-x" "prs: https://github.com/o/r/pull/19"
# two: a child of two parents, each with an open PR.
item "${s}" two "kind: code" "status: blocked" "depends_on: [dep-pr, all-done]"
item "${s}" hand "kind: code" "status: blocked" "depends_on: [operator:sign-off]"
# chain-b's dep all-done is readied earlier in the same walk, and has an open PR.
item "${s}" chain-b "kind: code" "status: blocked" "depends_on: [all-done]"
# startable's cases, for epic ep.
item "${s}" ep-ready "kind: code" "status: ready" "epic: ep"
item "${s}" ep-stacked "kind: code" "status: ready" "epic: ep" "depends_on: [dep-nopr]"
item "${s}" ep-on-epic "kind: code" "status: ready" "epic: ep" "depends_on: [open-epic]"
item "${s}" ep-on-both "kind: code" "status: ready" "epic: ep" "depends_on: [open-epic, dep-nopr]"
item "${s}" ep-reopen "kind: code" "status: ready" "epic: ep" "prs: https://github.com/o/r/pull/16"
item "${s}" ep-held "kind: code" "status: ready" "epic: ep"
item "${s}" ep-started "kind: code" "status: ready" "epic: ep"
item "${s}" ep-unblocked "kind: code" "status: blocked" "epic: ep" "depends_on: [done-a]"
item "${s}" ep-lead "kind: lead" "status: ready" "epic: ep"
# A backlog story whose touches clash with one in review, which stack_on_clash starts it on.
item "${s}" bl-clash "kind: code" "status: ready" "touches: [lib/x.go]"
item "${s}" bl-rev "kind: code" "status: review" "touches: [lib/x.go]" "prs: https://github.com/o/r/pull/17"

printf '2026-12-01T00:00:00Z\treconcile\tep-reopen\t-\tok (reopened)\n2026-12-01T00:00:01Z\thold\tep-held\t-\tlead (the lead looks first)\n' > "${proj}/.swarm/events.tsv"

g "${root}" init -q --bare -b main origin.git
g "${proj}" init -q -b main
g "${proj}" add docs
g "${proj}" commit -q -m "Add the board"
g "${proj}" remote add origin "${root}/origin.git"
g "${proj}" push -q origin main
g "${proj}" branch story/built
g "${proj}" branch story/held-branch
g "${root}/other" init -q -b main
mkdir -p "${root}/proj-wt/held-wt" "${root}/proj-wt/built-wt" "${root}/proj-wt/ep-started"

printf 'story/dep-pr https://github.com/o/r/pull/11\nstory/dep-other https://github.com/o/r/pull/12\nstory/all-done https://github.com/o/r/pull/18\n' > "${root}/bin/prs"
cat > "${root}/bin/gh" <<'STUB'
#!/bin/sh
# The fixture's gh: the URL bin/prs lists for pr list's --head branch, or nothing.
d="$(dirname "$0")"
[ ! -e "${d}/fail" ] || exit 1
head=""
while [ $# -gt 0 ]; do
  if [ "$1" = --head ]; then head="$2"; fi
  shift
done
[ -n "${head}" ] || exit 0
awk -v h="${head}" '$1 == h { print $2; exit }' "${d}/prs"
STUB
chmod +x "${root}/bin/gh"
