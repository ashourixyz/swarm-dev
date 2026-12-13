---
kind: code
status: blocked
epic: newest-lead
depends_on: [lead-claim-cmd]
needs: lead-claim-cmd: the swarm.sh lead command and its took, took-from, already and superseded: lines
touches: [commands/swarm.md:the swarm.sh lead paragraph before every step, tests/swarm_lead_gate_test.sh, scripts/test-map.tsv:commands/swarm.md row, README.md:the lead paragraph - one session leads a board, README.md:§ When /swarm-dev:swarm stops for you - the superseded: row, docs/method.md:the chain paragraph - the superseded sentence, skills/swarm-dev/SKILL.md:§ Why /swarm-dev:swarm stopped - the superseded sentence]
estimate_lines: 110
easy: false
---

# /swarm-dev:swarm runs swarm.sh lead before any other step, and a superseded session ends its loop

Needs lead-claim-cmd: the swarm.sh lead command and the lines it prints. Epic Done when 1-2. This is the changed behaviour; lead-claim-cmd is the new command, so they are two stories (commands/plan-epic.md:91). commands/swarm.md: a new paragraph right after the board paragraph (:5-7), before 'Drive the chain' (:9). So it runs before the herdr check, the docs read, the board check and swarm.sh doctor (:15-20), the brief (:22), swarm.sh version (:50), swarm.sh upgrade (:54) and the loop (:78). It says: before any other step, run swarm.sh lead. If it prints superseded:, end this session's loop: ScheduleWakeup with stop for a dynamic /loop, or CronDelete of the job CronList shows for a cron /loop. Start no agent and no wait --lead. Run nothing else. Tell the user in one line that another session leads this board and that ending this one is theirs. Then end the turn. Any other line: go on. Each /loop tick runs it too, and in the lead's own session that changes nothing. Docs that state where /swarm-dev:swarm stops, in this PR: README.md, a sentence after :97 that one session leads a board at a time, the newest that ran /swarm-dev:swarm, and an older one stops itself; and a superseded: row in § When /swarm-dev:swarm stops for you. docs/method.md: a new sentence after the one at :30-32 that lists the stops, not a longer one (AGENTS.md:76). skills/swarm-dev/SKILL.md § Why /swarm-dev:swarm stopped: a new sentence after :27-29. docs/running.md's superseded: row is next-superseded-line's.

**Done when:**
- tests/swarm_lead_gate_test.sh pins commands/swarm.md. The swarm.sh lead paragraph comes before the lines that name the herdr check, the docs read, swarm.sh doctor, the brief, swarm.sh version, swarm.sh upgrade and swarm.sh reconcile. Its superseded: arm names ScheduleWakeup's stop, CronDelete, no agent, no wait --lead, running nothing else and ending the turn.
- tests/command_names_test.sh passes: the new text says /swarm-dev:swarm, never a bare /swarm.
- On a worktree copy without .git: with the paragraph moved after swarm.sh version, the order case goes red; with CronDelete dropped, the arm case goes red. The PR quotes the FAIL lines.
- tests/doc_check_test.sh passes, with no new line over its word cap.
- scripts/select-tests.sh --run passes.
