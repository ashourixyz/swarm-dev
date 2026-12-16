---
story: release-reads-switch
kind: stage
---

# merge --release's first-parent read moves from a background step to the foreground

release_parent now runs in the binary (`_reader release-parent`), so its `gh api repos/<repo>/commits/<merge commit>` is a child of the binary, which bash waits on.
In bash, release_parent made that call on the left of a pipeline (`within ... gh api ... | json ...`), which the run files as a background step of `swarm.sh merge`.
The call, its arguments and every other call are unchanged; only where the run files it moves.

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
