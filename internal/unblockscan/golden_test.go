package unblockscan

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
)

// goldenTimeout bounds the build of the fixture board.
const goldenTimeout = time.Minute

// goldenRows are Scan's rows for the rules board, recorded against the last bash that ran unblock's own
// loop (58e271b34^): it readied every story here but zchain, which it asked stacked_on about and left,
// and stacked on rev. It readied no story that is not here.
var goldenRows = []Row{
	{"afteronly", ""}, {"free", ""}, {"held", ""}, {"hist", ""}, {"split-closed", ""}, {"stacked-gone", ""},
	{"stacked", "rev"}, {"zchain", "free"},
}

// TestGolden scans the board of tests/diff_fixtures_unblock_scan.sh (unblock_scan_board), one story for
// each rule, with the real store, git and history read. If Scan leaves out a story bash readied, or
// names one bash skipped before stacked_on, this goes red.
func TestGolden(t *testing.T) {
	for _, tool := range []string{"bash", "git"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("no " + tool)
		}
	}
	proj := t.TempDir() + "/proj"
	ctx, cancel := context.WithTimeout(context.Background(), goldenTimeout)
	defer cancel()
	fixtures := filepath.Join("..", "..", "tests", "diff_fixtures_unblock_scan.sh")
	build := exec.CommandContext(ctx, "bash", "-c", `set -euo pipefail; source "$1"; unblock_scan_board "$2"`, "_", fixtures, proj)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("unblock_scan_board: %v\n%s", err, out)
	}
	r := frontmatter.Reader{Store: store.Files{}, Board: proj + "/docs", ProjectDir: proj}
	rows, err := Scan(Board{Reader: r, Planned: graph.Graph{Reader: r, Repo: git.Repo{}}.EpicPlanned})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rows, goldenRows) {
		t.Errorf("rows = %q, want %q", rows, goldenRows)
	}
}
