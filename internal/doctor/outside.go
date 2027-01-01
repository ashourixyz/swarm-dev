package doctor

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/outsidejob"
)

// outsideRecent is how long after its last whole run the outside check still counts as running, and how
// long after its install its first run may still come: three of the scheduler's 5 minutes.
const outsideRecent = 15 * time.Minute

// OutsideInstall is the command that installs the outside check, or installs it again over a broken one.
const OutsideInstall = "swarm.sh outside-check --install --asked-file <file>, with the user's yes in <file>"

// Outside is what doctor found of the check outside any session (internal/outsidejob). With no job file
// only Now, Projects, ProjectsErr and Limits are set.
type Outside struct {
	Installed time.Time // when the job file was written, zero with none
	Gone, Fix string    // what the job needs that is not there, and what to run for it
	Err       string    // why a part of it could not be read
	Version   string    // the version the job would run now
	Run       outsidejob.Run
	Now       time.Time

	Projects    []string // the projects swarm.sh waits --projects lists
	ProjectsErr string   // why that list could not be read
	Limits      []string // when the check does not run, a sentence each, with no full stop
}

// checkOutside is the line on the outside check. Not having it installed fails nothing. An installed one
// fails doctor only when a part is known to be gone.
func checkOutside(o Outside) Result {
	status, detail := o.state()
	sentences := append([]string{detail}, o.Limits...)
	if o.ProjectsErr != "" {
		sentences = append(sentences, "The list of projects could not be read: "+o.ProjectsErr)
	}
	if len(o.Run.Missed) > 0 {
		sentences = append(sentences, "The last run could not check: "+strings.Join(o.Run.Missed, "; "))
	}
	return Result{Name: "outside check", Status: status, Detail: strings.Join(sentences, ". "), Fix: o.Fix}
}

// state is the check's status and the start of its line.
func (o Outside) state() (Status, string) {
	switch {
	case o.Gone != "":
		return Missing, "installed, but " + o.Gone
	case o.Err != "":
		return NotConfirmed, "could not be read: " + o.Err
	case o.Installed.IsZero():
		return OK, "not installed, so nothing tells you when the lead stops. To install it, run " + OutsideInstall
	}
	detail := "installed, last ran " + outsideAge(o.Run.Whole, o.Now)
	if o.Run.Whole.IsZero() {
		detail = "installed " + outsideAge(o.Installed, o.Now) + ", no whole run yet"
	}
	detail += ", runs " + o.Version + ", the installed one"
	if why := o.doubt(); why != "" {
		return NotConfirmed, detail + ". " + why
	}
	return OK, detail
}

// doubt is why an installed check may not be working, or "" when it is.
func (o Outside) doubt() string {
	since := o.Run.Whole
	if since.IsZero() {
		since = o.Installed
	}
	cut := o.Run.Began.After(o.Run.Whole)
	recent := !since.After(o.Now) && o.Now.Sub(since) <= outsideRecent
	switch {
	case cut && (!recent || o.Run.Whole.IsZero()):
		return "The last run began " + outsideAge(o.Run.Began, o.Now) + " and did not end as a whole one"
	case !recent:
		return "This machine may have slept, so run swarm.sh doctor again in 5 minutes"
	case o.Run.Whole.IsZero():
		return "It runs every 5 minutes, so run swarm.sh doctor again in 5 minutes"
	case o.ProjectsErr != "":
		return "Whether it checks any project is not known"
	case len(o.Projects) == 0:
		return "No project is listed, so it checks none: swarm.sh lead adds each project it leads"
	case !slices.ContainsFunc(o.Projects, func(p string) bool { return !o.missed(p) }):
		return "The last run could check no project"
	}
	return ""
}

// missed reports whether the last run has a line `<project>: <why>`.
func (o Outside) missed(project string) bool {
	return slices.ContainsFunc(o.Run.Missed, func(line string) bool { return strings.HasPrefix(line, project+": ") })
}

// outsideAge is how long before now at was, in the words swarm.sh waits uses.
func outsideAge(at, now time.Time) string {
	if at.After(now) {
		return "at a time later than this machine's clock"
	}
	return next.WaitAgeWords(at, now) + " ago"
}

// outsideVolumes is where macOS mounts other disks. outsideFolders are the folders under HOME it protects.
const outsideVolumes = "/Volumes"

var outsideFolders = []string{"Desktop", "Documents", "Downloads", "Library/Mobile Documents", "Library/CloudStorage"}

// Protected reports whether macOS keeps a job with no permission of its own out of path: one of the folders
// it protects, or a path under one.
func Protected(home, path string) bool {
	path = filepath.Clean(path)
	under := func(dir string) bool { return path == dir || strings.HasPrefix(path, dir+"/") }
	return under(outsideVolumes) || slices.ContainsFunc(outsideFolders, func(f string) bool { return under(filepath.Join(home, f)) })
}
