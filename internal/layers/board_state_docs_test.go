package layers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// boardStateDocsFile is the command file whose drop arm and board-pr rule TestBoardStateDocsPhrases reads.
const boardStateDocsFile = "commands/swarm.md"

// If commands/swarm.md's drop arm stopped telling the lead to hand the drop's board PR to the user under
// merge = human, or to stop until it merges, the lead would merge it or ask for the drop again; if the file
// stopped sending a conductor's story edit through board-pr, one would land in the main checkout: red here.
// Runs of whitespace read as one space, so a rewrapped line still passes.
// Each phrase is found once in the file: the arm above the drop arm ends in the same words, so the drop's
// starts before them.
func TestBoardStateDocsPhrases(t *testing.T) {
	root, _ := moduleRoot(t)
	data, err := os.ReadFile(filepath.Join(root, boardStateDocsFile))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(data)), " ")
	for name, phrase := range map[string]string{
		"the drop's PR is the user's under merge = human": "`swarm.sh merge --board` line it prints. With `merge = human` you never merge: hand the PR",
		"the drop arm stops until that PR merges":         "(only `merge = agent` with `merge_costs = on` merges it). Until the PR merges, `next` names the story again: that is a wait on the user's merge, so name the board PR, show what `swarm.sh status` lists under Waiting on you, and stop.",
		"a conductor's story edit goes through board-pr":  "edit to a story goes through `swarm.sh board-pr` too (its brief says so).",
	} {
		t.Run(name, func(t *testing.T) {
			if n := strings.Count(text, phrase); n != 1 {
				t.Errorf("%s says %q %d times, want once", boardStateDocsFile, phrase, n)
			}
		})
	}
}
