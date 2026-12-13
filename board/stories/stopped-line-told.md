---
kind: code
status: ready
epic: lead-loop
touches: [internal/prqueue/stops.go:StopLines, internal/prqueue/stops.go:stopsTold, internal/prqueue/stops_test.go:told note cases, cmd/swarm/lead_plans_test.go:told note case, tests/review_handoff_gaps_test.sh:case 6 told checks, scripts/allow/stage-3/stopped-line-told.md, commands/swarm.md:the stopped: arm of the wait --lead handler, docs/reference-lead.md:§ The lead - the stop note paragraph, docs/reference-lead.md:§ Commands - swarm.sh wait --lead's stopped: item]
estimate_lines: 130
easy: false
---

# wait --lead prints a review agent's stop note even while a running conductor has it

HLD goal 8, PR 2027: the lead heard nothing for 15 min. StopLines skips a note once its tell reached a running conductor (internal/prqueue/stops.go:167-169, stopsTold :177-191). Drop that skip: print the stopped: line once the note is Grace old (SWARM_STOP_GRACE, 120 s, cmd/swarm/lead_plans.go:60), whatever the .told marker says. Keep the line's text as it is, so a tell after it neither hides it nor wakes the lead again (LEAD_SEEN dedupes whole lines). Keep the done, grace and UserMerges skips. internal/leadagents/stuck.go and internal/noagent/events.go read .told for their own rules: leave them. tests/review_handoff_gaps_test.sh pins the skip in case 6 (:241-244, 'a running conductor the tell reached has the note: no line'): that check now expects the line. commands/swarm.md:462-467 says the tell hides the line while that conductor runs: rewrite the arm so that when .stop.told names a running conductor the lead reads its pane once, leaves the note to it if it is acting, else acts on the why as today. Same in docs/reference-lead.md. New behaviour, not fix: true; it ships in v0.48.0. Run tests/diff_run.sh --base: tests/diff_fixtures_lead_prs.sh holds told notes, so a fixture may now print the line; name each in the allow entry.

**Done when:**
- internal/prqueue's stops test: a note told to a conductor listed in an own pane, with no report and no newer brief, gets the stopped: line on the first poll past Grace, with the same text as an untold note. A note younger than Grace, a done story, and a review story whose PR waits on the user's merge get none.
- The same Stops run before and after the .told marker is written gives byte-identical lines.
- tests/review_handoff_gaps_test.sh's case 6 check for a running conductor the tell reached now expects the stopped: line, and the other case 6 checks pass unchanged.
- On a worktree copy without .git, with the told skip put back, the stops test's told case and review_handoff_gaps case 6 go red; the PR quotes the FAIL lines.
- tests/diff_run.sh --base <base> HEAD passes with scripts/allow/stage-3/stopped-line-told.md naming each changed line, every other fixture clean; or the PR shows no fixture changed and adds no entry.
- commands/swarm.md's stopped: arm and docs/reference-lead.md no longer say a tell hides the line, and say what the lead does when the conductor has the note; tests/doc_check_test.sh passes.
- gofmt -l . prints nothing; go vet ./..., errcheck ./..., go test ./... (the layer checks included) and scripts/select-tests.sh --run pass.
