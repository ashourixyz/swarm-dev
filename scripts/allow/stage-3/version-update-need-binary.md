---
story: version-update-need-binary
kind: fix
---

# version and update need this copy's binary

A fix: true story, P14 of the port-release epic.
In an installed copy whose binary can be neither fetched nor built, `swarm.sh version` now stops after its version line and binary_ensure's `binary:` line, and looks for no newer version, so it prints no WARNING.
`swarm.sh update` now runs binary_ensure first, and with no binary prints binary_ensure's line and one `warning:` line naming the two claude commands, runs no claude and exits 0: the lines of claude's own output, and of the new copy's run, go too.
With the binary there, or `SWARMDEV_BIN` set, or in a source tree, neither prints anything new.
No fixture runs a copy with no binary, so these hunks name fixtures no run has yet: they are skipped until one does, and are here to name each changed line.

## version_no_binary stdout

```diff
 swarm-dev <version>
-WARNING: swarm-dev 99.0.0 is out; this is <version>. To update, run:
-  swarm.sh update
-then restart Claude Code so the new version is loaded.
```

## update_no_binary stdout

```diff
-Restart Claude Code to load the new version.
+warning: the plugin was not updated: this copy has no swarm binary to run the update; run claude plugin marketplace update swarm-dev, then claude plugin update swarm-dev@swarm-dev
```
