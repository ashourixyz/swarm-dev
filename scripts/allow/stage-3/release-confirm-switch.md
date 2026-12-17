---
story: release-confirm-switch
kind: stage
---

# merge --release's release reads run from the binary

release_confirmed is now the binary's _reader release-confirmed, which runs each gh read itself.
Bash ran each read as `within ... gh api ... | json ...`, a pipeline whose gh side diff_run places in a step of its own.
The binary starts gh and waits on it, so the same reads, in the same order, are on the foreground.
No read is added or dropped, and stdout, stderr, exit and files are unchanged.

## release_confirm_ahead_off_base calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/compare/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa...2222222222222222222222222222222222222222

```diff
-gh api repos/ashourixyz/swarm-dev/compare/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa...2222222222222222222222222222222222222222
```

## release_confirm_ahead_off_base calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/compare/main...2222222222222222222222222222222222222222

```diff
-gh api repos/ashourixyz/swarm-dev/compare/main...2222222222222222222222222222222222222222
```

## release_confirm_ahead_off_base calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_confirm_ahead_off_base calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/compare/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa...2222222222222222222222222222222222222222
+gh api repos/ashourixyz/swarm-dev/compare/main...2222222222222222222222222222222222222222
```

## release_confirm_no_tag calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_confirm_no_tag calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_confirm_pre_behind calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_confirm_pre_behind calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_confirm_pre_behind calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_confirm_pre_behind calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_confirm_draft calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_confirm_draft calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_confirm_draft calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_confirm_not_uploaded calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_confirm_not_uploaded calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_confirm_not_uploaded calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_confirm_pre_unread calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_confirm_pre_unread calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_confirm_pre_unread calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_confirm_pre_unread calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_confirm_lacks_file calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_confirm_lacks_file calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_confirm_lacks_file calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_confirm_off_base calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/compare/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa...2222222222222222222222222222222222222222

```diff
-gh api repos/ashourixyz/swarm-dev/compare/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa...2222222222222222222222222222222222222222
```

## release_confirm_off_base calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_confirm_off_base calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/compare/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa...2222222222222222222222222222222222222222
```

## release_confirm_queue_later_tag calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_confirm_queue_later_tag calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_confirm_later_tag calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/compare/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa...2222222222222222222222222222222222222222

```diff
-gh api repos/ashourixyz/swarm-dev/compare/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa...2222222222222222222222222222222222222222
```

## release_confirm_later_tag calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/compare/main...2222222222222222222222222222222222222222

```diff
-gh api repos/ashourixyz/swarm-dev/compare/main...2222222222222222222222222222222222222222
```

## release_confirm_later_tag calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_confirm_later_tag calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_confirm_later_tag calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_confirm_later_tag calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/compare/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa...2222222222222222222222222222222222222222
+gh api repos/ashourixyz/swarm-dev/compare/main...2222222222222222222222222222222222222222
+gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
 herdr agent list
```

## release_confirm_pre_ahead calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_confirm_pre_ahead calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_confirm_pre_ahead calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_confirm_pre_ahead calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_upgrade_cut_short calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_upgrade_cut_short calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_upgrade_cut_short calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_upgrade_cut_short calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
 herdr agent list
```

## release_upgrade_list_fails calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_upgrade_list_fails calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_upgrade_list_fails calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_upgrade_list_fails calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
 herdr agent list
```

## release_upgrade_market_fails calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_upgrade_market_fails calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_upgrade_market_fails calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_upgrade_market_fails calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_upgrade_moves calls:[bash <tree>/bin/swarm.sh merge --release --upgrade https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_upgrade_moves calls:[bash <tree>/bin/swarm.sh merge --release --upgrade https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_upgrade_moves calls:[bash <tree>/bin/swarm.sh merge --release --upgrade https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_upgrade_moves calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
 herdr agent list
```

## release_upgrade_no_copy calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_upgrade_no_copy calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_upgrade_no_copy calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_upgrade_no_copy calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_upgrade_no_install calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_upgrade_no_install calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_upgrade_no_install calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_upgrade_no_install calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_upgrade_not_run calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_upgrade_not_run calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_upgrade_not_run calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_upgrade_not_run calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
 herdr agent list
```

## release_upgrade_two_installs calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```

## release_upgrade_two_installs calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
```

## release_upgrade_two_installs calls:[bash <tree>/bin/swarm.sh merge --release https://github.com/ashourixyz/swarm-dev/pull/7] gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0

```diff
-gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
```

## release_upgrade_two_installs calls:fg

```diff
 gh api --paginate repos/ashourixyz/swarm-dev/actions/runs\?head_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\&per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/check-runs\?per_page=100
 gh api --paginate repos/ashourixyz/swarm-dev/commits/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/status\?per_page=100
+gh api repos/ashourixyz/swarm-dev/git/ref/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/releases/tags/v1.3.0
+gh api repos/ashourixyz/swarm-dev/git/ref/heads/prerelease
```
