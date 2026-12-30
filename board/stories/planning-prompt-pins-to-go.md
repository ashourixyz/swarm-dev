---
kind: code
status: ready
epic: bash-tests-builds
port: true
depends_on: []
touches: [tests/hld_command_test.sh, tests/plan_epic_test.sh, tests/plan_hld_test.sh, internal/plugin/planning_prompts_test.go]
estimate_lines: 290
---

# The wording checks of the planning commands are one Go table

**Scope:**

No Go test reads these prompts, so every pin moves. Nothing is dropped and no prompt changes.

Write one test, TestPlanningPrompts, in a new internal/plugin/planning_prompts_test.go: a table of {name, file, section, pattern, want}, one line per pin, keeping each bash check's name. Read the files from the repo root (../..). The patterns are ERE; Go's regexp takes them as they are, but for a few quoted by the shell, such as `\\*`.

Each bash file makes its text in its own way. Give the test one helper for each, and use the one the pin used:
- hld_command: line starts lose "> ", and runs of whitespace become one space (l.17-19).
- plan_epic: the raw file, the folded file, and the sections step0, step2, step3, approval, risk and large (l.26-60 and on), cut from one step's heading to the next.
- plan_hld: folded, plus a plain-string check, hasF (l.32-56).

### tests/hld_command_test.sh (65 lines)
Left: 27 pins of commands/hld.md, and the order of step 5's parts in commands/hld.md and commands/epic.md (compare the index of each phrase).
### tests/plan_epic_test.sh (163 lines)
Left: about 110 pins of commands/plan-epic.md, commands/epic.md, commands/swarm.md, skills/swarm-dev/SKILL.md, docs/reference*.md (read as one text), templates/docs/stories/README.md, templates/docs/epics/README.md and board/epics/README.md. The `hasnt` pins are rows with want = false.
### tests/plan_hld_test.sh (144 lines)
Left:
- about 70 pins of commands/plan-hld.md, 8 of commands/swarm.md and 1 of commands/hld.md
- templates/docs/hld/README.md has the status line and no `planned:`; docs/reference*.md § Decomposing an HLD says each agent's pane is closed once read
- the carried-epic loop (l.129-142), as its own test, TestCarriedEpicLoop: take the shell block out of commands/plan-hld.md, fill its placeholders, and run it with sh and git over a clone. It prints docs/epics/a.md and docs/epics/d.md, the two epics whose front matter names the HLD, and not the one that names it in its body.

If a pin's bash check was already looser than the text (it passes on an empty section), make the Go helper fail on an empty section.

Proof: every pin gets its own break, so script it. In one copy of the worktree, build the Go test once (`go test -c`), and for each pin take its text out of the prompt (put it in, for a hasnt), run the bash file and the Go test, keep both FAIL lines and put the prompt back. One break may serve several pins where each one's FAIL line shows.

Leave the mention in tests/split_critic_test.sh:80: agent-start-tests-to-go deletes that file.

For every file above:
- Delete the bash file in this PR, with its Go tests in place. A helper under tests/ stays: others may source it.
- Leave its name in scripts/test-map.tsv and tests/select_tests_test.sh: the selector skips a test that is gone (#3173), and that test makes a stand-in for each name the map lists.
- Leave the names too in docs/port-leftovers/, board/, testdata/, tests/fixtures/ and tests/dropped_holds_cases*: they are records.
- macOS: the new tests run there in the merge queue and on main, as every package's do, so keep them quick.

**Done when:**
- The bash files are gone: tests/hld_command_test.sh, tests/plan_epic_test.sh, tests/plan_hld_test.sh. `git grep` finds their names only in the records and files the scope leaves.
- The PR gives the number of has, hasnt and hasF checks in the three bash files and the number of rows in the Go table, and they match.
- The PR has a row for every has, hasnt and hasF check, for the two step-5 order checks and for the carried-epic loop: its name (the same in bash and in Go), the text taken out, or put in for a hasnt, and the FAIL line of both the bash check and the Go test, taken in a copy of the worktree before the bash file went.
- With each section helper's section cut to nothing, its Go rows fail, a hasnt row too; the PR shows one FAIL line for each helper.
- `go vet ./...`, the packages this PR changes under `go test`, and `scripts/select-tests.sh --run` all pass.
- The PR gives the seconds its new tests take by themselves, and the four go-checks-shard times on its head beside main's last run. No shard passes 5 min (they took 155-193 s on 2026-12-30).
