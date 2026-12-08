---
kind: code
status: blocked
epic: v041-fixes-speed
risk: high
fix: true
depends_on: [stack-parent-rule, ]
needs: stack-parent-rule: restack_children's nudge from `_stack-text`, which this adds the allow record beside (a shared touches part).; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/guard/stackmerge.go, internal/guard/stackmerge_test.go, cmd/swarm/stack_allow.go, bin/ported/_stack-allow, hooks/merge-guard.sh:agent story-branch merge, bin/lib/lifecycle.sh:restack_children allow record, bin/lib/build.sh:stacked start allow record, tests/merge_guard_test.sh:story branch merge cases, tests/stacked_restack_test.sh:allow record case, docs/reference-building.md:stacked builds guard line, scripts/test-map.tsv:internal/guard stackmerge row]
estimate_lines: 260
easy: false
---

# The guard refuses an agent's merge of another story's branch unless its Stacked line or restack nudge named that branch

Needs stack-parent-rule: restack_children's nudge from `_stack-text`, beside which this records the allowed parent. Retires, with stack-parent-rule, the memory note swarm-dev-stacked-build-parent-merge; the PR says so. A builder that merged its unmerged parent's story branch blocked the dropped-lines check until the parent landed. New file internal/guard/stackmerge.go: StoryMerge(words, allowed) refuses a `git merge` or `git pull` whose ref names a story branch (`story/<slug>`, with or without a remote) not in allowed. origin/main, the base branch and any ref that is not a story branch stay allowed. allowed is the set in .swarm/stack/<slug>, one parent branch a line. The guard's caller reads that set through the store and passes it in, since internal/guard touches no file. Entry `_stack-allow <slug> <parent branch>` in cmd/swarm/stack_allow.go adds a line there; marker bin/ported/_stack-allow. It runs where a stacked build starts on its parent's branch (the Stacked line) and where restack_children sends its nudge. hooks/merge-guard.sh asks the binary for an agent's git merge and pull, as it does for its other Go rules. With no binary it allows, as its other Go rules do. It reuses the parent the stack start already names. stacked-parents-go (port-status) later reads the same record and writes no second one. internal/guard and hooks/ are protected: the user merges it. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue.

**Done when:**
- (1) go test ./internal/guard/ passes with StoryMerge cases: `git merge origin/story/x` with x not allowed (refused); with x allowed (allowed); `git pull origin story/x` not allowed (refused); `git merge origin/main` (allowed); a merge of a non-story branch (allowed). (2) tests/merge_guard_test.sh (or the guard's existing test file) runs the hook as an agent: an unpermitted parent merge is refused with a message naming the Stacked line and the nudge; a merge the nudge named is allowed; the origin/main restack merge is allowed. (3) tests/stacked_restack_test.sh's nudge case finds the parent in .swarm/stack/<child>. (4) docs/reference-building.md's Stacked builds section says the guard refuses it, its own item. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
