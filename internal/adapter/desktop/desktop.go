// Package desktop is the one implementation of iface.Desktop. It shows a notification with osascript
// on macOS and notify-send on Linux, and loads a job into launchd or systemd (job.go). It finds each
// program on PATH, so a test's stub works.
package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The programs Notify starts, looked up on PATH when it is called.
const (
	macProgram   = "osascript"
	linuxProgram = "notify-send"
)

// macOS is runtime.GOOS on a Mac. Every other system is taken as Linux.
const macOS = "darwin"

// console is the device whose owner is the user logged in at a Mac's screen.
const console = "/dev/console"

// notifyBound is how long a program has to take a notification before it is killed.
const notifyBound = 5 * time.Second

// outputGrace is how long Notify reads a program's stderr after the program ended, when something it
// started still holds it.
const outputGrace = 200 * time.Millisecond

// The variables Hidden reads. offVar hides every notification when it is offValue.
const (
	offVar   = "SWARM_NOTIFY"
	offValue = "off"
)

// hiddenBy holds, in the order Hidden reads them, each variable that hides notifications when it is
// set and not empty, and what it says about this process.
var hiddenBy = []struct{ name, why string }{
	{"SWARM_AGENT", "this is an agent's session"},
	{"SWARM_GH_CALLER", "this is an agent's session"},
	{"CODEX_SANDBOX", "this is codex's sandbox"},
	{"SSH_CONNECTION", "this session is over SSH"},
	{"SSH_TTY", "this session is over SSH"},
}

// notifyScript is the whole of what osascript runs. The text and the title reach it as arguments, so
// nothing in them is read as AppleScript.
const notifyScript = `on run argv
	display notification (item 1 of argv) with title (item 2 of argv)
end run`

// bodyEscapes keeps a text as it is on Linux: some desktops read the body as markup, and notify-send
// itself reads a backslash in the body as the start of an escape (g_strcompress). Neither holds for
// the title.
var bodyEscapes = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `\`, `\\`)

// Desktop shows notifications on this machine and loads its user's jobs. The zero Desktop reads the real machine; a test sets a
// field to stand in for another.
type Desktop struct {
	OS           string              // a runtime.GOOS; "" is this machine's
	Getenv       func(string) string // the environment Hidden reads; nil is os.Getenv. PATH is always this process's
	ConsoleOwner func() (int, error) // the uid that owns /dev/console; nil stats it
	Bound        time.Duration       // how long a program may take; 0 is notifyBound
	Ctx          context.Context     // its end kills a program that runs; nil never ends
}

var _ iface.Desktop = Desktop{}

// Notify starts osascript or notify-send with the text and the title as arguments after --, and waits
// for it to end. Where Hidden gives a reason it starts nothing, so no caller can skip that check. The
// program is killed once d.Bound passes or d.Ctx ends.
func (d Desktop) Notify(title, text string) error {
	if why := d.Hidden(); why != "" {
		return fmt.Errorf("no notification shown: %s", why)
	}
	bound := d.Bound
	if bound == 0 {
		bound = notifyBound
	}
	parent := d.Ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, bound)
	defer cancel()
	cmd := exec.CommandContext(ctx, linuxProgram, "--", title, bodyEscapes.Replace(text))
	if d.mac() {
		cmd = exec.CommandContext(ctx, macProgram, "-e", notifyScript, "--", text, title)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.WaitDelay = outputGrace
	err := cmd.Run()
	switch {
	case err == nil, errors.Is(err, exec.ErrWaitDelay): // ErrWaitDelay: it exited 0, and only its stderr was held open
		return nil
	case parent.Err() != nil:
		return fmt.Errorf("%s was stopped before it ended", d.program())
	case ctx.Err() != nil:
		return fmt.Errorf("%s did not end within %s", d.program(), bound)
	}
	if said := strings.TrimSpace(stderr.String()); said != "" {
		return fmt.Errorf("%s: %w: %s", d.program(), err, said)
	}
	return fmt.Errorf("%s: %w", d.program(), err)
}

// Hidden gives the first reason that holds: SWARM_NOTIFY=off, a variable of hiddenBy, no program on
// PATH, and no desktop session of this user's.
func (d Desktop) Hidden() string {
	if why := d.desktopOff(); why != "" {
		return why
	}
	getenv := d.desktopGetenv()
	for _, v := range hiddenBy {
		if getenv(v.name) != "" {
			return v.why + " (" + v.name + " is set)"
		}
	}
	if _, err := exec.LookPath(d.program()); err != nil {
		return "there is no " + d.program() + " on PATH"
	}
	if d.mac() {
		return d.consoleHidden()
	}
	if getenv("DISPLAY") == "" && getenv("WAYLAND_DISPLAY") == "" {
		return "there is no desktop session (neither DISPLAY nor WAYLAND_DISPLAY is set)"
	}
	return ""
}

// desktopOff is why nothing may be started at all, SWARM_NOTIFY=off, or "" when it is not set so.
func (d Desktop) desktopOff() string {
	if d.desktopGetenv()(offVar) == offValue {
		return offVar + " is " + offValue
	}
	return ""
}

// desktopGetenv is d.Getenv, or os.Getenv where that is nil.
func (d Desktop) desktopGetenv() func(string) string {
	if d.Getenv == nil {
		return os.Getenv
	}
	return d.Getenv
}

// consoleHidden is why this user has no desktop session on a Mac, or "" when they have one. launchctl
// managername is no use here: it says Background in a herdr pane of a user who is logged in.
func (d Desktop) consoleHidden() string {
	owner := d.ConsoleOwner
	if owner == nil {
		owner = consoleOwner
	}
	uid, err := owner()
	switch {
	case err != nil:
		return "whether you have a desktop session could not be read: " + err.Error()
	case uid != os.Getuid():
		return "you have no desktop session (another user owns " + console + ")"
	}
	return ""
}

func (d Desktop) mac() bool {
	return d.OS == macOS || d.OS == "" && runtime.GOOS == macOS
}

// program is the program Notify starts on d's system.
func (d Desktop) program() string {
	if d.mac() {
		return macProgram
	}
	return linuxProgram
}

// consoleOwner is the uid that owns /dev/console.
func consoleOwner() (int, error) {
	info, err := os.Stat(console)
	if err != nil {
		return 0, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, errors.New("the stat of " + console + " holds no owner")
	}
	return int(st.Uid), nil
}
