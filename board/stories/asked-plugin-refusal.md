---
kind: code
status: blocked
epic: merge-asked
risk: high
depends_on: [stage3-exit, asked-flag]
needs: "asked-flag: RouteArgs' --asked-file path (internal/merge/route.go:RouteArgs), internal/merge/asked.go, and tests/merge_asked_test.sh's `# --- plugin cases` header. stage3-exit: the last stage-3 port patch cut, so this feature merges into the minor (docs/reference-merging.md:1723, HLD:484)"
touches: ["internal/merge/run.go:RunSteps", "internal/merge/run.go:steps", "internal/merge/run_test.go:asked plugin step cases", "internal/merge/asked.go:plugin refusal", "internal/merge/asked_test.go:plugin refusal cases", "cmd/swarm/merge_checks.go:askedPlugin", "cmd/swarm/merge.go:steps", "tests/merge_asked_test.sh:plugin cases", "docs/reference-merging.md:merge --asked-file plugin line"]
estimate_lines: 170
easy: false
---

# merge --asked-file refuses a PR that changes .claude-plugin/plugin.json, and refuses when it cannot tell

Needs asked-flag: RouteArgs' --asked-file path, internal/merge/asked.go, and tests/merge_asked_test.sh's `# --- plugin cases` header.
Needs stage3-exit: the last port patch is cut.

Carve-out (HLD:474): it changes internal/merge, so the plan's board PR lists it. The user's go of 2026-12-16 (HLD:539-541) covers it, so it is written `blocked`.

A version bump merges only with `swarm.sh merge --release`, which holds the retro, patch and docs checks (HLD:264).
Today nothing on the story route refuses .claude-plugin/plugin.json: the protected hold holds it in the plugin's own repo (protectedOwn, internal/merge/protected.go:40-43), and with merge_protected = on not even that (Unlifted, :113-116).
asked-holds lifts the protected hold on asked runs, so this step must be on main first: it is what still refuses the file then.

The step:
- RunSteps (internal/merge/run.go:51) gains `Asked func() bool`, which mergeRun.steps (cmd/swarm/merge.go:155) sets from the parsed args. A nil Asked is a run with no --asked-file, so the other RunSteps literals in tests stay as they are. asked-unlisted gates a step on it too.
- steps() (run.go:194) adds one step on an asked run, after HeadCheck (:208) and before StoryFiles (:209), and on no other run. RunSteps gains its func, AskedPlugin.
- Its rule is one func in internal/merge/asked.go, AskedPluginWhy(url, head, files string, ok bool). It refuses when a line of the file list names routePluginFile (route.go:69) in any case of letters. The list has a renamed or removed file's old path on a line of its own (GuardPinnedFiles, internal/merge/guard.go:57-73), so a rename away from the file is refused too. Refusal: `--asked-file: <url> changes .claude-plugin/plugin.json; a version bump merges with swarm.sh merge --release`.
- It fails closed: a list that could not be read (ok false, or the compare cut at its bound) refuses with `--asked-file: cannot tell whether <url> changes .claude-plugin/plugin.json (its files at <h7> could not be read: <why>); a version bump merges with swarm.sh merge --release`. It never reads a failed list as empty.
- The wiring, cmd/swarm/merge_checks.go:askedPlugin, reads the list with m.pinned (:126-131) on its own read. Nothing caches pinned, so an asked run makes one more files-status read than a plain one; the PR says so. storyFiles (:103) is left as it is.

The HLD names plugin.json only. .claude-plugin/marketplace.json is not refused here; widening it is the user's call (contradiction 10 of the plan).

Docs: a docs/reference-merging.md line after asked-flag's --asked-file paragraph: the refusal, its fail-closed line, and that a version bump goes through `--release`.

Once this machine's plugin holds asked-guard's rule, a command with the word --asked is refused in an agent's session. Write the word only in files (the Write tool, `git commit -F`, `gh pr create --body-file`), and keep it out of the PR title.
Mutation proofs on a worktree copy without .git.

**Done when:**
- (1) go test ./internal/merge/:
  - AskedPluginWhy refuses `M .claude-plugin/plugin.json`, `M .CLAUDE-PLUGIN/Plugin.json`, and a rename whose old-path line is `.claude-plugin/plugin.json`, each with the plugin line.
  - It passes a list without the file, and a list naming `docs/.claude-plugin/plugin.json`.
  - With ok false it refuses with the cannot-tell line, for an empty list too.
- (2) go test ./internal/merge/: steps() with Asked giving true has AskedPlugin right after HeadCheck and before StoryFiles; with Asked nil or false it has no AskedPlugin step, and the steps are as they were.
- (3) tests/merge_asked_test.sh plugin cases, no HERDR_ENV, merge = agent, in a repo that is not the plugin's own (so no protected hold masks it), a story PR in review:
  - one that changes .claude-plugin/plugin.json, and one that renames .CLAUDE-PLUGIN/Plugin.json away, are refused with the plugin line and no `pr merge` call; the same PRs with no --asked-file merge
  - a files read that fails (the compare stub exits non-zero) is refused with the plugin step's cannot-tell line and no `pr merge`; the same PR with no --asked-file is still refused, by ProtectedHold's unreadable-files hold (internal/merge/protectedhold.go:96), as today
- (4) On a worktree copy without .git each goes red and the PR quotes the FAIL lines:
  - a failed read let through
  - only a rename's new path read
  - the match made case-sensitive
  - the step left off asked runs
- (5) The doc line is in. gofmt -l . prints nothing. go vet ./..., errcheck, go test ./..., tests/merge_rules_own_release_test.sh and scripts/select-tests.sh --run pass.
