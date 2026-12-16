---
kind: code
status: blocked
epic: port-agent-starts
fix: true
depends_on: [start-agent-go, start-fixtures, start-caller-fixtures, readers-exit]
needs: start-agent-go: internal/start Start, where the check sits. start-fixtures: the herdr and claude stubs. start-caller-fixtures: the callers' fixtures it extends.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/start/start.go:Start clash check, internal/start/start_test.go:clash cases, bin/lib/build.sh:start_conductor clash check, board/stories/name-clash-all-starts.md, tests/diff_fixtures_clash.sh, scripts/allow/stage-3/name-clash-all-starts.md, docs/reference-building.md:start clash line]
estimate_lines: 220
easy: false
---

# Every agent start refuses a name that clashes in its first 32 characters

Uses start-agent-go's internal/start Start, the one Go start path, after the agent port (P7), and the stubs of start-fixtures and start-caller-fixtures. The story file is rewritten (P7): epic port-agent-starts, fix: true, Go touches, no 'Python rewrite' text. Start runs agentnames.NameClash for every command, naming the command in the refusal as name_clash does, before it frees the name. review_agent's own early call stays: it must run before review_agent's own state checks and its free_agent_name (bin/lib/build.sh:990-998). A conductor needs more than the check in Start: conductor_name cuts conduct-<epic> (build.sh:2510), start_conductor frees the name before Start (:2904), and passes the pane name `conductor` (:2922), on which name_clash returns at once (:1059). So start_conductor runs the clash check with the full conduct-<epic> name, read back for the holder from where the conductor's start records its epic, before free_agent_name can retire an idle holder; the story names that record. Each fixture's oracle is the clash refusal's own text, `<command>: <full> would run as <name>, its first 32 characters ...`, never any refusal: restart dies earlier on a holder listed under the cut (bin/lib/lifecycle.sh:1267) and step-up has its own close refusal (:1927), so their fixtures use a holder the herdr stub lists only after those earlier reads. restart_resume reopens its own session under its own name and goes through `_resume-start`, not Start, so it starts no new name (contradictions). New tests/diff_fixtures_clash.sh: for agent, story, review-agent, conduct (busy and idle holders), step-up, step-up --resume and restart (restart_fresh), a start whose 32-character cut clashes with a running agent of another full name, and one that does not. Its allow entry scripts/allow/stage-3/name-clash-all-starts.md names each changed line (P14). Add a line to docs/reference-building.md, at its sorted place, saying every start refuses a clash (there is no such line now), and fix any doc that says the check runs only on swarm.sh agent.

From the plan PR's codex pass: start_conductor's early guard stays, so removing only Start's guard leaves the conduct fixtures refused there too. The mutation's expected result names agent, review-agent and conduct as the starts that still print the refusal.

**Done when:**
- (1) Each clash fixture prints the clash refusal's text and starts nothing (no herdr pane call in the stub log), and each non-clash fixture starts. (2) On a worktree copy without .git, with Start's check removed, no fixture but agent's and review-agent's prints the clash text; with review_agent's call dropped as well, review-agent's does not either; with start_conductor's early check dropped, the idle-holder conduct fixture retires the holder; the PR quotes the diffs. (3) tests/diff_run.sh --base <base> HEAD differs only by the allow entry's lines. (4) scripts/select-tests.sh --run passes.
