---
story: flowr-features
kind: stage
---

# flow's features section runs on the Go, and loses its traceback

The features section runs as a Go section through flow_report.py, in place of flow_features.py.
It prints the same lines as before on fx_flow_features and fx_flow_features_body, the stderr warnings included.
On fx_flow_features_fails, the features file's repo holds a .claude/swarm/config with a byte that is not UTF-8.
The Python raised there: flow_report.py printed `error: features: 'utf-8' codec can't decode byte 0xff in position 13: invalid start byte` under the heading and a traceback on stderr.
The Go section fails through its Input's Fail with the same message, so stdout is the same, and it prints no traceback (P14).
flow still exits 1.
The fixtures are in tests/diff_fixtures_flow_features.sh.
The traceback is the diff-run job's, from Ubuntu's python3 3.14, whose runpy has run_path at line 287 (a macOS 3.14.7 has it at 294).

## flow_features_fails stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/flow_report.py", line 71, in <module>
-    runpy.run_path(os.path.join(here, f"flow_{name}.py"), init_globals=dict(ctx), run_name="__main__")
-    ~~~~~~~~~~~~~~^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
-  File "<frozen runpy>", line 287, in run_path
-  File "<frozen runpy>", line 98, in _run_module_code
-  File "<frozen runpy>", line 88, in _run_code
-  File "<tree>/bin/lib/flow_features.py", line 144, in <module>
-    board_dir = re.search(r"^\s*board_dir\s*=\s*(\S+)", open(os.path.join(root, ".claude/swarm/config")).read(), re.M).group(1)
-                                                        ~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~^^
-  File "<frozen codecs>", line 325, in decode
-UnicodeDecodeError: 'utf-8' codec can't decode byte 0xff in position 13: invalid start byte
```
