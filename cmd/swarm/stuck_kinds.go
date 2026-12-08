package main

import (
	"github.com/redscaresu/swarm-dev/internal/screen"
)

func init() {
	// prompt_lines (bin/lib/lifecycle.sh) runs it in place of its old inline Python kinds program.
	register("_stuck-kinds", entry{needsFrame: true, run: stuckKinds})
}

// stuckKinds is the _stuck-kinds entry, which wait --lead's prompt_lines runs as
// `binary_run _stuck-kinds <read file>...`. For each pane read file, in order, it prints one line:
// screen.LeadKind of the file's text. It reads the files through the store and writes nothing. A file
// it cannot read ends the run there with exit 1 and one line on stderr, the lines before it printed,
// as the Python program's traceback did: prompt_lines takes each file with no line as unread. With no
// file it prints nothing and exits 0.
func stuckKinds(c *call) int {
	for _, f := range c.args {
		text, err := c.store.ReadFile(f)
		if err != nil {
			return c.die(1, "_stuck-kinds: reading "+f+": "+err.Error())
		}
		// A stdout that fails to take a line leaves prompt_lines that pane unread, as a failed
		// python3 did.
		_, _ = c.stdout.Write([]byte(screen.LeadKind(string(text)) + "\n"))
	}
	return 0
}
