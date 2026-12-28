// Package boardstate holds the board reads that next and the other commands share. epic.go has an
// epic's stories, whether an epic was built and its conductor's report is stale, where a worktree goes,
// whether an HLD's board PR is open, and where a conductor writes its report. story.go has the reads
// of one story.
//
// Each was ported from bash, and its test holds it to the wants recorded from that bash over one
// fixture board (testdata/).
//
// It is a rules package: files through iface.Store, git through iface.Repo, each git run bounded.
// The story graph it builds on is internal/graph's, and a story's repo folder is internal/base's
// RepoDir.
package boardstate
