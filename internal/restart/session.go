// Package restart holds the rules swarm.sh restart (cmd/swarm/restart.go) runs to start a story's
// builder again, which bash's restart_build ran.
package restart

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The resume command's lines, as resume_file writes them: python3 -I <dir>/<session>.py, then
// claude --resume <id>, one word a line, and the place of each word restart_session read.
const (
	sessionLines   = 6
	sessionPython  = "python3 -I"
	sessionClaude  = "claude --resume"
	sessionArgv    = ".argv"
	sessionScript  = ".py"
	sessionProgram = 0 // python3, then -I
	sessionFile    = 2 // <dir>/<session>.py
	sessionCommand = 3 // claude, then --resume
	sessionID      = 5
)

// Session is restart_session: the --resume id of session's resume command, <resumeDir>/<session>.argv,
// which hooks/agent-state.sh moves to the new session after a /clear. It gives false when the file
// cannot be read or is not the shape resume_file writes: six lines or more, python3 -I, the .py beside
// the .argv, claude --resume, then an id of letters, digits and dashes. Lines are read as bash's read
// loop read them: NULs dropped, and a last line with no newline not read. The .py's path is compared as
// bash spelled it, resumeDir and a slash joined as text, never cleaned.
func Session(st iface.Store, resumeDir, session string) (string, bool) {
	base := resumeDir + "/" + session
	data, err := st.ReadFile(base + sessionArgv)
	if err != nil {
		return "", false
	}
	a := strings.Split(strings.ReplaceAll(string(data), "\x00", ""), "\n")
	a = a[:len(a)-1]
	if len(a) < sessionLines || a[sessionProgram]+" "+a[sessionProgram+1] != sessionPython ||
		a[sessionFile] != base+sessionScript || a[sessionCommand]+" "+a[sessionCommand+1] != sessionClaude || // outcome-scan: ok it reads a resume command's <session>.argv, not events.tsv
		!sessionWord(a[sessionID]) {
		return "", false
	}
	return a[sessionID], true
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
