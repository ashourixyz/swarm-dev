---
kind: code
status: blocked
epic: after-ports-tidy
risk: high
depends_on: [stage3-exit]
needs: "stage3-exit: nothing here merges before the last port patch (HLD:484; docs/reference-merging.md:1721)"
touches: ["internal/tidy/oldlead.go", "internal/tidy/oldlead_test.go", "cmd/swarm/tidy.go:runTidy", "cmd/swarm/tidy.go:tidyCmdDeps", "cmd/swarm/tidy_test.go:TestTidyListsSupersededLead", "internal/optimise/tidy_test.go:TestTidyCandidatesSupersededLead", "tests/tidy_lead_test.sh", "scripts/test-map.tsv", "docs/reference-lead.md:swarm.sh tidy [--yes] superseded lead paragraph", "bin/swarm.sh:usage: tidy [--yes] superseded lead line", "scripts/allow/stage-<n>/tidy-lead-list.md"]
estimate_lines: 290
easy: false
---

# Plain tidy lists a superseded lead's wait --lead and watch processes, each checked by pid and start

Needs stage3-exit (HLD:484).

First, read-only on this machine, check what CLAUDE_PID names (HLD:61, HLD:353).
The live lead file is the main checkout's `.swarm/lead/leads.tsv`. The main checkout is the first `worktree` line of `git worktree list --porcelain`.
Your shell's SWARM_PROJECT names your worktree, which has no lead file, so read the main checkout's file directly and run no `swarm.sh` against it.
For each pid in it that is still alive, run `ps -o pid=,ppid=,lstart=,command= -p <pid>` and the same for its parent.
In the PR body, record only what kind of process each pid is: a per-session claude, or a daemon that more than one session's row names. Never paste a command line.
If it finds a shared daemon, the rule below still fails closed and lists no target, and the PR body says that the stop then has nothing to stop on this machine.

The rule goes in a new file, internal/tidy/oldlead.go, as a function that tidy-stop-lead calls.
It reads internal/leadfile through File.Read and Replay, and leaves that package unchanged, since after-ports-lead-items changes it.
The superseded sessions come from Replay. Each one's root is the pid and start of its last row.
A session whose last row has pid 0 or start `-` (leadfile.NoStart) has no root: it gets no ps walk and no target, and its line says its pid was not recorded.
With no superseded session there is no ps read and no section.
Otherwise there is one bounded `ps -A -ww -o pid=,ppid=,lstart=,command=` read through iface.AgentRunner.ProcessesWide, under a named bound.

A root is gone when no process has that pid with that lstart (leadfile.StartOf's rule).
A live root is shared, and fails closed with no target, when any of these holds:
- the current lead's row has pid 0 or start `-`, so where the current lead runs is unknown. Every root is shared then.
- the current lead's pid equals the root's, as a rekeyed old id of the lead's own process does (cmd/swarm/lead_cmd.go:93-96).
- another session's row names the same pid and start.
- the current lead's process, matched by pid and start, is the root, under it, or over it.
- a claude process other than the root runs under it.
- the root's own command line is no claude, as a daemon's may not be.

A claude is a process whose argv0 has the base name `claude`, or whose command line holds `@anthropic-ai/claude-code` or `claude-code/cli.js`, or whose binary is inside a `Claude.app` folder.
The shared daemon of HLD:61 is this case. The section then says, in plain words, that the root is shared and names its pid, and lists nothing under it.

Otherwise the rule walks the root's descendants by ppid, by internal/codexreview/stop.go:53 Tree's rule: children first, each pid once.
Do not import internal/codexreview, which pulls in review, start and waitagent.
- A target is a process whose command line, split on spaces, holds a word with the base name `swarm.sh` followed by `wait` and then a word `--lead`, or followed by `watch`, and that started no earlier than the root. A start that cannot be parsed is no target.
- A target's whole subtree belongs to it, and each process in it is a target too. Re-read how `wait --lead` runs at build time. On main today it does its work in a child whose command line is the binary's path, with no `swarm.sh`: bin/swarm.sh:636-637 runs it through binary_run, whose exec has no `-a` (bin/lib/binary.sh:457,538-539). Once port-lead-wait's lw-switch has merged, which stage3-exit waits on, it is one exec'd process with argv0 `swarm.sh` (BINARY_EXEC_NAME, bin/lib/binary.sh:471). The rule handles both shapes, and fixture cases cover both.
- A `swarm.sh merge` (the `swarm.sh` word followed by `merge`) and everything under it is kept as a running merge, inside a target's subtree too. A target with a merge under it is kept too, so a stop never ends a merge's parent.
- Anything else is kept as not a wait --lead or watch.
- The root is never a target.

The section prints only pids, session ids (ValidID already limits them to letters, digits and dashes), fixed kind labels (`wait --lead`, `watch`, `merge`, `other`) and fixed reasons. It never prints a command line, and strips control characters from any field it prints.

Plain `swarm.sh tidy` prints the section after Worktrees, whatever Worktrees' exit, and keeps that exit. A Panes die prints none.
No line of it starts `  remove  `, so optimise's TidyCandidates count (internal/optimise/tidy.go:50) is unchanged.
`tidy --yes` prints no such section and makes no ps read, so the drive never reads ps.
A ps read that fails or is cut short says so in one line, and leaves tidy's exit unchanged. So does a lead file that cannot be read.

Docs, in this PR:
- a paragraph in docs/reference-lead.md's **`swarm.sh tidy [--yes]`** block, on what the section lists and why a root counts as shared.
- a new usage line in bin/swarm.sh right after line 36. It does not lengthen line 36.

tidy-ended-trees edits line 36 and the same reference-lead.md block. The two stories' touches clash on purpose, so the conductor builds them one at a time.
The usage text is in the diff run's fixtures, so add scripts/allow/stage-<n>/tidy-lead-list.md naming those lines, with n read from scripts/stage-from.txt at build time.

**Done when:**
- A Go table test (internal/tidy/oldlead_test.go) runs the rule over ps fixtures:
  - a superseded root with a `swarm.sh wait --lead` child, whose own child's command line is the binary's path with `wait --lead` and no `swarm.sh`, and a `swarm.sh watch` grandchild gives all three as targets
  - a `swarm.sh merge` child and its child are kept as a running merge, and a `wait --lead` with a merge under it is kept
  - the root is never a target
  - a root whose pid lives on with another lstart is gone and gives no target
  - each of these gives shared and no target: a root another session's row names; a root with the current lead's pid under it; a root under the current lead's process; a root with a second claude under it, once for each of the three claude matches; a root whose own command line is no claude; a current lead row with pid 0; one with start `-`; and a rekeyed old id that has the current lead's pid
  - a superseded row with pid 0 or start `-` gives no root and no walk, and its line says the pid was not recorded
  - a lookalike (`swarm.sh wait --leader`, `swarm_sh watch`) is no target
  - a child that started before the root is no target
  - a fixture line whose argv holds `Authorization: token x` and an escape byte puts neither in the output
- tests/tidy_lead_test.sh builds a real tree, never a hand-typed ps line. It starts a stand-in root with argv0 `claude`, and under it a real `swarm.sh wait --lead` in tests/wait_lead_fixture.sh's project, in whatever shape main's `wait --lead` has at build time (after lw-switch, one exec'd `swarm.sh wait --lead`). It also starts a decoy whose command line reads `swarm.sh merge <url>`. It writes a leads.tsv that marks the root's session superseded, with a current lead row for another live pid. Plain `swarm.sh tidy` then lists the bash `wait --lead` and its binary child as targets and the decoy as a running merge.
- A cmd/swarm test: plain tidy prints the section after the worktrees lines, `tidy --yes` prints none, and with no superseded row no ps read is made.
- internal/optimise's TidyCandidates gives the same count for plain tidy's output with the section as without it.
- A ps that fails gives the could-not-read line, and tidy's exit is unchanged.
- Each new test goes red with its rule broken, proved in a worktree copy without .git, and the PR quotes the FAIL lines. Removing the shared check turns the shared cases red. Dropping the subtree rule turns the binary-child cases red.
- tests/doc_check_test.sh passes, and the diff run passes with the allow entry.
- `gofmt -l .` prints nothing. go vet ./..., errcheck, go test ./..., the layer checks and scripts/select-tests.sh --run pass.
