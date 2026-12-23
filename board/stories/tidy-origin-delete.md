---
kind: code
status: blocked
epic: after-ports-tidy
risk: high
depends_on: [stage3-exit]
needs: "stage3-exit: nothing here merges before the last port patch (HLD:484; docs/reference-merging.md:1721)"
touches: ["cmd/swarm/tidy.go:runTidy", "cmd/swarm/tidy_origin.go", "cmd/swarm/tidy_origin_test.go", "internal/tidy/origin.go", "internal/tidy/origin_test.go", "internal/boardpr/done.go:donePRs", "internal/drive/tidy_test.go:TestKindTidyArgs", "tests/tidy_origin_test.sh", "scripts/test-map.tsv", "docs/reference-lead.md:swarm.sh tidy --delete-origin", "bin/swarm.sh:usage: tidy --delete-origin", "commands/swarm.md:board-pr done, merged branches on origin", "AGENTS.md:Commands tidy --delete-origin", "docs/port/exit-codes.tsv", "scripts/allow/stage-<n>/tidy-origin-delete.md"]
estimate_lines: 300
easy: false
---

# tidy --delete-origin, typed only, deletes a board/* or release/v* branch on origin once its PR ended at its tip and nothing is stacked on it

Needs stage3-exit (HLD:484).

`swarm.sh tidy --delete-origin` is typed by the user or the lead. The drive never runs it.
- It takes nothing after it: a call with more dies, as `--board` does (cmd/swarm/tidy.go:58).
- The flag anywhere but first dies too, naming the flag. Today runTidy reads only args[0] (:48), so `tidy --yes --delete-origin` would run `tidy --yes` and delete nothing. Every other form reads as it does today.
- It refuses a call from an agent's session (SWARM_AGENT or SWARM_GH_CALLER set) before any git or gh call, as `lead` does (cmd/swarm/lead_cmd.go:113-114). It reuses lead_cmd.go's leadCmdEnvAgent and leadCmdEnvGhCaller constants (:30-33), so the new file names no SWARM_ variable and tests/port_swarm_names_test.sh holds with no new row. The guard does not refuse it, so an agent that clears those variables could run it. The PR body says so and cites `lead --take-back` as the precedent. The lease and the ended-PR rule bound what such a run can delete.
- Its branch in runTidy comes before the herdr check, as `--board`'s does. It runs no Panes, no Worktrees and no herdr call, and needs no HERDR_ENV.

The run:
- One bounded `git ls-remote --heads origin` lists origin's `board/*` and `release/v*` heads. story/* branches are never read.
- A failed ls-remote says so, deletes nothing, makes no gh call and exits non-zero.
- A rate-limit answer on any read stops the run at once: it deletes nothing more, names how many branches it left unread, and exits non-zero. A second run at the same time is harmless, since each delete is a lease push.
- For each branch, one `gh pr list -R <repo> --head <b> --state all --json state,headRefOid` read, as board-pr done reads it (internal/boardpr/done.go:125).
- Then one `gh pr list -R <repo> --base <b> --state open --json number` read. An open PR on that base keeps the branch as stacked.
- It deletes with `git push -q --force-with-lease=refs/heads/<b>:<tip> origin --delete <b>`, as doneRemove does (done.go:253), with the tip ls-remote gave. It does so only when a PR on the tip is MERGED or CLOSED, none is open on the branch, and none is stacked on it. A tip that moved since is then refused by git, and the branch is kept and named with git's first line.
- A `--head` read that fails, or a `--base` read that fails or gives anything but a JSON list, keeps the branch and names which read failed. A failed read never reads as "nothing open" or "nothing stacked".
- A branch with no PR on its tip is kept, named as such.

The shared judge: board-pr done's rule (donePRs, internal/boardpr/done.go:124-141) gives OPEN when any PR on the branch is open, else the states of the PRs on the tip.
Move only that pure judge, from decoded PRs and a tip to OPEN or the states, into a small exported function in internal/tidy/origin.go. donePRs and this flag both call it.
Each caller keeps its own gh read and its own wording: board-pr's `board-pr: ...` refusals stay as they are.
Do not export donePRs or build a boardpr.Deps in tidy. internal/boardpr pulls in internal/merge, internal/release and about 35 module packages (go list -deps), while internal/tidy imports neither boardpr nor merge.
On main, boardpr already imports every package internal/tidy imports (base, boardstate, clock, frontmatter, graph and iface), so importing tidy costs it next to nothing.

Each gh and git start has a bound, as board-pr's NetBound does.
The gh reads run only on the typed flag, and .swarm/gh-calls.tsv logs them with the via `swarm.sh tidy` (HLD:373).
Output:
- one line per branch: `deleted <b> (its PR <state> at tip <short>)` or `kept <b>: <why>`
- then `deleted <n> of <m> board and release branches on origin`
- with none on origin, `no board/* or release/v* branch on origin`, so a zero says what it means
It exits 1 for a refusal, a failed ls-remote, or any branch whose read or push failed, once it has gone through every branch. Otherwise it exits 0.
It logs no events.tsv line: bash's rule logs `tidy` only for `tidy --yes` (bin/swarm.sh:1296).

The drive never holds the flag: KindTidy's Args are `[tidy --yes]` (internal/drive/plan.go:59-60).
tidy-stop-lead adds internal/drive/tidy_test.go:TestKindTidyArgs, which pins exactly that. If this story merges first, add that one test here as it describes, and tidy-stop-lead keeps it. Either way there is one such test.

Docs, in this PR:
- a new **`swarm.sh tidy --delete-origin`** block in docs/reference-lead.md at its sorted place, right after **`swarm.sh tidy --board`**.
- a new usage line in bin/swarm.sh right after the `tidy --board` line (:37).
- one new line in commands/swarm.md after the `board-pr done` text (:52-54). When a board or release branch is left on origin after its PR ended, such as one whose worktree the drive's tidy removed, the lead runs `swarm.sh tidy --delete-origin` once, and tells the user what it kept.
- its own line in AGENTS.md's Commands list, right after the `swarm.sh tidy --board` line.
- its tidy 1 rows in docs/port/exit-codes.tsv.

The usage text is in the diff run's fixtures, so add scripts/allow/stage-<n>/tidy-origin-delete.md naming those lines, with n read from scripts/stage-from.txt at build time.

**Done when:**
- A gh stub that answers the third branch's read with a rate-limit error: the run deletes only what it settled before, names the count it left, and exits non-zero.
- tests/tidy_origin_test.sh has a bare origin and a gh stub that logs each call. board/a (MERGED at its tip) and board/b (CLOSED at its tip) are deleted on origin. These are kept, each named with its reason:
  - board/c, which has an open PR
  - release/v1.0.0, whose merged PR's head is not origin's tip
  - board/d, merged, with an open PR whose base is board/d
  - board/e, whose `--head` read fails
  - board/f, whose `--head` read passes but whose `--base` read fails, and board/f2, whose `--base` read gives text that is no JSON
  - board/g, merged at its tip, which the gh stub's `--base` read pushes a new commit to, so the lease refuses the delete
- story/h is still on origin, and no gh call names it.
- A run whose ls-remote fails exits non-zero, deletes nothing, makes no gh call and says ls-remote failed.
- A call with SWARM_AGENT set, and one with SWARM_GH_CALLER set, exit non-zero before any git or gh call. So do `tidy --delete-origin x`, `tidy --yes --delete-origin` and `tidy x --delete-origin`, with no git push and no gh call.
- With HERDR_ENV unset, `tidy --delete-origin` runs, makes no herdr call, closes no pane and leaves a removable worktree in place.
- Plain `tidy` and `tidy --yes` make no ls-remote and no `--state all` call (the stub logs).
- A Go table test of the judge (internal/tidy/origin_test.go): any open PR gives OPEN, and the states of the PRs on the tip come joined. With no PR on the tip, it gives none. board-pr done's existing tests pass unchanged.
- `go list -deps ./internal/tidy` holds neither internal/boardpr nor internal/merge.
- internal/drive/tidy_test.go:TestKindTidyArgs is on the branch and fails when KindTidy.Args() is anything but `[tidy --yes]`.
- Each new test goes red with its rule broken, proved in a worktree copy without .git, and the PR quotes the FAIL lines. Dropping the stacked check turns board/d red. Reading a failed `--base` read as nothing stacked turns board/f red. Leasing on a tip read again just before the push turns board/g red.
- tests/port_swarm_names_test.sh and tests/doc_check_test.sh pass, and the diff run passes with the allow entry.
- `gofmt -l .` prints nothing. go vet ./..., errcheck, go test ./..., the layer checks and scripts/select-tests.sh --run pass.
