---
story: release-reads-switch
kind: stage
---

# merge --release's first-parent read moves from a background step to the foreground

release_parent now runs in the binary (`_reader release-parent`), so its `gh api repos/<repo>/commits/<merge commit>` is a child of the binary, which bash waits on.
In bash, release_parent made that call on the left of a pipeline (`within ... gh api ... | json ...`), which the run files as a background step of `swarm.sh merge`.
The call, its arguments and every other call are unchanged; only where the run files it moves.
Every fixture whose release merges reaches release_parent, so the confirm and upgrade fixtures' call moves too.

## release_parent_other calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_parent_other calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_parent_no_fetch calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_parent_no_fetch calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_parent_unread_log calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_parent_unread_log calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_parent_unread_gh calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_parent_unread_gh calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_lacks_file calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_lacks_file calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_not_uploaded calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_not_uploaded calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_draft calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_draft calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_pre_behind calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_pre_behind calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_pre_ahead calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_pre_ahead calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_pre_unread calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_pre_unread calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_no_tag calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_no_tag calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_later_tag calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_later_tag calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_off_base calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_off_base calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_ahead_off_base calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_ahead_off_base calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_not_own calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/o/r/pull/7] gh api repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_not_own calls:fg

```diff
 gh api --paginate repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/o/r/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_ci_red calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_ci_red calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_queue_later_tag calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_confirm_queue_later_tag calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_no_install calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_no_install calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_two_installs calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_two_installs calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_market_fails calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_market_fails calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_no_copy calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_no_copy calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_not_run calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_not_run calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_cut_short calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_cut_short calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_list_fails calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_list_fails calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_moves calls:[bash <tree>/bin/swarm.sh merge --release --upgrade https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

```diff
-gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

## release_upgrade_moves calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```
