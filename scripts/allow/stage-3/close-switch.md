---
story: close-switch
kind: stage
---

# close runs in Go

swarm.sh close, and the forms of it that merge, reconcile, step-up and a review start run, now run in the binary, and their bash is gone.
Every close and archive fixture prints, exits and writes what it did, but for the four here.

- close_conductor_between: to tell a conductor between turns, bash's between_turns listed herdr's agents twice more, for the agent's pane and for its session.
  The binary reads both from the list the close already has, so herdr gets two `agent list` calls fewer, and the stub's log, h/log, holds two fewer.
  What the close prints, closes and records is the same.
- close_conductor_unlisted: with no pane listed for the conductor, bash's api_stopped still read the pane '' and its between_turns listed herdr's agents once more.
  The binary's Go close does neither, so herdr gets one `agent read` and one `agent list` fewer.
  arm-incident-stops-go added the fixture.
- close_body_review and close_body_conductor run the binary's close alone, and only on a tree with bin/ported/close.
  On a tree without it they run nothing, as tests/diff_fixtures_close.sh's cl_body says, so against such a tree the whole run is new: the line it prints, the stub's files, the pane-closed line and the calls.
  The `close - -` line in events.tsv is the build's, which runs swarm.sh close once to read the frame.
  fx_close_review and fx_close_conductor run the same closes through swarm.sh on both trees, with no difference.
- close_stepped_up (tests/diff_fixtures_lead_block.sh): a bare close the ladder steps up runs `swarm.sh _ladder-step` from the binary, which starts it with SWARM_PROJECT set to the project, as it starts every bash arm.
  The new builder's launch wrapper, h/su.1, exports SWARM_PROJECT then, as tell-switch.md says of a findings tell's step-up.

## close_conductor_between file:<root>/h/log

```diff
 
-agent
-list
-
-agent
-list
-
```

## close_conductor_between calls:[bash <tree>/bin/swarm.sh close conduct-ep] herdr agent list

```diff
-herdr agent list
```

## close_conductor_between calls:fg

```diff
 herdr agent read w:20 --source recent-unwrapped
-herdr agent list
```

## close_body_review stdout

```diff
^
+closed pane review-rv
```

## close_body_review files

```diff
^
+written <root>/h/agents
+written <root>/h/log
+written <root>/h/panes
+written <root>/proj/.swarm/events.tsv
+written <root>/proj/.swarm/state/rv
```

## close_body_review file:<root>/h/agents

```diff
^
+rv w:1 idle
```

## close_body_review file:<root>/h/log

```diff
^
+pane
+close
+w:2
+
```

## close_body_review file:<root>/h/panes

```diff
^
+w:1 w:t1
```

## close_body_review file:<root>/proj/.swarm/events.tsv

```diff
^
+<time>	close	-	-	ok ~~ version=<version>
+<time>	pane-closed	review-rv	w:lead	ok ~~ pane=w:2 slug=rv role=review version=<version>
```

## close_body_review file:<root>/proj/.swarm/state/rv

```diff
^
+w:1 rv
```

## close_body_review calls:fg

```diff
^
+herdr pane close w:2
```

## close_body_conductor stdout

```diff
^
+kept b1 (working) in tab ep: --all closes it too
+closed pane conduct-ep
```

## close_body_conductor files

```diff
^
+written <root>/h/agents
+written <root>/h/log
+written <root>/h/panes
+written <root>/proj/.swarm/events.tsv
+written <root>/proj/.swarm/state/ep
```

## close_body_conductor file:<root>/h/agents

```diff
^
+b1 w:21 working
```

## close_body_conductor file:<root>/h/log

```diff
^
+agent
+list
+
+pane
+close
+w:20
+
```

## close_body_conductor file:<root>/h/panes

```diff
^
+w:21 w:t2
```

## close_body_conductor file:<root>/proj/.swarm/events.tsv

```diff
^
+<time>	close	-	-	ok ~~ version=<version>
+<time>	pane-closed	conduct-ep	w:lead	ok ~~ pane=w:20 slug=ep role=conduct version=<version>
```

## close_body_conductor file:<root>/proj/.swarm/state/ep

```diff
^
+w:21 b1
```

## close_body_conductor calls:fg

```diff
^
+herdr pane list
+herdr agent list
+herdr tab list --workspace w
+herdr pane close w:20
```

## close_stepped_up file:<root>/h/su.1

```diff
 export SWARM_LEAD_DRIVE=off
+export SWARM_PROJECT=<root>/proj
```

## close_conductor_unlisted file:<root>/h/log

```diff
-agent
-read
-
---source
-recent-unwrapped
-
-agent
-list
-
```

## close_conductor_unlisted calls:[bash <tree>/bin/swarm.sh close conduct-ep] herdr agent read '' --source recent-unwrapped

```diff
-herdr agent read '' --source recent-unwrapped
```

## close_conductor_unlisted calls:fg

```diff
 herdr agent list
 herdr agent list
-herdr agent list
```
