# shellcheck shell=bash
# diff_fixtures_board_pr.sh — tests/diff_run.sh's fixtures for swarm.sh board-pr (cmd/swarm/board_pr.go and
# internal/boardpr; an older tree's board_pr, bin/lib/lifecycle.sh): start, open and done, their refusals,
# a split's critic check, a board at the project's root, done's critic rule for a closed plan PR, and
# open's kind line for each kind of name.
# Each fixture's command but fx_board_pr_body's is one script, ${ROOT}/run.sh, that runs the tree's board-pr
# steps in turn from the main checkout. diff_run.sh's snapshot leaves out every .git, so after each step the
# script prints its exit, stdout, stderr and new events.tsv lines, then the board/* branches here, git
# worktree list --porcelain with its paths made relative to the fixture root, and origin's board/*
# branches. origin is a local bare repo; gh is ${ROOT}/gh-stub, which lists the PRs a step wrote to
# ${ROOT}/fx/prs/board-<name> (none without it) and creates ${BPF_URL}.
# fx_board_pr_body, for tests/nopy_list.txt, runs the steps with no swarm.sh around them, as its own start
# runs awk.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# Every commit has this date, so its SHA is the same in each run and on each tree.
BPF_GIT_DATE="2026-11-19T12:00:00Z"
# The git settings a commit needs, as NAME=value words: no user config, a fixed author and date.
BPF_GIT_ENV=(GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t
  GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t "GIT_AUTHOR_DATE=${BPF_GIT_DATE}" "GIT_COMMITTER_DATE=${BPF_GIT_DATE}")
BPF_URL=https://github.com/o/r/pull/9

# bpf_git <args>... — git in the fixture's build with BPF_GIT_ENV.
bpf_git() { env "${BPF_GIT_ENV[@]}" git -c init.defaultBranch=main "$@"; }

# bpf_project <config line>... — a project at ${ROOT}/proj with those config lines, its board's story
# a.md and README.md under board/, plus every file the fixture wrote under ${ROOT}/proj before this
# call, all in one commit on origin's main (${ROOT}/origin.git). Then ${ROOT}/run.sh's prelude (the
# step functions below) and the fixture's settings; the fixture appends its steps to run.sh.
bpf_project() {
  local p="${ROOT}/proj"
  mkdir -p "${p}/.claude/swarm" "${p}/board/stories" "${ROOT}/fx/prs"
  printf '%s\n' "$@" > "${p}/.claude/swarm/config"
  echo .swarm/ > "${p}/.gitignore"
  echo '# Stories' > "${p}/board/stories/README.md"
  printf -- '---\nkind: code\nstatus: ready\n---\n\n# a\n' > "${p}/board/stories/a.md"
  git init -q --bare "${ROOT}/origin.git"; git -C "${ROOT}/origin.git" symbolic-ref HEAD refs/heads/main
  bpf_git -C "${p}" init -q; bpf_git -C "${p}" remote add origin "${ROOT}/origin.git"
  bpf_git -C "${p}" add -A; bpf_git -C "${p}" commit -q -m init; bpf_git -C "${p}" push -q origin HEAD:refs/heads/main
  bpf_git -C "${p}" fetch -q origin
  echo "The board edit." > "${ROOT}/body.md"
  cat > "${ROOT}/gh-stub" <<'BPF_GH'
#!/bin/sh
# The PRs on the branch --head names, from fx/prs/<branch with / as ->, or none.
FX="$(dirname "$0")/fx"
case "$1 $2" in
  "pr list") h=""; prev=""; for a in "$@"; do [ "${prev}" != --head ] || h="${a}"; prev="${a}"; done
             f="${FX}/prs/$(echo "${h}" | tr / -)"; if [ -f "${f}" ]; then cat "${f}"; else echo '[]'; fi ;;
  "pr create") echo https://github.com/o/r/pull/9 ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
BPF_GH
  chmod +x "${ROOT}/gh-stub"
  # A git that fails each fetch, for open's base fetch; step runs swarm.sh with it while BPF_PATH names it.
  mkdir -p "${ROOT}/gitwrap"
  printf '#!/bin/sh\ncase " $* " in *" fetch "*) echo "fatal: could not read from remote" >&2; exit 128 ;; esac\nexec %q "$@"\n' \
    "$(command -v git)" > "${ROOT}/gitwrap/git"
  chmod +x "${ROOT}/gitwrap/git"
  printf '#!/usr/bin/env bash\nSW=%q P=%q R=%q RR=%q URL=%q\n' "${TREE}/bin/swarm.sh" "${p}" "${ROOT}" \
    "$(cd "${ROOT}" && pwd -P)" "${BPF_URL}" > "${ROOT}/run.sh"
  cat >> "${ROOT}/run.sh" <<'BPF_RUN'
set -u
# rel — stdin with the fixture root, as given and as pwd -P prints it, cut from each path.
rel() { sed -e "s#${RR}/##g" -e "s#${R}/##g"; }
# state — the board/* branches here, the worktrees and origin's board/* branches.
state() {
  echo "branches:"; git -C "${P}" branch --list 'board/*' | sed 's/^/  /'
  echo "worktrees:"; git -C "${P}" worktree list --porcelain | rel | sed 's/^/  /'
  echo "origin:"; git -C "${P}" ls-remote origin 'refs/heads/board/*' | sed 's/^/  /'
}
# step <label> <board-pr args>... — run board-pr from the main checkout, run.sh's cwd (with BPF_PATH, when set, first
# on PATH) and print its exit, stdout, stderr and events.tsv lines (command, target, outcome without
# its key=value tail), then state.
step() {
  local label="$1" n=0 rc=0; shift
  [[ ! -f "${P}/.swarm/events.tsv" ]] || n="$(wc -l < "${P}/.swarm/events.tsv")"
  echo "== ${label}: board-pr $*"
  PATH="${BPF_PATH:-}${BPF_PATH:+:}${PATH}" bash "${SW}" board-pr "$@" > "${R}/fx/out" 2> "${R}/fx/err" || rc=$?
  echo "exit ${rc}"; sed 's/^/out: /' "${R}/fx/out"; sed 's/^/err: /' "${R}/fx/err"; rm -f "${R}/fx/out" "${R}/fx/err"
  [[ ! -f "${P}/.swarm/events.tsv" ]] || tail -n "+$((n + 1))" "${P}/.swarm/events.tsv" \
    | awk -F'\t' '{ o = $5; i = index(o, " ~~ "); if (i) o = substr(o, 1, i - 1); print "event: " $2 " " $3 " " o }'
  state
}
# pr <name> <state> [sha] — the one PR the gh stub lists on board/<name> from now on: <state>, its head
# board/<name>'s tip or <sha>.
pr() {
  printf '[{"state":"%s","url":"%s","headRefOid":"%s"}]\n' "$2" "${URL}" "${3:-$(git -C "${P}" rev-parse "board/$1")}" \
    > "${R}/fx/prs/board-$1"
}
# wt <name> — board PR <name>'s worktree.
wt() { echo "${R}/proj-wt/_board-$1"; }
# mtime <path> <epoch seconds, fractions too> — set <path>'s access and change times.
mtime() { perl -MTime::HiRes=utime -e 'utime($ARGV[1], $ARGV[1], $ARGV[0]) or die "utime $ARGV[0]: $!\n"' "$1" "$2"; }
BPF_RUN
  # The tree's binary is built here, where a git checkout builds it, so the command does not spend its
  # time on the build.
  # shellcheck disable=SC2016 # the inner bash expands $1
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
  FX_GH="${ROOT}/gh-stub"; FX_CWD="${p}"; FX_ENV=("${BPF_GIT_ENV[@]}")
  FX_CMD=(bash "${ROOT}/run.sh")
}

# A full cycle: start, an edit, open with commit_trailers set and a brief naming two trailers (one also
# in commit_trailers), a second open that pushes to the PR the first opened, and done once it merged.
# Each open's commit message is read back with git log.
fx_board_pr_cycle() {
  mkdir -p "${ROOT}/proj/.claude/swarm"
  cat > "${ROOT}/proj/.claude/swarm/brief.md" <<'BRIEF'
End every commit with these trailers:

Co-Authored-By: Lead Bot <lead@example.com>
Reviewed-By: Rev Bot <rev@example.com>
BRIEF
  bpf_project 'board_dir = board' 'commit_trailers = Co-Authored-By: Lead Bot <lead@example.com>'
  cat >> "${ROOT}/run.sh" <<'BPF_STEPS'
step start start x
echo changed > "$(wt x)/board/stories/a.md"
step open open x "Board edit" "${R}/body.md"
echo "message:"; git -C "$(wt x)" log -1 --format=%B | sed 's/^/  /'
pr x OPEN; echo more > "$(wt x)/board/stories/README.md"
step "a second open" open x "Board edit" "${R}/body.md"
echo "message:"; git -C "$(wt x)" log -1 --format=%B | sed 's/^/  /'
pr x MERGED
step "done once merged" done x
BPF_STEPS
  FX_CALLS=("gh pr list" "gh pr create")
}

# Each refusal, with its stderr, exit and events line, and one open that passes the path checks under
# board_dir = docs.
fx_board_pr_refusals() {
  mkdir -p "${ROOT}/outside-board/stories"
  bpf_project 'board_dir = board'
  cat >> "${ROOT}/run.sh" <<'BPF_STEPS'
step "a bad step" frob x
step "a bad step and a bad name" frob Bad_Name
step "a bad name" start Bad_Name
cp "${P}/.claude/swarm/config" "${R}/fx/config"; echo 'board_dir = ../outside-board' > "${P}/.claude/swarm/config"
step "a board outside the repo" start x
cp "${R}/fx/config" "${P}/.claude/swarm/config"
git -C "${P}" branch -q board/y origin/main
step "start over an existing branch with no worktree" start y
git -C "${P}" branch -q -D board/y
step start start x
step "start over an existing worktree" start x
step "open with three arguments" open x "Board edit"
step "open with an empty title" open x "" "${R}/body.md"
step "open with a missing body file" open x "Board edit" "${R}/no-body.md"
git -C "${P}" worktree add -q -b other/w "$(wt w)" origin/main
step "open on a worktree off board/w, its body file missing too" open w "Board edit" "${R}/no-body.md"
BPF_PATH="${R}/gitwrap" step "open whose base fetch fails" open x "Board edit" "${R}/body.md"
step "open with nothing changed" open x "Board edit" "${R}/body.md"
echo out > "$(wt x)/a-outside.txt"; echo q > "$(wt x)/board/stories/a\"b.md"
step "a path outside the board before a quoted path" open x "Board edit" "${R}/body.md"
rm "$(wt x)/a-outside.txt"
step "a quoted path alone" open x "Board edit" "${R}/body.md"
rm "$(wt x)/board/stories/a\"b.md"; echo changed > "$(wt x)/board/stories/a.md"
step open open x "Board edit" "${R}/body.md"
pr x CLOSED; echo again > "$(wt x)/board/stories/a.md"
step "open after the PR closed" open x "Board edit" "${R}/body.md"
pr x OPEN
step "done with the PR open" done x
pr x CLOSED
step "done with uncommitted changes" done x
echo 'board_dir = docs' > "${P}/.claude/swarm/config"
step "start under board_dir = docs" start n
mkdir -p "$(wt n)/docs"; echo notes > "$(wt n)/docs/notes.md"
step "docs/notes.md under board_dir = docs" open n "Notes" "${R}/body.md"
BPF_STEPS
  FX_CALLS=("gh pr list" "gh pr create")
}

# A large epic's split (scope-big leaves big at status: split): open refuses with no critic file, a
# findings that is not a list, a critic older than the worktree's .git, and one with .git's exact
# mtime; then one later than .git within the same second; one a second newer passes and writes
# split-pr; a second open keeps split-pr's first day.
fx_board_pr_split() {
  mkdir -p "${ROOT}/proj/board/epics"
  printf -- '---\nstatus: active\nagreed: 2026-01-01\n---\n\n# big\n' > "${ROOT}/proj/board/epics/big.md"
  bpf_project 'board_dir = board'
  cat >> "${ROOT}/run.sh" <<'BPF_STEPS'
C="${P}/.swarm/big/split-critic.json"; G="$(wt scope-big)/.git"
step start start scope-big
printf -- '---\nstatus: split\ndepends_on: []\n---\n\n# big\n' > "$(wt scope-big)/board/epics/big.md"
printf -- '---\nstatus: active\nparent: big\ndepends_on: []\n---\n\n# big-a\n' > "$(wt scope-big)/board/epics/big-a.md"
mtime "${G}" 1767225600.2
step "no critic file" open scope-big "Split big" "${R}/body.md"
mkdir -p "${P}/.swarm/big"; echo '{"findings": "none"}' > "${C}"
step "findings that is not a list" open scope-big "Split big" "${R}/body.md"
echo '{"findings": []}' > "${C}"; mtime "${C}" 1577836800
step "a critic older than the worktree" open scope-big "Split big" "${R}/body.md"
touch -r "${G}" "${C}"
step "a critic with .git's exact mtime" open scope-big "Split big" "${R}/body.md"
mtime "${C}" 1767225600.7
step "a critic later than .git in the same second" open scope-big "Split big" "${R}/body.md"
if [[ -f "${P}/.swarm/big/split-pr" ]]; then echo "split-pr: written"; rm "${P}/.swarm/big/split-pr"; else echo "split-pr: none"; fi
mtime "${C}" 1767225601.2
step "a critic a second newer" open scope-big "Split big" "${R}/body.md"
echo "split-pr:"; sed "s/^$(date +%F)	/<today>	/" "${P}/.swarm/big/split-pr" | sed 's/^/  /'
printf '2026-01-01\t%s\n' "${URL}" > "${P}/.swarm/big/split-pr"; pr scope-big OPEN
step "a second open" open scope-big "Split big" "${R}/body.md"
echo "split-pr:"; sed 's/^/  /' "${P}/.swarm/big/split-pr"
BPF_STEPS
  FX_CALLS=("gh pr list" "gh pr create")
}

# A board at the project's root (board_dir = .): a file beside the board's paths (Board.base.py) is
# refused, naming them; the board path alone opens.
fx_board_pr_root() {
  mkdir -p "${ROOT}/proj/stories"
  echo '# Stories' > "${ROOT}/proj/stories/README.md"
  bpf_project 'board_dir = .'
  cat >> "${ROOT}/run.sh" <<'BPF_STEPS'
step start start r
echo changed > "$(wt r)/stories/README.md"; echo 'print(1)' > "$(wt r)/Board.base.py"
step "a board path and Board.base.py" open r "Root edit" "${R}/body.md"
rm "$(wt r)/Board.base.py"
step "the board path alone" open r "Root edit" "${R}/body.md"
BPF_STEPS
  FX_CALLS=("gh pr list" "gh pr create")
}

# done on a plan PR closed unmerged removes its critic.json when that is no newer than the branch's tip
# commit, and keeps one a second newer; a merged plan PR and a closed finish PR keep theirs.
fx_board_pr_done_plan() {
  bpf_project 'board_dir = board'
  cat >> "${ROOT}/run.sh" <<'BPF_STEPS'
# cycle <name> <file> <state> <critic> <seconds past the tip> — start, add <file>, open, mark the PR
# <state>, write .swarm/<critic>/critic.json that many seconds past the tip's commit time, then done.
cycle() {
  local ct
  step "start $1" start "$1"
  mkdir -p "$(dirname "$(wt "$1")/$2")"; printf -- '---\nstatus: draft\n---\n\n# %s\n' "$1" > "$(wt "$1")/$2"
  step "open $1" open "$1" "Plan" "${R}/body.md"
  pr "$1" "$3"; ct="$(git -C "${P}" log -1 --format=%ct "board/$1")"
  mkdir -p "${P}/.swarm/$4"; echo '{"findings": []}' > "${P}/.swarm/$4/critic.json"; mtime "${P}/.swarm/$4/critic.json" "$((ct + $5))"
  step "done $1 ($3, critic $5 s past the tip)" done "$1"
  if [[ -f "${P}/.swarm/$4/critic.json" ]]; then echo "critic $4: kept"; else echo "critic $4: removed"; fi
}
cycle plan-h1 board/hld/h1.md CLOSED h1 0
cycle plan-h2 board/hld/h2.md CLOSED h2 1
cycle plan-h3 board/hld/h3.md MERGED h3 0
cycle finish-s board/stories/README.md CLOSED s 0
BPF_STEPS
  FX_CALLS=("gh pr list" "gh pr create")
}

# start and open for one name of each kind, so open's kind line on stderr is in the run: plan (plan-<hld>,
# scope-<epic>), agreement (agree-<hld>, agree-<epic>), retro file (retro-<x>), finish (finish-, drop-),
# hold (hold-), and story-scope edit (plan-hld-gaps, which names no HLD, and edit-a).
fx_board_pr_kinds() {
  bpf_project 'board_dir = board'
  cat >> "${ROOT}/run.sh" <<'BPF_STEPS'
# kind <name> <file> — start <name>, write <file> in its worktree, open it.
kind() {
  step "start $1" start "$1"
  mkdir -p "$(dirname "$(wt "$1")/$2")"; printf -- '---\nstatus: draft\n---\n\n# %s\n' "$1" > "$(wt "$1")/$2"
  step "open $1" open "$1" "Kind $1" "${R}/body.md"
}
kind plan-h board/hld/h.md
kind scope-e board/epics/e.md
kind agree-ah board/hld/ah.md
kind agree-ae board/epics/ae.md
kind retro-v1 board/retros/v1.md
kind finish-a board/stories/README.md
kind drop-a board/stories/README.md
kind hold-a board/stories/README.md
kind plan-hld-gaps board/stories/README.md
kind edit-a board/stories/README.md
BPF_STEPS
  FX_CALLS=("gh pr list" "gh pr create")
}

# The body of fx_board_pr_body: bpr, which its prelude defines, through each step, with builtins and git
# alone, so the programs tests/nopy_list.txt bars can only be the steps' own. It prints each step's exit,
# stdout, stderr, and the board/* branches here and on origin after it.
# shellcheck disable=SC2016 # the script expands its own variables
BPF_BODY='
wt() { echo "${R}/proj-wt/_board-$1"; }
step() {
  local label="$1" rc=0; shift
  bpr "$@" > "${R}/fx/out" 2> "${R}/fx/err" || rc=$?
  echo "== ${label}: exit ${rc}"; printf "%s\n" "$(< "${R}/fx/out")" "$(< "${R}/fx/err")"
  git -C "${P}" branch --list "board/*"; git -C "${P}" ls-remote origin "refs/heads/board/*"
}
pr() { printf "[{\"state\":\"%s\",\"url\":\"%s\",\"headRefOid\":\"%s\"}]\n" "$2" "${URL}" "$(git -C "${P}" rev-parse "board/$1")" > "${R}/fx/prs/board-$1"; }
step "start" start x
echo changed > "$(wt x)/board/stories/a.md"
step "open" open x "Board edit" "${R}/body.md"
git -C "$(wt x)" log -1 --format=%B
pr x MERGED
step "done once merged" done x
step "start a split" start scope-big
printf -- "---\nstatus: split\ndepends_on: []\n---\n\n# big\n" > "$(wt scope-big)/board/epics/big.md"
printf -- "---\nstatus: active\nparent: big\ndepends_on: []\n---\n\n# big-a\n" > "$(wt scope-big)/board/epics/big-a.md"
mkdir -p "${P}/.swarm/big" "${P}/.swarm/h1"; echo "{\"findings\": []}" > "${P}/.swarm/big/split-critic.json"
touch -t 203001010000 "${P}/.swarm/big/split-critic.json"
step "open a split with a critic" open scope-big "Split big" "${R}/body.md"
IFS="	" read -r day url < "${P}/.swarm/big/split-pr"; echo "split-pr: ${day:+<today>} ${url}"; : > "${P}/.swarm/big/split-pr"
step "start a plan" start plan-h1
mkdir -p "$(wt plan-h1)/board/hld"; printf -- "---\nstatus: draft\n---\n\n# h1\n" > "$(wt plan-h1)/board/hld/h1.md"
step "open a plan" open plan-h1 "Plan h1" "${R}/body.md"
pr plan-h1 CLOSED; echo "{\"findings\": []}" > "${P}/.swarm/h1/critic.json"; touch -t 202001010000 "${P}/.swarm/h1/critic.json"
step "done on a closed plan" done plan-h1
if [[ -e "${P}/.swarm/h1/critic.json" ]]; then echo "critic: kept"; else echo "critic: removed"; fi
'

# The three steps with no swarm.sh around them: start, open and done on a plain name, start and open on a
# split with its critic, and start, open and done on a plan PR that closed, whose critic.json goes. A tree
# with the marker runs its binary's entry, with the SWARMDEV_ frame set here. An older one runs its
# bash board_pr, from a copy of its swarm.sh less the last line, which calls main, so neither side logs an
# event; it gets its PATH back once sourced, so its gh is the fixture's too, not bin/gh-shim's.
fx_board_pr_body() {
  local p="${ROOT}/proj" old="${ROOT}/old" trailer="Co-Authored-By: Lead Bot <lead@example.com>" prelude run=()
  mkdir -p "${p}/board/epics"
  printf -- '---\nstatus: active\nagreed: 2026-01-01\n---\n\n# big\n' > "${p}/board/epics/big.md"
  bpf_project 'board_dir = board' "commit_trailers = ${trailer}"
  if tree_runs "${TREE}" board-pr; then
    FX_ENV+=(SWARMDEV_HOME="${TREE}" SWARMDEV_PROJECT="${p}" SWARMDEV_BOARD="${p}/board" SWARMDEV_BOARD_REL=board/
      SWARMDEV_BOARD_IN_REPO=1 SWARMDEV_BOARD_PATHS=board/stories/ SWARMDEV_PROJECT_BRIEF="${p}/.claude/swarm/brief.md"
      "SWARMDEV_CFG_commit_trailers=${trailer}")
    # shellcheck disable=SC2016 # the script expands its own names
    prelude='BPR=("$@"); bpr() { "${BPR[@]}" "$@"; }'
    run=("$(config_bin)" board-pr)
  else
    mkdir -p "${old}/internal/agentenv"
    cp -R "${TREE}/bin" "${old}/"
    # agents.sh reads the agents' environment lists from here; a tree from before the file holds them itself.
    [[ ! -f "${TREE}/internal/agentenv/lists.txt" ]] || cp "${TREE}/internal/agentenv/lists.txt" "${old}/internal/agentenv/"
    sed '$d' "${TREE}/bin/swarm.sh" > "${old}/bin/swarm.sh"
    FX_ENV+=(SWARMDEV_BIN="$(config_bin)")
    # shellcheck disable=SC2016 # the script expands its own names
    printf -v prelude 'FX_PATH="${PATH}"; source %q; PATH="${FX_PATH}"; set +euo pipefail\nbpr() { (set -euo pipefail; board_pr "$@"); }' "${old}/bin/swarm.sh"
  fi
  printf '%s\nR=%q P=%q URL=%q\n%s' "${prelude}" "${ROOT}" "${p}" "${BPF_URL}" "${BPF_BODY}" > "${ROOT}/body.sh"
  FX_CMD=(bash "${ROOT}/body.sh" ${run[@]+"${run[@]}"})
  FX_CALLS=("gh pr list" "gh pr create"); FX_EXPECT="${BPF_URL}"
}
