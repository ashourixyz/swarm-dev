---
kind: code
status: blocked
epic: newest-lead
depends_on: [lead-file-rules, lead-claim-cmd]
needs: lead-file-rules: internal/leadfile's TakeBack; lead-claim-cmd: the lead entry in cmd/swarm/lead_cmd.go, its refusals, ps read and events line, and tests/lead_cmd_test.sh
touches: [cmd/swarm/lead_cmd.go:leadCmd, cmd/swarm/lead_cmd_test.go:take-back cases, bin/swarm.sh:usage swarm.sh lead --take-back line, tests/lead_cmd_test.sh:take-back cases, commands/swarm.md:the take-back rule after step 3, docs/reference-lead.md:§ Commands - swarm.sh lead --take-back block, docs/reference-logs.md:§ The audit log - the lead item - the took-back line, docs/running.md:§ Every stop - the wrong session leads row, scripts/allow/stage-3/lead-take-back.md]
estimate_lines: 170
easy: false
---

# swarm.sh lead --take-back: the one typed command that takes the lead back

Needs lead-file-rules: TakeBack. Needs lead-claim-cmd: the lead entry, its refusals, its ps read, its events line and tests/lead_cmd_test.sh. Epic Done when 1, the typed command. swarm.sh lead --take-back runs TakeBack. It appends a take-back row, reads the file again and prints what the replay says: `lead: this session took the lead back from session <id> (pid <pid>)`, the took line on an empty file, the already line, or SupersededLine when another claim landed after its own. It logs one lead line with outcome `took-back <old id>`. It has lead-claim-cmd's agent refusal (exit 1). With no session id, or a lead file it cannot read, it exits 1 with one line, since the user asked for an act it cannot do. Code cannot tell a typed command from one the model runs (HLD:316, :426). So commands/swarm.md says that /swarm-dev:swarm and a /loop tick never run it, and that only the user types it, as `! swarm.sh lead --take-back`, in the session they want. After it they start /loop /swarm-dev:swarm again there, since the superseded: arm ended that loop. That text is its own paragraph after step 3 'Go back to 1' and before **Your own story merges.** (:909-912), away from swarm-runs-lead's paragraph at the top. A test pins it, and the PR says the code cannot stop a model from running it. Docs: a usage line; a docs/reference-lead.md § Commands block after swarm.sh lead's; a new line under docs/reference-logs.md's lead item for took-back; and a docs/running.md row for the wrong session leading, after the 'API rate limit exceeded' row (:73), whose Do is the typed command. Not AGENTS.md: lead-claim-cmd's item there stays true, and AGENTS.md is a shared hot file one story edits.

**Done when:**
- tests/lead_cmd_test.sh: sess-b took over from sess-a. sess-a's swarm.sh lead --take-back prints the took-back line and logs took-back sess-b. Then sess-a's swarm.sh lead prints the already line, and sess-b's prints the superseded line with sess-a's take-back time. sess-b's next swarm.sh lead (a /loop tick) does not take it back.
- cmd/swarm Go test: a store whose second read shows a claim row appended after the take-back's makes it print the superseded line.
- With SWARM_AGENT set it exits 1 and the file is unchanged. With no id, and with a bad row, it exits 1 and writes nothing. Another flag exits with usage.
- The test pins commands/swarm.md's take-back rule: it names `swarm.sh lead --take-back`, and says that /swarm-dev:swarm and a /loop tick never run it and that the user types it.
- On a worktree copy without .git, with TakeBack's supersede of the old lead removed, the sess-b superseded case goes red; the PR quotes the FAIL lines.
- tests/doc_check_test.sh passes. tests/diff_run.sh --base <base> HEAD passes with scripts/allow/stage-3/lead-take-back.md naming the usage lines.
- gofmt -l . prints nothing; go vet ./..., errcheck ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
