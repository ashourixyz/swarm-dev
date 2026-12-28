// Package restart holds the rules swarm.sh restart (cmd/swarm/restart.go) runs to start a story's
// builder again, which bash's restart_build ran.
package restart

import (
	"path/filepath"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The resume command's lines, one word a line, and the place of each word Session reads. It has two
// forms, each a start and then claude --resume <id>: env <binary> _restore <dir>/<session>.restore, as
// each start and upgrade writes, and python3 -I <dir>/<session>.py, which an older version wrote.
const (
	sessionPython  = "python3 -I"
	sessionEnv     = "env"
	sessionRestore = "_restore"
	sessionClaude  = "claude --resume"
	sessionArgv    = ".argv"
	sessionScript  = ".py"
	sessionData    = ".restore"
	sessionProgram = 0 // python3, then -I; or, past env, the binary, then _restore
	sessionFile    = 2 // <dir>/<session>.py, or <dir>/<session>.restore
	sessionCommand = 3 // claude, then --resume
	sessionID      = 5
	sessionLines   = 6 // past env
)

// Session is restart_session: the --resume id of session's resume command, <resumeDir>/<session>.argv,
// which hooks/agent-state.sh moves to the new session after a /clear. It gives false when the file
// cannot be read or is in neither form: a start sessionStarts takes, claude --resume, then an id of
// letters, digits and dashes. Lines are read as bash's read loop read them:
// NULs dropped, and a last line with no newline not read.
func Session(st iface.Store, resumeDir, session string) (string, bool) {
	base := resumeDir + "/" + session
	data, err := st.ReadFile(base + sessionArgv)
	if err != nil {
		return "", false
	}
	a := strings.Split(strings.ReplaceAll(string(data), "\x00", ""), "\n")
	a = a[:len(a)-1]
	env := len(a) > 0 && a[0] == sessionEnv
	if env {
		a = a[1:]
	}
	if len(a) < sessionLines || !sessionStarts(a, env, base) || a[sessionCommand]+" "+a[sessionCommand+1] != sessionClaude || // outcome-scan: ok it reads a resume command's <session>.argv, not events.tsv
		!sessionWord(a[sessionID]) {
		return "", false
	}
	return a[sessionID], true
}

// sessionStarts reports whether a's first three words start a restore of the session whose files are
// base's: python3 -I and the .py beside the .argv, or, where env came before them, a binary's absolute
// path, _restore and the data file beside the .argv. The file's path is compared as bash spelled it, the
// folder and a slash joined as text, never cleaned.
func sessionStarts(a []string, env bool, base string) bool {
	if !env {
		return a[sessionProgram]+" "+a[sessionProgram+1] == sessionPython && a[sessionFile] == base+sessionScript
	}
	return filepath.IsAbs(a[sessionProgram]) && a[sessionProgram+1] == sessionRestore && a[sessionFile] == base+sessionData
}

// sessionWord reports whether s matches ^[A-Za-z0-9-]+$.
func sessionWord(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}
