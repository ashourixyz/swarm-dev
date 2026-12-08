---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: [tidy-minutes-setting, ]
needs: tidy-minutes-setting: the tidy_minutes setting file, which this suggests a value for and reads.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/optimise/tidy.go, internal/optimise/tidy_test.go, internal/optimise/settings.go:tidy_minutes suggestion, cmd/swarm/optimise.go:tidy candidates read, cmd/swarm/optimise_test.go:overdue tidy cases, docs/reference-lead.md:optimise tidy lines]
estimate_lines: 200
easy: false
---

# optimise suggests tidy_minutes from the repo's own numbers and flags an overdue tidy that has something to tidy

Needs tidy-minutes-setting: the tidy_minutes setting, which this reads and suggests. swarm.sh optimise is Go (internal/optimise); settings.go already suggests queue_minutes and stall_minutes from the repo's numbers. Add tidy_minutes: the suggestion is the median time between conductor collects in events.tsv over the last 14 days, rounded to 15 minutes and bounded to 15 to 240 (named constants). It prints `settings: ... Fix: set tidy_minutes = <v> in .claude/swarm/config.` only when it differs from the setting by more than half. Flag an overdue tidy when the last `tidy` event is older than twice tidy_minutes and tidy has a safe candidate: print an item whose fix is `swarm.sh tidy --yes`. The candidates are what `swarm.sh tidy` (the list form, which changes nothing) prints. cmd/swarm/optimise.go runs it through the bridge (c.swarm) and counts its lines, so optimise and tidy share one rule for what is safe, with no second copy. The PR names tidy-switch (port-close) as the story that makes that call in-process.

**Done when:**
- (1) go test ./internal/optimise/ passes with cases: collects every 30 minutes and tidy_minutes = 60 give the suggestion 30; one within half of the setting gives none; a last tidy three hours old with tidy_minutes = 60 and one candidate gives the overdue item with its fix; the same with no candidate, or a recent tidy, gives none. (2) go test ./cmd/swarm/ passes with the public optimise over a fixture project and a stubbed tidy list: an overdue tidy with a closable pane prints the item; an overdue tidy whose only worktree holds uncommitted work (which tidy lists as kept) prints none. (3) docs/reference-lead.md's optimise entry lists both, each its own item. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
