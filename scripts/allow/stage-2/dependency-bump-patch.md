---
story: dependency-bump-patch
pr: 1351
kind: fix
---

# The patch gate reads each merged PR's author, under rule 3

non_fix_change now asks gh for each merged PR's author, so it can pass a Dependabot or Renovate version bump as a fix.
A change to what counts as a fix bumps NON_FIX_RULE, so the cache file is now rule3-, and its answer is written under that name.
merge --release's pass line names a dependency bot's version bump among the fixes.

## gate_next_tests_only files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule2-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-c2674f22d1cb9ed19c591beac1ac34373a0efab7.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule3-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-c2674f22d1cb9ed19c591beac1ac34373a0efab7.json
```

## gate_next_tests_only file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule3-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-c2674f22d1cb9ed19c591beac1ac34373a0efab7.json

```diff
^
+""
\ No newline at end of file
```

## gate_next_tests_only calls:fg

```diff
-gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit --limit 1000
+gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
```

## gate_next_port_listed files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule2-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-43c5404dd8028bd76daea4643be670d5f61c0a95.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule3-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-43c5404dd8028bd76daea4643be670d5f61c0a95.json
```

## gate_next_port_listed file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule3-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-43c5404dd8028bd76daea4643be670d5f61c0a95.json

```diff
^
+""
\ No newline at end of file
```

## gate_next_port_listed calls:fg

```diff
-gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit --limit 1000
+gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
```

## gate_next_port_unlisted files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule2-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-48fead416e3a08c5085560ff88cf264034978fb0.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule3-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-48fead416e3a08c5085560ff88cf264034978fb0.json
```

## gate_next_port_unlisted file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule3-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-48fead416e3a08c5085560ff88cf264034978fb0.json

```diff
^
+"48fead4 #3 story/p2: port: true, but it changes tests/b_test.sh, not in docs/stories/p2.md's touches before the merge"
\ No newline at end of file
```

## gate_next_port_unlisted calls:fg

```diff
-gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit --limit 1000
+gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
```

## gate_next_port_self_listed files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule2-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-cd2f16e55c33cb155bf4b2fc7d88a7018c9e00fd.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule3-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-cd2f16e55c33cb155bf4b2fc7d88a7018c9e00fd.json
```

## gate_next_port_self_listed file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule3-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-cd2f16e55c33cb155bf4b2fc7d88a7018c9e00fd.json

```diff
^
+"cd2f16e #3 story/p3: port: true, but it changes tests/b_test.sh, not in docs/stories/p3.md's touches before the merge"
\ No newline at end of file
```

## gate_next_port_self_listed calls:fg

```diff
-gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit --limit 1000
+gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
```

## gate_next_neither files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule2-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-1a1fc20228fb2008dad2a44c7121fc59f5fbf1b3.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule3-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-1a1fc20228fb2008dad2a44c7121fc59f5fbf1b3.json
```

## gate_next_neither file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule3-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-1a1fc20228fb2008dad2a44c7121fc59f5fbf1b3.json

```diff
^
+"1a1fc20 #3 story/s9: docs/stories/s9.md had no fix: true or port: true before the merge"
\ No newline at end of file
```

## gate_next_neither calls:fg

```diff
-gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit --limit 1000
+gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
```

## gate_next_port_x files

```diff
-written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule2-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-2182e4e4b61068797c9c4f3fbc76981c3e33f3dc.json
+written <root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule3-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-2182e4e4b61068797c9c4f3fbc76981c3e33f3dc.json
```

## gate_next_port_x file:<root>/gh-cache/ashourixyz--swarm-dev/non-fix/rule3-docs%2F-e88c59af8c8a3409da3ec9c2d381cb061a813e15-2182e4e4b61068797c9c4f3fbc76981c3e33f3dc.json

```diff
^
+"2182e4e #3 story/p8: docs/stories/p8.md had port: x before the merge, not true"
\ No newline at end of file
```

## gate_next_port_x calls:fg

```diff
-gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit --limit 1000
+gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
```

## gate_release_port_listed stdout

```diff
-retro gate: v1.2.1 is a patch; every change since v1.2.0 is from a fix: true or port: true story, a fix-main build or a change only under tests/
+retro gate: v1.2.1 is a patch; every change since v1.2.0 is from a fix: true or port: true story, a fix-main build, a dependency bot's version bump or a change only under tests/
```

## gate_release_port_listed files

```diff
-written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule2-docs%2F-ff8fbfb71dd67b492c72cfde8d75a2a1cd30e714-833649a5d23def4a870eace63d3aded860a4c5e5.json
+written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule3-docs%2F-ff8fbfb71dd67b492c72cfde8d75a2a1cd30e714-833649a5d23def4a870eace63d3aded860a4c5e5.json
```

## gate_release_port_listed file:<root>/gh.log

```diff
-pr list --repo ashourixyz/swarm-dev --state merged --search merged:>=2026-10-31 --json number,headRefName,mergeCommit --limit 1000
+pr list --repo ashourixyz/swarm-dev --state merged --search merged:>=2026-10-31 --json number,headRefName,mergeCommit,author --limit 1000
```

## gate_release_port_listed file:<root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule3-docs%2F-ff8fbfb71dd67b492c72cfde8d75a2a1cd30e714-833649a5d23def4a870eace63d3aded860a4c5e5.json

```diff
^
+""
\ No newline at end of file
```

## gate_release_port_listed calls:fg

```diff
-gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit --limit 1000
+gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
```

## gate_release_port_unlisted files

```diff
-written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule2-docs%2F-b11528ce870dc063a3aed88f0190e3ee2eaf6315-abd5c1fabe59cc3866c1f52a51fbdcf8f6752ee2.json
+written <root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule3-docs%2F-b11528ce870dc063a3aed88f0190e3ee2eaf6315-abd5c1fabe59cc3866c1f52a51fbdcf8f6752ee2.json
```

## gate_release_port_unlisted file:<root>/gh.log

```diff
-pr list --repo ashourixyz/swarm-dev --state merged --search merged:>=2026-10-31 --json number,headRefName,mergeCommit --limit 1000
+pr list --repo ashourixyz/swarm-dev --state merged --search merged:>=2026-10-31 --json number,headRefName,mergeCommit,author --limit 1000
```

## gate_release_port_unlisted file:<root>/proj/.swarm/gh-cache/ashourixyz--swarm-dev/non-fix/rule3-docs%2F-b11528ce870dc063a3aed88f0190e3ee2eaf6315-abd5c1fabe59cc3866c1f52a51fbdcf8f6752ee2.json

```diff
^
+"abd5c1f #9 story/port-a: port: true, but it changes tests/b_test.sh, not in docs/stories/port-a.md's touches before the merge"
\ No newline at end of file
```

## gate_release_port_unlisted calls:fg

```diff
-gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit --limit 1000
+gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
```
