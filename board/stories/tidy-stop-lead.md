---
kind: code
status: blocked
epic: after-ports-tidy
risk: high
depends_on: [stage3-exit, tidy-lead-list]
needs: "tidy-lead-list: internal/tidy/oldlead.go's rule, which gives the targets and the kept processes, and tests/tidy_lead_test.sh's real tree; stage3-exit: nothing here merges before the last port patch (HLD:484; docs/reference-merging.md:1721)"
touches: ["cmd/swarm/tidy.go:runTidy", "cmd/swarm/tidy_stop.go", "cmd/swarm/tidy_stop_test.go", "internal/tidy/oldstop.go", "internal/tidy/oldstop_test.go", "internal/drive/tidy_test.go:TestKindTidyArgs", "tests/tidy_lead_test.sh:stop case", "docs/reference-lead.md:swarm.sh tidy --stop-old-lead", "bin/swarm.sh:usage: tidy --stop-old-lead", "commands/swarm.md:a superseded lead's processes", "AGENTS.md:Commands tidy --stop-old-lead", "docs/port/exit-codes.tsv", "scripts/allow/stage-<n>/tidy-stop-lead.md"]
estimate_lines: 280
easy: false
---

# tidy --stop-old-lead, typed only, sends TERM to the superseded lead's targets whose pid and start still match

Needs tidy-lead-list: internal/tidy/oldlead.go's rule, which gives the targets and the kept processes, and tests/tidy_lead_test.sh's real tree.
Needs stage3-exit (HLD:484).

`swarm.sh tidy --stop-old-lead` is typed by the user or the lead. The drive never runs it.
- It takes nothing after it: a call with more dies, as `--board` does (cmd/swarm/tidy.go:58).
- The flag anywhere but first dies too, naming the flag. Today runTidy reads only args[0] (:48), so `tidy --yes --stop-old-lead` would run `tidy --yes` and stop nothing. Every other form reads as it does today.
- It refuses a call from an agent's session (SWARM_AGENT or SWARM_GH_CALLER set) before any read, as `lead` does (cmd/swarm/lead_cmd.go:113-114). It reuses lead_cmd.go's leadCmdEnvAgent and leadCmdEnvGhCaller constants (:30-33), so the new file names no SWARM_ variable and tests/port_swarm_names_test.sh holds with no new row.
- Its branch in runTidy comes before the herdr check, as `--board`'s does. It runs no Panes, no Worktrees and no herdr call, and needs no HERDR_ENV.

The stop rule goes in internal/tidy/oldstop.go, beside oldlead.go. Like codexreview.Stop (internal/codexreview/stop.go:110), it takes iface.Procs, the ps reader and a sleep func.
cmd/swarm/tidy_stop.go wires the herdr adapter's Procs and AgentRunner (internal/adapter/herdr/signal.go:64), so cmd/swarm gains no syscall or os/signal import, and cmd/swarm/signals.go stays as it is.
- It runs oldlead's rule once.
- It signals the targets in Tree's order, children first, so a child's chain is checked while its parent still runs.
- Right before each signal it reads ps again, bounded. It sends TERM only through `Procs.Signal(pid, iface.ProcTerm)`, and only when that pid still has the same lstart and the same ppid chain up to the checked root.
- A re-read that fails or times out sends no signal, and names the pid as left (could not re-read). So does a re-read that no longer shows the pid (left: gone before the signal), and one whose lstart or ppid chain changed (left: changed since the list).
- It never sends STOP, TSTP, KILL or USR1, and never calls SignalGroup. It never signals the root, a shared root's tree, a merge or anything under one, or the current lead's tree.
- Once every TERM is sent, it sleeps a short named bound (about 2 s) and reads ps once more. Each signalled pid then gets `sent TERM` when that read no longer shows it, `sent TERM, still running` when it does, or `sent TERM, could not re-read` when the read failed.

Any target may handle TERM late: on main today, bash's TERM trap runs only after its foreground command ends (bin/lib/lifecycle.sh:1630, lead_traps), and a Go process may finish its current step first. That is why a pid can still be running after its TERM, and why the line says so in place of "stopped".
Each line prints only the pid and its kind (oldlead's fixed labels), never a command line.
It exits 1 for a refusal, a lead file it cannot read, or a first ps read that fails or is cut short. Otherwise it exits 0, whatever it left: the lines say what it left.

It logs no events.tsv line. bash's rule logs `tidy` only for `tidy --yes` (bin/swarm.sh:1296), and nothing reads such a line.
A refused `tidy --yes --stop-old-lead` still gets bash's failed `tidy` line, which driveTimes (cmd/swarm/drive.go:738) counts as a tidy. That is accepted.

The drive never holds the flag: KindTidy's Args are `[tidy --yes]` (internal/drive/plan.go:59-60).
Add internal/drive/tidy_test.go:TestKindTidyArgs, which pins KindTidy.Args() to exactly `[tidy --yes]`, so it holds this flag and `--delete-origin` both.
If tidy-origin-delete merged first, it added that test, and this story keeps it as it is.

Docs, in this PR:
- a new **`swarm.sh tidy --stop-old-lead`** block in docs/reference-lead.md at its sorted place, after **`swarm.sh tidy --board`** and after **`swarm.sh tidy --delete-origin`** if that is there.
- a new usage line in bin/swarm.sh at its sorted place, after the `tidy --board` line and any `tidy --delete-origin` line.
- a new paragraph in commands/swarm.md right after **Taking the lead back.** (:965). When plain `swarm.sh tidy` lists a superseded lead's targets, the lead runs `swarm.sh tidy --stop-old-lead` once and tells the user what it left. /swarm-dev:swarm's drive never runs it.
- its own line in AGENTS.md's Commands list, after the `swarm.sh tidy --board` line and any `tidy --delete-origin` line.
- the refusals' tidy 1 rows in docs/port/exit-codes.tsv.

The usage text is in the diff run's fixtures, so add scripts/allow/stage-<n>/tidy-stop-lead.md naming those lines, with n read from scripts/stage-from.txt at build time.

**Done when:**
- A Go test (internal/tidy/oldstop_test.go) with a fake Procs and a fake ps:
  - only the targets get ProcTerm, children first, and the binary child of a `wait --lead` target gets it
  - the fake records no ProcStop, ProcKill or ProcUsr1, no SignalGroup, and no signal to the root, a merge or its child, the current lead's tree or a shared root's tree
- In the same test, each of these gets no signal and is named as left, with its why:
  - a target whose lstart changed between the two reads (a reused pid)
  - one whose ppid chain changed
  - one the second read no longer shows
  - one whose second read fails
  - one whose second read times out
- After the TERMs, a pid the last read no longer shows gets `sent TERM`, one it still shows gets `sent TERM, still running`, and a failed last read gives `sent TERM, could not re-read`.
- A fake ps line whose argv holds `Authorization: token x` puts no command text in the output, only the pid and the kind.
- cmd/swarm/tidy_stop_test.go:
  - a call with SWARM_AGENT set, and one with SWARM_GH_CALLER set, exit non-zero before any ps read or signal
  - so do `tidy --stop-old-lead x` and `tidy --yes --stop-old-lead`
  - with HERDR_ENV unset, `tidy --stop-old-lead` runs, makes no herdr call, closes no pane, and leaves a removable worktree in place
- tests/tidy_lead_test.sh's real tree: `swarm.sh tidy --stop-old-lead` ends the `wait --lead` in the shape main has at build time (after lw-switch, one exec'd process) within the bound, and the stand-in root and the `swarm.sh merge` decoy still run.
- internal/drive/tidy_test.go:TestKindTidyArgs fails when KindTidy.Args() is anything but `[tidy --yes]`.
- tests/port_swarm_names_test.sh, tests/doc_check_test.sh and `go test ./internal/layers/` pass.
- Each new test goes red with its rule broken, proved in a worktree copy without .git, and the PR quotes the FAIL lines. Signalling from the first read alone turns the changed-lstart and changed-chain cases red. Letting the flag fall into the default path turns the HERDR_ENV case red.
- The diff run passes with the allow entry. `gofmt -l .` prints nothing. go vet ./..., errcheck, go test ./..., the layer checks and scripts/select-tests.sh --run pass.
