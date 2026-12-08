---
story: retro-findings-memories-go
pr: 1581
kind: stage
---

# retro's memories section says why it failed in one line, not a traceback

The story moves retro's findings and memories sections from bin/lib/retro_findings.py and bin/lib/retro_memories.py to Go sections in internal/sections, which retro_report.py runs through the binary.
Both print what the .py files printed: fx_retro_lists and fx_retro_lists_empty are clean.
On fx_retro_lists_fail, a memory note has mode 000.
retro_memories.py raised on it, so retro_report.py printed the exception under the heading and a traceback on stderr.
The Go section prints the note's path and the error on stderr, in one line, and exits 1.
So retro_report.py prints `error: memories: exit 1` under the heading, as it does for every Go section that fails.
The cause still shows, on stderr, and the Python traceback is gone.
The incidents section's lines on the same fixture are not this story's.
The traceback's lines are those of the python3 the diff-run job runs (Ubuntu 26.04's 3.14), whose frozen runpy differs by line number from other 3.14 releases.

## retro_lists_fail stdout

```diff
-error: memories: [Errno 13] Permission denied: '<root>/memory/locked.md'
+error: memories: exit 1
```

## retro_lists_fail stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/retro_report.py", line 57, in <module>
-    runpy.run_path(os.path.join(here, f"retro_{name}.py"), init_globals=dict(ctx), run_name="__main__")
-    ~~~~~~~~~~~~~~^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
-  File "<frozen runpy>", line 287, in run_path
-  File "<frozen runpy>", line 98, in _run_module_code
-  File "<frozen runpy>", line 88, in _run_code
-  File "<tree>/bin/lib/retro_memories.py", line 63, in <module>
-    with open(p, encoding="utf-8", errors="replace") as f:
-         ~~~~^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
-PermissionError: [Errno 13] Permission denied: '<root>/memory/locked.md'
+memories: open <root>/memory/locked.md: permission denied
```
