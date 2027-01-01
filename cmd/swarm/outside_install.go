package main

// outside_install.go is swarm.sh outside-check: on the user's yes it gives the system's scheduler the job that
// checks the projects from outside any session (internal/outsidejob), and it takes that job out again.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/desktop"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/outsidejob"
	"github.com/redscaresu/swarm-dev/internal/plugin"
)

// The command, its two forms and its usage line.
const (
	outsideInstallName   = "outside-check"
	outsideInstallPut    = "--install"
	outsideInstallRemove = "--remove"
	outsideInstallUsage  = "usage: swarm.sh " + outsideInstallName + " " + outsideInstallPut + " " + merge.AskedFlag + " <file> | " + outsideInstallRemove
)

// outsideInstallFailed is the exit code of a run that was refused or did not do all it was asked to.
const outsideInstallFailed = 1

// outsideInstallProgram is the swarm binary's name in the plugin's folder.
const outsideInstallProgram = "swarm"

// outsideInstallAgain ends the refusal of a copy that Claude Code's record does not name.
const outsideInstallAgain = ": restart Claude Code after an update, or run this from the installed plugin and not from a checkout"

// outsideInstallStore is the Store's methods the command needs: the job's, and whether two paths are one file.
type outsideInstallStore interface {
	outsidejob.Store
	iface.SameStore
}

// outsideInstallDeps are what the command reaches outside the binary through, so a test can pass stubs.
type outsideInstallDeps struct {
	store   outsideInstallStore
	desktop iface.JobDesktop
	exe     func() (string, error) // the file this process runs
	table   map[string]entry       // the binary's entries, which must hold the one the job runs
}

func init() {
	register(outsideInstallName, entry{needsFrame: true, run: func(c *call) int {
		return outsideInstallCmd(c, outsideInstallDeps{store: store.Files{}, desktop: desktop.Desktop{},
			exe: os.Executable, table: entries})
	}})
}

// outsideInstallCmd is swarm.sh outside-check. --install --asked-file <file> takes the user's yes from file,
// keeps their words for the run's events.tsv line, and puts the job in; --remove takes it out. An agent's
// session may do neither. Each prints every file and step on stdout.
func outsideInstallCmd(c *call, d outsideInstallDeps) int {
	install := len(c.args) == 3 && c.args[0] == outsideInstallPut && c.args[1] == merge.AskedFlag
	if !install && !slices.Equal(c.args, []string{outsideInstallRemove}) {
		return c.die(exitUsage, outsideInstallUsage)
	}
	r := outsideInstallRun{c: c, d: d, home: os.Getenv(envUserHome)}
	if os.Getenv(leadCmdEnvAgent) != "" || os.Getenv(leadCmdEnvGhCaller) != "" {
		return r.fail("an agent's session neither installs nor removes the check (" + leadCmdEnvAgent + " or " + leadCmdEnvGhCaller + " is set)")
	}
	if !filepath.IsAbs(r.home) {
		return r.fail("HOME is not an absolute path, so where the job's files go is not known")
	}
	if install {
		return r.install(c.args[2])
	}
	return r.remove()
}

// outsideInstallRun is one run of the command past its arguments.
type outsideInstallRun struct {
	c    *call
	d    outsideInstallDeps
	home string
}

func (r outsideInstallRun) say(line string) {
	_, _ = fmt.Fprintln(r.c.stdout, outsideInstallName+": "+line) // a stdout that takes no line stops nothing
}

// fail ends the run with why, on one line, as an error of several parts has a newline between them.
func (r outsideInstallRun) fail(why string) int {
	return r.c.die(outsideInstallFailed, outsideInstallName+": "+strings.ReplaceAll(why, "\n", "; "))
}

// install puts the job in, in place of any job already there. Every reason to refuse is read before the old
// job is unloaded, so a refusal leaves that job loaded and its files as they were. Once the old one is out, a
// write or a load that fails takes out all there is, so the scheduler never has half a job.
func (r outsideInstallRun) install(asked string) int {
	words := &mergeRun{c: r.c, a: merge.RouteArgs{Asked: asked}}
	if why := words.readAsked(); why != "" {
		return r.fail(why)
	}
	r.c.eventFields(words.asked)
	program, files, err := r.plan()
	if err != nil {
		return r.fail("nothing was installed or changed: " + err.Error())
	}
	if _, err := r.unload(); err != nil {
		return r.fail("nothing was installed: " + err.Error())
	}
	if err := r.put(program, files); err != nil {
		why := "the job was not installed: " + err.Error()
		if _, err := r.takeOut(); err != nil {
			return r.fail(why + "\nand not all of it was taken out again, so run swarm.sh " + outsideInstallName + " " + outsideInstallRemove + ": " + err.Error())
		}
		return r.fail(why + "\nso all of it was taken out again")
	}
	r.say("loaded " + outsidejob.Label + ", which runs every 5 minutes until swarm.sh " + outsideInstallName + " " + outsideInstallRemove)
	return 0
}

// plan gives the program the job is to run and the job's files, or the first reason to refuse.
func (r outsideInstallRun) plan() ([]byte, []outsidejob.File, error) {
	if _, ok := r.d.table[outsidejob.RunCommand]; !ok {
		return nil, nil, errors.New("this version's binary has no " + outsidejob.RunCommand + ", so the job could not run: update the plugin first")
	}
	record := updateConfigDir() + updateInstalled
	if !filepath.IsAbs(record) {
		return nil, nil, fmt.Errorf("the path of Claude Code's record, %s, is not absolute, so the job could not find it: set %s to an absolute path", record, envClaudeConfig)
	}
	id, err := r.id(record)
	if err != nil {
		return nil, nil, err
	}
	program, err := r.program()
	if err != nil {
		return nil, nil, err
	}
	if why := r.d.desktop.Hidden(); why != "" {
		return nil, nil, errors.New("no notification can be shown from here, and the job does nothing else: " + why)
	}
	files, err := outsidejob.Files(r.d.desktop.Launchd(), os.LookupEnv, id, record)
	if err != nil {
		return nil, nil, err
	}
	return program, files, r.folders(files)
}

// id is the plugin ID that Claude Code's record has for this copy's folder. The job finds the installed
// version with plugin.InstallPath, so that must give this folder too.
func (r outsideInstallRun) id(record string) (string, error) {
	id, why, ok := plugin.InstalledAt(r.d.store, record, r.c.frame.home)
	if !ok {
		return "", errors.New(why + outsideInstallAgain)
	}
	at, ok := plugin.InstallPath(r.d.store, record, id)
	if !ok {
		return "", errors.New(at + outsideInstallAgain)
	}
	if at != r.c.frame.home {
		return "", fmt.Errorf("%s has the user's %s at %s, and this copy is at %s%s", record, id, at, r.c.frame.home, outsideInstallAgain)
	}
	return id, nil
}

// program is the bytes of the plugin's own binary, which this process must be: with SWARMDEV_BIN naming
// another file, one that nobody checked would run for good.
func (r outsideInstallRun) program() ([]byte, error) {
	own := filepath.Join(r.c.frame.home, outsideInstallProgram)
	exe, err := r.d.exe()
	if err != nil {
		return nil, err
	}
	if !r.d.store.SameFile(exe, own) {
		return nil, fmt.Errorf("this process runs %s and not the plugin's own %s, so nobody has checked what the job would run: unset SWARMDEV_BIN", exe, own)
	}
	return r.d.store.ReadFile(own)
}

// folders fails for a folder there now that the write of files would refuse.
func (r outsideInstallRun) folders(files []outsidejob.File) error {
	checks := []error{outsidejob.CheckFolder(r.d.store, r.home)}
	for _, f := range files {
		checks = append(checks, outsidejob.CheckScheduler(r.d.store, r.home, f.Path))
	}
	for _, err := range checks {
		if err != nil && !errors.Is(err, fs.ErrNotExist) { // the write makes a missing one
			return err
		}
	}
	return nil
}

// put writes the program and the job's files, and loads the job.
func (r outsideInstallRun) put(program []byte, files []outsidejob.File) error {
	if err := outsidejob.WriteProgram(r.d.store, r.home, program); err != nil {
		return err
	}
	r.say("wrote " + outsidejob.Program(r.home))
	if err := outsidejob.WriteFiles(r.d.store, r.home, files); err != nil {
		return err
	}
	for _, f := range files {
		r.say("wrote " + f.Path)
	}
	return r.d.desktop.LoadJob(files[len(files)-1].Path)
}

// remove takes the job out, whatever part of it is there.
func (r outsideInstallRun) remove() int {
	found, err := r.takeOut()
	if err != nil {
		return r.fail(err.Error())
	}
	if !found {
		r.say("nothing was installed")
	}
	return 0
}

// takeOut unloads the job, then deletes its files and has the scheduler read its folders again. found is
// whether any part of the job was there. The error names each path it left.
func (r outsideInstallRun) takeOut() (found bool, err error) {
	loaded, err := r.unload()
	if err != nil {
		return loaded, err
	}
	removed, left := r.deleteFiles()
	if err = r.d.desktop.ReloadJobs(); err == nil && !r.d.desktop.Launchd() {
		r.say("systemd read its units again")
	}
	return loaded || removed, errors.Join(append(left, err)...)
}

// unload takes the job out of the scheduler. loaded is whether it was there, which changes only what is
// said. An error says the scheduler may still hold the job, so no file of it may go.
func (r outsideInstallRun) unload() (loaded bool, err error) {
	loaded, _ = r.d.desktop.JobLoaded(outsidejob.Label)
	answer, err := r.d.desktop.UnloadJob(outsidejob.Label)
	if answer != iface.JobGone {
		return loaded, fmt.Errorf("the job's files stay as they are, as the scheduler may still hold the job: %w", err)
	}
	if loaded {
		r.say("unloaded " + outsidejob.Label)
	}
	return loaded, nil
}

// deleteFiles deletes each of the job's files that is there, and then the job's own folder, which goes only
// when it is empty. It deletes nothing in a folder that others can change. left has an error for each path
// that is still there.
func (r outsideInstallRun) deleteFiles() (removed bool, left []error) {
	scheduler := func(path string) error { return outsidejob.CheckScheduler(r.d.store, r.home, path) }
	own := func(string) error { return outsidejob.CheckFolder(r.d.store, r.home) }
	drop := func(check, remove func(string) error, paths ...string) {
		for _, path := range paths {
			if _, err := r.d.store.Lstat(path); errors.Is(err, fs.ErrNotExist) {
				continue
			}
			err := check(path)
			if err == nil {
				err = remove(path)
			}
			if err != nil {
				left = append(left, fmt.Errorf("left %s: %w", path, err))
				continue
			}
			removed = true
			r.say("removed " + path)
		}
	}
	drop(scheduler, r.d.store.Remove, slices.Concat(outsidejob.JobFiles(r.d.desktop.Launchd(), r.home), outsidejob.JobLinks(r.d.desktop.Launchd(), r.home))...)
	drop(own, r.d.store.Remove, outsidejob.Program(r.home), outsidejob.RunFile(r.home))
	drop(own, r.d.store.RemoveDir, outsidejob.Folder(r.home))
	return removed, left
}
