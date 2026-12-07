---
kind: code
status: blocked
epic: port-board-pr
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/initproject/repo.go, internal/initproject/repo_test.go, internal/initproject/testdata/repo/, scripts/test-map.tsv:internal/initproject repo row]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: init's root check, origin's default branch, CI, gate, hook and commit step

Needs no story: the template list, the write funcs, the make check, the bounds and the env come from the caller. internal/initproject/repo.go (no package comment; its unexported names start with repo, so it compiles beside init-board-go in either order), rule for rule from bin/lib/lifecycle.sh. Check (init_check, :2496-2501): the toplevel from git rev-parse, the physical cwd and the project, with each die text. OriginHead (origin_head, :2515-2537): the cached origin/HEAD, else ls-remote --symref origin HEAD with GIT_TERMINAL_PROMPT=0, plus GIT_SSH_COMMAND='ssh -o BatchMode=yes' unless the caller's env or core.sshCommand names one; bounded by the ORIGIN_ASK_SECONDS the caller gives (none, without asking, when it is not positive); origin/<branch>, or none. CI (init_ci, :2543-2566): a workflow holding CI_MARK is left and its gate written if missing; other workflows are left, and the gate step printed as the template's lines from '- name: Skip a board-only change' up to before '- name: make check'; no origin branch means no CI; else ci.yml with @BRANCH@ filled once, and for a board outside the repo the gate's comment block, its if: line and fetch-depth: 0 dropped, as the sed drops them. Gate (init_gate): @BOARD@ filled once, then a newline. Hook (init_hook, :2580-2600): git rev-parse --git-path hooks/pre-commit; core.hooksPath set globally or locally; husky's own file; an equal or existing hook; else a new hook, its bytes the template filled and a newline, written with perm 0777 as chmod +x leaves it; the no-check-target line from the caller's make check. CommitStep (init_commit_step, :2603-2617): each path init names, the template list the caller gives included, that git does not track or has changed against HEAD. Templates are read from <home>/templates at run time, as bash reads them. No caller yet. scripts/test-map.tsv gains a row for this story's files.

**Done when:**
- (1) go test ./internal/initproject/ passes with each want recorded from the bash: not a repo, a subdirectory, another project; origin/HEAD cached, asked of a local bare origin, no origin, and a Repo whose ls-remote hits its bound (none); core.sshCommand set; a workflow init wrote, with and without its gate; other workflows (the printed step); a fresh repo with the gate, and with a board outside the repo (no gate lines); a hook already there and an equal one; core.hooksPath global, local and husky's; a fresh hook (the fake store records its bytes, last newline included, and perm 0777); no check target; the commit step after a first run, after a commit, and with a changed file. (2) On a worktree copy without .git, FAIL lines with the outside-board ci.yml keeping its fetch-depth line, with BatchMode set over a core.sshCommand, and with the husky path left under .husky/_/; the PR quotes them. (3) gofmt -l . prints nothing; go vet ./... and go test ./... pass.
