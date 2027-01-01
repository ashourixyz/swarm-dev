package main

import (
	"os"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/desktop"
)

// desktopOff hides every desktop notification from this process and what it starts. TestMain runs it after
// mainKeepOff, which drops every SWARM_ name.
func desktopOff() error { return os.Setenv("SWARM_NOTIFY", "off") }

// If TestMain left out desktopOff, or ran it before mainKeepOff, a test here could put a notification on the
// user's screen: this goes red.
func TestDesktopOff(t *testing.T) {
	if why := (desktop.Desktop{}).Hidden(); !strings.Contains(why, "SWARM_NOTIFY") {
		t.Errorf("Hidden() under TestMain's environment is %q; want SWARM_NOTIFY in it", why)
	}
}
