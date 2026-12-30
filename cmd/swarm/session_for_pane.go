package main

import (
	"time"
)

// sessionForPaneBound is how long herdr's agent list may take before herdr is killed and the pane read
// as having no session. bash's read had no bound.
const sessionForPaneBound = 10 * time.Second
