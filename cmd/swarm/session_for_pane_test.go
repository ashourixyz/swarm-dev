package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// sessionForPaneHerdr answers Agents with list and err, and records each bound it got.
type sessionForPaneHerdr struct {
	list   string
	err    error
	bounds []time.Duration
}

func (h *sessionForPaneHerdr) Agents(bound time.Duration) ([]byte, error) {
	h.bounds = append(h.bounds, bound)
	return []byte(h.list), h.err
}

// sessionForPaneRun runs the entry with args over h and gives its exit code, stdout and stderr.
func sessionForPaneRun(h *sessionForPaneHerdr, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}}
	return sessionForPaneCmd(c, h), out.String(), errs.String()
}

// sessionForPaneList is herdr's agent list with a session in w:1, none in w:2 and a null value in w:3.
const sessionForPaneList = `{"result":{"agents":[{"pane_id":"w:1","agent_session":{"value":"s1"}},` +
	`{"pane_id":"w:2"},{"pane_id":"w:3","agent_session":{"value":null}}]}}`

// If the entry printed anything for a pane with no session, a failed herdr or a list it cannot read,
// or exited non-zero for one, a caller would read a session that is not there, or a caller under
// set -e would stop. If it read herdr without its bound, a hung herdr would hang that caller (upgrade's
// resume, flow's lead row). Each row goes red then.
func TestSessionForPanePrintsTheSession(t *testing.T) {
	failed := errors.New("exit status 1")
	for _, tc := range []struct {
		name, list, pane string
		err              error
		out              string
	}{
		{"a pane with a session", sessionForPaneList, "w:1", nil, "s1\n"},
		{"a pane whose session is null, as Python printed it", sessionForPaneList, "w:3", nil, "None\n"},
		{"a pane with no session", sessionForPaneList, "w:2", nil, ""},
		{"a pane herdr does not list", sessionForPaneList, "w:9", nil, ""},
		{"a list that is not JSON", "herdr: not json", "w:1", nil, ""},
		{"a herdr that failed, its list printed", sessionForPaneList, "w:1", failed, ""},
	} {
		h := &sessionForPaneHerdr{list: tc.list, err: tc.err}
		code, out, errs := sessionForPaneRun(h, tc.pane)
		if code != 0 || out != tc.out || errs != "" || len(h.bounds) != 1 || h.bounds[0] != sessionForPaneBound {
			t.Errorf("%s: code %d, stdout %q, stderr %q, reads within %v; want 0, %q, nothing, one read within %v",
				tc.name, code, out, errs, h.bounds, tc.out, sessionForPaneBound)
		}
	}
}

// With a wrong number of arguments the entry stops in one line with exitUsage, reading no herdr.
func TestSessionForPaneArgumentCount(t *testing.T) {
	for _, args := range [][]string{nil, {"w:1", "w:2"}} {
		h := &sessionForPaneHerdr{list: sessionForPaneList}
		code, out, errs := sessionForPaneRun(h, args...)
		if code != exitUsage || out != "" || !strings.Contains(errs, "_session-for-pane takes <pane>") || len(h.bounds) != 0 {
			t.Errorf("args %q: code %d, stdout %q, stderr %q, reads %v; want %d, nothing, the usage line, none",
				args, code, out, errs, h.bounds, exitUsage)
		}
	}
}
