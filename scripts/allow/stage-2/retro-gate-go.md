---
story: retro-gate-go
pr: 1882
kind: stage
---

# The retros README init copies names no bash 3.2 check

retro_done's check of a retro file moved to Go (internal/release/retro.go), so templates/docs/retros/README.md no longer says the check runs in bash 3.2.
It says what the check needs instead: each of covers: and done: on one line, with no quotes and nothing after the value.
init copies that README into each new project's board, so the three init fixtures write the new line.

## merge_rule_init_rule file:<root>/proj/docs/retros/README.md

```diff
 `covers:` is the window the retro covers, from an earlier tag to the version the file is named for, and `done:` is the day it was finished.
-Write each on one line with no quotes, so that a check running in bash 3.2 can read them.
+Write each on one line, with no quotes and nothing after the value: the check fails a file that has either.
```

## merge_rule_init_origin file:<root>/proj/docs/retros/README.md

```diff
 `covers:` is the window the retro covers, from an earlier tag to the version the file is named for, and `done:` is the day it was finished.
-Write each on one line with no quotes, so that a check running in bash 3.2 can read them.
+Write each on one line, with no quotes and nothing after the value: the check fails a file that has either.
```

## merge_rule_init_none file:<root>/proj/docs/retros/README.md

```diff
 `covers:` is the window the retro covers, from an earlier tag to the version the file is named for, and `done:` is the day it was finished.
-Write each on one line with no quotes, so that a check running in bash 3.2 can read them.
+Write each on one line, with no quotes and nothing after the value: the check fails a file that has either.
```
