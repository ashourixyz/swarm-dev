---
kind: code
status: blocked
epic: merge-asked
risk: high
depends_on: [stage3-exit, asked-plugin-refusal, asked-guard]
needs: "asked-plugin-refusal: RunSteps' Asked (internal/merge/run.go:RunSteps), which this story's steps gate on, and the plugin.json step this route runs too. Through it, asked-flag: RouteArgs' --asked-file path, internal/merge/asked.go, the asked= record and tests/merge_asked_test.sh's `# --- unlisted cases` header. asked-guard: internal/guard/asked.go, the guard's refusal in an agent's session, on main before a PR no review agent read can merge on the words (HLD:427-428). stage3-exit: the last stage-3 port patch cut, so this feature merges into the minor (docs/reference-merging.md:1723, HLD:484)"
touches: ["internal/merge/route.go:RouteFound", "internal/merge/route.go:routeLookup", "internal/merge/route_test.go:asked unlisted cases", "internal/merge/run.go:steps", "internal/merge/run_test.go:asked costs step cases", "internal/merge/asked.go:unlisted refusal and line", "internal/merge/asked_test.go:unlisted cases", "internal/merge/holds.go:HoldMinor", "internal/merge/holds.go:HoldMinorNote", "internal/merge/holds_test.go:unlisted minor note cases", "cmd/swarm/merge_front.go:itemStep", "cmd/swarm/merge_checks.go:boardCosts", "cmd/swarm/merge_checks.go:minorNote", "cmd/swarm/merge_tail.go:storyTail", "tests/merge_asked_test.sh:unlisted cases", "docs/reference-merging.md:unlisted --asked-file line", "docs/reference-logs.md:merge asked unlisted line", "commands/swarm.md:unlisted arm"]
estimate_lines: 260
easy: false
---

# merge --asked-file merges a PR no story lists, when the board says so for certain, under the costs-line check

Needs asked-plugin-refusal: RunSteps' Asked, which this story's steps gate on, and the plugin.json step this route runs too. Through it, asked-flag: the parsed --asked-file path, internal/merge/asked.go, the asked= record and the `# --- unlisted cases` header.
Needs asked-guard: the guard's refusal of --asked in an agent's session (HLD:427-428).
Needs stage3-exit: the last port patch is cut.

Carve-out (HLD:474): it changes internal/merge, so the plan's board PR lists it. The user's go of 2026-12-16 (HLD:539-541) covers it, so it is written `blocked`.

A PR no story lists merges on the user's words with no review agent having read it (HLD:425-426). So this route takes "no story lists it" only when the board says so for certain.

The lookup:
- routeLookup (internal/merge/route.go:398) refuses `no story or epic lists <url> ...` (:414). On an asked run that case gives the URL as target, no refusal, and a new RouteFound (:144) field, Unlisted, set.
- A PR an item lists by routeLookup's word match (:402) but not in review keeps its refusal (`<slug> is <state>, not review`, :419). An asked run never turns such a PR into an unlisted one.
- Non-asked runs keep the word match and the refusal, so TestRouteAsBash holds.

The board check, before the URL is taken as target. itemStep (cmd/swarm/merge_front.go:47) runs it on a found Unlisted, and its rule is one func in internal/merge/asked.go:
- Fail closed on a board it cannot read. routeLookup reads the board with its errors dropped (List, merge_front.go:76; Field, :99), so a read error looks like no listing. A board stories/ or epics/ folder that is there but cannot be listed refuses, through m.canList (:156), as routeLead does (route.go:443-450). A story or epic it cannot read refuses too, through leadPRListed (cmd/swarm/lead_pr.go:67-89), which errors where routeLookup is silent. Refusal: `--asked-file: cannot read <what>, so whether a story or epic lists <url> is unknown`.
- The canonical match. leadPRListed matches each prs: line with merge.ListsPR (internal/merge/lead_pr.go:57): case, commas, a YAML list's brackets and quotes, and leading zeros. An item it finds listing the URL, which the word match missed, refuses: `--asked-file: <story|epic> <slug> lists <url> on its prs: line, so it does not merge as unlisted`.
- A builder's branch. A head on `story/<slug>` (leadStoryBranch, lead_pr.go:19) refuses, as LeadRefusal does (:44-47): `--asked-file: <url> is on <branch>, a builder's branch: run swarm.sh review <slug> <url> first`. So a builder's PR whose story has no prs: line yet never merges unread.
- It does not take LeadRefusal's merge-setting refusal (:38-40): --asked-file runs under merge = human too.
- A PR it takes prints and logs `asked: no story or epic lists <url>, lifted on the user's words` under the URL, as --lead's LeadRecord line is (lead_pr.go:51), so the lift says what it did.

The steps on an unlisted run:
- It takes the story route's steps (route ""), which read no item where there is none: StoryFiles, EpicGuard, DroppedHold and asked-plugin-refusal's plugin step all run. PullForward finds no story worktree for the URL (cmd/swarm/merge_checks.go:40-51) and the money hold no story listing it, so each does nothing; a case shows it.
- BoardCosts (internal/merge/run.go:214; HoldCostsDiff, holds.go:111-127) runs on every asked run, listed or not: --asked-file goes with neither --board nor --lead, and the HLD keeps `a board PR changes a costs: line` (HLD:283). boardCosts (cmd/swarm/merge_checks.go:249-254) passes `--asked-file` as the route on an asked run, so an unreadable diff refuses with `--asked-file: gh cannot read the diff of <url>, ...`, not with an empty prefix (:251, holds.go:114). merge_costs' lift (:120-124) stays as it is.
- PortUnlisted (run.go:232) still runs on route "": it reads by repo, number, head and head branch, not the item (holds.go:223; cmd/swarm/merge_checks.go:281).
- The minor note: HoldMinorNote (holds.go:157) says nothing with no story (:158). HoldMinor gains Unlisted, which minorNote (merge_checks.go:266) sets. An unlisted run in the plugin's own repo then prints `note: <url> is in no story, so it has no fix: true or port: true, and the next release after it is a minor`. It prints nothing when every file is on the board, or holdPatchOnly (:182) passes the files.
- The tail: Run's end hands route "" to StoryTail (run.go:292-293), which reconciles the item. An unlisted run has none, so storyTail (cmd/swarm/merge_tail.go:31) hands it to --lead's tail, merge.AfterRouteTail: the wait for CI on the base and its main-ci line, and no reconcile.

Under merge = human, the Grant step still holds an unlisted PR with its no-grant line until asked-human lifts it. Whichever of asked-human and this story builds second adds the case: under merge = human, --asked-file merges a PR no story lists, with its unlisted and grant lines.

It adds no field to RouteDeps and changes neither RouteStart nor merge_front.go's routeDeps (superseded-merge's parts).

Docs:
- docs/reference-merging.md: a line after asked-flag's --asked-file paragraph and asked-plugin-refusal's line: a PR no story lists merges on the words when the board says so for certain, and each refusal above.
- docs/reference-logs.md: a new line in the `merge` list after :80: the unlisted line, under the URL, with no hold= field.
- commands/swarm.md's unlisted arm (:108-115): under `merge = human`, the PR waits on the user unless they ask you to merge it; then write their words to a file and run `swarm.sh merge --asked-file <file> <PR URL>`.

Once this machine's plugin holds asked-guard's rule, a command with the word --asked is refused in an agent's session. Write the word only in files (the Write tool, `git commit -F`, `gh pr create --body-file`), and keep it out of the PR title.
Mutation proofs on a worktree copy without .git.

**Done when:**
- (1) tests/merge_asked_test.sh unlisted cases, no HERDR_ENV, merge = agent: --asked-file merges a PR no story or epic lists, on a branch that is not story/: `pr merge` called, the unlisted line, then `merge <url> ok` with asked=, then the main-ci line, and no reconcile line. The same PR with no --asked-file is refused `no story or epic lists`.
- (2) Each refused with its own line and no `pr merge`, with --asked-file:
  - a story in ready lists the PR as the bare URL (`s is ready, not review`)
  - a story in ready lists it as `[<url>]`, and one lists it in upper case with a trailing comma
  - an epic in active lists it
  - the board's stories/ folder cannot be listed (mode 000)
  - a story file cannot be read
  - the head is on story/s, and s's story has no prs: line
  - the unlisted PR's diff changes a story's costs: line (HoldCostsDiff's held: line, hold=money)
  - a listed story PR in review whose diff changes a costs: line
  - the diff cannot be read: the line starts `--asked-file: gh cannot read the diff`
  - an unlisted PR that sets an epic active with no ticket
  - an unlisted PR with dropped base lines
  - an unlisted PR whose head CI is red, one that changes .claude-plugin/plugin.json, and a draft: each is refused with the story route's own line and no `pr merge`
- (3) In the plugin's own repo: an unlisted asked merge that changes a file under cmd/ prints the minor note, and one whose files are all under tests/ prints none.
- (4) If asked-human is on main: under merge = human, --asked-file merges an unlisted PR, with the unlisted line, the grant line and `merge <url> ok`. If it is not, the same run is refused by the grant's line, never by `no story or epic lists`, and the PR says which.
- (5) go test ./internal/merge/:
  - steps() for an asked run on route "" has BoardCosts and PortUnlisted; for a plain run on route "" it has neither BoardCosts nor any new step.
  - routeLookup on an asked run gives the URL as target and Unlisted for an unlisted PR, and the not-review refusal for a listed one.
  - The asked.go rule refuses an unreadable board, a canonical listing and a story/ branch, and passes an unlisted PR on another branch.
  - HoldMinorNote with Unlisted says the note in the own repo, and nothing for tests-only or board-only files or another repo.
- (6) On a worktree copy without .git each goes red and the PR quotes the FAIL lines:
  - the canonical match dropped (the `[<url>]` case)
  - the CanList check dropped (the mode 000 case)
  - a story read error read as no listing
  - the story/ branch refusal dropped
  - BoardCosts left off asked runs
  - the unlisted run's lines under a slug, not the URL
  - the minor note skipped on an unlisted run
  - the head CI check, the plugin step or the draft check left off the unlisted route
- (7) The doc lines are in. gofmt -l . prints nothing. go vet ./..., errcheck, go test ./..., tests/merge_rules_test.sh and scripts/select-tests.sh --run pass.
