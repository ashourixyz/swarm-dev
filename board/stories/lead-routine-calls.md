---
kind: docs
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [commands/swarm.md:the lead's routine calls]
estimate_lines: 30
easy: true
---

# commands/swarm.md says the lead makes the routine calls and logs each one

Retires the memory note swarm-lead-decides; the PR says so. commands/swarm.md gains a block: the lead makes the routine calls without asking (restart a builder or review agent, start a conductor, hold new work under load) and logs each with `swarm.sh intervene lead-hand <cause> "<one line>"`; a quiet board means next names the epic to conduct (next-front-of-board) or the drive's need lines name what waits on a person. One sentence a line, its own block. Run the humanizer skill over it.

**Done when:**
- (1) commands/swarm.md has the block, and tests/doc_check_test.sh passes. (2) Every swarm.sh command the block names is one swarm.sh has (doc_check_test.sh checks it).
