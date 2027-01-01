package main

// waits_projects.go is the list of the projects on this machine (internal/projects): where it is, lead's
// add to it (lead_cmd.go), and swarm.sh waits --projects, which prints what waits in each.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/projects"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
)

const (
	waitsProjectsFlag = "--projects"
	waitsProjectsEnv  = "SWARM_PROJECTS" // unset is $HOME/.swarm/projects; "" is off
	// waitsProjectsCacheEnv names the workflow-file cache's folder (internal/ghenv).
	waitsProjectsCacheEnv = "SWARM_WORKFLOW_CACHE"
	// waitsProjectsConfig is a project's config file, under its folder.
	waitsProjectsConfig = "/.claude/swarm/config"
	// waitsProjectsGrace is how long a project's run may take past its own deadline: a read that started in
	// time runs to its end.
	waitsProjectsGrace = 15 * time.Second
)

// The lines that stand in a listed project's place, or the list's.
const (
	waitsProjectsGone     = "  gone: no such folder"
	waitsProjectsNoConfig = "  no swarm config there"
	waitsProjectsUnread   = "  could not be read: "
	waitsProjectsNone     = "no project is listed yet: swarm.sh lead adds each project it leads"
	waitsProjectsOff      = "no list of projects: " + waitsProjectsEnv + " is set empty, which turns it off"
)

func init() {
	registerWaits(waitsProjectsFlag, waitsForm{usage: waitsProjectsFlag, run: waitsProjects})
}

// waitsProjectsFile gives the list and whether there is one: the file waitsProjectsEnv names, none when that
// is set empty, else $HOME/.swarm/projects. $HOME/.swarm must then be a folder this user owns and no symlink
// (ghEnvSharedLevel): an add makes it when it is missing, and a read leaves it missing.
func waitsProjectsFile(lookup lookupEnv, st iface.RegularStore, add bool) (projects.File, bool, error) {
	if path, set := lookup(waitsProjectsEnv); set {
		return projects.File{Store: st, Path: path}, path != "", nil
	}
	home, _ := lookup("HOME")
	if !filepath.IsAbs(home) {
		return projects.File{}, false, fmt.Errorf("HOME is %q, not an absolute path", home)
	}
	dir := filepath.Join(home, ".swarm")
	_, err := st.Lstat(dir)
	if (add || !errors.Is(err, fs.ErrNotExist)) && !ghEnvSharedLevel(st, dir, false) {
		return projects.File{}, false, errors.New(dir + " is not a folder of your own, or is a symlink")
	}
	return projects.File{Store: st, Path: filepath.Join(dir, "projects")}, true, nil
}

// waitsProjectsAdd adds project to the list, and says so on stderr when it was not there. One that cannot be
// added is one warning there, and the caller goes on as before.
func waitsProjectsAdd(lookup lookupEnv, st iface.RegularStore, stderr io.Writer, project string) {
	file, on, err := waitsProjectsFile(lookup, st, true)
	added := false
	if on && err == nil {
		added, err = file.Add(project)
	}
	switch {
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "lead: this project could not be added to the list of this machine's projects: %v\n", err)
	case added:
		_, _ = fmt.Fprintf(stderr, "lead: added %s to the list of this machine's projects, %s\n", project, file.Path)
	}
}

// waitsProjects is swarm.sh waits --projects: each listed project's path, then its section, in the file's
// order. It exits 0 when it could print the list, whatever a project gave, and 1 when the list could not be
// read.
func waitsProjects(c *call, args []string) int {
	if len(args) > 0 {
		return waitsBadUsage(c)
	}
	file, on, err := waitsProjectsFile(os.LookupEnv, store.Files{}, false)
	var listed []string
	if on && err == nil {
		listed, err = file.List()
	}
	switch {
	case err != nil:
		return c.die(1, waitsEntry+": the list of projects could not be read: "+err.Error())
	case !on:
		return waitsProjectsPrint(c, waitsProjectsOff)
	case len(listed) == 0:
		return waitsProjectsPrint(c, waitsProjectsNone)
	}
	seconds := reportwindow.Seconds(os.Getenv(nextEnvSeconds))
	return waitsProjectsRun(c, listed, time.Duration(seconds)*time.Second+waitsProjectsGrace)
}

// waitsProjectsRun prints the sections of listed, worked out all at once, each within bound. A TERM, HUP or
// INT ends every run still going, and nothing is printed.
func waitsProjectsRun(c *call, listed []string, bound time.Duration) int {
	ctx, stop := signalsReportCatch(context.Background(), func() {}, os.Exit)
	defer stop()
	sections, said := make([]string, len(listed)), make([]bridgeTail, len(listed))
	var all sync.WaitGroup
	for i, project := range listed {
		all.Go(func() {
			sub := &call{stdin: strings.NewReader(""), stderr: &said[i], store: c.store,
				frame: frame{home: c.frame.home, project: project}, bridgeUnset: waitsProjectsUnset(c)}
			section, _ := waitsProjectsSection(ctx, sub, waitsEntry, bound)
			sections[i] = project + "\n" + section
		})
	}
	all.Wait()
	if ctx.Err() != nil {
		return 1 // the catch exits with the signal's own code
	}
	for i := range said {
		_, _ = c.stderr.Write(said[i].bytes())
	}
	return waitsProjectsPrint(c, strings.Join(sections, "\n\n"))
}

// waitsProjectsPrint ends a run with text on stdout.
func waitsProjectsPrint(c *call, text string) int {
	if _, err := io.WriteString(c.stdout, text+"\n"); err != nil {
		return c.die(1, waitsEntry+": cannot print: "+err.Error())
	}
	return 0
}

// waitsProjectsSection is what the swarm.sh command entry prints, run in sub's project with sub's environment,
// and true; or the line that says why there is none, and false. What that run says on stderr goes to sub's.
func waitsProjectsSection(ctx context.Context, sub *call, entry string, bound time.Duration) (string, bool) {
	project := sub.frame.project
	if !filepath.IsAbs(project) {
		return waitsProjectsUnread + "not an absolute path", false
	}
	info, err := sub.store.Stat(project)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return waitsProjectsGone, false
	case err != nil:
		return waitsProjectsUnread + err.Error(), false
	case !info.IsDir():
		return waitsProjectsUnread + "not a folder", false
	}
	if _, err := sub.store.Stat(project + waitsProjectsConfig); errors.Is(err, fs.ErrNotExist) {
		return waitsProjectsNoConfig, false
	} else if err != nil {
		return waitsProjectsUnread + err.Error(), false
	}
	ctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	var out bridgeTail // locked, as a run that was cut may write on
	code, why := sub.bridgeLast(func(w *call) int { return w.bridgeWithin(ctx, &out, entry) })
	switch {
	case code == 0:
		return strings.TrimRight(string(out.bytes()), "\n"), true
	case ctx.Err() != nil:
		return waitsProjectsUnread + "it ran past " + bound.String(), false
	default:
		return waitsProjectsUnread + cmp.Or(why, fmt.Sprintf("its swarm.sh %s exited %d", entry, code)), false
	}
}

// waitsProjectsUnset is the variables mainGhEnv set for c's own project, which another project's run must not
// take: that run sets its own gh log and workflow-file cache. A cache folder the user chose, or turned off,
// stays. So does SwarmGhVia, which names no project and tells the run that another swarm.sh started it.
func waitsProjectsUnset(c *call) []string {
	unset := []string{agentenv.SwarmGhLog}
	if os.Getenv(waitsProjectsCacheEnv) == c.frame.project+"/.swarm/workflow-cache" {
		unset = append(unset, waitsProjectsCacheEnv)
	}
	return unset
}
