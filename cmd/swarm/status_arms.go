package main

// status's reads of its agents that bash's pane_check and upgrade_status made (bin/lib), in process,
// over the run's one agent list and under its deadline: a pane check of each agent, and the lines on
// agents' versions.

// statusArmsPane is one pane status checks: the agent's name and its pane.
type statusArmsPane struct {
	Name, Pane string
}

// checkPanes is pane_check on each pane, in order (the _pane-check entry's): it keeps each pane's file
// under .swarm/panes and logs a stop it finds. status reads neither here.
func (s *statusWire) checkPanes(panes []statusArmsPane) {
	lookup := nextLookup(s.w.bridgeEnv())
	for _, p := range panes {
		nextEntry(s.c, func(c *call) int { return paneCheckRunWith(c, lookup) }, "", p.Name, p.Pane)
	}
}

// upgradeLines is upgrade_status: one line per running agent on an older plugin than this one, over
// herdr's one list and claude's listing sessions ("" when that read failed), then, while an upgrade runs
// here, its block. An _old-version run that fails still gives the line it printed.
func (s *statusWire) upgradeLines(sessions string) string {
	list, _ := s.agentList() // "" when herdr gave none
	f := s.c.frame
	old, _ := nextEntry(s.c, oldVersion, "", f.project+nextTabRecords, f.eventsLog, list, f.agentsLog, sessions)
	block, _ := nextEntry(s.c, upgradeStatus, list, upgradeStatusStdin)
	return old + block
}
