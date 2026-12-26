package tidy

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

const endsTestURL = "https://github.com/o/r/pull/7"

var endsTestHead = strings.Repeat("0123456789abcdef", 3)[:40]

// If ReadEnds takes a row that is not four fields with an ended state and a whole head, tidy removes a
// worktree on it; if it drops one, tidy cannot say why it keeps the worktree. Either way this goes red.
func TestEndsReadsOnlyAWholeRow(t *testing.T) {
	bad := func(b string) map[string]End { return map[string]End{b: {Branch: b, Unreadable: true}} }
	good := End{Branch: "board/x", State: EndMerged, URL: endsTestURL, Head: endsTestHead}
	release := End{Branch: "release/v1.2.3", State: EndClosed, URL: endsTestURL, Head: endsTestHead}
	for _, tc := range []struct {
		name, text string
		want       map[string]End
	}{
		{"two good rows", good.Line() + release.Line(), map[string]End{"board/x": good, "release/v1.2.3": release}},
		{"no LF on the last row", strings.TrimSuffix(good.Line(), "\n"), map[string]End{"board/x": good}},
		{"three fields", "board/x\tMERGED\t" + endsTestURL + "\n", bad("board/x")},
		{"five fields", "board/x\tMERGED\t" + endsTestURL + "\t" + endsTestHead + "\tx\n", bad("board/x")},
		{"a short head", "board/x\tMERGED\t" + endsTestURL + "\t" + endsTestHead[:39] + "\n", bad("board/x")},
		{"a long head", "board/x\tMERGED\t" + endsTestURL + "\t" + endsTestHead + "0\n", bad("board/x")},
		{"an empty head", "release/v1\tCLOSED\t" + endsTestURL + "\t\n", bad("release/v1")},
		{"an open PR", "board/x\tOPEN\t" + endsTestURL + "\t" + endsTestHead + "\n", bad("board/x")},
		{"a branch alone", "board/x\n", bad("board/x")},
		{"one branch twice", good.Line() + good.Line(), bad("board/x")},
		{"other branches", "story/s\tMERGED\t" + endsTestURL + "\t" + endsTestHead + "\nrelease/1\nboard/\n\nxboard/x\n", nil},
		{"an empty file", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			tidyTestWrite(t, dir+EndsFile, tc.text)
			got, err := ReadEnds(store.Files{}, dir)
			if err != nil || !maps.Equal(got, tc.want) {
				t.Errorf("ReadEnds = %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

// If a file that is there and cannot be read gives no error, tidy takes it for no ended PR and says
// nothing; if a missing one gives an error, every project with none gets a warning. This goes red.
func TestEndsUnreadFile(t *testing.T) {
	dir := t.TempDir()
	if got, err := ReadEnds(store.Files{}, dir); err != nil || len(got) != 0 {
		t.Errorf("no file: %v, %v; want no row and no error", got, err)
	}
	tidyTestNoErr(t, os.MkdirAll(filepath.Join(dir, EndsFile), 0o755)) // a folder, which no read reads
	if _, err := ReadEnds(store.Files{}, dir); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file that cannot be read: %v; want its error", err)
	}
}
