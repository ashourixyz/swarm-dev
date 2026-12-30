# What the bash's plan_lines printed for each poll

Each folder is one poll, as `record.sh`'s header describes it.
`want` holds what the bash's plan_lines (bin/lib/lifecycle.sh, at commit f1135ba8) printed for it.
The cases are those of tests/plan_names_test.sh and of plan_lines' own bash test, since deleted, and a few more for the edges of each rule.
`TestPlanLinesAsBash` in `plans_test.go` holds the Go to these files.
Run `bash internal/prqueue/testdata/plans/record.sh` from the repo's root to record them again, on a checkout from before plan_lines ran the binary's `_plan-lines`, such as f1135ba8: the bash is gone since.
