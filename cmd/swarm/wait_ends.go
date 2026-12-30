package main

import (
	"time"

	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/stall"
)

// waitEndsBound is how long herdr's agent list may take before the check reads it as unread.
const waitEndsBound = 10 * time.Second

// waitEndsDir is the folder under the project that holds the claims, one file per agent and pane.
const waitEndsDir = "/.swarm/stall-waits"

// waitEndsNone is the argument that says there is no story, or no caller pane.
const waitEndsNone = "-"

// waitEndsLine is the check form's line, "" while the wait goes on: the wait entry (wait.go) asks it in
// process.
func waitEndsLine(c *call, runner iface.AgentRunner, name, target, slug, log, projects string) string {
	w := stall.WaitEndsWatch{Name: name, Target: target}
	there := true
	if slug != waitEndsNone && slug != "" {
		w.Story = slug
		there = c.store.IsFile(c.frame.board + "/stories/" + slug + ".md")
	}
	list, err := runner.Agents(waitEndsBound)
	if err != nil {
		list = nil
	}
	stopped := func(status string) bool {
		s := sessions.Sessions{Store: c.store, Projects: projects}
		lines, ok := s.Log(s.SessionID(log, name))
		if !ok {
			return false
		}
		done, err := bgtasks.Stopped(lines, status, runner)
		return err == nil && done
	}
	return stall.WaitEnds(w, list, there, stopped)
}
