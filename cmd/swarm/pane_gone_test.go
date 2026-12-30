package main

import (
	"time"
)

// paneGoneHerdr answers PaneClose with out, errOut and err, and records each pane and bound it got.
type paneGoneHerdr struct {
	out, errOut string
	err         error
	panes       []string
	bounds      []time.Duration
}

func (h *paneGoneHerdr) PaneClose(pane string, bound time.Duration) (string, string, error) {
	h.panes, h.bounds = append(h.panes, pane), append(h.bounds, bound)
	return h.out, h.errOut, h.err
}
