---
kind: code
status: blocked
epic: v041-fixes-speed
port: true
depends_on: [readonly-folder, ]
needs: readonly-folder: bin/readonly/ and tests/readonly/, where _fix-main-slug registers as read-only.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/fixmain/fixmain.go, internal/fixmain/fixmain_test.go, cmd/swarm/fix_main_slug.go, bin/ported/_fix-main-slug, bin/lib/board.sh:fix_main_wrote, bin/lib/board.sh:fix_main_slug_why, tests/diff_fixtures_fix_main_slug.sh, scripts/test-map.tsv:internal/fixmain row, bin/readonly/_fix-main-slug, tests/readonly/_fix-main-slug]
estimate_lines: 160
easy: false
---

# fix_main_wrote and fix_main_slug_why run in Go, called from the bash

Needs readonly-folder: bin/readonly/ and tests/readonly/, where _fix-main-slug registers. The Go follow-up of plan-slug-fix-main (https://github.com/ashourixyz/swarm-dev/pull/1464, merged in bash). fix_main_wrote (bin/lib/board.sh:1287-1297) says whether swarm.sh wrote story <slug> as a fix-main story; fix_main_slug_why (:1298-1310) says why a planner's story may not take a fix-main- slug. Both run from build_story (bin/lib/build.sh:812-814) and board_pr (bin/lib/lifecycle.sh:163). New rules package internal/fixmain: Wrote and Why, rule for rule, over what the bash reads (passed in by the caller). Entry `_fix-main-slug <slug>` in cmd/swarm/fix_main_slug.go exits 0 when fix_main wrote the slug, and otherwise prints the why line (empty when the slug may be taken); marker bin/ported/_fix-main-slug. The two bash functions become thin calls of it. It writes nothing, so it registers as read-only the way readonly-folder sets up: the files bin/readonly/_fix-main-slug and tests/readonly/_fix-main-slug. No behaviour changes. The PR names story-port (port-story) as the story that deletes the bash. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue.

**Done when:**
- (1) go test ./internal/fixmain/ passes with tests/board_pr_test.sh's and tests/epic_overlap_test.sh's slug cases as Go cases: a fix-main slug fix_main wrote, one a planner wrote, a plain slug. (2) tests/diff_fixtures_fix_main_slug.sh runs swarm.sh board-pr and swarm.sh story on those three slugs, and tests/diff_run.sh --base <base> is clean on them. (3) tests/board_pr_test.sh, tests/epic_overlap_test.sh and tests/events_test.sh pass. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
