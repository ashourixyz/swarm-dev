package layers

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// If the reference pages, or the command that runs the chain, stopped naming swarm.sh upgrade, a user
// would have no page that says how to move running agents to a new version: this goes red.
func TestUpgradeDocsPhrases(t *testing.T) {
	root, _ := moduleRoot(t)
	for _, glob := range []string{"docs/reference*.md", "commands/swarm.md"} {
		files, err := filepath.Glob(filepath.Join(root, glob))
		if err != nil {
			t.Fatal(err)
		}
		named := false
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			named = named || bytes.Contains(data, []byte("swarm.sh upgrade"))
		}
		if !named {
			t.Errorf("%s: none of its %d files names swarm.sh upgrade", glob, len(files))
		}
	}
}
