package leadstart

import (
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/noagent"
)

// The names Restart uses, as review_restart (bin/lib/lifecycle.sh) spells them.
const (
	restartLeadDir = "/.swarm/lead"         // LEAD_DIR, under PROJECT_DIR
	restartEvent   = "review-agent:restart" // the line review_restart_try counts as a try spent
	restartKind    = "restart"              // the try line's kind that lets a restart start
	restartTryVar  = "SWARM_START_TRY"
	restartProjVar = "SWARM_PROJECT"
)

// RestartStart is one detached start: the argv, the variables added to the environment as NAME=value,
// and the file that gets the program's stdout and stderr, truncated. The start runs it with stdin on
// /dev/null in a session of its own, waits on nothing and gives its pid.
type RestartStart struct {
	Argv []string
	Env  []string
	Out  string
}

// RestartDeps is what Restart reads and runs through. Project is PROJECT_DIR, Home the plugin root
// and PerReview STARTS_PER_REVIEW. Try is review_restart_try for a slug, and Start the
// detached session start, which fails when nothing started.
type RestartDeps struct {
	Store     iface.Store
	Events    *events.Appender
	Now       func() time.Time
	Try       func(slug string) (noagent.Try, error)
	Start     func(s RestartStart) (int, error)
	Project   string
	Home      string
	PerReview int
}

// Restart is review_restart: wait --lead's restart of review-<slug> for PR url at try try. It makes
// .swarm/lead if missing and takes .swarm/lead/review-<slug>.restart.lock with one mkdir, giving false
// when that fails. Under the lock it starts nothing while .restart.pid names a live process, or unless
// Try says `restart <try>`. Otherwise it logs the review-agent:restart line first, so a restart killed
// before its own line still spends its try, then starts `bash <home>/bin/swarm.sh review-agent <slug>
// <url>` with SWARM_START_TRY and SWARM_PROJECT, its output in .restart, and writes its pid to
// .restart.pid. The lock is removed on every path once taken. True only when it started one.
func Restart(d RestartDeps, slug, url string, try int) bool {
	dir := d.Project + restartLeadDir
	base := dir + "/review-" + slug + ".restart"
	_ = d.Store.MkdirAll(dir) // a folder it could not make fails the lock's mkdir below
	lock := base + ".lock"
	if d.Store.MakeDir(lock) != nil {
		return false
	}
	defer func() { _ = d.Store.RemoveDir(lock) }() // as bash's rmdir ... || true
	if restartAlive(d.Store, base+".pid") {
		return false
	}
	if t, err := d.Try(slug); err != nil || t != (noagent.Try{Kind: restartKind, N: try}) {
		return false
	}
	outcome := "started (try " + strconv.Itoa(try) + " of " + strconv.Itoa(d.PerReview) + ")"
	_ = d.Events.Append(d.Now(), restartEvent, slug, outcome) // record_event: a failed append starts it still
	pid, err := d.Start(RestartStart{
		Argv: []string{"bash", d.Home + "/bin/swarm.sh", "review-agent", slug, url},
		Env:  []string{restartTryVar + "=" + strconv.Itoa(try), restartProjVar + "=" + d.Project},
		Out:  base,
	})
	if err != nil {
		return false
	}
	_ = d.Store.WriteLine(base+".pid", strconv.Itoa(pid)) // bash's echo > .pid fails on, rc 0
	return true
}

// restartAlive is pidAlive for the text of the file at path, its trailing newlines cut as $(cat) cuts
// them.
func restartAlive(st iface.Store, path string) bool {
	data, err := st.ReadFile(path)
	return err == nil && pidAlive(st, strings.TrimRight(string(data), "\n"))
}

// pidDigits is bash's `[[ s =~ ^[0-9]+$ ]]`.
func pidDigits(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

// pidAlive is bash's `[[ s =~ ^[0-9]+$ ]] && kill -0 s`. Store.Alive is false for pid 0, where kill -0 0
// names the group.
func pidAlive(st iface.Store, s string) bool {
	if !pidDigits(s) {
		return false
	}
	pid, err := strconv.Atoi(s)
	return err == nil && st.Alive(pid)
}
