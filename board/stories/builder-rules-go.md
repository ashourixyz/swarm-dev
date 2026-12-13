---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [readers-exit, port-agent-starts, story-readers-go]
needs: the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/brief/rules.go, internal/brief/rules_test.go, internal/brief/testdata/rules/]
estimate_lines: 240
easy: false
---

# The builder brief's rules are a Go library, checked against the bash's text

No deps in this epic. New file internal/brief/rules.go: guard_rule, sign_rule, merge_rule, wait_pr_rule, base_merge_rule, codex_review_cmd, codex_rule, mutation_rule, load_rule, review_tests_rule, stop_run_rule and reply_sentence (bin/lib/build.sh:21-60, 160-193, 395-438, 560-563), byte for byte, codex_rule as main has it since #1379. Settings come in as arguments; review_tests_rule and stop_run_rule read the worktree through iface.Store. No caller yet and no bash change: brief-go wires them and deletes the bash, as stack-go's Start waits for story-port. The tests.tsv Go checks live here: a Go test reads the mutation rule and fails when it stops telling builders to paste each FAIL line, and one reads the reply sentence.

From the plan PR's codex pass: it waits on story-readers-go (now in port-story), whose Go readers codex_rule's security_story branch uses.

Re-read note (lead-loop, https://github.com/ashourixyz/swarm-dev/pull/2056): brief-push-after-codex changes review_tests_rule, stop_run_rule and codex_rule's skip sentences in place; port them as main has them then.

**Done when:**
- (1) go test ./internal/brief/ compares each rule, under each setting it reads, with the bash's output recorded as testdata (the recording script is in the PR). (2) The two Go checks pass, and on a worktree copy without .git go red with the paste-each-FAIL-line sentence dropped and with a word of the reply sentence changed; quoted. (3) go test ./..., the layer checks and scripts/select-tests.sh --run pass.
