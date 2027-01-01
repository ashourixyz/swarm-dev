package main

// doctor_outside.go is what doctor reads of the check outside any session (internal/outsidejob): its files,
// the scheduler, the installed version, its last run, and when it does not run. It changes nothing.

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/doctor"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/outsidejob"
	"github.com/redscaresu/swarm-dev/internal/plugin"
)

// doctorOutsideLinger is systemd's folder with a file for each user whose services outlive their logout.
const doctorOutsideLinger = "/var/lib/systemd/linger"

// doctorOutsideProjectsVar names another file than $HOME/.swarm/projects, or turns the list off when empty.
const doctorOutsideProjectsVar = "SWARM_PROJECTS"

// doctorOutside gives what doctor's outside check line is made from. With no job file it starts nothing.
func doctorOutside(st iface.OwnerStore, d doctorDeps) doctor.Outside {
	home := os.Getenv(envUserHome)
	o := doctor.Outside{Now: d.now(), Err: "HOME is not an absolute path"}
	var args []string
	lookup := os.LookupEnv
	if filepath.IsAbs(home) {
		o.Err = ""
		var text string
		if args, text = doctorOutsideJob(st, d.mac, home, &o); args != nil {
			lookup = func(name string) (string, bool) { return outsidejob.JobVar(d.mac, text, name) }
		}
	}
	projects, err := doctorOutsideProjects(st, lookup, home)
	o.Projects, o.ProjectsErr, o.Limits = projects, doctorOutsideWhy(err), doctorOutsideLimits(st, d, home, projects)
	if args == nil {
		return o
	}
	doctorOutsideParts(st, args, &o)
	if o.Gone != "" {
		return o
	}
	loaded, err := d.desktop.JobLoaded(outsidejob.Label)
	switch {
	case err != nil:
		o.Err = cmp.Or(o.Err, doctorOutsideWhy(err))
	case !loaded:
		o.Gone, o.Fix = "the scheduler has not loaded its job", doctor.OutsideInstall
	}
	return o
}

// doctorOutsideJob reads the job's files and its last run into o and gives what the job runs and the text it
// is from, or nil when o already says all there is: no job, or one that is broken or could not be read.
func doctorOutsideJob(st iface.OwnerStore, mac bool, home string, o *doctor.Outside) ([]string, string) {
	files := outsidejob.JobFiles(mac, home)
	var gone []string
	for _, file := range files {
		info, err := st.Stat(file)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			gone = append(gone, file)
		case err != nil:
			o.Err = doctorOutsideWhy(err)
			return nil, ""
		default:
			o.Installed = info.ModTime()
		}
	}
	if len(gone) == len(files) {
		return nil, ""
	}
	run, err := outsidejob.ReadRun(st, home)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		o.Err = "its last run: " + doctorOutsideWhy(err)
	}
	o.Run = run
	if len(gone) > 0 {
		o.Gone, o.Fix = "its job file "+gone[0]+" is not there", doctor.OutsideInstall
		return nil, ""
	}
	text, err := st.ReadFile(files[0])
	if err != nil {
		o.Err = doctorOutsideWhy(err)
		return nil, ""
	}
	args, ok := outsidejob.JobArgs(mac, string(text))
	if !ok {
		o.Gone, o.Fix = "its job file "+files[0]+" does not hold the job that swarm.sh writes", doctor.OutsideInstall
		return nil, ""
	}
	return args, string(text)
}

// doctorOutsideParts looks for what the job needs: its program, and the installed version that it hands over
// to on each run, found as the job finds it, by the job's own id in Claude Code's record.
func doctorOutsideParts(st iface.Store, args []string, o *doctor.Outside) {
	program, id, record := args[0], args[2], args[3]
	if there, err := doctorOutsideThere(st, program, doctorOutsideRuns); err != nil || !there {
		doctorOutsideGone(o, err, "there is no program at "+program, doctor.OutsideInstall)
		return
	}
	_, err := st.ReadFile(record)
	folder, ok := plugin.InstallPath(st, record, id)
	switch {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		o.Err = doctorOutsideWhy(err)
		return
	case err == nil && folder == record+" could not be read": // InstallPath's words for a record that is no JSON it knows
		o.Err = record + " is not in the form Claude Code writes"
		return
	case !ok:
		o.Gone, o.Fix = "it finds no installed version to run: "+folder, "claude plugin install "+id
		return
	}
	if there, err := doctorOutsideThere(st, folder, fs.FileInfo.IsDir); err != nil || !there {
		doctorOutsideGone(o, err, "the installed version's folder "+folder+" is not there", "claude plugin uninstall "+id+", then claude plugin install "+id)
		return
	}
	binary := filepath.Join(folder, "swarm")
	if there, err := doctorOutsideThere(st, binary, doctorOutsideRuns); err != nil || !there {
		doctorOutsideGone(o, err, "the installed version has no binary at "+binary, "bash "+filepath.Join(folder, "bin", "swarm.sh")+" version, which fetches it")
		return
	}
	manifest := filepath.Join(folder, ".claude-plugin", "plugin.json")
	text, err := st.ReadFile(manifest)
	if o.Version, ok = plugin.Version(text); err != nil || !ok {
		o.Err = "the installed version, as " + manifest + " gives none"
	}
}

// doctorOutsideThere reports whether what is at path passes is. The error says that it could not be told,
// and is nil when nothing is there.
func doctorOutsideThere(st iface.Store, path string, is func(fs.FileInfo) bool) (bool, error) {
	info, err := st.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil && is(info), err
}

// doctorOutsideGone puts a part that is not there into o, or err when it could not be told.
func doctorOutsideGone(o *doctor.Outside, err error, gone, fix string) {
	if err != nil {
		o.Err = doctorOutsideWhy(err)
		return
	}
	o.Gone, o.Fix = gone, fix
}

// doctorOutsideRuns reports whether info is of a file with an execute bit.
func doctorOutsideRuns(info fs.FileInfo) bool {
	return info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

// doctorOutsideLimits is when the check does not run on this machine, and for which of projects.
func doctorOutsideLimits(st iface.Store, d doctorDeps, home string, projects []string) []string {
	limits := []string{"It does not run while this machine sleeps"}
	if !d.mac {
		return append(limits, doctorOutsideLogout(st, d.linger)...)
	}
	target := func(path string) string {
		if to, err := st.RealPath(path); err == nil {
			return to
		}
		return path
	}
	for _, p := range projects {
		if doctor.Protected(home, p) || doctor.Protected(target(home), target(p)) {
			limits = append(limits, "It does not check "+p+", which is in a folder macOS protects")
		}
	}
	return limits
}

// doctorOutsideLogout is what a logout does to systemd's job, nothing when the user's file is in linger.
func doctorOutsideLogout(st iface.Store, linger string) []string {
	user := cmp.Or(os.Getenv("USER"), os.Getenv("LOGNAME"))
	if user == "" {
		return []string{"Whether it runs after you log out is not known, as USER is not set"}
	}
	switch _, err := st.Stat(filepath.Join(linger, user)); {
	case errors.Is(err, fs.ErrNotExist):
		return []string{"It stops when you log out, unless you run loginctl enable-linger"}
	case err != nil:
		return []string{"Whether it runs after you log out could not be read: " + doctorOutsideWhy(err)}
	}
	return nil
}

// doctorOutsideProjects is the list that swarm.sh waits --projects reads under lookup, a path a line, none
// when there is no file or the list is turned off. lookup is the installed job's environment, which can name
// another list than this shell's, and this shell's with no job.
func doctorOutsideProjects(st iface.Store, lookup lookupEnv, home string) ([]string, error) {
	path, set := lookup(doctorOutsideProjectsVar)
	if !set {
		path = filepath.Join(home, ".swarm", "projects")
	}
	if path == "" {
		return nil, nil
	}
	info, err := st.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	case !info.Mode().IsRegular():
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	text, err := st.ReadFile(path)
	return strings.FieldsFunc(string(text), func(r rune) bool { return r == '\n' }), err
}

// doctorOutsideWhy is err on one line, "" for none.
func doctorOutsideWhy(err error) string {
	if err == nil {
		return ""
	}
	return strings.Join(strings.Fields(err.Error()), " ")
}
