package waitpr

import (
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// GreenDeps is what first-green needs: the store its marker goes in, the project, and append_event.
type GreenDeps struct {
	Store   iface.Store
	Project string // PROJECT_DIR
	// Append is append_event <command> <target> <outcome> [key=value...]: an error when the line was not
	// written (events.Appender's Append, with the time now).
	Append func(command, target, outcome string, fields ...string) error
}

// FirstGreen is first_green: for a PR on story/<slug>, log `first-green <slug>`, outcome ok, with
// sha=<sha>, once per PR. wait-pr runs again and again, the builder's and the review agent's at once,
// so the wait whose one-folder mkdir makes the PR's marker, .swarm/first-green/<owner>+<repo>#<n>, logs
// it and no other does. A line it cannot write removes the marker, so the next green wait tries again.
// It changes nothing wait-pr prints or exits with.
func (d GreenDeps) FirstGreen(repo, n, branch, sha string) {
	slug, ok := strings.CutPrefix(branch, "story/")
	if !ok || slug == "" {
		return
	}
	dir := d.Project + "/.swarm/first-green"
	mark := dir + "/" + strings.Replace(repo, "/", "+", 1) + "#" + n
	if d.Store.MkdirAll(dir) != nil || d.Store.MakeDir(mark) != nil {
		return
	}
	if d.Append("first-green", slug, "ok", "sha="+sha) != nil {
		_ = d.Store.RemoveDir(mark) // best effort, as bash's rmdir ... || true
	}
}
