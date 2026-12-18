package iface

// Mover moves a file to a new name only where nothing is, as mv -n does. The tell queue puts a tell
// on its way back with it (tell_requeue, tell_queue_handoff in bin/lib/agents.sh), so a newer tell
// queued meanwhile is never written over. It sits in its own file and off Store, so no Store double
// changes. internal/adapter/store's Files implements it.
type Mover interface {
	// MoveNew gives oldpath's file the name newpath, keeping its inode, so its mode and times, and
	// takes the name oldpath away. It fails with an error wrapping fs.ErrExist when anything is at
	// newpath, leaving both as they were. It is atomic: a hard link, which fails over any file, then
	// the removal of oldpath. It returns the os error of the step that failed.
	MoveNew(oldpath, newpath string) error
}
