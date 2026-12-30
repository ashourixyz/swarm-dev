package main

import (
	"time"
)

// paneGoneBound is how long herdr's pane close may take before it is killed and the pane read as open.
const paneGoneBound = 10 * time.Second
