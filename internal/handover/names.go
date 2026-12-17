// Package handover holds the rules of swarm.sh handover, which the binary's handover entry
// (cmd/swarm/handover.go) runs: Report, ported from bash's handover_report, and its copy half, Write,
// ported from bin/lib/handover.py. The comments name each rule by its Python name.
//
// This file holds handover.py's rules for what the copy leaves out: names that look like a
// credential's, what in .swarm/ belongs to this machine, and agent session ids. Each name is
// handover.py's, in Go's case, and each rule gives the answer handover.py gives on the same input.
// Three things Python's re does on a str that Go's regexp does not are spelled out in the patterns:
// pyEnd, pyI and pySpaces.
package handover

import (
	"bytes"
	"io/fs"
	"path"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// pyEnd is Python's $ outside MULTILINE: the end of the text, or just before one newline that ends
// it. Go's $ is the end alone, so a name such as "x.pem\n" would slip past it.
const pyEnd = `(?:\n?\z)`

// pyI is the letter i as Python's re.I has it on a str: İ (U+0130) and ı (U+0131) as well as i and I.
// Go's (?i) folds i only to I. It already folds k to the Kelvin sign and s to the long s, as
// Python's does, and no other letter in these patterns folds to anything more in Python.
const pyI = `[iİı]`

// pySpaces is the set Python's \s has on a str, which is what str.isspace counts. Go's \s is
// [\t\n\f\r ], with no \v and nothing past ASCII.
const pySpaces = `\t\n\v\f\r\x1c-\x1f \x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}`

// CredentialWord is CREDENTIAL_WORD: a word a credential's name holds, which a slug can hold too.
var CredentialWord = regexp.MustCompile(`(?i)token|secret|key|credent` + pyI + `al|passw`)

// CredentialFile is CREDENTIAL_FILE: a credential file's type or name, which no slug exemption
// overrides.
var CredentialFile = regexp.MustCompile(`(?i)\.(pem|p12|pfx|key|keystore|jks|env)` + pyEnd +
	`|^\.env|netrc|^` + pyI + `d_(rsa|dsa|ecdsa|ed25519)`)

// SlugSuffixes is SLUG_SUFFIXES: the names swarm.sh gives a record by slug, <slug> and <slug>.md.
var SlugSuffixes = []string{"", ".md"}

// SessionLog is SESSION_LOG: a Claude Code session log's file name.
var SessionLog = regexp.MustCompile(`\.jsonl(\.gz)?` + pyEnd)

// SessionsDir is SESSIONS_DIR: a folder whose files are all session logs.
const SessionsDir = "sessions"

// StateDir is STATE_DIR, as bin/swarm.sh names it: this machine's herdr pane records.
const StateDir = "state"

// Local is LOCAL: each path in .swarm/ that belongs to this machine, with why it is left out.
var Local = map[string]string{
	StateDir:                "this machine's herdr pane records, which would claim panes of the same id on another",
	"launch":                "agent launch wrappers, which hold the environment values an agent started with, credentials among them",
	"locks":                 "this machine's locks",
	"lead/workspace":        "this machine's herdr workspace id for the lead",
	"lead/agents-workspace": "this machine's herdr workspace id for the lead's agents",
	"auto-mode-done": "this machine's word that auto mode's setup ran: run /auto-mode-setup on the new one, " +
		"then swarm.sh init --auto-mode-done",
}

// Lock is LOCK: a lock at any depth. A merge lock holds a pid, which on another machine may name a
// live process.
var Lock = regexp.MustCompile(`\.lock` + pyEnd)

// PidFile is PID_FILE: a pid file at any depth.
var PidFile = regexp.MustCompile(`(^|\.)pid` + pyEnd)

// The reasons LocalWhy gives for a lock and a pid file.
const (
	whyLock = "this machine's lock"
	whyPid  = "a process id on this machine"
)

// LocalWhy is local_why: why name, in folder rel of .swarm/, belongs to this machine, or "" when it
// does not.
func LocalWhy(rel, name string) string {
	if why, ok := Local[normJoin(rel, name)]; ok {
		return why
	}
	if Lock.MatchString(name) {
		return whyLock
	}
	if PidFile.MatchString(name) {
		return whyPid
	}
	return ""
}

// normJoin is os.path.normpath(os.path.join(rel, name)). path.Clean differs from normpath only in
// turning a leading // into /, and a path that starts with a slash is no key of Local either way.
func normJoin(rel, name string) string {
	p := rel + "/" + name
	switch {
	case strings.HasPrefix(name, "/"):
		p = name
	case rel == "" || strings.HasSuffix(rel, "/"):
		p = rel + name
	}
	return path.Clean(p)
}

// PaneRecord is PANE_RECORD: a pane record's line as own_panes (bin/lib/agents.sh) reads it,
// "<pane> [name]". Its first group is the pane. Python's \s and \S are spelled out as pySpaces.
var PaneRecord = regexp.MustCompile(`^([A-Za-z0-9]+:[A-Za-z0-9]+)(?:[` + pySpaces + `]+[^` + pySpaces + `]+)?[` +
	pySpaces + `]*` + pyEnd)

// UUID is handover.py's UUID: an agent session id, or any other UUID, in a file's bytes.
var UUID = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)

// AgentsTSV is AGENTS_TSV: the agents log, whose session column Scrub empties.
const AgentsTSV = "agents.tsv"

// SessionColumn is SESSION_COLUMN: agents.tsv's 7th field, counted from 0.
const SessionColumn = 6

// NoSession is NO_SESSION: the value the readers take as no session.
var NoSession = []byte("-")

// Scrub is scrub: data with every UUID NoSession and, when isAgentsLog, every line's session column
// NoSession whatever it held. A line with no session column is left as it is.
func Scrub(data []byte, isAgentsLog bool) []byte {
	data = UUID.ReplaceAllLiteral(data, NoSession)
	if !isAgentsLog {
		return data
	}
	lines := bytes.Split(data, []byte("\n"))
	for i, line := range lines {
		cols := bytes.Split(line, []byte("\t"))
		if len(cols) > SessionColumn {
			cols[SessionColumn] = NoSession
		}
		lines[i] = bytes.Join(cols, []byte("\t"))
	}
	return bytes.Join(lines, []byte("\n"))
}

// Slugs is the set of slugs swarm.sh names its records by, as known_slugs gives it: a slug is in it
// when its value is true.
type Slugs map[string]bool

// CredentialNamed is credential_named: name looks like a credential's. A credential file's type
// counts whatever the stem, so it is checked first. A credential word counts unless name is exactly
// a slug in known with one of SlugSuffixes, never a slug's prefix: <slug>-token is a credential.
func (known Slugs) CredentialNamed(name string) bool {
	if CredentialFile.MatchString(name) {
		return true
	}
	if !CredentialWord.MatchString(name) {
		return false
	}
	for _, x := range SlugSuffixes {
		if strings.HasSuffix(name, x) && known[name[:len(name)-len(x)]] {
			return false
		}
	}
	return true
}

// The reasons Readable gives.
const (
	whyCredential = "its name looks like a credential, so it was not read"
	whyIrregular  = "not a regular file"
)

// Readable is readable: why the file at p, named name, must not be opened, or "" when it may be. The
// name is checked before st is asked anything about p.
func (known Slugs) Readable(st iface.Store, p, name string) string {
	if known.CredentialNamed(name) {
		return whyCredential
	}
	if info, err := st.Lstat(p); (err == nil && info.Mode()&fs.ModeSymlink != 0) || !st.IsFile(p) {
		return whyIrregular
	}
	return ""
}
