---
story: watch-repo-name-cache
kind: fix
---

# watch and merge keep each repo's GitHub name in .swarm/repo-names

repo_slug (watch, next) and origin_repo (merge) now keep the owner/name gh gave for an origin URL in `.swarm/repo-names`.
Each fixture here asks gh once, as before, and now leaves that file with one line for its project's origin.
The gh calls of every fixture are unchanged: each run starts from a fresh project, so its first read still asks gh.

## ci_gate_next_queued files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## ci_gate_next_queued file:<root>/proj/.swarm/repo-names

```diff
^
+<root>/origin.git o/r
```

## dropped_own_story files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## dropped_own_story file:<root>/proj/.swarm/repo-names

```diff
^
+<root>/origin.git o/r
```

## dropped_merge_own_story files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## dropped_merge_own_story file:<root>/proj/.swarm/repo-names

```diff
^
+<root>/origin.git o/r
```

## dropped_merge_unchecked files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## dropped_merge_unchecked file:<root>/proj/.swarm/repo-names

```diff
^
+<root>/origin.git o/r
```

## merge_board files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## merge_board file:<root>/proj/.swarm/repo-names

```diff
^
+<root>/origin.git o/r
```

## gate_release_go_docs files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## gate_release_go_docs file:<root>/proj/.swarm/repo-names

```diff
^
+<root>/origin.git ashourixyz/swarm-dev
```

## gate_release_port_listed files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## gate_release_port_listed file:<root>/proj/.swarm/repo-names

```diff
^
+<root>/origin.git ashourixyz/swarm-dev
```

## gate_release_port_unlisted files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## gate_release_port_unlisted file:<root>/proj/.swarm/repo-names

```diff
^
+<root>/origin.git ashourixyz/swarm-dev
```

## watch_merged_none files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## watch_merged_none file:<root>/proj/.swarm/repo-names

```diff
^
+https://github.com/o/svc o/svc
```

## watch_waiting files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## watch_waiting file:<root>/proj/.swarm/repo-names

```diff
^
+https://github.com/o/svc o/svc
```

## watch_waiting_no_why files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## watch_waiting_no_why file:<root>/proj/.swarm/repo-names

```diff
^
+https://github.com/o/svc o/svc
```

## watch_waiting_other_project files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## watch_waiting_other_project file:<root>/proj/.swarm/repo-names

```diff
^
+https://github.com/o/svc o/svc
```

## watch_waiting_codex files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## watch_waiting_codex file:<root>/proj/.swarm/repo-names

```diff
^
+https://github.com/o/svc o/svc
```

## watch_waiting_list_failed files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## watch_waiting_list_failed file:<root>/proj/.swarm/repo-names

```diff
^
+https://github.com/o/svc o/svc
```

## epic_guard_merge_stage files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## epic_guard_merge_stage file:<root>/proj/.swarm/repo-names

```diff
^
+<root>/origin.git o/r
```

## merge_readers_release_base_404 files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## merge_readers_release_base_404 file:<root>/proj/.swarm/repo-names

```diff
^
+<root>/origin.git ashourixyz/swarm-dev
```

## merge_readers_release_file files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## merge_readers_release_file file:<root>/proj/.swarm/repo-names

```diff
^
+<root>/origin.git ashourixyz/swarm-dev
```

## merge_readers_release_head_404 files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## merge_readers_release_head_404 file:<root>/proj/.swarm/repo-names

```diff
^
+<root>/origin.git ashourixyz/swarm-dev
```

## merge_readers_release_head_500 files

```diff
 written <root>/proj/.swarm/gh-calls.tsv
+written <root>/proj/.swarm/repo-names
```

## merge_readers_release_head_500 file:<root>/proj/.swarm/repo-names

```diff
^
+<root>/origin.git ashourixyz/swarm-dev
```
