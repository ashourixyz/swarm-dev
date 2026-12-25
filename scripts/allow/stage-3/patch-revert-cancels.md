---
story: patch-revert-cancels
kind: fix
---

# The patch gate pairs reverts, under rule 5

The gate now judges neither change of a revert pair, a change and a later change in the range that reverts it exactly outside the board.
A change to what counts as a fix bumps NonFixRule, so the gate's cache file is now rule5-, with the same answer in it.

The two fixtures that plant a cached answer (gate_next_cached and gate_next_cached_empty) plant it under rule 5 now, so the old tree misses it: it works the answer out, asks gh and writes its own rule4- file.
So this entry holds their change from a tree that misses the plant to one that reads it, and patch-gate-accept's entry now holds only their rule3- to rule4- rename, so a stage run from a tag under rule 3 makes that change once.
The next PR that bumps the rule moves these two fixtures' change into its own entry the same way.
The hunks are CI's Linux run of PR #2873's first head.

## gate_next_bot_bin files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-c7cff02008c2b8005fa46d37f62f29080336665f.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-c7cff02008c2b8005fa46d37f62f29080336665f.json
```

## gate_next_bot_bin file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-c7cff02008c2b8005fa46d37f62f29080336665f.json

```diff
^
+"c7cff02 #2 dependabot/go_modules/golang.org/x/sys-0.30.0: not a story or fix-main branch"
\ No newline at end of file
```

## gate_next_cached stdout

```diff
-release
-origin/main has 1 commit(s) since v1.2.0 that change files outside the board, and every one is a fix: cut v1.2.1, a patch
+retro v1.3.0
+origin/main has 1 commit(s) since v1.2.0 that change files outside the board, and c2674f2 #99 story/ghost: docs/stories/ghost.md had no fix: true before the merge is no fix, so the release is a minor, and v1.3.0 has no done retro file (no docs/retros/v1.3.0.md at origin/main): open retro-v1-3-0 (kind: lead), then swarm.sh retro --since v1.2.0
```

## gate_next_cached files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-c2674f22d1cb9ed19c591beac1ac34373a0efab7.json
```

## gate_next_cached calls:fg

```diff
 gh repo view <root>/origin.git --json nameWithOwner
-gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
 gh pr list -R <root>/origin.git --author @me --state open --limit 1000 --json url\,headRefName
```

## gate_next_cached_empty stdout

```diff
-retro v1.3.0
-origin/main has 1 commit(s) since v1.2.0 that change files outside the board, and 1a1fc20 #3 story/s9: docs/stories/s9.md had no fix: true or port: true before the merge is no fix, so the release is a minor, and v1.3.0 has no done retro file (no docs/retros/v1.3.0.md at origin/main): open retro-v1-3-0 (kind: lead), then swarm.sh retro --since v1.2.0
+release
+origin/main has 1 commit(s) since v1.2.0 that change files outside the board, and every one is a fix: cut v1.2.1, a patch
```

## gate_next_cached_empty files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-1a1fc20228fb2008dad2a44c7121fc59f5fbf1b3.json
```

## gate_next_cached_empty calls:fg

```diff
 gh repo view <root>/origin.git --json nameWithOwner
-gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
 gh pr list -R <root>/origin.git --author @me --state open --limit 1000 --json url\,headRefName
```

## gate_next_dependabot files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-b3c5651b965dff744849a6865e106eab5ef7d8ba.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-b3c5651b965dff744849a6865e106eab5ef7d8ba.json
```

## gate_next_dependabot file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-b3c5651b965dff744849a6865e106eab5ef7d8ba.json

```diff
^
+""
\ No newline at end of file
```

## gate_next_fix_main files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-a7f7489a7053315459c95c69e88debf249505998.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-a7f7489a7053315459c95c69e88debf249505998.json
```

## gate_next_fix_main file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-a7f7489a7053315459c95c69e88debf249505998.json

```diff
^
+""
\ No newline at end of file
```

## gate_next_fix_main_docs files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-3a9a5fe990a74cdc1fc74d545718d13781803705.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-3a9a5fe990a74cdc1fc74d545718d13781803705.json
```

## gate_next_fix_main_docs file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-3a9a5fe990a74cdc1fc74d545718d13781803705.json

```diff
^
+"3a9a5fe #3 story/fix-main-docs: docs/stories/fix-main-docs.md had no fix: true or port: true before the merge"
\ No newline at end of file
```

## gate_next_fix_main_long files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-ff174e5d3dbfb312f1deba1148c3a75ed7f53bcf.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-ff174e5d3dbfb312f1deba1148c3a75ed7f53bcf.json
```

## gate_next_fix_main_long file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-ff174e5d3dbfb312f1deba1148c3a75ed7f53bcf.json

```diff
^
+"ff174e5 #3 story/fix-main-abc1234-docs: docs/stories/fix-main-abc1234-docs.md had no fix: true or port: true before the merge"
\ No newline at end of file
```

## gate_next_fix_true files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-9846e66b279129bd6c56fbc5d12c8f8725654383.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-9846e66b279129bd6c56fbc5d12c8f8725654383.json
```

## gate_next_fix_true file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-9846e66b279129bd6c56fbc5d12c8f8725654383.json

```diff
^
+""
\ No newline at end of file
```

## gate_next_fix_x files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-86e033ea2e65e1dade52c91d581c057eb4ba22a7.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-86e033ea2e65e1dade52c91d581c057eb4ba22a7.json
```

## gate_next_fix_x file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-86e033ea2e65e1dade52c91d581c057eb4ba22a7.json

```diff
^
+"86e033e #3 story/x1: docs/stories/x1.md had fix: x before the merge, not true"
\ No newline at end of file
```

## gate_next_neither files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-1a1fc20228fb2008dad2a44c7121fc59f5fbf1b3.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-1a1fc20228fb2008dad2a44c7121fc59f5fbf1b3.json
```

## gate_next_neither file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-1a1fc20228fb2008dad2a44c7121fc59f5fbf1b3.json

```diff
^
+"1a1fc20 #3 story/s9: docs/stories/s9.md had no fix: true or port: true before the merge"
\ No newline at end of file
```

## gate_next_port_listed files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-43c5404dd8028bd76daea4643be670d5f61c0a95.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-43c5404dd8028bd76daea4643be670d5f61c0a95.json
```

## gate_next_port_listed file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-43c5404dd8028bd76daea4643be670d5f61c0a95.json

```diff
^
+""
\ No newline at end of file
```

## gate_next_port_self_listed files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-cd2f16e55c33cb155bf4b2fc7d88a7018c9e00fd.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-cd2f16e55c33cb155bf4b2fc7d88a7018c9e00fd.json
```

## gate_next_port_self_listed file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-cd2f16e55c33cb155bf4b2fc7d88a7018c9e00fd.json

```diff
^
+"cd2f16e #3 story/p3: port: true, but it changes tests/b_test.sh, not in docs/stories/p3.md's touches before the merge"
\ No newline at end of file
```

## gate_next_port_unlisted files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-48fead416e3a08c5085560ff88cf264034978fb0.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-48fead416e3a08c5085560ff88cf264034978fb0.json
```

## gate_next_port_unlisted file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-48fead416e3a08c5085560ff88cf264034978fb0.json

```diff
^
+"48fead4 #3 story/p2: port: true, but it changes tests/b_test.sh, not in docs/stories/p2.md's touches before the merge"
\ No newline at end of file
```

## gate_next_port_x files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-2182e4e4b61068797c9c4f3fbc76981c3e33f3dc.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-2182e4e4b61068797c9c4f3fbc76981c3e33f3dc.json
```

## gate_next_port_x file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-2182e4e4b61068797c9c4f3fbc76981c3e33f3dc.json

```diff
^
+"2182e4e #3 story/p8: docs/stories/p8.md had port: x before the merge, not true"
\ No newline at end of file
```

## gate_next_renovate files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-750d45410b1acf3a6f2d07fa16ca5c4c8c25d45b.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-750d45410b1acf3a6f2d07fa16ca5c4c8c25d45b.json
```

## gate_next_renovate file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-750d45410b1acf3a6f2d07fa16ca5c4c8c25d45b.json

```diff
^
+""
\ No newline at end of file
```

## gate_next_tests_only files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-c2674f22d1cb9ed19c591beac1ac34373a0efab7.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-c2674f22d1cb9ed19c591beac1ac34373a0efab7.json
```

## gate_next_tests_only file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-c2674f22d1cb9ed19c591beac1ac34373a0efab7.json

```diff
^
+""
\ No newline at end of file
```

## gate_next_user_dependabot files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-a474cecb489472aab466c21662dc2043e7bbf66a.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-a474cecb489472aab466c21662dc2043e7bbf66a.json
```

## gate_next_user_dependabot file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-a474cecb489472aab466c21662dc2043e7bbf66a.json

```diff
^
+"a474cec #2 dependabot/go_modules/golang.org/x/sys-0.30.0: not a story or fix-main branch"
\ No newline at end of file
```

## gate_release_bot_bin files

```diff
 written <root>/fx/wf.plugin.json.n
 written <root>/gh.log
 written <root>/proj/.swarm/events.tsv
-written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-b4da9feaef8468394c8a16265ac48c8446e83880.json
+written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-b4da9feaef8468394c8a16265ac48c8446e83880.json
 written <root>/proj/.swarm/gh-calls.tsv
 written <root>/proj/.swarm/repo-names
```

## gate_release_bot_bin file:<root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-b4da9feaef8468394c8a16265ac48c8446e83880.json

```diff
^
+"b4da9fe #2 dependabot/go_modules/golang.org/x/sys-0.30.0: not a story or fix-main branch"
\ No newline at end of file
```

## gate_release_cached_fresh files

```diff
 written <root>/fx/wf.plugin.json.n
 written <root>/gh.log
 written <root>/proj/.swarm/events.tsv
-written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-b36da143e0317e3354af006daf8565248fedca27.json
+written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-b36da143e0317e3354af006daf8565248fedca27.json
 written <root>/proj/.swarm/gh-calls.tsv
 written <root>/proj/.swarm/repo-names
```

## gate_release_cached_fresh file:<root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-b36da143e0317e3354af006daf8565248fedca27.json

```diff
^
+"b36da14 #3 story/s9: docs/stories/s9.md had no fix: true or port: true before the merge"
\ No newline at end of file
```

## gate_release_dependabot files

```diff
 written <root>/fx/wf.plugin.json.n
 written <root>/gh.log
 written <root>/proj/.swarm/events.tsv
-written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-252456aa92ad52e7d0c4bccd5ae7b3833e5ed6d3.json
+written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-252456aa92ad52e7d0c4bccd5ae7b3833e5ed6d3.json
 written <root>/proj/.swarm/gh-calls.tsv
 written <root>/proj/.swarm/repo-names
```

## gate_release_dependabot file:<root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-252456aa92ad52e7d0c4bccd5ae7b3833e5ed6d3.json

```diff
^
+""
\ No newline at end of file
```

## gate_release_fix_main files

```diff
 written <root>/fx/wf.plugin.json.n
 written <root>/gh.log
 written <root>/proj/.swarm/events.tsv
-written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-172441f3c28f84017176522161f18a31ba67bb78.json
+written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-172441f3c28f84017176522161f18a31ba67bb78.json
 written <root>/proj/.swarm/gh-calls.tsv
 written <root>/proj/.swarm/repo-names
```

## gate_release_fix_main file:<root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-172441f3c28f84017176522161f18a31ba67bb78.json

```diff
^
+""
\ No newline at end of file
```

## gate_release_fix_main_docs files

```diff
 written <root>/fx/wf.plugin.json.n
 written <root>/gh.log
 written <root>/proj/.swarm/events.tsv
-written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-d6431834e3c8cc56e7cabf34a0034216685fb4a4.json
+written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-d6431834e3c8cc56e7cabf34a0034216685fb4a4.json
 written <root>/proj/.swarm/gh-calls.tsv
 written <root>/proj/.swarm/repo-names
```

## gate_release_fix_main_docs file:<root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-d6431834e3c8cc56e7cabf34a0034216685fb4a4.json

```diff
^
+"d643183 #3 story/fix-main-docs: docs/stories/fix-main-docs.md had no fix: true or port: true before the merge"
\ No newline at end of file
```

## gate_release_fix_main_long files

```diff
 written <root>/fx/wf.plugin.json.n
 written <root>/gh.log
 written <root>/proj/.swarm/events.tsv
-written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-d7ab30208b15a1795af0dd8d02773002f8433571.json
+written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-d7ab30208b15a1795af0dd8d02773002f8433571.json
 written <root>/proj/.swarm/gh-calls.tsv
 written <root>/proj/.swarm/repo-names
```

## gate_release_fix_main_long file:<root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-d7ab30208b15a1795af0dd8d02773002f8433571.json

```diff
^
+"d7ab302 #3 story/fix-main-abc1234-docs: docs/stories/fix-main-abc1234-docs.md had no fix: true or port: true before the merge"
\ No newline at end of file
```

## gate_release_fix_true files

```diff
 written <root>/fx/wf.plugin.json.n
 written <root>/gh.log
 written <root>/proj/.swarm/events.tsv
-written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-7218445a02151a8babef6f2c453e7b96e4ae0973.json
+written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-7218445a02151a8babef6f2c453e7b96e4ae0973.json
 written <root>/proj/.swarm/gh-calls.tsv
 written <root>/proj/.swarm/repo-names
```

## gate_release_fix_true file:<root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-7218445a02151a8babef6f2c453e7b96e4ae0973.json

```diff
^
+""
\ No newline at end of file
```

## gate_release_fix_x files

```diff
 written <root>/fx/wf.plugin.json.n
 written <root>/gh.log
 written <root>/proj/.swarm/events.tsv
-written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-fe9a638748928ae283cbe12b0ef25c4d3328f7e6.json
+written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-fe9a638748928ae283cbe12b0ef25c4d3328f7e6.json
 written <root>/proj/.swarm/gh-calls.tsv
 written <root>/proj/.swarm/repo-names
```

## gate_release_fix_x file:<root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-fe9a638748928ae283cbe12b0ef25c4d3328f7e6.json

```diff
^
+"fe9a638 #3 story/x1: docs/stories/x1.md had fix: x before the merge, not true"
\ No newline at end of file
```

## gate_release_port_listed files

```diff
 written <root>/fx/wf.plugin.json.n
 written <root>/gh.log
 written <root>/proj/.swarm/events.tsv
-written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-ff8fbfb71dd67b492c72cfde8d75a2a1cd30e714-833649a5d23def4a870eace63d3aded860a4c5e5.json
+written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-ff8fbfb71dd67b492c72cfde8d75a2a1cd30e714-833649a5d23def4a870eace63d3aded860a4c5e5.json
 written <root>/proj/.swarm/gh-calls.tsv
 written <root>/proj/.swarm/repo-names
```

## gate_release_port_listed file:<root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-ff8fbfb71dd67b492c72cfde8d75a2a1cd30e714-833649a5d23def4a870eace63d3aded860a4c5e5.json

```diff
^
+""
\ No newline at end of file
```

## gate_release_port_unlisted files

```diff
 written <root>/fx/wf.plugin.json.n
 written <root>/gh.log
 written <root>/proj/.swarm/events.tsv
-written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-b11528ce870dc063a3aed88f0190e3ee2eaf6315-abd5c1fabe59cc3866c1f52a51fbdcf8f6752ee2.json
+written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-b11528ce870dc063a3aed88f0190e3ee2eaf6315-abd5c1fabe59cc3866c1f52a51fbdcf8f6752ee2.json
 written <root>/proj/.swarm/gh-calls.tsv
 written <root>/proj/.swarm/repo-names
```

## gate_release_port_unlisted file:<root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-b11528ce870dc063a3aed88f0190e3ee2eaf6315-abd5c1fabe59cc3866c1f52a51fbdcf8f6752ee2.json

```diff
^
+"abd5c1f #9 story/port-a: port: true, but it changes tests/b_test.sh, not in docs/stories/port-a.md's touches before the merge"
\ No newline at end of file
```

## gate_release_renovate files

```diff
 written <root>/fx/wf.plugin.json.n
 written <root>/gh.log
 written <root>/proj/.swarm/events.tsv
-written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-7cffe48d97c4076cadd648ede295fa8a3af15c39.json
+written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-7cffe48d97c4076cadd648ede295fa8a3af15c39.json
 written <root>/proj/.swarm/gh-calls.tsv
 written <root>/proj/.swarm/repo-names
```

## gate_release_renovate file:<root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-7cffe48d97c4076cadd648ede295fa8a3af15c39.json

```diff
^
+""
\ No newline at end of file
```

## gate_release_user_dependabot files

```diff
 written <root>/fx/wf.plugin.json.n
 written <root>/gh.log
 written <root>/proj/.swarm/events.tsv
-written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-3259ab8c22632205d3eec62851778a56182bb79c.json
+written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-3259ab8c22632205d3eec62851778a56182bb79c.json
 written <root>/proj/.swarm/gh-calls.tsv
 written <root>/proj/.swarm/repo-names
```

## gate_release_user_dependabot file:<root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-0fb128ede83c762d57849e5e1b1179272054a374-3259ab8c22632205d3eec62851778a56182bb79c.json

```diff
^
+"3259ab8 #2 dependabot/go_modules/golang.org/x/sys-0.30.0: not a story or fix-main branch"
\ No newline at end of file
```

## next_origin_annotated files

```diff
-written <root>/gh-cache/o--r/non-fix/rule4-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-eb2d3b98615c563eeb12b2483555d05c2e200413.json
+written <root>/gh-cache/o--r/non-fix/rule5-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-eb2d3b98615c563eeb12b2483555d05c2e200413.json
```

## next_origin_annotated file:<root>/gh-cache/o--r/non-fix/rule5-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-eb2d3b98615c563eeb12b2483555d05c2e200413.json

```diff
^
+""
\ No newline at end of file
```

## next_origin_moved files

```diff
-written <root>/gh-cache/o--r/non-fix/rule4-docs%2F-eb2d3b98615c563eeb12b2483555d05c2e200413-88ad74cc9da754e53140fa2f254ab7f1d82b2324.json
+written <root>/gh-cache/o--r/non-fix/rule5-docs%2F-eb2d3b98615c563eeb12b2483555d05c2e200413-88ad74cc9da754e53140fa2f254ab7f1d82b2324.json
```

## next_origin_moved file:<root>/gh-cache/o--r/non-fix/rule5-docs%2F-eb2d3b98615c563eeb12b2483555d05c2e200413-88ad74cc9da754e53140fa2f254ab7f1d82b2324.json

```diff
^
+""
\ No newline at end of file
```

## next_origin_release_pushed files

```diff
-written <root>/gh-cache/o--r/non-fix/rule4-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-eb2d3b98615c563eeb12b2483555d05c2e200413.json
+written <root>/gh-cache/o--r/non-fix/rule5-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-eb2d3b98615c563eeb12b2483555d05c2e200413.json
```

## next_origin_release_pushed file:<root>/gh-cache/o--r/non-fix/rule5-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-eb2d3b98615c563eeb12b2483555d05c2e200413.json

```diff
^
+""
\ No newline at end of file
```

## next_report_release_held files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-92446ff7ce51dd4a835a9f200f1ed7eed1245d13.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-92446ff7ce51dd4a835a9f200f1ed7eed1245d13.json
```

## next_report_release_held file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-92446ff7ce51dd4a835a9f200f1ed7eed1245d13.json

```diff
^
+""
\ No newline at end of file
```

## next_step_release_held_patch files

```diff
-written <root>/gh-cache/o--r/non-fix/rule4-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-790054a8eeec2edcc9ddc025a75094efe6388708.json
+written <root>/gh-cache/o--r/non-fix/rule5-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-790054a8eeec2edcc9ddc025a75094efe6388708.json
```

## next_step_release_held_patch file:<root>/gh-cache/o--r/non-fix/rule5-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-790054a8eeec2edcc9ddc025a75094efe6388708.json

```diff
^
+""
\ No newline at end of file
```

## next_step_release_minor files

```diff
-written <root>/gh-cache/o--r/non-fix/rule4-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-c5ae2d157a47a55965e339bd194917dbd2a1afbe.json
+written <root>/gh-cache/o--r/non-fix/rule5-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-c5ae2d157a47a55965e339bd194917dbd2a1afbe.json
```

## next_step_release_minor file:<root>/gh-cache/o--r/non-fix/rule5-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-c5ae2d157a47a55965e339bd194917dbd2a1afbe.json

```diff
^
+"ba0906a #3 story/s1: docs/stories/s1.md had no fix: true before the merge"
\ No newline at end of file
```

## next_step_release_patch files

```diff
-written <root>/gh-cache/o--r/non-fix/rule4-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-eb2d3b98615c563eeb12b2483555d05c2e200413.json
+written <root>/gh-cache/o--r/non-fix/rule5-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-eb2d3b98615c563eeb12b2483555d05c2e200413.json
```

## next_step_release_patch file:<root>/gh-cache/o--r/non-fix/rule5-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-eb2d3b98615c563eeb12b2483555d05c2e200413.json

```diff
^
+""
\ No newline at end of file
```

## next_step_release_retro files

```diff
-written <root>/gh-cache/o--r/non-fix/rule4-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-ba0906ae58c5aa624f31a64d078cec0acf81e6b5.json
+written <root>/gh-cache/o--r/non-fix/rule5-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-ba0906ae58c5aa624f31a64d078cec0acf81e6b5.json
```

## next_step_release_retro file:<root>/gh-cache/o--r/non-fix/rule5-docs%2F-a373073ae8b12bcd5f39628db4d3fb084fbe792e-ba0906ae58c5aa624f31a64d078cec0acf81e6b5.json

```diff
^
+"ba0906a #3 story/s1: docs/stories/s1.md had no fix: true before the merge"
\ No newline at end of file
```

## retro_next_covers_late files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-b57b52ceb8468e4e5089df0b5b52eff4a3367402.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-b57b52ceb8468e4e5089df0b5b52eff4a3367402.json
```

## retro_next_covers_late file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-b57b52ceb8468e4e5089df0b5b52eff4a3367402.json

```diff
^
+"1a1fc20 #3 story/s9: docs/stories/s9.md had no fix: true or port: true before the merge"
\ No newline at end of file
```

## retro_next_done files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-01dd343929ee8a999029ee94184014f86b3674ed.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-01dd343929ee8a999029ee94184014f86b3674ed.json
```

## retro_next_done file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-01dd343929ee8a999029ee94184014f86b3674ed.json

```diff
^
+"1a1fc20 #3 story/s9: docs/stories/s9.md had no fix: true or port: true before the merge"
\ No newline at end of file
```

## retro_next_none files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-1a1fc20228fb2008dad2a44c7121fc59f5fbf1b3.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-1a1fc20228fb2008dad2a44c7121fc59f5fbf1b3.json
```

## retro_next_none file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-1a1fc20228fb2008dad2a44c7121fc59f5fbf1b3.json

```diff
^
+"1a1fc20 #3 story/s9: docs/stories/s9.md had no fix: true or port: true before the merge"
\ No newline at end of file
```

## retro_next_note files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-c133ef74e13fc62a31d175a787bae7fd3e8d524a.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-c133ef74e13fc62a31d175a787bae7fd3e8d524a.json
```

## retro_next_note file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-c133ef74e13fc62a31d175a787bae7fd3e8d524a.json

```diff
^
+"1a1fc20 #3 story/s9: docs/stories/s9.md had no fix: true or port: true before the merge"
\ No newline at end of file
```

## stage_next_base_copy files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-92446ff7ce51dd4a835a9f200f1ed7eed1245d13.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-92446ff7ce51dd4a835a9f200f1ed7eed1245d13.json
```

## stage_next_base_copy file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-92446ff7ce51dd4a835a9f200f1ed7eed1245d13.json

```diff
^
+""
\ No newline at end of file
```

## stage_next_deleted_malformed files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-08453be3f3455c73904d9eb392ad73f31d5e7e27.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-08453be3f3455c73904d9eb392ad73f31d5e7e27.json
```

## stage_next_deleted_malformed file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-08453be3f3455c73904d9eb392ad73f31d5e7e27.json

```diff
^
+""
\ No newline at end of file
```

## stage_next_malformed files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-ebc8392fad9ea8c682e3f38148e20ec4c670c529.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-ebc8392fad9ea8c682e3f38148e20ec4c670c529.json
```

## stage_next_malformed file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-ebc8392fad9ea8c682e3f38148e20ec4c670c529.json

```diff
^
+""
\ No newline at end of file
```

## stage_next_patch files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule4-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-92446ff7ce51dd4a835a9f200f1ed7eed1245d13.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-92446ff7ce51dd4a835a9f200f1ed7eed1245d13.json
```

## stage_next_patch file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule5-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-92446ff7ce51dd4a835a9f200f1ed7eed1245d13.json

```diff
^
+""
\ No newline at end of file
```
