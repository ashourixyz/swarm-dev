---
status: active
hld: 2026-11-18-swarm-dev-v0-32-go-rewrite
depends_on: [readers-exit, port-merge, port-upgrade, reread-port-guard]
---

# The guard hook is Go behind hooks/merge-guard.sh: every rule it has today, with no bash fast path and no python3

Stage 3 of the [v0.32 Go rewrite HLD](../hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md).

**Done when:** (1) hooks/hooks.json is unchanged, and hooks/merge-guard.sh is a wrapper that finds the binary and runs it. (2) Every case of tests/merge_guard_test.sh and tests/guard_forms_test.sh gives the same exit code, the same `merge-guard: blocked (<form>)` message and the same event line, and the hook differential run is clean. (3) With no binary the hook refuses a command that says merge, in any project, and inside a swarm project a command that says one of the forms the guard blocks because they lose work: a cd joined by `;`, and git checkout, switch, restore, reset --hard, stash and clean. Each refusal is one line that says the guard cannot run and names the fix, `swarm.sh version`. The rest pass: pkill, killall, a `gh pr checks` loop and a bare `make test` among them, and a lose-work form outside a swarm project. One fixture file holds a command per lose-work form. The Go guard and the no-binary wrapper both refuse every line of it, and a test fails when the guard blocks a lose-work form the file lacks. The hook never downloads or builds, shown with an empty plugin folder and gh and go stubs that fail on any call. (4) After `swarm.sh update`, `upgrade`, an agent start or any other swarm.sh call the binary is there: a test makes a session's first Bash call after each and finds the guard running. (5) From a worktree of a forbidden project the hook writes no event line. (6) The harness shows the hook starts no python3, awk, sed or perl, with a binary and without one, and it ends within the time CI's fixture sets, on the first run after an update too. (7) Stage 3's allow list has the entry for the no-binary refusals: with no python3, v0.31.2 passed the commands that lose work (hooks/merge-guard.sh:43-45). With no binary and SWARM_AGENT set, the hook also refuses pkill, killall and `kill $(pgrep ...)`, which can end another session's process and lose its work (hooks/merge-guard.sh:17-19,37) (critic).

**Out of scope:**
- The other four hooks and the gh shim (port-hooks)
- Changing what the guard refuses when its binary is there
- Adding a timeout to the guard in hooks.json
- Signing the binaries

**Constraints:**
- Port rules P1 to P6 and P8.
- hooks/ and the guard's Go package are protected: the user merges every PR here.
- The guard is 45 lines of bash around one Python shell parser of about 700 lines (hooks/merge-guard.sh:47-752): contradiction 3. It is one unit over the 300-line cap, so its Go lands first as code no hook runs, in stories under the cap with Go tests of the parser, and the last story switches the hook and deletes the Python. Until then the Python is the only guard that runs (contradiction 18).
- The whole parser sits in internal/guard, not in a shared package (ship-gates).
- Its bash fast path (hooks/merge-guard.sh:30-45) goes, so every Bash tool call starts the binary (HLD:244-248).
- The guard hook has no timeout (hooks/hooks.json): a hung binary stalls every Bash call in every session with the plugin on.
- Every swarm.sh call fetches the binary (binary-fetch) and update runs the new wrapper once (release-client), so this epic edits no other epic's package. After Claude Code updates the plugin by itself, a session has no binary until some swarm.sh call. In that window the hook fails closed for a command that says merge or loses work (HLD:238-243; the user, 2026-11-19), under exception 2 (HLD:276-277).
- With no binary there is no parser and no reading of the tree as the guard reads it (hooks/merge-guard.sh:47-752). So the wrapper matches words, as the fast path does today (:33-41), and tells a swarm project the way the guard does (:2-4). It refuses more than the guard would, a safe `git checkout -b`, `stash list` or `clean -n` too, until a swarm.sh call fetches the binary: contradiction 25. The lose-work forms are the ones the guard's header names (:9-16).
- The wrapper's word match is bash alone. The fast path uses sed and tr today (hooks/merge-guard.sh:35), and bash-retired's test fails a hook that starts sed, awk or perl.
- Hooks load when a session starts, so an old session keeps the bash guard until it restarts. Both write the same event lines.
- The wrapper runs on bash 3.2.
- The docs say the guard needs python3 (docs/reference-merging.md:801,810,874; docs/reference-lead.md:644): they move with the port. README.md's update section gains the run-once step, and says what the hook refuses until then.
- Port rules P13 and P14.

**Checks before every stage:**
- On a merge conflict in a list file (docs/port/*.tsv, tests/speed_list.txt, tests/nopy_list.txt), keep both sides.
- A comparison test that runs bash or Python the plan deletes records its outputs as Go testdata, or skips once it is gone.

**Planned ahead (2026-12-06):** the user asked to plan this epic before the epics it waits on land. Every story is blocked on them as well as its own dependencies.

**Re-read (2026-12-24):** the stories were re-read against main at 07122aafa (reread-port-guard). 4 kept, 0 dropped, 13 re-scoped. The plan was written at be10c1f5a. The stories cite the hook's Python by function, so the script pass diffed each function's body: Shell, the merge rules, the gh and git word readers, the checkout and project readers and the record's helpers are unchanged, and every story still ports or tests code main runs, so none is dropped. Three merges changed the guard since the plan (#1653, #1957, #2495), and each change is now in its story:
- the kill rules moved to Go: kills_others is gone, and kill_check asks the binary's `_kill-check`, whose rule is internal/guard/stop.go's StopKill; a stop signal is refused in every session. pg-verdicts-go drops kills_others, pg-loss-rules-go calls StopKill in process, and pg-forms-tests' mutation proof breaks the Go.
- an agent's merge of another story's branch (story_git, story_merge, `_stack-allow check`), read also for an agent's call outside every swarm project through its board (agent_board, stories-only): pg-loss-rules-go, pg-run-go, pg-call-go (the Call's new inputs), pg-checkout-go (a new caller of git, with git's own options).
- shared readers: unwrap, cut out of runs_suite, and git_args, with GIT_VALUES in place of -C and -c alone: pg-make-test-go.
- gh pr checks read behind wrappers (polls_checks), and the hook on Monitor too: pg-loss-rules-go, pg-call-go.
- with no binary to ask, main passes the kill and story-branch rules, so the no-binary answers change at the switch beyond the plan's: pg-guard-fixtures (a fixture for each new verdict), pg-nopy-refusals (that third route stays as main has it), pg-switch (the no-binary and fast-path cases, and the lines that go false).
- the fast path's sed splits at \v, \f and \_ too: pg-nopy-refusals.
- internal/guard is on main (stackmerge.go, stop.go), with its package doc and its scripts/test-map.tsv row (:488): pg-parser-go adds no doc.go and no new row; pg-checkout-go rewords the doc. stackmerge.go's package-level names carry no file prefix (storyPrefix, slugRe, integrates, valueLongs, valueShorts, optionalShorts), so a wave-1 file must not reuse any of them.
- `_guard` gets its bin/ported/ marker, which TestTableMatchesMarkers already wanted at the plan's commit (cmd/swarm/frame_test.go:197): pg-run-go.
- update runs in Go: pg-binary-there's (b) break point is in cmd/swarm/update.go.
- the lead's checkpoint before a port patch (AGENTS.md:111-112), and a patch that is no longer v0.32.x: pg-live-check.

Kept unchanged: pg-git-words-go, pg-merge-rules-go, pg-agent-fields-go, pg-forms-file-go. No depends_on line changed; reread-port-guard, the one line order-board added here, is still in this epic's depends_on.

Decided in this re-read, as main has it; the user may overrule: `stop signal` and `merge of another story's branch` do not lose work in the table's sense, so tests/guard_lose_forms.txt holds no line for them, and the no-binary wrapper's words do not refuse them, as main passes both with no binary today. A story-branch git merge with no binary is still refused, by the merge word. A git cut short in the story-branch rule passes ErrGitBound up, as the lead's call of 2026-12-07 has every caller of the bounded git do.

Size: pg-loss-rules-go's estimate is now 380, past the 300-line cap; pg-run-go is 310 and pg-switch 320, and pg-parser-go was 320 in the plan. The lead may split the story-branch rule (story_git, story_merge and the stories-only walk) into a story of its own, which pg-loss-rules-go's walk calls through a func: that adds a story and one level to the chain to pg-switch.

Carve-out (board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md:474): the changed stories that touch internal/guard or hooks/merge-guard.sh, given the go by the user's standing approval of 2026-12-16 (that HLD's :541, the lead approves every carve-out a stage-3 re-read gate lists), so they go straight to `blocked`, not `later`: pg-parser-go, pg-checkout-go, pg-verdicts-go, pg-call-go, pg-make-test-go, pg-loss-rules-go, pg-run-go, pg-nopy-refusals, pg-switch. None names env:. pg-forms-tests, pg-guard-fixtures, pg-binary-there and pg-live-check changed too but touch neither, and stay `blocked`.

Re-checks in this gate's scope. The lead reads each story against main once its upstream merges:
- pg-binary-there, on upg-tests-first (the fixture's binaries and swarm-dev-pre root) and on upg-switch (route (c) through the Go upgrade).

**Decided by the lead (2026-12-07), as the plan proposed; the user may overrule any of these:**
- the words the hook refuses when the guard cannot run, for you to clear on the board PR (the epic's Your part). (a) Anywhere: a call that says merge, through quotes and backslashes. (b) Inside a swarm project: the word cd followed later by `;`, and the word git followed later by checkout, switch, restore, stash or clean, or by reset and --hard. (c) Inside a swarm project with SWARM_AGENT set: pkill, killall, and kill before $(pgrep, $(pidof or a backticked pgrep or pidof. Everything else passes: a gh pr checks loop, a bare make test, a lead's pkill, and (b) outside a swarm project. Matching by word refuses more than the guard does, such as `git checkout -b`, `git stash list` and `echo git clean` (epic contradiction 25). The routes: until pg-switch, python3 missing or exiting other than 0 or 2 (pg-nopy-refusals); after it, no binary, a binary that cannot run, any exit but 0 or a real answer, and the binary's own cannot judge (pg-switch).
- the word refusals land first as their own fix: true story, pg-nopy-refusals, on today's two routes where python3 cannot run the check: it is missing, or it exits other than 0 or 2 (hooks/merge-guard.sh's no-python3 line and its exit tail). That is the v0.31.2 difference the epic's Done when (7) names. pg-switch then moves the routes to the binary's, and the line's cause and fix to `swarm.sh version`. The cost: for one stretch, a machine with no python3 also refuses those words. Such a machine cannot run swarm.sh before bash-retired anyway. The other way is to fold them into pg-switch as fix: true, which puts pg-switch over the 300-line cap and mixes a port with a behaviour change.
- an agent's `kill 0` or `kill -<n>` when the guard cannot run. The guard refuses it (kills_others), but the epic's Done when (7) lists only pkill, killall and `kill $(pgrep ...)`. The plan follows the epic: it passes them by word, and tests/guard_lose_forms.txt holds no such line, since the no-binary wrapper must refuse every line of it. Say if they should be refused too.
- three narrow places where the Go guard, with its binary there, may answer otherwise than the Python. (i) Nesting: Parse and check stop at named depths with RecursionError's line. The Python's limit falls where its 1000 frames run out, which moves with the python3 version, so calls nested between the two depths differ: both refuse, with a different line. The fixtures pin 20 levels (both parse) and 1000 (both refuse alike). JSON nesting is the same kind: pyjson stops at 10000 levels, and json.load raises RecursionError much sooner, so a call nested between the two is read by the Go and refused by the Python when it says merge. (ii) Stdin bytes that are not UTF-8: the Go reads them as a UTF-8 session's Python does (UnicodeDecodeError, refused when the call says merge). Under a C or POSIX locale the Python reads them with surrogateescape and goes on. Claude Code sends JSON it encodes itself. (iii) ~user: os/user, with cgo off, reads only /etc/passwd on Linux, so a user only NSS knows stays as written where Python's pwd finds it. Recommendation: accept all three. Each is named in a test. Say if any must match the Python, and it becomes a fix: true story with its allow entry.
- an agent started after Claude Code installed a newer plugin copy loads that copy, which has no binary until the agent's own first swarm.sh call (codex). The epic's constraints already accept this window for updates Claude Code makes by itself. pg-binary-there checks the copy installed_plugins.json names. In the newer-copy case, the hook refuses by word and names `swarm.sh version`, which pg-switch's no-binary cases cover. Say if an agent start must fetch the newest copy's binary first: that would be a fix: true story in port-agent-starts' code, outside this epic.

**Your part:**
- Carve-out (HLD:480-485): every story is listed: all of them touch the guard. You clear them on the board PR, and with them the list of words the hook refuses with no binary.
- Lead: shared step L2 (below): cut patches to the prerelease ref as ports merge, and roll back by the ref if the swarm stalls.
- You merge every PR in this epic: hooks/ and the guard's Go package are protected.
- Lead and you: after any plugin update, run `swarm.sh version` once before other work. Until then the hook refuses by word, which is more than the guard would.
- Lead: once the switch has shipped, restart the sessions and check in a live session that a raw merge and a `git reset --hard` are still refused, before port-hooks starts.

**Areas:**
- hooks/merge-guard.sh
- internal/guard
- tests/
- docs/reference-merging.md
- docs/reference-lead.md (the guard)
- README.md (updating)

**Shared rules cited above:**
- L2: Lead: cut a v0.32.x patch to the prerelease ref as ports merge (HLD:307). If the swarm stalls, revert or fix the port on main, move the ref back and restart the sessions (HLD:433-436). After each patch, and before and after each stable move, the lead checks that stable and prerelease point at their expected tags: the lead and every agent share one gh login, so the ruleset cannot tell an agent's push from the lead's.
- P1: No stage: line. Every story is port: true, fix: true or tests-only. Anything else merged after v0.32.0 makes `next` ask for a minor (bin/lib/board.sh:477). A fix to code still in bash goes into the PR that ports it, by the rule of board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md § 2.
- P2: The six port steps (HLD:250-262). A tests-only PR first rewrites the inside-reaching tests to drive swarm.sh from outside, passes on the bash, and shows each rewritten check can fail. The port PR then adds the Go, deletes the bash and Python it replaces, adds the command's marker file, repeats the mutation proofs on the Go, corrects every doc line that names a deleted file, and shows a clean differential run against the tree just before.
- P3: One copy of each rule (goal 3). When bash left behind still calls a ported rule, that bash runs the binary for it in the same PR, through a `_` entry.
- P4: The Go takes the same lock files the same way and writes the same file formats (HLD:337-338,447-449). While any bash caller of a lock is left, a test has the bash hold it while the Go waits, and the reverse.
- P5: Rules packages reach herdr, gh, git and files only through the four interfaces, and time through the clock (go-layers). Every gh, herdr and git call keeps its time bound. SWARM_FORBID_PROJECT is refused (bin/swarm.sh:201-211).
- P6: The reviewer reads the deleted bash against the Go, rule by rule, with the inventory as the checklist (HLD:261-262; rules.md:13).
- P8: The file lists shrink with the files: the shellcheck list (Makefile:37; .github/workflows/ci.yml:41; AGENTS.md), py_compile (ci.yml:44), LINT_FILES (Makefile:47) and scripts/test-map.tsv's rows.
- P13: A port's check that it starts no python3, awk, sed, perl or curl covers the ported body. The frame's own starts, such as the awk that checks SWARM_SLEEP_SCALE (bin/swarm.sh:120), are port-frame's, and the full check with a failing python3 on PATH is bash-retired's.
- P14: Any story, in any stage, that changes output on purpose adds its entry to its stage's allow list in its own PR, citing the story and the exact lines. port-checks writes the entries for the stories that merged before the list existed, ship-gates' two at least.
