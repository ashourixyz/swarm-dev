package main

// stalls_stepup.go reads what stalls' failed step-up line takes: each .swarm/briefs/<slug>.step-up
// marker of a story on the board, events.tsv's step-up lines (drive.StepUpLogs), whether the swarm.sh
// on the marker's pid line still runs, and the builders herdr lists.

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/drive"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/stalls"
)

// The marker a step-up leaves while it runs, and after it failed to start the next builder.
const (
	stepUpBriefsDir = "briefs"
	stepUpMarkerExt = ".step-up"
)

// stepUps sets the StepUp of each story on b with a .step-up marker whose last step-up line in
// events.tsv is step-up:failed. herdr's list is read once, only when such a story is found; when it
// cannot be read, each counts as listed, so no line asks to start a builder that may run. A read that
// fails is said on stderr and lists no failed step-up.
func (r stallsRead) stepUps(b *stalls.Board, runner iface.AgentRunner) {
	files, err := r.c.store.Glob(r.project(".swarm", stepUpBriefsDir), "*"+stepUpMarkerExt)
	if err != nil || len(files) == 0 {
		return
	}
	rows, err := eventRows(r.c.store, r.project(events.LogFile))
	if err != nil {
		r.warn("events.tsv could not be read (" + err.Error() + "), so no failed step-up is listed")
		return
	}
	logs := drive.StepUpLogs(rows)
	var names []string
	listed, read := false, false
	for _, f := range files {
		slug := strings.TrimSuffix(filepath.Base(f), stepUpMarkerExt)
		st, ok := b.Stories[slug]
		l := logs[slug]
		if !ok || !l.Failed {
			continue
		}
		text, err := r.c.store.ReadFile(f)
		info, serr := r.c.store.Stat(f)
		if err != nil || serr != nil {
			continue // gone since the glob: the rung started
		}
		if !read {
			names, listed = r.agentNames(runner)
			read = true
		}
		pid := drive.MarkerPid(string(text))
		st.StepUp = &stalls.StepUp{Failed: true, Since: float64(l.Since.Unix()),
			Running: l.Running(pid > 0 && r.c.store.Alive(pid), info.ModTime()),
			Listed:  !listed || slices.Contains(names, report.AgentName(slug))}
		b.Stories[slug] = st
	}
}

// agentNames is the agents herdr lists in this project's panes, and false when herdr cannot be read.
func (r stallsRead) agentNames(runner iface.AgentRunner) ([]string, bool) {
	list, err := runner.Agents(stallsHerdrBound)
	if err == nil {
		var names []string
		if names, err = stalls.AgentNames(list, r.ownPanes()); err == nil {
			return names, true
		}
	}
	r.warn("herdr agent list could not be read, so no failed step-up is listed")
	return nil, false
}

// eventRows are events.tsv's rows at path, each split at its tabs; none when it is missing.
func eventRows(st iface.Store, path string) ([][]string, error) {
	data, err := st.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rows [][]string
	for _, line := range strings.Split(string(data), "\n") {
		if line != "" {
			rows = append(rows, strings.Split(line, "\t"))
		}
	}
	return rows, nil
}
