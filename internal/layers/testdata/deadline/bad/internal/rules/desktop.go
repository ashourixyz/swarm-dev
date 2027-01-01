package rules

import "os/exec"

// desktopNotify starts each notification program with no deadline.
func desktopNotify() {
	_ = exec.Command("osascript", "-e", "beep")
	_ = exec.Command("notify-send", "--", "title", "text")
}
