---
kind: code
status: blocked
epic: hold-reasons
depends_on: [grants-find-reasons, grants-state-file-prs]
needs: grants-find-reasons: Find's Held, passed up by readerPRHLDFind. grants-state-file-prs: its case (2), which this story rewrites.
touches: [cmd/swarm/grants.go:grantsRun, cmd/swarm/grants.go:grantsHLD, cmd/swarm/grants_test.go:TestGrantsBoardPR, tests/grants_test.sh:PR URL none cases, tests/diff_fixtures_grants.sh:header and fixture comments, scripts/allow/stage-3/grants-held-lines.md, bin/swarm.sh:usage line for grants, docs/reference-planning.md:swarm.sh grants entry - PR sentences, docs/reference-lead.md:stalls --ready grants sentence, docs/reference-merging.md:§ Merging protected path - grants sentences, commands/swarm.md:closing rules on merge = human, commands/plan-hld.md:board PR lands paragraph]
estimate_lines: 300
easy: false
---

# grants prints held: <why> in place of none for a PR it holds

`grants <PR URL>` prints Find's Held (grants-find-reasons) as `held: <why>`, the only line, exit 0, wherever it prints a bare `none` for a PR URL today: every reason Find gives, PlanRides' among them. A PR under an HLD prints what it prints today. `grants <story|epic|hld>` keeps `none`: cmd/swarm/drive.go:935, drive_review.go:127 and commands/plan-epic.md:141 read it. The binary-failing case stays a non-zero exit (tests/grants_test.sh:242-253). Rewrite each PR-URL `none` expect in tests/grants_test.sh to its exact held line, grants-state-file-prs' case (2), a board in no git repo, among them. Add a case for a PR from another repo than the board's if none has one. This story alone changes the usage line and the held-line format, so no two stage-3 entries name the same output line. Allow entry scripts/allow/stage-3/grants-held-lines.md: every changed hunk (`--draft` lists them: the grants fixtures, and the fixtures in diff_fixtures_protected, _go_paths, _storyprs, _epic_guard and _hld that run grants on a PR URL) and fx_usage's. Docs in this PR: bin/swarm.sh:41; docs/reference-planning.md's grants entry (its PR `none` sentences, :226-240); docs/reference-lead.md:1430, true once this lands; docs/reference-merging.md:141 and :152; commands/swarm.md's closing merge = human rules (:977) and commands/plan-hld.md:182, which pass the held: line on to the user. docs/reference-merging.md:143 stays.

**Done when:**
- (1) tests/grants_test.sh: each PR-URL case that printed `none` prints exactly one line, `held: ` and its reason, exit 0. That covers a protected path (the line names it), a PR no story lists on a board in no git repo (grants-state-file-prs' case) and from another repo, no origin, no nameWithOwner, an hld/ PR that plans nothing, the plugin_repo fail-closed case and items under two HLDs. No held output has a line equal to `merge` or `none`.
- (2) Every case that printed an HLD prints the same lines, and the story, epic and HLD cases are unchanged.
- (3) The binary-failing case still exits non-zero with no /hld/ line.
- (4) `tests/diff_run.sh --base` passes with only the entry's hunks; fx_grants_body (`_reader pr-hld`) shows no difference.
- (5) On a worktree copy without .git, making grantsRun print `none` again turns (1) red; the PR quotes the FAIL lines.
