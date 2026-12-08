---
kind: code
status: blocked
epic: port-agent-starts
port: true
depends_on: [hook-idle-switch, readers-exit]
needs: hook-idle-switch: this story waits on it, as both edit the same part (v041-fixes-speed). the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/resume_report_test.sh, docs/port/tests.tsv:tests/resume_report_test.sh row]
estimate_lines: 200
easy: false
---

# resume_report_test drives swarm.sh agent from outside

No deps in this epic. Tests-only, on the bash (P2 step 1). tests/resume_report_test.sh sources bin/lib/agents.sh, stubs policy, require_trusted, require_claude, record_agent, nap, free_agent_name, clean_env, next_pane and deliver_prompt, and calls start_agent and resume_refusal (tests/resume_report_test.sh:62-90, docs/port/tests.tsv:132). It reaches require_herdr_version, agent_env_names, resume_refusal, resume_file, plan_mark and codex_out_dir unstubbed, so every story that turns one of those into a binary_run line depends on this one. Rewrite each check to run `swarm.sh agent` with herdr and claude stubs on PATH (tests/env_allowlist_test.sh:46-74 is the model): the reported resume command (report-agent's argv), the .argv and .py files under the resume dir, a refusal for an apostrophe, a control character, more than 64 arguments and more than 8 KiB, and the written restore wrapper run by hand (it scrubs the environment, remakes its ZDOTDIR, refuses a folder that is not this user's). Name each contract and its outside check in the PR.

**Done when:**
- (1) tests/resume_report_test.sh sources no bin/lib file and passes on the bash. (2) On a worktree copy without .git, each contract goes red with its rule broken: resume_refusal's 64-argument limit raised, its 8 KiB limit raised, the apostrophe check dropped, the control-character check dropped, the wrapper's uid check dropped, report-agent's command cut to `claude --resume <id>`; the PR quotes the FAIL lines. (3) docs/port/tests.tsv's row for it is updated as tests/port_tests_list_test.sh requires, and that test passes.
