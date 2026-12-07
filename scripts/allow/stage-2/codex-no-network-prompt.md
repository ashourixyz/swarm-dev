---
story: codex-no-network-prompt
pr: 1379
kind: fix
---

# codex runs with approvals, network and web search off

codex-review now passes `-c approval_policy="never" -c sandbox_mode="read-only" -c web_search="disabled"` before codex's other arguments.
So codex never stops to ask for approval and cannot reach the internet.
Each fixture's codex stub records its arguments, so each shows the three settings before the prompt.
The fixtures are in tests/diff_fixtures_codex.sh.

## codex_declines file:<root>/prompt

```diff
-[exec][review][Review the changes on this branch against origin/main, committed or not: git diff $(git merge-base origin/main HEAD) for tracked files, and each untracked file git status --porcelain lists. They implement a story that touches: [bin/a.sh:fn_one]
+[exec][review][-c][approval_policy="never"][-c][sandbox_mode="read-only"][-c][web_search="disabled"][Review the changes on this branch against origin/main, committed or not: git diff $(git merge-base origin/main HEAD) for tracked files, and each untracked file git status --porcelain lists. They implement a story that touches: [bin/a.sh:fn_one]
```

## codex_declines_empty file:<root>/prompt

```diff
-[exec][review][Review the changes on this branch against origin/main, committed or not: git diff $(git merge-base origin/main HEAD) for tracked files, and each untracked file git status --porcelain lists. They implement a story that touches: [bin/a.sh:fn_one]
+[exec][review][-c][approval_policy="never"][-c][sandbox_mode="read-only"][-c][web_search="disabled"][Review the changes on this branch against origin/main, committed or not: git diff $(git merge-base origin/main HEAD) for tracked files, and each untracked file git status --porcelain lists. They implement a story that touches: [bin/a.sh:fn_one]
```

## codex_declines_other_pr file:<root>/prompt

```diff
-[exec][review][Review the changes on this branch against origin/main, committed or not: git diff $(git merge-base origin/main HEAD) for tracked files, and each untracked file git status --porcelain lists. They implement a story that touches: [bin/a.sh:fn_one]
+[exec][review][-c][approval_policy="never"][-c][sandbox_mode="read-only"][-c][web_search="disabled"][Review the changes on this branch against origin/main, committed or not: git diff $(git merge-base origin/main HEAD) for tracked files, and each untracked file git status --porcelain lists. They implement a story that touches: [bin/a.sh:fn_one]
```

## codex_declines_no_file file:<root>/prompt

```diff
-[exec][review][Review the changes on this branch against origin/main, committed or not: git diff $(git merge-base origin/main HEAD) for tracked files, and each untracked file git status --porcelain lists. They implement a story that touches: [bin/a.sh:fn_one]
+[exec][review][-c][approval_policy="never"][-c][sandbox_mode="read-only"][-c][web_search="disabled"][Review the changes on this branch against origin/main, committed or not: git diff $(git merge-base origin/main HEAD) for tracked files, and each untracked file git status --porcelain lists. They implement a story that touches: [bin/a.sh:fn_one]
```

## codex_declines_bad_bytes file:<root>/prompt

```diff
-[exec][review][Review the changes on this branch against origin/main, committed or not: git diff $(git merge-base origin/main HEAD) for tracked files, and each untracked file git status --porcelain lists. They implement a story that touches: [bin/a.sh:fn_one]
+[exec][review][-c][approval_policy="never"][-c][sandbox_mode="read-only"][-c][web_search="disabled"][Review the changes on this branch against origin/main, committed or not: git diff $(git merge-base origin/main HEAD) for tracked files, and each untracked file git status --porcelain lists. They implement a story that touches: [bin/a.sh:fn_one]
```

## codex_declines_no_pr file:<root>/prompt

```diff
-[exec][review][Review the changes on this branch against origin/main, committed or not: git diff $(git merge-base origin/main HEAD) for tracked files, and each untracked file git status --porcelain lists. They implement a story that touches: [bin/a.sh:fn_one]
+[exec][review][-c][approval_policy="never"][-c][sandbox_mode="read-only"][-c][web_search="disabled"][Review the changes on this branch against origin/main, committed or not: git diff $(git merge-base origin/main HEAD) for tracked files, and each untracked file git status --porcelain lists. They implement a story that touches: [bin/a.sh:fn_one]
```
