package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadqueue"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// queueDroppedUsage is the one line a call with the wrong arguments prints.
const queueDroppedUsage = "_queue-dropped takes read <file> [--keep-unnamed] [<owner/repo>...] or lines <file>"

// queueDroppedKeepUnnamed is read's flag for a heads pass that could not name every repo: the old rows of
// a repo it does not name stand.
const queueDroppedKeepUnnamed = "--keep-unnamed"

func init() {
	// wait --lead (bin/lib/lifecycle.sh) runs read on its heads pass and lines on each poll.
	register("_queue-dropped", entry{needsFrame: true, run: func(c *call) int { return queueDropped(c, gh.Host{}) }})
}

// queueDropped is the _queue-dropped entry. read reads each <owner/repo>'s open story PRs that the
// merge queue dropped (leadqueue.QueueDropRead), counting each PR a story's prs: names on stdin
// (queueDroppedNamed) as that story's, and writes them to <file> as JSON, keeping <file>'s old
// rows for a repo whose read failed (leadqueue.QueueDropKeep), one stderr line each, and with
// --keep-unnamed those of each repo it does not name too. With no row it
// removes <file>, and it prints nothing.
// lines prints the queue-dropped: line of each row of <file> no swarm.sh merge waits on (merge.Waiter's
// Waiting, over <project>/.swarm/merge-waiters), and nothing for a missing <file>. Either exits 0 once
// it has done what it could. A <file> lines cannot read, or one read cannot write, exits 1 with one
// line; read starts afresh from one it cannot read. Wrong arguments exit exitUsage.
func queueDropped(c *call, host iface.CodeHost) int {
	if len(c.args) < 2 || c.args[0] == "lines" && len(c.args) != 2 || c.args[0] != "lines" && c.args[0] != "read" {
		return c.die(exitUsage, queueDroppedUsage)
	}
	file := c.args[1]
	old, err := queueDroppedRows(c.store, file)
	if err != nil && c.args[0] == "lines" {
		return c.die(1, "_queue-dropped: "+err.Error())
	}
	if c.args[0] == "lines" {
		w := merge.Waiter{Store: c.store, Now: clock.Real, Dir: filepath.Join(c.frame.project, mergeWaiterDir), Limit: mergeWaiterLimit()}
		lines, errs := leadqueue.QueueDropLines(old, func(r leadqueue.QueueDropRow) (bool, error) {
			return w.Waiting(merge.WaiterPR{Repo: r.Repo, N: r.N})
		})
		for _, e := range errs {
			_, _ = fmt.Fprintln(c.stderr, "warning: _queue-dropped: could not tell whether a merge waits on "+e.Error())
		}
		if len(lines) > 0 {
			_, _ = fmt.Fprintln(c.stdout, strings.Join(lines, "\n"))
		}
		return 0
	}
	if err != nil {
		// A file no read wrote whole keeps nothing: this pass's reads write it again.
		_, _ = fmt.Fprintln(c.stderr, "warning: _queue-dropped: "+err.Error()+"; reading every repo afresh")
	}
	repos := c.args[2:]
	keepUnnamed := len(repos) > 0 && repos[0] == queueDroppedKeepUnnamed
	if keepUnnamed {
		repos = repos[1:]
	}
	named, err := queueDroppedNamed(c.stdin)
	if err != nil {
		return c.die(1, "_queue-dropped: reading the stories' prs: "+err.Error())
	}
	read := map[string][]leadqueue.QueueDropRow{}
	for _, repo := range repos {
		if !mergeWaiterRepo.MatchString(repo) {
			return c.die(exitUsage, queueDroppedUsage+": <owner/repo> is not '"+repo+"'")
		}
		rows, err := leadqueue.QueueDropRead(context.Background(), host, repo, named)
		if err != nil {
			_, _ = fmt.Fprintln(c.stderr, "warning: _queue-dropped: "+err.Error()+"; its rows stand as last read")
			continue
		}
		read[repo] = rows
	}
	keep := leadqueue.QueueDropKeep(old, repos, read, keepUnnamed)
	if len(keep) == 0 {
		// No file, no row: a poll's lines then starts no process.
		err = c.store.Remove(file)
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	} else {
		var data []byte
		if data, err = json.Marshal(keep); err == nil {
			err = c.store.WriteAtomic(file, data)
		}
	}
	if err != nil {
		return c.die(1, "_queue-dropped: writing "+file+": "+err.Error())
	}
	return 0
}

// queueDroppedNamed is read's stdin, `<story>\t<prs: value>` lines (stories_fm prs), as a map from each PR
// URL a story's prs: names (frontmatter.PRWords) to that story.
func queueDroppedNamed(in io.Reader) (map[string]string, error) {
	named := map[string]string{}
	sc := bufio.NewScanner(in)
	for sc.Scan() {
		slug, prs, _ := strings.Cut(sc.Text(), "\t")
		for _, u := range frontmatter.PRWords(prs) {
			named[u] = slug
		}
	}
	return named, sc.Err()
}

// queueDroppedRows is the rows <file> holds: none when it is missing.
func queueDroppedRows(store iface.Store, file string) ([]leadqueue.QueueDropRow, error) {
	data, err := store.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rows []leadqueue.QueueDropRow
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("%s is not the rows a read wrote: %w", file, err)
	}
	return rows, nil
}
