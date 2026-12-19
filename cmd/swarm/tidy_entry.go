package main

// tidy_entry.go registers tidy beside its marker bin/ported/tidy.

func init() {
	register("tidy", entry{needsFrame: true, run: tidyEntry})
}

// tidyEntry is tidy: runTidy with close_panes.go's newTidyClosers. A frame without a field the closers
// need dies before tidy reads or closes anything.
func tidyEntry(c *call) int {
	closers, err := newTidyClosers(c)
	if err != nil {
		return c.die(1, "tidy: "+err.Error())
	}
	return runTidy(c, c.args, closers)
}
