package iface

// Desktop is the user's desktop on this machine. It sits in its own file, so the interfaces in
// iface.go are unchanged. internal/adapter/desktop's Desktop is its one implementation.
type Desktop interface {
	// Notify shows one notification with text under title. It starts nothing where Hidden gives a
	// reason, and its error then holds that reason. The error is also for a program that could not
	// start, that failed, or that its deadline cut short. A nil error says the desktop took the
	// notification, not that anyone saw it.
	Notify(title, text string) error
	// Hidden is why no notification can be shown from this process, or "" when one can. It starts
	// nothing.
	Hidden() string
}
