package rules

import "os/exec"

// jobLoaded starts each scheduler's program with no deadline.
func jobLoaded() {
	_ = exec.Command("launchctl", "print", "gui/501/label")
	_ = exec.Command("systemctl", "--user", "is-active", "label.timer")
}
