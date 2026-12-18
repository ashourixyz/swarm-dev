---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [costs-go, sessions-go, state-writer-switch, readers-exit, port-agent-starts]
needs: costs-go: the money walk; sessions-go: SessionState; state-writer-switch: frontmatter.Set live; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/closeagent/keep.go, internal/closeagent/keep_test.go]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: keep_build, back_to_ready and conductor_busy

Needs costs-go's money walk, sessions-go's SessionState and state-writer-switch's frontmatter.Set. heads_green, close-arms' `_review-pass` and `_review-state`, tell-arms' `_api-stopped`, and Shut, Session, Herdr and HerdrStatus come in as plain func fields of KeepDeps, so this builds at once and reads herdr's status in no function of its own. internal/closeagent/keep.go, rule for rule from lifecycle.sh:652-736: Keep (keep_build: the heads' checks read fresh through the HeadsGreen func and their review read once, the note, the review state with its held parents, the shut, back to ready and NOT_CLOSED when the pane is kept, the kept event line, and its three messages, costs money among them); BackToReady (back_to_ready); Busy (conductor_busy: the state from Session, else Herdr's where the session says herdr or gone, a busy turn stopped on an API error, every BUSY_WHY text, and with merge = agent the Finish PR read through iface.CodeHost.Run under context.WithTimeout made in the function). keep.go names its types with a keep prefix (KeepDeps).

Re-read (2026-12-18, reread-port-close, main 158a6edc): conductor_busy gained one rule (:698-736): a conductor whose session says busy, while herdr says done or idle and its session log shows its turn ended with only its own swarm.sh waits live (between_turns, which runs `_bg-running --between`, internal/bgtasks' Between) is between turns and passes. Busy takes that check as a func field. Done when (1) gains: busy with only its waits passes; busy with another task live is refused. heads_green is Go on main (cmd/swarm/lead_heads.go over internal/prqueue), and still comes in as the HeadsGreen func.

**Done when:**
- (1) go test ./internal/closeagent/ passes with cases from the bash's recorded outputs: kept with green and reviewed heads, red, unread checks and not reviewed; kept and held under a parent that costs money; kept with the pane kept (back to ready); each conductor state Busy refuses or passes, herdr read only when the session says herdr or gone; merge = agent with the Finish PR open, closed and gh failing; merge = human asks gh nothing. (2) On a worktree copy without .git, the kept line written when the pane is kept, and an unknown state let through, each go red; the PR quotes the FAIL lines. (3) gofmt, go vet and go test ./internal/layers/ pass.
