# What the bash's lead_bases gave for each heads pass

Each folder but `answers/` is one heads pass, as `record.sh`'s header describes it.
The `want.*` files hold what the bash's lead_bases (bin/lib/lifecycle.sh, at commit 37d3dca1) gave for it, with the real binary's `_ci-gate base` answering its CI reads.
`want.bases` is LEAD_BASES after the pass, `want.memory` the run's memory, `want.calls` every gh call in order, `want.clears` each clear_red_main call and `want.stderr` its warnings.
`answers/` holds the gh answers the folders' `gh` tables name.
`TestBasesAsBash` in `bases_test.go` holds the Go to these files.
Run `bash internal/prqueue/testdata/bases/record.sh` from the repo's root to record them again, while the bash is still there.
