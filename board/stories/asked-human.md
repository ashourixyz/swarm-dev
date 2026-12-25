---
kind: code
status: blocked
epic: merge-asked
risk: high
depends_on: [stage3-exit, asked-plugin-refusal, asked-guard]
needs: "asked-plugin-refusal: the plugin.json step, on main before this lift. Through it, asked-flag: RouteArgs' --asked-file path, internal/merge/asked.go, the asked= record and tests/merge_asked_test.sh's `# --- human lift cases` header. asked-guard: internal/guard/asked.go, the guard's refusal in an agent's session, the second check this lift rests on (HLD:428). stage3-exit: the last stage-3 port patch cut, so this feature merges into the minor (docs/reference-merging.md:1723, HLD:484)"
touches: ["internal/merge/protectedhold.go:ProtectedHoldGrantReads", "internal/merge/protectedhold.go:ProtectedHoldGrant", "internal/merge/protectedhold_test.go:asked grant cases", "internal/merge/asked.go:grant lift line", "internal/merge/asked_test.go:grant lift line case", "cmd/swarm/merge_checks.go:grant", "internal/prqueue/stops_test.go:asked grant line case", "internal/next/holds_test.go:asked grant line case", "tests/merge_asked_test.sh:human lift cases", "docs/reference-merging.md:merge = human grant --asked-file line", "docs/reference-logs.md:merge asked grant line", "README.md:It merges step you merge each --asked-file line", "README.md:safety list nothing merges --asked-file line", "docs/method.md:Who does what merge PRs --asked-file line"]
estimate_lines: 170
easy: false
---

# merge --asked-file gets past merge = human's no-grant hold, and says so

Needs asked-plugin-refusal: the plugin.json step, on main before this lift. Through it, asked-flag: the parsed --asked-file path, internal/merge/asked.go, the asked= record and the `# --- human lift cases` header.
Needs asked-guard: the guard's refusal of --asked in an agent's session, on main before any lift (HLD:428).
Needs stage3-exit: the last port patch is cut.

Carve-out (HLD:474): it changes internal/merge, so the plan's board PR lists it. The user's go of 2026-12-16 (HLD:539-541) covers it, so it is written `blocked`.

This is asked-holds' human-route wiring, split out so each PR stays under about 300 lines. asked-holds lifts the money and protected-path holds wherever they run. This story lifts the one hold only merge = human has: no grant.

Under merge = human the grant step is the one place a PR waits for the user (internal/merge/run.go:212). It is grant (cmd/swarm/merge_checks.go:213-231), which runs ProtectedHoldGrant (internal/merge/protectedhold.go:209):
- merge_grant first (protectedHoldGrantWhy, :227), then the protected hold on the files story_files kept (the Kept branch, :213-217), then Money, which merge wires to a no-op (merge_checks.go:227).
- GuardStoryFiles runs the protected hold only under agent (internal/merge/guard.go:126). Under human it only keeps the read for the grant (:131-133). So the lift goes here, not in GuardStoryFiles.

The lift:
- ProtectedHoldGrantReads (protectedhold.go:191) gains Asked, which grant sets from the parsed args.
- With Asked, a why from protectedHoldGrantWhy that names a moved head or base (:231-235) still refuses: the pinned head and a base that moved are kept (HLD:280, :282).
- Any other why (no HLD over the PR, an HLD with no merge grant, an HLD or grants: that cannot be read) is the hold --asked-file lifts. It prints `asked: <target> has no merge grant it could read under merge = human, lifted on the user's words`, logs that line as a `merge` line, and goes on to the Kept branch. The line is true whether the grant is missing or could not be read.
- The Kept branch runs as before. With asked-holds on main, its ProtectedHold lifts a protected path with its own asked: line and keeps its fail-closed holds. Without it, a protected path still holds, which errs towards a hold.
- A PR that a grant covers prints no grant line.

The line says `lifted`, never "merged", holds none of the phrases stopsUserText (internal/prqueue/stops.go:51) and holdRefusedText (internal/next/holds.go:77) match, and starts neither `held:` nor `unconfirmed`. In particular it never says `waits on the user's merge`, which protectedHoldWaitsFor's lines say (:258).

asked-unlisted's PR with no story under merge = human reaches this step too. Whichever of asked-unlisted and this story builds second adds the case: under merge = human, --asked-file merges a PR no story lists, with its unlisted and grant lines.

Docs, each a line of its own:
- docs/reference-merging.md: a line after :165 (`So under merge = human a story PR that changes a protected path ... waits on you whatever its HLD ...`): --asked-file lifts the no-grant hold for one PR, with its line, and keeps a moved head or base.
- docs/reference-logs.md: a new line in the `merge` list after :83: the grant line, with no hold= field.
- README.md: one line after :90 (`By default you merge each green, reviewed PR.`) and one after :136 (`Nothing merges until you say so, ...`): you can also ask the lead to merge one PR, and it runs `swarm.sh merge --asked-file` with your words.
- docs/method.md: one line after :62, the **You** item's last, before **The lead** (:63): under `merge = human` you can ask the lead to merge one PR no grant covers.

Once this machine's plugin holds asked-guard's rule, a command with the word --asked is refused in an agent's session. Write the word only in files (the Write tool, `git commit -F`, `gh pr create --body-file`), and keep it out of the PR title.
Mutation proofs on a worktree copy without .git.

**Done when:**
- (1) tests/merge_asked_test.sh human lift cases, no HERDR_ENV, merge = human, a story PR in review under no HLD that grants merge:
  - --asked-file merges it: `pr merge` called once, the grant line printed and in events.tsv before `merge <slug> ok`. With no --asked-file it is refused with today's `waits on the user's merge (merge = human, ...)` line.
  - The same with an HLD whose grants: cannot be read merges with the same line.
  - A story PR under no grant whose head moved since the pin, or whose base moved, is refused with today's moved line and no `pr merge`.
  - If asked-holds is on main: a story PR that changes hooks/x under no grant merges, with the grant line and then the protected line. If it is not, that PR is held with today's protected line, and the PR says which.
  - If asked-unlisted is on main: the unlisted merge = human case above.
- (2) go test ./internal/merge/: ProtectedHoldGrant with Asked turns each no-grant why into the line and goes on to the Kept branch, refuses a moved head and a moved base with today's lines, and prints nothing for a PR a grant covers. Without Asked every case is as before.
- (3) go test ./internal/prqueue/ ./internal/next/: with the grant line as a story's last merge line, written through events.Appender and read back from the file (merge = agent, no costs: money), UserMerges and mergeRefused say false.
- (4) On a worktree copy without .git each goes red and the PR quotes the FAIL lines:
  - the no-grant why still refusing with Asked
  - a moved head lifted
  - the lift printing no line
  - the line worded with `waits on the user's merge` (the reader case)
- (5) The doc lines are in. gofmt -l . prints nothing. go vet ./..., errcheck, go test ./..., tests/grants_test.sh, tests/merge_protected_hold_test.sh and scripts/select-tests.sh --run pass.
