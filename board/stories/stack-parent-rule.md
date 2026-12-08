---
kind: code
status: blocked
epic: v041-fixes-speed
fix: true
depends_on: [readonly-folder, ]
needs: readonly-folder: bin/readonly/ and tests/readonly/, where _stack-text registers as read-only.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/stacktext/stacktext.go, internal/stacktext/stacktext_test.go, cmd/swarm/stack_text.go, bin/ported/_stack-text, bin/lib/build.sh:story_brief parent rule line, bin/lib/lifecycle.sh:restack_children nudge text, tests/epic_briefs_test.sh:parent rule case, tests/stacked_restack_test.sh:nudge case, docs/reference-building.md:stacked builds parent rule, scripts/test-map.tsv:internal/stacktext row, bin/readonly/_stack-text, tests/readonly/_stack-text]
estimate_lines: 180
easy: false
---

# A stacked builder's brief forbids merging a parent's branch unasked, and the restack nudge names the main merge and the Go build

Needs readonly-folder: bin/readonly/ and tests/readonly/, where _stack-text registers. Retires, with stack-merge-guard, the memory note swarm-dev-stacked-build-parent-merge. A builder that merged its unmerged parent's story branch blocked the dropped-lines check until the parent landed. New rules package internal/stacktext: ParentRule() is the brief's line (merge no other story's branch; only a Stacked line or a restack nudge names one to merge), and Restack(slug, base, parents) is the nudge restack_children writes today (bin/lib/lifecycle.sh:3917, from https://github.com/ashourixyz/swarm-dev/pull/1334) with two steps added: `git merge origin/main`, then `go build ./... && go vet ./...` before the push. Entry `_stack-text rule|restack <slug> <base> <parents>` in cmd/swarm/stack_text.go prints them; marker bin/ported/_stack-text. story_brief (bin/lib/build.sh:604) prints the rule line in every builder's brief, and restack_children writes the nudge from the entry. It writes nothing, so it registers as read-only the way readonly-folder sets up: the files bin/readonly/_stack-text and tests/readonly/_stack-text. stack-merge-guard adds the guard's refusal on top of this. The PR names brief-go (port-story) as the story that moves the brief's caller to Go. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue.

**Done when:**
- (1) go test ./internal/stacktext/ passes: Restack's text names the origin/main merge and the go build and vet step before the push, and ParentRule names the Stacked line and the nudge. (2) tests/stacked_restack_test.sh's nudge case checks the two new steps. (3) tests/epic_briefs_test.sh finds the rule line in a builder's brief. (4) docs/reference-building.md's Stacked builds section says so, its own item. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
