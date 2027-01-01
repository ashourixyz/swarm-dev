package iface

// JobDesktop is the Desktop with two more methods, which swarm.sh outside-check needs: which scheduler it has,
// as each takes its own files, and a reload once the job's files are deleted. It sits in its own file, so the
// Desktop in desktop.go is unchanged. internal/adapter/desktop's Desktop implements it.
type JobDesktop interface {
	Desktop
	// Launchd reports whether the scheduler is macOS's launchd. Otherwise it is systemd.
	Launchd() bool
	// ReloadJobs has the scheduler read its folders again, so it forgets a unit whose file has gone. It
	// starts nothing on macOS, as launchd keeps nothing of a job it has unloaded. The error says that the
	// scheduler could not be asked.
	ReloadJobs() error
}
