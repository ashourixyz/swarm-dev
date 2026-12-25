---
kind: code
status: blocked
epic: merge-asked
risk: high
depends_on: [stage3-exit, asked-plugin-refusal, asked-guard]
needs: "asked-plugin-refusal: the plugin.json step that still refuses the one protected file this lift must not let through, on main first. Through it, asked-flag: RouteArgs' --asked-file path, internal/merge/asked.go, the asked= record and tests/merge_asked_test.sh's `# --- lift cases` header. asked-guard: internal/guard/asked.go, the guard's refusal in an agent's session, the second check these lifts rest on (HLD:428), on main before any lift. stage3-exit: the last stage-3 port patch cut, so this feature merges into the minor (docs/reference-merging.md:1723, HLD:484)"
touches: ["internal/merge/holds.go:HoldMoney", "internal/merge/holds.go:HoldLifted.Money", "internal/merge/holds_test.go:asked money cases", "internal/merge/protectedhold.go:ProtectedHoldPR", "internal/merge/protectedhold.go:ProtectedHold", "internal/merge/protectedhold_test.go:asked lift cases", "internal/merge/asked.go:money and protected lift lines", "internal/merge/asked_test.go:money and protected lift line cases", "cmd/swarm/merge_checks.go:moneyHold", "cmd/swarm/merge_checks.go:protectedPR", "internal/prqueue/stops_test.go:asked lift line case", "internal/next/holds_test.go:asked lift line case", "tests/merge_asked_test.sh:lift cases", "tests/merge_asked_test.sh:kept cases", "docs/reference-merging.md:holds --asked-file lines", "docs/reference-merging.md:Nothing else lifts a protected-path hold sentence", "docs/reference-logs.md:merge asked lift line", "README.md:It merges step --asked-file line", "README.md:safety list --asked-file line", "docs/method.md:Who does what costs money --asked-file line", "skills/swarm-dev/SKILL.md:held PR --asked-file line"]
estimate_lines: 300
easy: false
---

# merge --asked-file gets past the costs: money and protected-path holds, says so, and keeps every other refusal

Needs asked-plugin-refusal: the plugin.json step, on main before this lift. Through it, asked-flag: the parsed --asked-file path, internal/merge/asked.go, the asked= record and the `# --- lift cases` header.
Needs asked-guard: the guard's refusal of --asked in an agent's session, on main before any lift (HLD:428).
Needs stage3-exit: the last port patch is cut.

Carve-out (HLD:474): it changes internal/merge, so the plan's board PR lists it. The user's go of 2026-12-16 (HLD:539-541) covers it, so it is written `blocked`.

asked-human lifts merge = human's no-grant hold, through ProtectedHoldGrant. This story lifts the money and protected-path holds wherever they run, and touches no part of the grant.

The money hold:
- It is Run's own step, under merge = agent at internal/merge/run.go:203 and under merge = human at :213. ProtectedHoldGrant's Money call is wired to a no-op (cmd/swarm/merge_checks.go:227), so these two steps are the only money hold.
- HoldMoney (internal/merge/holds.go:45) gains Asked, which moneyHold (cmd/swarm/merge_checks.go:32) sets from the parsed args.
- With Asked, HoldLifted.Money (:68) treats a why that names a story as it treats one under costs_lifted (:74-77): no hold, and it sets the line Note says. The line is `asked: <slug> costs money, lifted on the user's words`. With merge_costs = on too, the asked line is the only one.
- A why that starts with the URL (a story or walk it could not read, :48-50) still holds, with Asked as without: an unreadable costs: never lifts.
- Under merge = agent, Note says the line at run.go:206, after the item lookup, as today. Under merge = human the money step runs after that Note, so moneyHold says it right after Money, through m.lifted.Note under the item's target. No lift is ever silent.

The protected hold:
- ProtectedHoldPR (internal/merge/protectedhold.go:47) gains Asked, which protectedPR (cmd/swarm/merge_checks.go:134) sets from the parsed args.
- With Asked, ProtectedHold (:95) lifts every protected path it finds, whatever merge_protected says: it drops the item's protected: record, as a lift by the setting does, prints `asked: <target> changes <path>, a protected path, lifted on the user's words` naming the first one, logs that line as a `merge` line, and goes on. With merge_protected lifting the path too, the asked line is the only one.
- Its fail-closed holds stay with Asked: a file list that could not be read (:96-100) and an own-repo read that failed (:102-105) still hold.
- Under merge = agent it runs from StoryFiles (GuardStoryFiles, internal/merge/guard.go:126). Under merge = human it runs from the grant step, ProtectedHoldGrant's Kept branch (protectedhold.go:213-217), once a grant covers the PR, so the lift holds there too. A PR with no grant under human is asked-human's.

The lines say `lifted on the user's words`, never "merged": a kept refusal after a lift merges nothing, and the line stays true. They hold none of the phrases stopsUserText (internal/prqueue/stops.go:51) and holdRefusedText (internal/next/holds.go:77) match, and start neither `held:` nor `unconfirmed`.

Every other step runs as before, so each refusal of HLD:272-287 that is not lifted holds. The kept cases run through tests/merge_fixture.sh on a costs: money story under merge = agent with --asked-file, so the lift is in force when the kept refusal fires. They are one table loop in tests/merge_asked_test.sh: each row a stub setup, the refusal's line, and no `pr merge` call.
- A head whose CI cannot be read is HeadGreen's (internal/merge/headgreen.go:64), kept as it is: every try failing on the network, and a read that fails on anything else, each refuse with their own line.
- A board PR's costs: line and a listed story not in review are asked-unlisted's cases.

A draft (HLD:287):
- The first run marks it ready through `_pr-ready --merge` (cmd/swarm/merge_checks.go:288-295, internal/review/ready.go:242-266) and merges nothing.
- A second run while the head's checks are pending (the CI marking started) merges nothing. In this repo marking ready starts no workflow (AGENTS.md:526), so the stub makes the head pending.
- A third, once green on the pinned head, merges.
- The limit, stated in the doc lines: in a repo whose workflows run when a PR is marked ready, a second run before GitHub has registered those runs reads the checks the draft had.

Docs, each a line of its own:
- docs/reference-merging.md: lines after the money and protected-path holds (:130-169), before `The conductor merges no story PR` (:170): what --asked-file lifts here, the line each lift prints, the fail-closed holds it keeps, and the draft limit.
- docs/reference-merging.md:152, `Nothing else lifts a protected-path hold for one PR: you merge it by hand, ...`, becomes false: it names `swarm.sh merge --asked-file` as the one other lift, and keeps the rest of its words.
- docs/reference-logs.md: a new line in the `merge` list after :84: an asked run's money and protected `asked: ... lifted on the user's words` lines, with no hold= field.
- README.md: one line after :94 and one after :139: you can ask the lead to merge one PR held for money or a protected path, and it runs `swarm.sh merge --asked-file` with your words.
- docs/method.md: one line after :60 (`... A costs: money PR still waits for you.`), inside that item: unless you ask the lead to merge it.
- skills/swarm-dev/SKILL.md: one line after :29: a PR held for money or a protected path merges when the user asks the lead to merge it.

Once this machine's plugin holds asked-guard's rule, a command with the word --asked is refused in an agent's session. Write the word only in files (the Write tool, `git commit -F`, `gh pr create --body-file`), and keep it out of the PR title.
If this runs over about 300 lines, move the kept-case table into a test-only story under the same depends_on, and say so in the PR.
Mutation proofs on a worktree copy without .git.

**Done when:**
- (1) tests/merge_asked_test.sh lift cases, no HERDR_ENV. --asked-file merges each, `pr merge` called once, its asked: line printed and in events.tsv before `merge <slug> ok`:
  - a costs: money story under merge = agent, merge_costs off
  - the same with merge_costs = on: only the asked line, no `merged under merge_costs` line
  - a story that changes hooks/x under merge = agent, merge_protected off
  - a costs: money story under merge = human under an HLD that grants merge
  Each of the four with no --asked-file is held with today's line.
- (2) Fail-closed cases, each with --asked-file under merge = agent, refused with today's hold line and no `pr merge`:
  - the story's costs: cannot be read (a why that starts with the URL)
  - the PR's files cannot be read at the pinned head
  - the own-repo read fails
  - the head's CI read fails on the network every try
  - the head's CI read fails on something else
- (3) Kept cases, one table loop, each refused with its own existing line and no `pr merge`: head red; head pending; head with no checks; --head not the PR's head; dropped base lines; base moved; base red; base unreadable; an epic set active with no ticket; PR closed; another merge waits on it; the merge queue's refusal; no merge method allowed. Any asked: line logged before one says `lifted`, and no `merge <slug> ok` line is written.
- (4) Draft: the first run calls `pr ready` and no `pr merge`; the second, head pending, no `pr merge`; the third, head green, `pr merge` once.
- (5) go test ./internal/merge/: HoldLifted.Money with Asked lifts a slug-led why with the asked line, and holds a URL-led why. ProtectedHold with Asked lifts a found path with its line and holds a list that could not be read and a failed own-repo read.
- (6) go test ./internal/prqueue/ ./internal/next/: with each asked: line as a story's last merge line, written through events.Appender and read back from the file (merge = agent, no costs: money), UserMerges and mergeRefused say false.
- (7) On a worktree copy without .git each goes red and the PR quotes the FAIL lines:
  - Money's asked lift skipped under merge = human (the step at run.go:213)
  - a URL-led money why lifted
  - the protected hold not lifted
  - an unreadable file list lifted
  - DroppedHold gated off on an asked run
  - a lift that prints no line (the human money case)
- (8) The doc lines are in. gofmt -l . prints nothing. go vet ./..., errcheck, go test ./..., tests/merge_protected_hold_test.sh, tests/merge_costs_setting_test.sh, tests/grants_test.sh and scripts/select-tests.sh --run pass.
