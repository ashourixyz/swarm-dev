---
kind: code
status: blocked
epic: port-conduct
risk: high
port: true
depends_on: [start-agent-go, free-name-go, agent-field-go, close-fields-go, close-archive-go, close-tabs-go, review-shared-rules-go, project-rules-go, readers-exit, port-story, port-wait-agent, port-merge]
needs: start-agent-go: Start. free-name-go: FreeName. agent-field-go: Field. close-fields-go: agentnames.Cut. close-archive-go: Archive. close-tabs-go: the tab close. review-shared-rules-go: Checklist. project-rules-go: ProjectRules.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/codexreview/fallback.go, internal/codexreview/fallback_test.go, internal/codexreview/testdata/fallback/]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: the fallback reviewer codex-review starts in codex's place

Uses start-agent-go's internal/start Start, free-name-go's FreeName, agent-field-go's Field (pane_name_of's holder read), close-fields-go's agentnames.Cut, close-archive-go's Archive, close-tabs-go's tab close, review-shared-rules-go's Checklist and project-rules-go's ProjectRules. It also uses wait_conductor's Go (bin/lib/agents.sh:2059; bin/swarm.sh:1404 calls it), which port-wait-agent owns and has no story for yet; the lead adds that epic as a blocker (contradictions), so the Go exists before this builds, and no copy is written here. internal/codexreview/fallback.go, rule for rule from bin/swarm.sh:1343-1475: the cause line; Brief (fallback_brief, byte for byte); Skip (fallback_skip: its stderr line, codex=skipped and codex's exit); Fallback (codex_fallback: HERDR_ENV, FALLBACK_MIN_SECONDS, the id and the 32-character name, a holder of another full name refused, FreeName, the brief and findings paths, the start in its own tab fallback-<id> with role review-fallback passed as a literal, so start-agent-go's roles scan still finds it, stopped at the deadline and its pane closed, a failed start's pane closed, the wait for the findings file in what is left, then the close, findings or not; on a stop signal, the start or the wait stopped and the agent closed); Close (fallback_close: the session archived, its tab closed by its exact label, its state file removed). Every outcome is returned for the entry to print and exit with. Nothing calls it until codex-review-go. risk high: it starts an agent, closes tabs by label and archives sessions. Its files add no package comment (codex-prompt-go's prompt.go holds it) and prefix their test doubles with the file's name, so the six internal/codexreview stories merge in any order.

From the plan PR's codex pass: it needs port-wait-agent's Go wait_conductor, and unblock reads only a story's own depends_on, so it waits on port-wait-agent there.

**Done when:**
- (1) Go tests over fakes from the bash's recorded outputs: each skip line (not in herdr, no time left, a name held, FreeName's refusal, a brief that cannot be written, a start that fails, a start past the deadline, no findings in time), a review that writes findings, a stop signal during the wait (the agent closed), and Brief for each cause with a story and without. (2) On a worktree copy without .git, a test goes red with the pane left open after a start past the deadline, with another fallback's tab closed by a label prefix, and with the agent left open on a stop signal; the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and the layer checks pass.
