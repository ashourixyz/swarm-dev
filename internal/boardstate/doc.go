// Package boardstate holds the Go copies of the board reads that next shares with bash. epic.go has an
// epic's stories, whether an epic was built and its conductor's report is stale, where a worktree goes,
// whether an HLD's board PR is open, and where a conductor writes its report. story.go has the reads
// of one story.
//
// Their bash copies in bin/lib stay while bash still calls them, many in loops, where a binary start
// for each call would cost too much. So each file here has a compare test that runs the bash function
// beside the Go over one fixture board, and each case of it skips once its bash function is gone,
// leaving the Go test's recorded wants.
//
// It is a rules package: files through iface.Store, git through iface.Repo, each git run bounded.
// The story graph it builds on is internal/graph's, and a story's repo folder is internal/base's
// RepoDir.
package boardstate
