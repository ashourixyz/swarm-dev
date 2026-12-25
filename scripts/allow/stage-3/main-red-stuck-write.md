---
story: main-red-stuck-write
pr: 2874
kind: fix
---

# A fix-main row with no run running, past the run's bound, reads as failed

The fixture's rel-a head has a LEAD_FIXES row in state `wait`, its start held back by a running `swarm.sh merge`, first read red at the fixture's epoch, long before the run's now.
The old tree said a fix-main run was writing its story however long the hold lasted, so the line never became the lead's check.
This tree reads a row whose run is not running as failed once 600 seconds (`leadstart.FixSeconds`) have passed since the head's first red read and its last start, and the rel-a line gets the failed exit that rel-b's already had.

## lead_prs_base_untold stdout

```diff
-main-red: aaaaaaa o/r rel-a (test), exit: wait for fix-main-aaaaaaa, which a fix-main run is writing and next then names first
+main-red: aaaaaaa o/r rel-a (test), exit: read .swarm/lead/fix-main-aaaaaaa.log, as no run wrote fix-main-aaaaaaa, then fix rel-a by hand
 main-red: bbbbbbb o/r rel-b (test), exit: read .swarm/lead/fix-main-bbbbbbb.log, as no run wrote fix-main-bbbbbbb, then fix rel-b by hand
 exit 0
```

```diff
 seen:
-main-red: aaaaaaa o/r rel-a (test), exit: wait for fix-main-aaaaaaa, which a fix-main run is writing and next then names first
+main-red: aaaaaaa o/r rel-a (test), exit: read .swarm/lead/fix-main-aaaaaaa.log, as no run wrote fix-main-aaaaaaa, then fix rel-a by hand
```

## lead_prs_base_untold file:<root>/proj/.swarm/lead/seen

```diff
-main-red: aaaaaaa o/r rel-a (test), exit: wait for fix-main-aaaaaaa, which a fix-main run is writing and next then names first
+main-red: aaaaaaa o/r rel-a (test), exit: read .swarm/lead/fix-main-aaaaaaa.log, as no run wrote fix-main-aaaaaaa, then fix rel-a by hand
 main-red: bbbbbbb o/r rel-b (test), exit: read .swarm/lead/fix-main-bbbbbbb.log, as no run wrote fix-main-bbbbbbb, then fix rel-b by hand
```
