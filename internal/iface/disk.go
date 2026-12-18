package iface

// DiskUsage gives a folder's size on disk, as du -sk counts it. tidy_worktrees (bin/lib/lifecycle.sh)
// runs du -sk on each worktree it removes for the size it freed, and the port drops du. It sits in its
// own file and off Store, so no Store double changes. internal/adapter/store's Files implements it.
type DiskUsage interface {
	// DiskKB returns the blocks allocated to path and everything under it, in KB rounded up, as
	// du -sk prints them: each inode counted once, so a hard link adds nothing, a sparse file counts
	// only its allocated blocks, and no symlink is followed, path's own included. A missing or
	// unstatable path gives 0 and the os error. A part of the tree it cannot read leaves the total it
	// could count, as du prints it, with the first error.
	DiskKB(path string) (int64, error)
}
