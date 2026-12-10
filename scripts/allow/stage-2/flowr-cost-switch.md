---
story: flowr-cost-switch
kind: stage
---

# flow's cost section runs on the Go, and loses its traceback

The cost section runs as a Go section through flow_report.py, in place of flow_cost.py.
It prints the same lines as before on fx_flow_cost and fx_flow_cost_body.
On fx_flow_cost_fails, agents.tsv holds a 0xff byte, and open() reads the file as strict UTF-8.
The Python raised there: flow_report.py printed `error: cost: 'utf-8' codec can't decode byte 0xff in position 7: invalid start byte` under the heading and a traceback on stderr.
The byte is past the file's first 8 KiB, so its position counts from the start of the read that holds it, which begins with the first byte of a character the read before it cut.
The Go section fails through its Input's Fail with the same message, so stdout is the same, and it prints no traceback.
flow still exits 1.
The fixtures are in tests/diff_fixtures_flow_cost.sh.
The traceback is the diff-run job's, from Ubuntu's python3 3.14, whose runpy has run_path at line 287 (a macOS 3.14.7 has it at 294).

## flow_cost_fails stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/flow_report.py", line 71, in <module>
-    runpy.run_path(os.path.join(here, f"flow_{name}.py"), init_globals=dict(ctx), run_name="__main__")
-    ~~~~~~~~~~~~~~^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
-  File "<frozen runpy>", line 287, in run_path
-  File "<frozen runpy>", line 98, in _run_module_code
-  File "<frozen runpy>", line 88, in _run_code
-  File "<tree>/bin/lib/flow_cost.py", line 10, in <module>
-    for line in open(log):
-                ~~~~^^^^^
-  File "<frozen codecs>", line 325, in decode
-UnicodeDecodeError: 'utf-8' codec can't decode byte 0xff in position 7: invalid start byte
```
