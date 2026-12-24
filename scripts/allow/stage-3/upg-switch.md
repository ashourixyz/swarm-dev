---
story: upg-switch
kind: stage
---

# swarm.sh upgrade runs in the binary

`swarm.sh upgrade` now execs the binary's upgrade entry (cmd/swarm/upgrade.go, bin/ported/upgrade), and bin/lib/lifecycle.sh's upgrade bash is gone.
On Linux, which CI runs, every upgrade fixture's lines, files, exit and calls are bash's, but for one read in upgrade_fresh.
There b1 has no session in herdr or agents.tsv, and the run reads herdr's agent list once for both its session and whether the list names its pane (internal/upgradeone's oneFind).
bash read it twice: session_for_pane, then a count of its own.
So the list is read three times between the claude stub's sixth call and b1's first key, where bash read it four times.

On macOS the differential run places some of the list reads bash's rounds made in steps of their own, and the binary's on the foreground.
A run there shows those moves as well, and this entry has no hunk for them.

## upgrade_fresh stdout

```diff
 claude 6
-agent list 
```

## upgrade_fresh calls:fg

```diff
 herdr agent prompt w:c swarm.sh\ upgrade\ is\ moving\ this\ epic\'s\ agents\ to\ swarm-dev\ <version>\,\ restarting\ each\ with\ --resume\,\ so\ it\ keeps\ its\ context.\ Write\ a\ handover\ to\ <root>/h/my\ proj/.swarm/handover-e-<today>.md:\ each\ open\ PR\ with\ its\ review\ round\,\ what\ its\ builder\ still\ owes\,\ and\ any\ findings\ you\ have\ not\ sent.\ Then\ end\ your\ turn:\ start\ nothing\ and\ run\ no\ wait\ or\ watch\ until\ upgrade\ tells\ you\ to\ carry\ on. --wait --until working --until blocked --timeout 60000
-herdr agent list
```
