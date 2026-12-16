package boardpr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// kindBoard is the board every kind case reads: an HLD and an epic whose file names need making
// clean, a name that is only clean once its leading and trailing - go, a README, a retro, and a
// folder named like a file.
var kindBoard = map[string]string{
	"hld/2026-10-25-Big_Plan.md": "# big plan\n",
	"hld/Big Plan (v2).md":       "# v2\n",
	"hld/_Lead.md":               "# lead\n",
	"epics/my-epic.md":           "# my epic\n",
	"epics/README.md":            "# epics\n",
	"retros/v0.48.md":            "# retro\n",
	"hld/notes.md/x":             "a folder, not a file\n",
}

// kindCases are the names whose kind and line TestStartRecord recorded from bash's board_pr_kind and
// board_pr_kind_line over kindBoard.
var kindCases = []string{
	"plan-2026-10-25-big-plan", // an HLD's name made clean
	"plan-hld-gaps",            // a story slug that names no file
	"scope-my-epic",
	"scope-creep",
	"agree-2026-10-25-big-plan", // an agreement on an HLD
	"agree-my-epic",             // and on an epic
	"agree-big-plan-v2",         // a name whose trailing - is trimmed
	"plan-lead",                 // and its leading one
	"retro-v0-48",
	"retro-goals-step",
	"finish-x",
	"drop-x",
	"hold-x",
	"agree-readme", // the README is never a name
	"plan-notes",   // a folder is never one
	"plan-",
	"fix-thing",
	"plan",
}

// kindRun is one case's kind and line, as the recording holds them.
type kindRun struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Line string `json:"line"`
}

// kindBoardDir writes kindBoard into a new folder and gives its path.
func kindBoardDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for p, text := range kindBoard {
		startWrite(t, filepath.Join(dir, p), text)
	}
	return dir
}

// kindDriver prints board_pr_kind's and board_pr_kind_line's answers for name $2 over board $3, from
// $1's bin/lib/lifecycle.sh. Sourced alone it may warn of the frame it lacks, so its stderr is dropped.
const kindDriver = `source "$1/bin/lib/lifecycle.sh" 2>/dev/null
declare -F board_pr_kind board_pr_kind_line > /dev/null || exit 8
printf '%s\t%s' "$(board_pr_kind "$2" "$3")" "$(board_pr_kind_line "$2" "$3")"
`

// kindRecordAll runs bash's board_pr_kind and board_pr_kind_line from root over kindBoard for each
// case.
func kindRecordAll(t *testing.T, root string) []kindRun {
	t.Helper()
	board := kindBoardDir(t)
	var got []kindRun
	for _, name := range kindCases {
		out := startBashOut(t, os.Environ(), "-c", kindDriver, "bash", root, name, board)
		kind, line, ok := strings.Cut(out, "\t")
		if !ok {
			t.Fatalf("%s: the driver printed %q", name, out)
		}
		got = append(got, kindRun{Name: name, Kind: kind, Line: line})
	}
	return got
}

// If Kind took a name that names no file for a plan or agreement, read a name without making it clean
// (lower case, runs of other bytes one -, - trimmed from both ends), took the README or a folder for a
// file, or KindLine worded a line differently, a row goes red against what bash gave.
func TestKindRecorded(t *testing.T) {
	rec := startLoad(t)
	board := kindBoardDir(t)
	for i, name := range kindCases {
		want := rec.Kinds[i]
		got := kindRun{Name: name, Kind: Kind(store.Files{}, name, board), Line: KindLine(store.Files{}, name, board)}
		if got != want {
			t.Errorf("%s: the Go gave %+v; bash gave %+v", name, got, want)
		}
	}
}
