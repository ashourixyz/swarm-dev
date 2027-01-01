package iface

// Desktop is the user's desktop on this machine, and the scheduler that runs a job for that user. It
// sits in its own file, so the interfaces in iface.go are unchanged. internal/adapter/desktop's Desktop
// is its one implementation.
type Desktop interface {
	// Notify shows one notification with text under title. It starts nothing where Hidden gives a
	// reason, and its error then holds that reason. The error is also for a program that could not
	// start, that failed, or that its deadline cut short. A nil error says the desktop took the
	// notification, not that anyone saw it.
	Notify(title, text string) error
	// Hidden is why no notification can be shown from this process, or "" when one can. It starts
	// nothing.
	Hidden() string
	// LoadJob gives the scheduler the job in file: a launchd plist on macOS, a systemd timer's unit on
	// Linux. Both are named <label>.<suffix>. It starts nothing where Hidden gives a reason, and its
	// error then holds that reason. A load that failed can leave a part of the job loaded.
	LoadJob(file string) error
	// UnloadJob takes the job label out of the scheduler, ends a run under way and waits until both are
	// done. The error is nil for JobGone alone, and otherwise says why.
	UnloadJob(label string) (JobAnswer, error)
	// JobLoaded reports whether the scheduler holds the job label and will run it. The error says that
	// the scheduler could not be asked.
	JobLoaded(label string) (bool, error)
}

// JobAnswer is what UnloadJob found once it was done. Only JobGone says the job's files can go.
type JobAnswer int

const (
	JobUnasked JobAnswer = iota // the scheduler could not be asked
	JobStill                    // it still held the job when UnloadJob stopped waiting
	JobGone                     // it holds no part of the job, and no run is under way
)
