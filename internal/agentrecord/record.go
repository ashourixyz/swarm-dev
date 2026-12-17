// Package agentrecord is the record of an agent start (internal/start's record step, once bash's
// record_agent in bin/lib/agents.sh): the line .swarm/agents.tsv keeps for
// each agent start, appended under the log's lock, and the plugin version the agent starts on, which
// upgrade prints. start_rung's drop of an unstarted rung (bin/lib/lifecycle.sh) reads the log and then
// replaces it under the same lock, so it never loses a line recorded meanwhile.
package agentrecord

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/plugin"
)

// LockSuffix ends the log's lock folder, beside the log: bash's "${AGENTS_LOG}.lock".
const LockSuffix = ".lock"

// noSession is the session column of an agent with none, such as codex: bash's ${6:--}.
const noSession = "-"

// ErrLock is what Record's error wraps when the log's lock could not be taken, with the Lock's own
// error wrapped beside it.
var ErrLock = errors.New("cannot take the agents log's lock")

// Lock takes the lock folder path, waiting up to wait while another holds it, and returns the release
// that lets go of it. The caller's Lock is the board lock's protocol, as bash's state_lock takes it.
type Lock func(path string, wait time.Duration) (release func() error, err error)

// Deps is what Record needs from its caller: the store, the lock, and the clock the line's date comes
// from, such as clock.Real.
type Deps struct {
	Store iface.Store
	Lock  Lock
	Now   func() time.Time
}

// Paths are the files Record writes and reads, and how long it waits for the log's lock.
type Paths struct {
	// Log is agents.tsv; its lock is Log+LockSuffix.
	Log string
	// VersionsDir holds one file per agent name: the plugin version it started on.
	VersionsDir string
	// PluginJSON is the installed plugin's .claude-plugin/plugin.json.
	PluginJSON string
	// Wait is how long the lock take waits, as long as bash's state_lock waits.
	Wait time.Duration
}

// Agent is one start: agents.tsv's columns after the date, in their order.
type Agent struct {
	Role, Name, Kind, Model, Effort, Session string
}

// Line is the agents.tsv line for a, dated now in now's zone as date +%F gives it, without its newline:
// its seven columns joined by tabs, an empty session written as noSession.
func Line(now time.Time, a Agent) string {
	session := a.Session
	if session == "" {
		session = noSession
	}
	return fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s\t%s", now.Format(time.DateOnly), a.Role, a.Name, a.Kind, a.Model, a.Effort, session)
}

// Record makes the log's folder, takes the log's lock, appends a's line, and lets go of the lock. It
// then writes the plugin version from PluginJSON to VersionsDir/<name>, read first so a failed read
// never leaves an empty file in place of the last one; a version it cannot read or write is skipped,
// as upgrade reads a missing one as unknown. A take that fails returns an error wrapping ErrLock and
// the Lock's error, before anything is written. Otherwise it returns the append's error, else the
// release's, the version written either way.
func Record(d Deps, p Paths, a Agent) error {
	if err := d.Store.MkdirAll(filepath.Dir(p.Log)); err != nil {
		return err
	}
	release, err := d.Lock(p.Log+LockSuffix, p.Wait)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrLock, err)
	}
	err = d.Store.AppendLine(p.Log, Line(d.Now(), a))
	if rerr := release(); err == nil {
		err = rerr
	}
	writeVersion(d.Store, p, a.Name)
	return err
}

// writeVersion writes the version PluginJSON names to VersionsDir/<name>, a plain join as bash's
// "${VERSIONS_DIR}/$2" is, and does nothing when the version cannot be read.
func writeVersion(st iface.Store, p Paths, name string) {
	b, err := st.ReadFile(p.PluginJSON)
	if err != nil {
		return
	}
	v, ok := plugin.Version(b)
	if !ok || v == "" || st.MkdirAll(p.VersionsDir) != nil {
		return
	}
	_ = st.WriteLine(p.VersionsDir+"/"+name, v)
}
