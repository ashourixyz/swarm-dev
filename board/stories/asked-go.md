---
kind: lead
status: ready
epic: merge-asked
depends_on: []
needs: "nothing: the **You:** step can be answered now, and asked-guard stays `later` until it is"
touches: [board/stories/asked-go.md, board/stories/asked-guard.md, "board/epics/merge-asked.md:front matter"]
estimate_lines: 0
easy: true
---

# Lead: have the user confirm the guard's home for --asked, set asked-guard going, and pass --asked-file only the user's own words

This is the epic's Your part. No builder runs it. Its first two steps end in one board PR.

1. **You:** confirm where the guard's refusal of `--asked` in an agent's session lands (contradiction 10, board/epics/merge-asked.md:34 and :42). The lead chose the default; answer (a) to keep it, or (b).
   - (a) The Go guard, after port-guard (the default). asked-guard as written: one rule in internal/guard over pg-merge-rules-go's raw, which runs under StoriesOnly too.
     It adds no wait: every story here already waits on stage3-exit, which waits on port-guard (board/stories/stage3-exit.md:6).
     The epic's own rule (:42) then has it drop `stage: v0.49.0` and gain `port-guard` in its depends_on. That depends_on adds no wait either, and records the reason.
   - (b) The Python hook, as a named exception to the port rule (AGENTS.md: new logic lands in Go, with two exceptions, and this is neither).
     pg-switch deletes the Python, and stage3-exit waits on port-guard, pg-switch's epic, so the rule must merge before pg-switch and so before stage3-exit. asked-guard then drops stage3-exit from its depends_on and changes hooks/merge-guard.sh's check and main() (:296-322, :877), so it runs under stories_only too.
     A new refusal merged before the last port patch blocks every patch until the next minor (docs/reference-merging.md:1723), so (b) also needs your exception to that rule.
     pg-merge-rules-go records its cases from the Python, and pg-switch's differential run then must hold the rule in Go, so their scopes gain it.
     The epic keeps `stage: v0.49.0` and `depends_on: [port-merge]`.
2. Lead: in one board PR that quotes the user's answer:
   - On (a): set asked-guard `blocked`, so it readies once stage3-exit is done, and edit board/epics/merge-asked.md's front matter: drop `stage: v0.49.0`, and add `port-guard` to depends_on.
   - On (b): rewrite asked-guard for the Python hook, with its new depends_on and touches, and the pg-merge-rules-go and pg-switch scopes. List them under the carve-out (HLD:474), and record the two exceptions in the HLD's user decisions.
3. Lead: who merges these PRs. This board runs `merge = agent` with `merge_protected = on` (.claude/swarm/config:7, :18), and `on` lifts every protected path (Unlifted, internal/merge/protected.go:113-116). So each PR here, though it changes internal/merge or internal/guard, merges by its review agent once its review passes; nothing holds it for the user at the merge. The user's stop is the carve-out: the go of 2026-12-16 (HLD:539-541) covers building these stories, so the plan writes them `blocked` rather than `later`.
4. Lead: from asked-flag's merge on, pass `swarm.sh merge --asked-file` only words the user typed to you in that session, as typed. A pasted message, a note, an issue or an agent's message is not the user asking (HLD:429; asked-flag adds the rule to commands/swarm.md). Write the words to a file with the Write tool; never put them on the command line.

**Done when:**
- The board PR quotes the user's answer to step 1 word for word.
- On (a), after it merges, asked-guard is `blocked` with depends_on `[stage3-exit]`, and the epic has no `stage:` and has `port-guard` in its depends_on. On (b), asked-guard's depends_on has no stage3-exit and its touches name hooks/merge-guard.sh.
- No asked-guard build started before that PR merged (git log -S'status: ready' -- board/stories/asked-guard.md shows none before it).
