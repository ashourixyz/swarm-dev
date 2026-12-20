// Package sessionarchive is close's gzip'd copy
// of an agent's Claude session log, kept once per session under .swarm/sessions, since Claude Code
// deletes session logs after cleanupPeriodDays. The _archive entry runs it for bash's archive_session (bin/lib/lifecycle.sh).
package sessionarchive

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// copySuffix ends a copy's name: <date>-<name>-<session>.jsonl.gz.
const copySuffix = ".jsonl.gz"

// dayLayout is a copy's date, as date +%F prints it.
const dayLayout = "2006-01-02"

// Archive holds what archive_session reads from bash's globals: agents.tsv (AGENTS_LOG), Claude
// Code's projects folder (CLAUDE_PROJECTS) and the copies' folder (SESSIONS_DIR). Stderr takes the
// line a failed copy prints.
type Archive struct {
	Store     iface.Store
	Stderr    io.Writer
	AgentsLog string
	Projects  string
	Dir       string
}

// Session keeps a copy of name's session log, the session of agents.tsv's newest 7-field line for
// name (sessions.SessionID), as Dir/<date>-<name>-<session>.jsonl.gz, the date local through
// internal/clock. It skips a name the 32-byte cut changes (another agent's line may share the cut),
// a name with no session (a codex agent's -), a session with a copy in Dir already and a session
// whose log report.Logs.SessionLog does not find. Dir is made 0700 and the copy 0600: it may hold
// secrets, and nothing is redacted. A copy that fails removes its temp file and prints
// "<name>: could not archive session <session>; its log is still at <log>" to Stderr; it never
// fails the caller, and the log itself is untouched.
func (a Archive) Session(name string) {
	if agentnames.Cut(name, report.AgentNameMax) != name {
		return
	}
	session := sessions.Sessions{Store: a.Store}.SessionID(a.AgentsLog, name)
	if session == "" || a.archiveCopied(session) {
		return
	}
	src := report.Logs{Store: a.Store}.SessionLog(a.Projects, session, "")
	if src == "" {
		return
	}
	if a.archiveKeep(name, session, src) != nil {
		_, _ = fmt.Fprintf(a.Stderr, "%s: could not archive session %s; its log is still at %s\n", name, session, src)
	}
}

// archiveCopied reports whether Dir holds a copy of session, a name that matches bash's
// *-<session>.jsonl.gz glob: one that ends -<session>.jsonl.gz and does not start with a dot.
func (a Archive) archiveCopied(session string) bool {
	entries, err := a.Store.ReadDir(a.Dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if n := e.Name(); !strings.HasPrefix(n, ".") && strings.HasSuffix(n, "-"+session+copySuffix) {
			return true
		}
	}
	return false
}

// archiveKeep gzips src into a private temp file in Dir, then renames it to the copy's name. On a
// failure after the temp file's write it removes that file.
// ponytail: the log is read and gzipped in memory; stream it if a session log outgrows that.
func (a Archive) archiveKeep(name, session, src string) error {
	day, err := clock.Today()
	if err != nil {
		return err
	}
	data, err := a.Store.ReadFile(src)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if err := a.Store.MkdirAll(filepath.Dir(a.Dir)); err != nil {
		return err
	}
	if err := a.Store.MakePrivateDir(a.Dir); err != nil {
		return err
	}
	tmp := filepath.Join(a.Dir, "."+session+".tmp")
	err = a.Store.WritePrivate(tmp, buf.Bytes())
	if err == nil {
		err = a.Store.Rename(tmp, filepath.Join(a.Dir, day.Format(dayLayout)+"-"+name+"-"+session+copySuffix))
	}
	if err != nil {
		_ = a.Store.Remove(tmp)
	}
	return err
}
