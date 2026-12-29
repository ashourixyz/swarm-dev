# shellcheck shell=bash
# diff_fixtures_stacked.sh — tests/diff_run.sh's fixtures for the Stacked section of `swarm.sh status`:
# stacked_lines (bin/lib/merge.sh) prints one line per parent of a stacked build that needs action. Each
# fixture runs status on a project whose origin is a local bare repo, with stories that have worktrees,
# stacked and story events in .swarm/events.tsv, and a gh stub that answers `pr list --head story/<p>`
# per parent. The two trees must print the same lines, exit the same way and make the same gh calls.
# The SSH transport and the git reads' deadline are tests/diff_fixtures_stacked_git.sh's.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# Every commit has this date, so its SHA is the same in each run and on each tree.
SK_DATE="2026-11-20T12:00:00Z"

# sk_git <args> — git with no user config, no signing and the fixed date.
sk_git() {
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_DATE="${SK_DATE}" GIT_COMMITTER_DATE="${SK_DATE}" \
    git -c user.name=t -c user.email=t@t -c init.defaultBranch=main -c commit.gpgsign=false "$@"
}

# sk_bin — build the tree's binary as binary_path finds or builds it, so the run times status and not
# the build. A tree that is a git checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN;
# one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
sk_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" )
}

# sk_story <slug> <status> — a code story on the board, in the project's own repo.
sk_story() { printf -- '---\nkind: code\nstatus: %s\n---\n\n# %s\n' "$2" "$1" > "${P}/docs/stories/$1.md"; }

# sk_pr <p> <state> — gh's answer for story/<p>'s PRs: one PR in <state> (OPEN, MERGED or CLOSED).
sk_pr() { printf '[{"state":"%s"}]\n' "$2" > "${ROOT}/prs/$1.json"; }

# sk_parent <p> — parent p on the board in review, its branch story/p one commit past main on origin,
# and its PR open.
sk_parent() {
  sk_story "$1" review
  sk_git -C "${SK_UP}" checkout -q -b "story/$1" origin/main
  sk_git -C "${SK_UP}" commit -q --allow-empty -m "$1 1"
  sk_git -C "${SK_UP}" push -q origin "story/$1"
  sk_pr "$1" OPEN
}

# sk_moves <branch> — one more commit on origin's <branch>, so a child made before it lacks its head.
sk_moves() {
  sk_git -C "${SK_UP}" fetch -q origin
  sk_git -C "${SK_UP}" checkout -q -B "$1" "origin/$1"
  sk_git -C "${SK_UP}" commit -q --allow-empty -m "$1 moved"
  sk_git -C "${SK_UP}" push -q origin "$1"
}

# sk_child <child> <outcome> <parent>... — child ready, its worktree on story/<child> made from
# origin/story/<first parent> with each other parent merged in, pushed to origin, and its build's
# events: `stacked <child>` with <outcome> (stack_start's `ok (on ...)`), then the ok `story <child>`
# main logs once the build is done.
sk_child() {
  local child="$1" outcome="$2" wt p; shift 2
  wt="${P}-wt/${child}"
  sk_story "${child}" ready
  sk_git -C "${P}" fetch -q origin
  sk_git -C "${P}" worktree add -q -b "story/${child}" "${wt}" "origin/story/$1"
  for p in "${@:2}"; do sk_git -C "${wt}" merge -q --no-edit "origin/story/${p}"; done
  sk_git -C "${wt}" push -q origin "story/${child}"
  printf '2026-11-20T12:00:00Z\tstacked\t%s\tw:9\t%s\n2026-11-20T12:05:00Z\tstory\t%s\tw:9\tok\n' \
    "${child}" "${outcome}" "${child}" >> "${P}/.swarm/events.tsv"
}

# sk_project — the project, its origin and the stubs, with no stories yet. origin is a bare repo whose
# HEAD is main (base_for's base); ${SK_UP}, a clone of it, pushes the parents' branches. The gh stub
# answers `pr list --head story/<p>` from ${ROOT}/prs/<p>.json, or [] with none; it fails while
# ${ROOT}/prs/<p>.fail exists, and sleeps 60 s first while ${ROOT}/prs/<p>.sleep does. Any other pr
# list gives []; any other call fails, naming itself. The herdr stub lists no agent and no pane, and tests/claude_stub.sh, first on PATH, lists no
# session, so no real claude runs inside herdr. The command is `swarm.sh status` outside herdr, with a
# deadline of an hour so no read is cut on a slow host.
sk_project() {
  P="${ROOT}/proj"; SK_UP="${ROOT}/up"
  mkdir -p "${P}/.claude/swarm" "${P}/.swarm/state" "${P}/docs/stories" "${ROOT}/prs" "${ROOT}/bin"
  : > "${P}/.claude/swarm/config"; : > "${P}/.swarm/events.tsv"
  sk_git init -q --bare "${ROOT}/origin.git"
  sk_git -C "${ROOT}/origin.git" symbolic-ref HEAD refs/heads/main
  sk_git -C "${P}" init -q
  sk_git -C "${P}" remote add origin "${ROOT}/origin.git"
  sk_git -C "${P}" commit -q --allow-empty -m init
  sk_git -C "${P}" push -q origin HEAD:refs/heads/main
  sk_git clone -q "${ROOT}/origin.git" "${SK_UP}" 2> /dev/null
  printf '#!/bin/sh\nD=%q\n' "${ROOT}/prs" > "${ROOT}/gh-stub"
  cat >> "${ROOT}/gh-stub" <<'SK_GH'
head=""; prev=""; for a in "$@"; do [ "${prev}" != --head ] || head="${a}"; prev="${a}"; done
case "$1 $2" in
  "pr list")
    [ -n "${head}" ] || { echo '[]'; exit 0; }
    p="${head#story/}"
    [ ! -e "${D}/${p}.sleep" ] || sleep 60
    [ ! -e "${D}/${p}.fail" ] || { echo "gh: HTTP 502" >&2; exit 1; }
    if [ -f "${D}/${p}.json" ]; then cat "${D}/${p}.json"; else echo '[]'; fi ;;
  *) echo "stub: no answer for gh $*" >&2; exit 1 ;;
esac
SK_GH
  cat > "${ROOT}/herdr-stub" <<'SK_HERDR'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[]}}' ;;
  "pane list") echo '{"result":{"panes":[]}}' ;;
  *) echo '{"result":{}}' ;;
esac
SK_HERDR
  cp "${BASH_SOURCE[0]%/*}/claude_stub.sh" "${ROOT}/bin/claude"
  chmod +x "${ROOT}/gh-stub" "${ROOT}/herdr-stub" "${ROOT}/bin/claude"
  FX_CWD="${P}"; FX_GH="${ROOT}/gh-stub"; FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" SWARM_REPORT_SECONDS=3600)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" status)
}

# p's branch moved past the child: `child: merge origin/story/p`.
fx_stacked_merge_parent() {
  sk_project; sk_parent p; sk_child child 'ok (on p)' p; sk_moves story/p
  FX_CALLS=("gh pr list --head story/p")
}

# p's PR merged and main moved past the child: `child: merge origin/main (p merged)`.
fx_stacked_parent_merged() {
  sk_project; sk_parent p; sk_child child 'ok (on p)' p; sk_pr p MERGED; sk_moves main
  FX_CALLS=("gh pr list --head story/p")
}

# p's PR closed unmerged: `child: lost story/p`.
fx_stacked_parent_closed() {
  sk_project; sk_parent p; sk_child child 'ok (on p)' p; sk_pr p CLOSED
  FX_CALLS=("gh pr list --head story/p")
}

# p's PR is open but origin lacks its branch: `child: lost story/p`.
fx_stacked_parent_branch_gone() {
  sk_project; sk_parent p; sk_child child 'ok (on p)' p
  sk_git -C "${SK_UP}" push -q origin --delete story/p
  FX_CALLS=("gh pr list --head story/p")
}

# The child stacked on q and left p out (stack_start's `; left p: ...` part). p's PR is open and its
# branch moved, but merging it would conflict, so no line names it, and q is in the child: no Stacked
# section.
fx_stacked_left_open() {
  sk_project; sk_parent p; sk_parent q
  sk_child child 'ok (on q; left p: conflicts with q in a.txt)' q; sk_moves story/p
  FX_CALLS=("gh pr list --head story/q" "gh pr list --head story/p")
}

# The left-out p's PR merged and main moved: it arrives through the base, `child: merge origin/main
# (p merged)`.
fx_stacked_left_merged() {
  sk_project; sk_parent p; sk_parent q
  sk_child child 'ok (on q; left p: conflicts with q in a.txt)' q; sk_pr p MERGED; sk_moves main
  FX_CALLS=("gh pr list --head story/q" "gh pr list --head story/p")
}

# gh fails on p's PR list: `child: could not check p`.
fx_stacked_gh_fails() {
  sk_project; sk_parent p; sk_child child 'ok (on p)' p; touch "${ROOT}/prs/p.fail"
  FX_CALLS=("gh pr list --head story/p")
}

# A parent name that is not a slug is never read: `child: could not check Bad!`, and p is in the child.
fx_stacked_bad_name() {
  sk_project; sk_parent p; sk_child child 'ok (on p Bad!)' p
  FX_CALLS=("gh pr list --head story/p")
}

# Origin lacks the child's branch, so its local branch is read: it lacks p's new head, `child: merge
# origin/story/p`.
fx_stacked_child_local() {
  sk_project; sk_parent p; sk_child child 'ok (on p)' p; sk_moves story/p
  sk_git -C "${SK_UP}" push -q origin --delete story/child
  FX_CALLS=("gh pr list --head story/p")
}

# Inside herdr, with no builder in herdr's agent list: `child: merge origin/story/p (no builder)`.
fx_stacked_no_builder() {
  sk_project; sk_parent p; sk_child child 'ok (on p)' p; sk_moves story/p
  ! tree_runs "${TREE}" _status-agents || sk_bin > /dev/null 2>&1 || true
  FX_ENV+=(HERDR_ENV=1 HERDR_PANE_ID=w1:lead)
  FX_CALLS=("herdr agent list" "gh pr list --head story/p")
}

# sk_builder <agent>... — inside herdr, whose agent list has each <agent> in the next pane from
# w1:p1, with a tab record of this project for w1:p1.
sk_builder() {
  local n=0 a list=""
  for a in "$@"; do n=$((n + 1)); list+="${list:+,}{\"name\":\"${a}\",\"agent_status\":\"working\",\"pane_id\":\"w1:p${n}\"}"; done
  echo "w1:p1 $1" > "${P}/.swarm/state/$1"
  # shellcheck disable=SC2016 # the stub's own sh expands $1 and $2
  { printf '#!/bin/sh\n[ "$1 $2" != "agent list" ] || { echo %q; exit 0; }\n' "{\"result\":{\"agents\":[${list}]}}"
    echo "echo '{\"result\":{}}'"; } > "${ROOT}/herdr-stub"
  FX_ENV+=(HERDR_ENV=1 HERDR_PANE_ID=w1:lead SWARM_WAIT_STARTED=1796600000)   # a fixed first-seen time in its pane file
  FX_CALLS=("herdr agent list" "gh pr list --head story/p")
}

# The child's builder is open in this project's pane: `child: merge origin/story/p`, with no builder note.
fx_stacked_builder_open() {
  sk_project; sk_parent p; sk_child child 'ok (on p)' p; sk_moves story/p
  sk_builder child
}

# The child's name is held in a pane no tab record of this project names: its builder is not open here.
fx_stacked_builder_elsewhere() {
  sk_project; sk_parent p; sk_child child 'ok (on p)' p; sk_moves story/p
  sk_builder other child
}

# herdr gives no agent list: whether the builder is open is unknown, so the line does not say it is gone.
fx_stacked_builder_unknown() {
  sk_project; sk_parent p; sk_child child 'ok (on p)' p; sk_moves story/p
  sk_builder child
  printf '#!/bin/sh\nexit 1\n' > "${ROOT}/herdr-stub"
}

# Two children in one repo: c1 on p (moved) and r (merged), c2 on q (merged). c1 gets both lines, and
# c2 the base line, the base looked up once for the repo.
fx_stacked_two_children() {
  sk_project; sk_parent p; sk_parent q; sk_parent r
  sk_child c1 'ok (on p r)' p r; sk_child c2 'ok (on q)' q
  sk_moves story/p; sk_pr q MERGED; sk_pr r MERGED; sk_moves main
  FX_CALLS=("gh pr list --head story/p" "gh pr list --head story/r" "gh pr list --head story/q")
}

# A deadline of 15 s, and the stub's pr list sleeping 60 s: the read is cut at the deadline,
# `child: could not check p`, the later sections are skipped, and the last line names `gh pr list`.
# A read due once the deadline has passed is named the same way without running, so the fixture names
# the call: a run that never started it is red (MISSING). 15 s, not 1, so status's own work before the
# read does not use up the deadline on a loaded host.
fx_stacked_deadline() {
  sk_project; sk_parent p; sk_child child 'ok (on p)' p; touch "${ROOT}/prs/p.sleep"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" SWARM_REPORT_SECONDS=15)
  FX_CALLS=("gh pr list --head story/p")
}
