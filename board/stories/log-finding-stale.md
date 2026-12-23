---
kind: code
status: blocked
epic: after-ports-lead-items
depends_on: [stage3-exit]
needs: "stage3-exit: the last stage-3 port patch cut, so this feature merges into the minor (docs/reference-merging.md:1721), and scripts/stage-from.txt on stage 4 (its step 11) for the allow entry's folder"
touches: ["internal/logfinding/logfinding.go:outcomes const block", "internal/logfinding/logfinding.go:usage const", "internal/logfinding/logfinding.go:Flags", "internal/logfinding/logfinding.go:ParseFlags", "internal/logfinding/logfinding.go:Record", "internal/logfinding/logfinding.go:extra", "internal/logfinding/logfinding_test.go:stale cases", "tests/log_finding_test.sh:--stale case", "internal/brief/review_rules.go:reviewRulesFinding", "internal/brief/testdata/review_rules/finding.txt", "internal/brief/testdata/review_tail/r1.txt", "internal/brief/testdata/review_tail/r2.txt", "internal/brief/testdata/review_tail/demote-r1.txt", "internal/brief/testdata/review_tail/demote-r2.txt", "internal/brief/testdata/review_tail/codex-off.txt", "internal/brief/testdata/review_tail/builder-codex-off.txt", "commands/plan-epic.md:board PR findings lines", "commands/plan-hld.md:board PR findings lines", "commands/swarm.md:log-finding --filed and escaped lines", "bin/swarm.sh:usage log-finding line", "AGENTS.md:Commands log-finding --stale line", "docs/reference-logs.md:§ The outer loop stale line", "docs/reference-logs.md:§ Commands log-finding entry", "scripts/allow/stage-4/log-finding-stale.md"]
estimate_lines: 170
easy: false
---

# log-finding --stale "<why>": a finding the code had already fixed gets its own outcome

Needs stage3-exit: stage 3's last port patch is cut (its steps 2 and 4), so this feature merges into v0.49.0 and blocks no patch (docs/reference-merging.md:1721, HLD:483).
Its step 11 sets scripts/stage-from.txt to stage 4, the folder this story's allow entry goes in.

In internal/logfinding (internal/logfinding/logfinding.go):
- A `Stale = "stale"` outcome in the outcomes const block (:20-27), its comment saying it is a finding the code had already fixed when review raised it.
- ParseFlags (:49-83) takes `--stale <why>`, two words, so `_finding-flags`' Skip counts both.
  bash main's existing rule (bin/swarm.sh:826-831) then logs `log-finding:stale <kind> <pr>` with no bash change.
- A `--stale` whose next word is missing or starts `--` takes no why, as `--declined` takes no reason there (:64-67). Record then refuses it as a missing why.
- ParseFlags is last-flag-wins on Outcome today (:61-75), so `--stale w --declined nit` would drop the why and write a declined row.
  ParseFlags still never fails, but Flags keeps the clash: `--stale` with `--declined` or `--filed` in the same call, in either order.
  Record refuses that first, naming both flags in the order given, as `--stale and --declined do not go together`.
- extra (:134-160) writes the why in the ninth field, where `--because` puts a decline's, after an empty reason and round, cut to 200 characters and flattened as `--because` is.
- The other refusals reuse the existing checks: a blank why (its own line, like `--because`'s at :154-156), `--reviewer escaped` (Record's `drop --stale`, :110-116), and `--because` without `--declined` (:150-153).
- The usage const (:30) names `--stale <why>`.

The review brief tells a reviewer when to use it, one line each, so the outcome gets written at all:
- internal/brief/review_rules.go's reviewRulesFinding (:64-67) gains one line after the `--declined` form: a finding the code had already fixed when it was raised is logged with `--stale "<why>"`.
  The goldens that print it change: testdata/review_rules/finding.txt and the six testdata/review_tail/*.txt files.
- commands/plan-epic.md:155-157 and commands/plan-hld.md:175-178 each gain one line of their own after the `--declined` form: a skeptic, codex or critic finding the plan had already fixed is logged with `--stale "<why>"`.

No reader changes here: flow-stale-count adds the one report column, on the lead's decision.

Docs, in this PR, each a line of its own and none lengthened but the command's own form:
- AGENTS.md's Commands log-finding bullet (:201) stays as it is. A new bullet under it gives `swarm.sh log-finding --stale "<why>" <kind> <pr> <text>`: log a finding the code had already fixed.
- bin/swarm.sh:23's usage comment names `--stale <why>` in the form and says what it records.
- docs/reference-logs.md § Commands, the log-finding entry (:1317-1325): its form names `--stale <why>`, and a `--stale "<why>"` item goes at its sorted place, after `--round`.
- docs/reference-logs.md § The outer loop (:1128-1142): a new line after the paragraph that ends `counts each round's yield from it.` says a finding the code had already fixed is logged with `log-finding --stale "<why>"`, its outcome is `stale`, and no report counts it. flow-stale-count rewrites that line once flow counts it.
- commands/swarm.md:196-200 names the outcome set the lead logs: a new line after the escaped one says the lead logs a finding the code had already fixed with `--stale "<why>"`.

The usage text differs in fx_log_finding (tests/diff_fixtures_log_finding.sh:40), and the review brief's new line in every review-agent start fixture `--draft` shows.
Add scripts/allow/stage-4/log-finding-stale.md naming those hunks (scripts/allow/README.md).
Mutation proofs on a worktree copy without .git.

**Done when:**
- (1) go test ./internal/logfinding/ has these cases:
  - `--stale "why" k o/r#1 a line` gives the row date, k, o/r#1, a line, stale, unknown, an empty reason, an empty round and `why`, and `recorded k (stale)`.
  - With `--round 2`, the 8th field is 2.
  - A 250-character why with a tab is cut to 200, the tab a space.
  - ParseFlags([--stale why k]) gives Outcome stale and Skip 2.
  - It refuses a `--stale` with no word, one with a blank why, and `--stale --round 2 k o/r#1 t` as a missing why.
  - `--stale w --declined nit`, `--declined nit --stale w`, `--stale w --filed`, `--filed --stale w` and `--stale --filed` each refuse, naming both flags in the order given.
  - It refuses `--stale` with `--reviewer escaped` (`drop --stale`) and with `--because`.
- (2) tests/log_finding_test.sh: a `--stale` call through swarm.sh appends that row to .swarm/findings.tsv and an events.tsv line whose command is log-finding:stale and target `<kind> <pr>`.
  A `--stale w --declined nit` call through swarm.sh exits 1, names both flags and appends no row.
- (3) go test ./internal/brief/: every golden under testdata/review_rules/ and testdata/review_tail/ matches, each with the `--stale "<why>"` line.
- (4) On a worktree copy without .git, each of these goes red, and the PR quotes the FAIL lines: ParseFlags' `--stale` case removed; the why written to the 7th field; a blank why accepted; the clash left last-flag-wins; reviewRulesFinding's new line dropped.
- (5) AGENTS.md's new bullet, bin/swarm.sh:23, logfinding.go's usage, docs/reference-logs.md's log-finding entry and outer-loop line, commands/swarm.md, commands/plan-epic.md and commands/plan-hld.md name `--stale`. AGENTS.md:201 reads as it does on main.
- (6) diff-run passes with the allow entry. gofmt -l . prints nothing. go vet ./..., errcheck, go test ./..., tests/doc_check_test.sh and scripts/select-tests.sh --run pass.
