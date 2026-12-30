---
story: close-says-no-such-agent
kind: fix
---

# close says so when it finds no pane or record

A close that found no pane and no tab record of the name printed nothing and exited 0, so it read as closed.
It now says so in one line on stderr.
In each of these fixtures the name has no pane line and no tab record, so nothing closes.

## close_cut_story stderr

```diff
 swarm: close: close-cut-skeptic-of-a-long-slug is herdr's cut of close-cut-skeptic-of-a-long-slug-epx, the one recorded name under it, so close-cut-skeptic-of-a-long-slug-epx is closed
+swarm: close: no pane or record was found for close-cut-skeptic-of-a-long-slug-epx, so nothing was closed; swarm.sh status lists the names
```

## close_cut_none stderr

```diff
^
+swarm: close: no pane or record was found for close-cut-skeptic-of-a-long-slug, so nothing was closed; swarm.sh status lists the names
```

## close_cut_conduct_brief stderr

```diff
^
+swarm: close: no pane or record was found for conduct-close-cut-builder-of-a-l, so nothing was closed; swarm.sh status lists the names
```
