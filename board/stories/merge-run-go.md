---
kind: code
status: blocked
epic: port-merge
risk: high
port: true
depends_on: [lead-pr-merge-route, readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr]
needs: lead-pr-merge-route: the --lead route's place in the order.; the epics this one waits on (readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/run.go, internal/merge/run_test.go]
estimate_lines: 280
easy: false
---

# Go that nothing runs: the order of merge's steps on each route, with one refusal path

Needs lead-pr-merge-route: the --lead route's place in the order. Planned ahead of its dependency epics (the user, 2026-12-04 and 2026-12-06): it waits on them and the epics before them. risk high: the order is a rule; a check moved after the merge is a check lost. internal/merge/run.go: Run(ctx, args, steps) runs merge_pr's steps in its order, each step a func field of Steps. The order: parse, caller, PR read, pin, money hold under agent, lookup or own checks, release check (--release), costs note, pull-forward for an earlier base-merged head (story), head check, story files (story), epic guard (not --release), dropped-lines hold (not --release), the grant step under human (not --release), the --board costs check, the method read, the admin check or queue read, board ready (--board), minor note (story), then the queue or direct branch, then the wait and the route's tail (merge-after-go's on the story route, merge-after-routes-go's on the others). Each Steps field is a func of plain types, and the switch closes over each step's Go, so this file uses no type another story here adds. The method read and the admin or queue choice are here, rule for rule: ci_gate methods (internal/merge/methods.go, in process) gives squash, merge or rebase, with its three refusals (below); merge_admin = on runs ci_gate admin; otherwise ci_gate queue, refusing `could not read whether <base> has a merge queue: <why>`. Every refusal takes one path: it records `merge <target> <why>` with hold=<kind> when set, frees the lock, then dies `merge: <why>` with exit 1 (merge_fail). Package rules shared by this epic's parallel internal/merge stories: every package-level name this story adds starts with `run` (or its exported form), so no two of them declare one name; a refusal goes back as a plain string and a hold kind as a string, for merge-run-go's one refusal path; a line for events.tsv goes through a recorder func passed in (record_event's fields in order), never formatted here; every input from another package is a func whose signature holds only strings, []string, []byte, ints, bools and error, the shape the merge-wire-* stories give, called in bash's order and only where bash calls it.

Re-read (2026-12-21, reread-port-merge, main bbcd54de1): merge_pr is bin/lib/merge.sh:1207-1566 and merge_fail :693. The order on main gained five steps since the plan, and two steps changed:
- the claim, right after the caller check (merge-route-go's; #1736, :1227);
- port_unlisted, right after the minor note, on the story route (merge-holds-go's; #2525, :1379);
- the draft check on every route, after port_unlisted and before either branch (#1971, :1383): `_pr-ready --merge <head> <url>` (cmd/swarm/pr_ready.go) marks a draft ready and fails, so this run merges nothing, and refuses with its line too while a review bot's thread is open. Its failure refuses with its line, or `_pr-ready failed on <url>, so whether it is a draft is unknown` when it said nothing. A func here, which merge-switch fills from pr_ready.go's merge form;
- in the queue branch, the look before the lock and the red-base step after it (merge-queue-go's), and in the direct branch the red-base step after the rounds (merge-direct-go's);
- the method read is `ci_gate methods` (internal/merge/methods.go; #1950, :1355-1360), its read made again on the network as net_read makes one. Three refusals: every try on the network gives `gh cannot read <repo>'s merge methods: <line>; run swarm.sh merge again`, any other failure `gh cannot read <repo>'s merge methods: <why, less error >`, and an empty answer `<repo> allows no merge method`;
- the one refusal path also releases the claim (merge_release, :1002-1006) after it frees the lock and the epic guard's file list.

**Done when:**
- Go tests through stub steps that record their calls: the order on the story, --board, --release and --lead routes, under merge = agent and human, merge_admin on and off, queued and direct; a refusal at each step stops every later step and gives one merge line and exit 1; a hold carries its field; the lock is freed on every refusal after it is taken; each method answer and the no-method refusal.
- Each goes red on a worktree copy without .git with one rule broken (the epic guard after the grant, the dropped-lines hold run on --release, the lock kept on a refusal); the PR quotes the FAIL lines.
- The order tests include the claim, port_unlisted, the draft check and the red-base step at their places on each route; the draft check's refusal with its line and with none; the method read's three refusals; and a refusal after the claim releasing it. Each goes red on a worktree copy without .git with its rule broken (the draft check after the merge call, the claim kept on a refusal); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
