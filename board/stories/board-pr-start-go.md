---
kind: code
status: blocked
epic: port-board-pr
risk: high
port: true
depends_on: [next-epic-reads-go, base-port, readers-exit]
needs: next-epic-reads-go: internal/boardstate's WorktreeFor. base-port: internal/base's base read.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/boardpr/doc.go, internal/boardpr/deps.go, internal/boardpr/kind.go, internal/boardpr/kind_test.go, internal/boardpr/start.go, internal/boardpr/start_test.go, internal/boardpr/testdata/start/, scripts/test-map.tsv:internal/boardpr row]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: internal/boardpr's shared types, board-pr's name rule, kinds and start

Needs next-epic-reads-go's internal/boardstate.WorktreeFor and base-port's internal/base base read. risk high: start makes branches and worktrees. New rules package internal/boardpr. This story owns the package's shared names, which board-pr-done-go, board-pr-checks-go and board-pr-publish-go use and declare none of. doc.go holds the package comment. deps.go holds: Deps (Repo, CodeHost, Store, NetBound for calls that reach origin or GitHub, LocalBound for local git, Project, BoardInRepo, BoardRel, BoardPaths); Refusal (a die: its text, which main's board-pr:<step> line keeps, and the failing call's stderr, which the entry writes first, as bash lets it through); Bare (a set -e failure: the failing call's stderr and exit code, and no die line); and one bounded git helper and one bounded gh helper, each taking the bound for its kind of call. Rule for rule from bin/lib/lifecycle.sh: the name rule and the board-outside-the-repo refusal (:126-127). Kind, Names and KindLine are board_pr_kind, board_pr_names and board_pr_kind_line (:76-120): lower-cased, each run of bytes outside a-z and 0-9 one '-', '-' trimmed from both ends, README never a name. The worktree path comes from boardstate.WorktreeFor(project, '_board-'+name). Start (:131-143): the path resolved through RealPath so it never lands in the main checkout; refusals for an existing path, then an existing branch, then an origin branch; origin_has' rule (exit 0 yes, 2 no, anything else stops with 'cannot tell whether origin has'); the base read through internal/base, whose failure is Bare as under set -e; worktree add from origin/<base>, git's stdout sent to stderr; the path on stdout. Start, Done (board-pr-done-go) and Open (board-pr-switch) are the API finish-drop-go calls (Start(name), Open(name, title, body file)). Git runs through iface.Repo and gh through iface.CodeHost under the bound Deps gives. No caller yet: board-pr-switch wires it. Testdata recorded from the bash over git fixtures with a local bare origin and a gh stub; the PR shows that run. scripts/test-map.tsv gains the row for internal/boardpr/**, so the three stories that add files to the package after this one are mapped.

**Done when:**
- (1) go test ./internal/boardpr/ passes with each want recorded from the bash: a good name and each bad one; every kind (plan, agreement on an HLD and on an epic, retro file, finish, drop, hold, plan-hld-gaps naming no file, '2026-10-25-Big_Plan' made clean, README); start's refusals, and an existing path with an existing branch together (the path's refusal); a worktree path through a symlink into the main checkout; ls-remote exiting 2 (no) and 128 (cannot tell); a base read that fails (Bare: its stderr and exit, no die line). (2) On a worktree copy without .git, FAIL lines with Names keeping a trailing '-', with origin_has taking 128 as no, and with the branch check before the path check; the PR quotes them. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
