package main

import (
	"io"

	"github.com/redscaresu/swarm-dev/internal/dialog"
)

// dialogEntry is `swarm.sh dialog <slug> <accepted|dismissed>`, which bin/swarm.sh's dispatch runs in
// the binary through its marker bin/ported/dialog. main's event logic stays bash: it logs
// `dialog <slug>` with `ok (<result>)`.
const dialogEntry = "dialog"

func init() {
	register(dialogEntry, entry{needsFrame: true, run: dialogRun})
}

// dialogRun checks the answer through dialog.Answered on the frame's board, prints its `logged:` line
// and exits 0, or dies with exit 1 and its line. A missing argument reads as empty and an extra one is
// ignored, as bash's dispatch passed "${1:-}" "${2:-}". It writes nothing.
func dialogRun(c *call) int {
	slug, result := dialogArg(c.args, 0), dialogArg(c.args, 1)
	line, err := dialog.Answered(c.store, c.frame.board, slug, result)
	if err != nil {
		return c.die(1, err.Error())
	}
	_, _ = io.WriteString(c.stdout, line+"\n")
	return 0
}

// dialogArg is args[i], or "" past its end.
func dialogArg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}
