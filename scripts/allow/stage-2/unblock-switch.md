---
story: unblock-switch
kind: stage
---

# unblock's open PR reads move to the foreground

The binary's unblock walks the board in its own process, under its deadline, where the bash ran its walk as a background job.
So the `gh pr list` call for each open dependency moves from that background step to the foreground path.
The calls themselves, their order, and every line, file and event are the same.

## unblock calls:[bash <tree>/bin/swarm.sh unblock] gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty

```diff
-gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty
-gh pr list -R <root>/proj.git --head story/nop --state open --json url --jq .\[0\].url\ //\ empty
-gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty
```

## unblock calls:fg

```diff
^
+gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty
+gh pr list -R <root>/proj.git --head story/nop --state open --json url --jq .\[0\].url\ //\ empty
+gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty
```

## unblock_startable calls:[bash <tree>/bin/swarm.sh unblock --startable e1] gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty

```diff
-gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty
-gh pr list -R <root>/proj.git --head story/nop --state open --json url --jq .\[0\].url\ //\ empty
-gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty
```

## unblock_startable calls:fg

```diff
^
+gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty
+gh pr list -R <root>/proj.git --head story/nop --state open --json url --jq .\[0\].url\ //\ empty
+gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty
```

## unblock_startable_backlog calls:[bash <tree>/bin/swarm.sh unblock --startable --backlog] gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty

```diff
-gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty
-gh pr list -R <root>/proj.git --head story/nop --state open --json url --jq .\[0\].url\ //\ empty
-gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty
```

## unblock_startable_backlog calls:fg

```diff
^
+gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty
+gh pr list -R <root>/proj.git --head story/nop --state open --json url --jq .\[0\].url\ //\ empty
+gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty
```

## unblock_body calls:[bash <tree>/bin/swarm.sh unblock --startable e1] gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty

```diff
-gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty
-gh pr list -R <root>/proj.git --head story/nop --state open --json url --jq .\[0\].url\ //\ empty
-gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty
```

## unblock_body calls:fg

```diff
^
+gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty
+gh pr list -R <root>/proj.git --head story/nop --state open --json url --jq .\[0\].url\ //\ empty
+gh pr list -R <root>/proj.git --head story/opr --state open --json url --jq .\[0\].url\ //\ empty
```
