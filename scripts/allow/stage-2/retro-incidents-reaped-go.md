---
story: retro-incidents-reaped-go
pr: 1566
kind: stage
---

# retro's incidents and reaped lists run on the Go, and incidents loses its traceback

The incidents and reaped lists run as Go sections through retro_report.py, in place of retro_incidents.py and retro_reaped.py.
Both print the same lines as before on fx_retro_lists and fx_retro_lists_empty.
On fx_retro_lists_fail, events.tsv is a folder, so incidents cannot read it.
The Python raised there: retro_report.py printed `error: incidents: <message>` under the heading and a traceback on stderr.
The Go section prints the path and the os error on stderr, one line, and exits 1, so the runner prints `error: incidents: exit 1` (P14).
retro still exits 1, and reaped still prints its missing-file line for the folder.
The fixtures are in tests/diff_fixtures_retro_lists.sh.
The traceback is the diff-run job's, from Ubuntu's python3 3.14, whose runpy has run_path at line 287 (a macOS 3.14.7 has it at 294).

## retro_lists_fail stdout

```diff
-error: incidents: [Errno 21] Is a directory: '<root>/proj/.swarm/events.tsv'
+error: incidents: exit 1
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
-  File "<tree>/bin/lib/retro_incidents.py", line 34, in <module>
-    with open(path, errors="ignore") as log:
-         ~~~~^^^^^^^^^^^^^^^^^^^^^^^
-IsADirectoryError: [Errno 21] Is a directory: '<root>/proj/.swarm/events.tsv'
+incidents: <root>/proj/.swarm/events.tsv: is a directory
```
