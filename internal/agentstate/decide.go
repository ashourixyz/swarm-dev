package agentstate

import (
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/hookinput"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The reasons a SessionEnd hands the pane back on: the user quit. Any other (a herdr restart ends
// the session too) keeps the pane, so a restart can still resume the agent.
const (
	decideReasonExit   = "prompt_input_exit"
	decideReasonLogout = "logout"
)

// The resume file's suffix, and the clearing marker's, which takes its place beside it.
const (
	decideArgvSuffix     = ".argv"
	decideClearingSuffix = ".clearing"
)

// decideMarkerAge is how young a clearing marker must be for its SessionStart to move the argv, as
// `find -mmin -1` counts it: under a minute, or dated ahead of now.
const decideMarkerAge = time.Minute

// DecidePlace is where Decide finds the resume file, and what it needs to move it.
type DecidePlace struct {
	Path string    // the resume file the hook names; in.Resume is its content
	Pid  int       // the hook's pid, which names the temp file <Path>.<Pid>
	Now  time.Time // the time now, for the marker's age
}

// Decide is hooks/agent-state.sh's sh path, rule for rule: the /clear marker and move, release, and
// the working, idle and blocked reports. It reaches files only through s, starts nothing, and gives Herdr
// with herdr's args after `pane`, or Nothing.
//
// Nothing when the hook's python3 would fail on the input or there is no session_id. A SessionEnd
// with reason clear in the pane's own session (the line after the first `--resume` line) writes
// <Path less .argv>.clearing holding the id at 0600, and any SessionEnd clear is Nothing. A
// SessionStart with source clear that finds the marker under a minute old removes it and rewrites
// every line after a `--resume` line to the new id, through <Path>.<Pid> at 0600 renamed over Path;
// a failed write or rename removes the temp file and is Nothing. The new id is then the pane's
// session. Then a session that is not the pane's is Nothing; release is
// `release-agent --source swarm --agent claude --seq <seq> <pane>` on reason prompt_input_exit or
// logout and Nothing on any other; working, idle and blocked report as idleReport builds them; any
// other state is Nothing.
func Decide(s iface.Store, in Input, at DecidePlace) Result {
	v := in.Fields
	if v.Fails(hookinput.KeySessionID, hookinput.KeyHookEventName, hookinput.KeySource, hookinput.KeyReason) {
		return Result{Kind: Nothing}
	}
	id := hookinput.ShellRead(v.SessionID)
	if id == "" {
		return Result{Kind: Nothing}
	}
	event, reason := hookinput.ShellRead(v.HookEventName), hookinput.ShellRead(v.Reason)
	pane := idlePaneSession(in.Resume)
	clearing := strings.TrimSuffix(at.Path, decideArgvSuffix) + decideClearingSuffix
	if event == eventSessionEnd && reason == valueClear {
		if id == pane {
			_ = s.WritePrivate(clearing, []byte(id+"\n")) // a failed write leaves no marker, as the hook's > does
		}
		return Result{Kind: Nothing}
	}
	if event == eventSessionStart && hookinput.ShellRead(v.Source) == valueClear && decideFresh(s, clearing, at.Now) {
		_ = s.Remove(clearing)
		moved, ok := decideMove(s, in.Resume, id, at)
		if !ok {
			return Result{Kind: Nothing}
		}
		in.Resume, pane = moved, id
	}
	if id != pane {
		return Result{Kind: Nothing}
	}
	switch in.State {
	case StateRelease:
		if reason != decideReasonExit && reason != decideReasonLogout {
			return Result{Kind: Nothing}
		}
		return Result{Kind: Herdr, Args: []string{"release-agent", "--source", "swarm", "--agent", "claude",
			"--seq", strconv.FormatInt(in.Seq, 10), in.Pane}}
	case StateWorking, StateIdle, StateBlocked:
		return idleReport(in, id)
	}
	return Result{Kind: Nothing}
}

// decideFresh is whether `find <marker> -mmin -1` prints it: something is at marker, its symlink
// not followed, last changed under decideMarkerAge before now.
func decideFresh(s iface.Store, marker string, now time.Time) bool {
	info, err := s.Lstat(marker)
	return err == nil && now.Sub(info.ModTime()) < decideMarkerAge
}

// decideMove writes decideRewrite's argv to <Path>.<Pid> and renames it over Path, as the hook's
// awk > tmp && mv -f does, and gives the new content. When either step fails it removes the temp
// file, as rm -f does, and gives false.
func decideMove(s iface.Store, resume, id string, at DecidePlace) (string, bool) {
	moved := decideRewrite(resume, id)
	tmp := at.Path + "." + strconv.Itoa(at.Pid)
	if s.WritePrivate(tmp, []byte(moved)) != nil || s.Rename(tmp, at.Path) != nil {
		_ = s.Remove(tmp)
		return "", false
	}
	return moved, true
}

// decideRewrite is what `awk 'p == "--resume" { $0 = id } { p = $0; print }'` prints from resume:
// each line, a last one with no LF included, ended by an LF, with each line after a `--resume` line
// taken by id. A line it takes is no longer `--resume`, so of two in a row only the second goes.
// ponytail: id is taken as it is, where awk -v reads backslash escapes in it; a session id is a
// UUID, and macOS's awk and gawk read the escapes differently.
func decideRewrite(resume, id string) string {
	lines := strings.Split(resume, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1] // the empty piece after the last LF is no record to awk
	}
	var b strings.Builder
	prev := ""
	for _, line := range lines {
		if prev == resumeFlag {
			line = id
		}
		prev = line
		b.WriteString(line + "\n")
	}
	return b.String()
}
