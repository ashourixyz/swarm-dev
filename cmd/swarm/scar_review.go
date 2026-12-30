package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/optimise"
	"github.com/redscaresu/swarm-dev/internal/scarreview"
)

// scarReviewUsage is _scar-review's usage line.
const scarReviewUsage = "usage: swarm.sh _scar-review [--memory <dir>] [--notes <file>|-] [--since <version>] [--upgrade] | [--memory <dir>] delete <id> | [--memory <dir>] issue <id>"

// The files and folders _scar-review reads and writes, beside the frame's.
const (
	scarReviewProjectsVar = "CLAUDE_PROJECTS_DIR" // Claude Code's per-project folders, as bin/lib/agents.sh's CLAUDE_PROJECTS
	scarReviewClaudeDir   = ".claude"             // under HOME, with no CLAUDE_CONFIG_DIR
	scarReviewClaudeMD    = "CLAUDE.md"
	scarReviewIndex       = "MEMORY.md" // Claude Code's index of the memory notes
	scarReviewNoteSuffix  = ".md"
	scarReviewManifest    = ".claude-plugin/plugin.json"
	scarReviewAgents      = "AGENTS.md"
	scarReviewDocs        = "docs"
	scarReviewCopies      = ".swarm/scar-review" // under the project: the copy kept of each file it changes
	scarReviewScratch     = ".swarm"             // under the project: the swarm's scratch, where a lead may keep scripts too
	scarReviewMemoryLabel = "memory"             // how the report names the memory folder in a script's path
	scarReviewScriptMax   = 1 << 20              // a larger executable is matched by its name alone: its first comment is not read
	scarReviewExecBits    = 0o111                // any execute bit makes a regular file a script
	scarReviewStamp       = "20060102-150405"
	scarReviewGitBound    = 10 * time.Second
	scarReviewGhBound     = 60 * time.Second
	scarReviewFailed      = 1
)

// scarReviewVersion is a version --since takes: x.y.z, so it names a folder beside the installed one
// and never a path.
var scarReviewVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

func init() {
	register("_scar-review", entry{needsFrame: true, run: func(c *call) int {
		return scarReviewCmd(c, scarReviewDeps{host: gh.Host{}, repo: git.Repo{}, getenv: os.Getenv, now: clock.Real})
	}})
}

// scarReviewDeps is what _scar-review reaches beyond its call: gh, only after a yes, git for the main
// checkout, the environment and the time.
type scarReviewDeps struct {
	host   iface.CodeHost
	repo   iface.Repo
	getenv func(string) string
	now    func() time.Time
}

// scarReviewArgs is _scar-review's arguments.
type scarReviewArgs struct {
	memory  string // the memory folder; "" for Claude Code's folder for the project
	notes   string // the release notes file, - for stdin; "" for none
	since   string // the older version whose docs the check lines are found against; "" for the notes' from
	upgrade bool   // upgrade's form: nothing when no note or line names swarm-dev and no script is listed, and no note's text
	action  string // "", delete or issue
	id      string // the item delete or issue acts on
}

// scarReviewParse reads _scar-review's arguments.
func scarReviewParse(args []string) (scarReviewArgs, error) {
	var a scarReviewArgs
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--memory", "--notes":
			if i+1 >= len(args) || args[i+1] == "" {
				return a, errors.New(args[i] + " takes a path")
			}
			if args[i] == "--memory" {
				a.memory = args[i+1]
			} else {
				a.notes = args[i+1]
			}
			i++
		case "--since":
			if i+1 >= len(args) || !scarReviewVersion.MatchString(args[i+1]) {
				return a, errors.New("--since takes a version, x.y.z")
			}
			a.since = args[i+1]
			i++
		case "--upgrade":
			a.upgrade = true
		case "delete", "issue":
			if i+2 != len(args) {
				return a, errors.New(args[i] + " takes one id, last")
			}
			a.action, a.id = args[i], args[i+1]
			i++
		default:
			return a, errors.New("unknown argument '" + args[i] + "'")
		}
	}
	if a.action != "" && (a.notes != "" || a.since != "" || a.upgrade) {
		return a, errors.New("--notes, --since and --upgrade are for the report, not " + a.action)
	}
	return a, nil
}

// scarReviewCmd is swarm.sh _scar-review. With no action it prints the report (scarreview.Write): each
// memory note and CLAUDE.md line that names swarm-dev, with its verdict against the installed
// version's AGENTS.md and docs/ and, with --notes, the release notes whatsNewCmd wrote, and against the
// docs lines new since --since's version (the notes' from by default), read from that version's
// install beside this one in Claude Code's plugin cache, then each of the lead's scripts with the command that now does its job (scarreview.MatchJob). It writes nothing
// and runs no gh. With --upgrade, as swarm.sh upgrade runs it, it prints nothing when no note or line
// names swarm-dev and no script is listed, and shows each by its id alone: upgrade's log keeps what it
// prints, and a note's text stays out of it. delete <id> shows the note or line and deletes it only on a yes on stdin,
// keeping a copy; issue <id> shows the issue draft and files it on the plugin's repo only on a yes.
// Every read is on this machine; nothing is sent anywhere before a yes to issue.
func scarReviewCmd(c *call, d scarReviewDeps) int {
	a, err := scarReviewParse(c.args)
	if err != nil {
		return c.die(exitUsage, "_scar-review: "+err.Error()+"\n"+scarReviewUsage)
	}
	r, err := scarReviewGather(c, d, a.memory)
	if err != nil {
		return c.die(scarReviewFailed, "_scar-review: "+err.Error())
	}
	switch a.action {
	case "delete":
		return scarReviewDelete(c, d, r, a.id)
	case "issue":
		return scarReviewIssue(c, d, r, a.id)
	}
	if a.upgrade && len(r.items) == 0 && len(r.scripts) == 0 {
		return 0
	}
	from, changes, err := scarReviewChanges(c, r, a.notes)
	if err != nil {
		return c.die(scarReviewFailed, "_scar-review: "+err.Error())
	}
	since := a.since
	if since == "" && scarReviewVersion.MatchString(from) {
		since = from
	}
	newLines, oldDocs, err := scarReviewNewLines(c, since)
	if err != nil {
		return c.die(scarReviewFailed, "_scar-review: "+err.Error())
	}
	results := scarreview.Review(r.items, append(changes, newLines...), r.manifest.Repo, r.words)
	rep := scarreview.Report{Version: r.manifest.Version, From: from, Since: since, OldDocs: oldDocs, Skipped: r.skipped,
		IDsOnly: a.upgrade, Scripts: r.scripts}
	if err := scarreview.Write(c.stdout, rep, results); err != nil {
		return c.die(scarReviewFailed, "_scar-review: writing the report: "+err.Error())
	}
	return 0
}

// scarReviewRead is what _scar-review read: the items, where each source's file is, the installed
// manifest and the words that mark a swarm-dev note.
type scarReviewRead struct {
	items    []scarreview.Item
	scripts  []scarreview.Script
	skipped  int               // memory notes that name no swarm-dev word
	memory   string            // the memory folder
	files    map[string]string // a CLAUDE.md source to its path
	manifest scarreview.Manifest
	words    scarreview.Words
}

// scarReviewGather reads the installed plugin.json, then the items: each regular *.md file in the
// memory folder but MEMORY.md (a symlink is not followed, so a link to a key file is never read), and
// each line of the user's and the project's CLAUDE.md that names swarm-dev. Then it lists the scripts
// in the memory folder and the project's .swarm/ (scarReviewScripts).
func scarReviewGather(c *call, d scarReviewDeps, memory string) (scarReviewRead, error) {
	r := scarReviewRead{files: map[string]string{}}
	data, err := c.store.ReadFile(filepath.Join(c.frame.home, scarReviewManifest))
	if err != nil {
		return r, fmt.Errorf("reading the installed plugin.json: %w", err)
	}
	if r.manifest, err = scarreview.ReadManifest(data); err != nil {
		return r, err
	}
	for _, s := range c.frame.settings {
		r.words.Settings = append(r.words.Settings, s.key)
	}
	r.words.Board = scarReviewBoard(c.frame.project, c.frame.board)
	main := scarReviewMain(c, d.repo)
	config := d.getenv(envClaudeConfig)
	if config == "" && d.getenv(envUserHome) != "" {
		config = filepath.Join(d.getenv(envUserHome), scarReviewClaudeDir)
	}
	r.memory = memory
	if r.memory == "" {
		projects := d.getenv(scarReviewProjectsVar)
		if projects == "" && config != "" {
			projects = filepath.Join(config, "projects")
		}
		if projects != "" {
			r.memory = filepath.Join(projects, scarReviewFolder(main), "memory")
		}
	}
	if err := r.notes(c); err != nil {
		return r, err
	}
	if config != "" {
		r.files[scarreview.SourceUser] = filepath.Join(config, scarReviewClaudeMD)
	}
	r.files[scarreview.SourceProject] = filepath.Join(main, scarReviewClaudeMD)
	for _, src := range []string{scarreview.SourceUser, scarreview.SourceProject} {
		path, ok := r.files[src]
		if !ok || !scarReviewPlain(c, path, src == scarreview.SourceUser) {
			continue
		}
		data, err := c.store.ReadFile(path)
		if err != nil {
			return r, fmt.Errorf("reading %s: %w", path, err)
		}
		r.items = append(r.items, scarreview.LineItems(src, data, r.words)...)
	}
	for _, root := range [][2]string{{scarReviewMemoryLabel, r.memory}, {scarReviewScratch, filepath.Join(c.frame.project, scarReviewScratch)}} {
		if root[1] == "" {
			continue
		}
		if err := r.listScripts(c, root[1], root[0]); err != nil {
			return r, err
		}
	}
	return r, nil
}

// listScripts adds to r each script under dir, shown as label/<path>: a regular file with an execute
// bit, in dir or a folder below it, past dot names and without following a symlink, so a link to a key
// file is never read. A script's first comment is read only to match a job, and never shown. A
// missing dir holds none.
func (r *scarReviewRead) listScripts(c *call, dir, label string) error {
	entries, err := c.store.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("listing %s for scripts: %w", dir, err)
	}
	for _, e := range entries {
		name, path := e.Name(), filepath.Join(dir, e.Name())
		switch {
		case strings.HasPrefix(name, "."):
			continue
		case e.IsDir():
			if err := r.listScripts(c, path, label+"/"+name); err != nil {
				return err
			}
			continue
		case !e.Type().IsRegular():
			continue
		}
		info, err := e.Info()
		if err != nil {
			return fmt.Errorf("reading %s's mode: %w", path, err)
		}
		if info.Mode().Perm()&scarReviewExecBits == 0 {
			continue
		}
		comment := ""
		if info.Size() <= scarReviewScriptMax {
			data, err := c.store.ReadFile(path)
			if err != nil {
				return fmt.Errorf("reading the script %s: %w", path, err)
			}
			comment = scarreview.FirstComment(data)
		}
		r.scripts = append(r.scripts, scarreview.Script{Path: label + "/" + name, Job: scarreview.MatchJob(name, comment)})
	}
	return nil
}

// scarReviewBoard is the board's stories/ and epics/ folders as a note names them: by its absolute
// path, and by its path in the project when it is inside it (stories/ and epics/ alone for a board at
// the project's root, board_dir = .).
func scarReviewBoard(project, board string) []string {
	if board == "" {
		return nil
	}
	var out []string
	for _, sub := range []string{"stories/", "epics/"} {
		out = append(out, filepath.Join(board, sub)+"/")
		if rel, err := filepath.Rel(project, board); err == nil && rel == "." {
			out = append(out, sub)
		} else if err == nil && filepath.IsLocal(rel) {
			out = append(out, rel+"/"+sub)
		}
	}
	return out
}

// scarReviewPlain reports whether path is a regular file it may read and write. A symlink counts only
// when follow is set: the user's own CLAUDE.md, a path the user owns, is often a link into a config
// repo, while a project's CLAUDE.md or MEMORY.md that links elsewhere could name any file.
func scarReviewPlain(c *call, path string, follow bool) bool {
	if follow {
		return c.store.IsFile(path)
	}
	info, err := c.store.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

// notes reads the memory folder's notes into r. A missing folder holds none.
func (r *scarReviewRead) notes(c *call) error {
	if r.memory == "" {
		return nil
	}
	entries, err := c.store.ReadDir(r.memory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("listing the memory folder %s: %w", r.memory, err)
	}
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || name == scarReviewIndex || strings.HasPrefix(name, ".") || !strings.HasSuffix(name, scarReviewNoteSuffix) {
			continue
		}
		data, err := c.store.ReadFile(filepath.Join(r.memory, name))
		if err != nil {
			return fmt.Errorf("reading the memory note %s: %w", filepath.Join(r.memory, name), err)
		}
		if it, ok := scarreview.NoteItem(name, data, r.words); ok {
			r.items = append(r.items, it)
		} else {
			r.skipped++
		}
	}
	return nil
}

// scarReviewMain is the project's main checkout, as bin/swarm.sh's main_checkout finds it: the folder
// above git's common dir, with the project's path below its top added; the project itself when git
// cannot say.
func scarReviewMain(c *call, repo iface.Repo) string {
	res, err := repo.Run(iface.GitCall{Dir: c.frame.project, Bound: scarReviewGitBound,
		Args: []string{"rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir"}})
	lines := strings.Split(strings.TrimSpace(res.Stdout), "\n")
	if err != nil || res.Code != 0 || res.TimedOut || len(lines) != 2 {
		return c.frame.project
	}
	rel, err := filepath.Rel(lines[0], c.frame.project)
	if err != nil || !filepath.IsLocal(rel) {
		rel = "."
	}
	return filepath.Join(filepath.Dir(lines[1]), rel)
}

// scarReviewFolder is Claude Code's folder name for a project at path: each character outside
// A-Za-z0-9 turned into -, as swarm.sh retro names it.
func scarReviewFolder(path string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, path)
}

// scarReviewChanges reads the changes the items are judged against: the release notes in notes (- for
// stdin; none for ""), then the installed AGENTS.md and docs/*.md. It gives the version the notes start
// from.
func scarReviewChanges(c *call, r scarReviewRead, notes string) (string, []scarreview.Change, error) {
	var from string
	var changes []scarreview.Change
	if notes != "" {
		var data []byte
		var err error
		if notes == "-" {
			data, err = io.ReadAll(c.stdin)
		} else {
			data, err = c.store.ReadFile(notes)
		}
		if err != nil {
			return "", nil, fmt.Errorf("reading the release notes %s: %w", notes, err)
		}
		from, changes = scarreview.ParseNotes(data, r.manifest.Repo)
	}
	docs, err := scarReviewDocNames(c, c.frame.home)
	if err != nil {
		return "", nil, err
	}
	for _, name := range docs {
		data, err := c.store.ReadFile(filepath.Join(c.frame.home, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", nil, fmt.Errorf("reading the installed %s: %w", name, err)
		}
		changes = append(changes, scarreview.DocChanges(name, data, r.manifest.Repo)...)
	}
	return from, changes, nil
}

// scarReviewDocNames is the docs of the install at home that the review reads: AGENTS.md, then each
// docs/*.md, by its name in the install.
func scarReviewDocNames(c *call, home string) ([]string, error) {
	docs := []string{scarReviewAgents}
	paths, err := c.store.Glob(filepath.Join(home, scarReviewDocs), "*.md")
	if err != nil {
		return nil, err
	}
	for _, p := range paths {
		docs = append(docs, filepath.Join(scarReviewDocs, filepath.Base(p)))
	}
	return docs, nil
}

// scarReviewNewLines gives each installed docs line that the install of since does not hold
// (scarreview.NewDocLines), and true; or none and false when since is "" or this machine holds no
// install of it. That install is the folder named since beside the installed one, as Claude Code's
// plugin cache keeps each version, and it counts only when its plugin.json names that version.
func scarReviewNewLines(c *call, since string) ([]scarreview.Change, bool, error) {
	if since == "" {
		return nil, false, nil
	}
	old := filepath.Join(filepath.Dir(c.frame.home), since)
	data, err := c.store.ReadFile(filepath.Join(old, scarReviewManifest))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("reading %s's plugin.json: %w", since, err)
	}
	if m, err := scarreview.ReadManifest(data); err != nil || m.Version != since {
		return nil, false, nil
	}
	docs, err := scarReviewDocNames(c, c.frame.home)
	if err != nil {
		return nil, false, err
	}
	var out []scarreview.Change
	for _, name := range docs {
		now, err := c.store.ReadFile(filepath.Join(c.frame.home, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, false, fmt.Errorf("reading the installed %s: %w", name, err)
		}
		was, err := c.store.ReadFile(filepath.Join(old, name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, false, fmt.Errorf("reading %s's %s: %w", since, name, err)
		}
		out = append(out, scarreview.NewDocLines(name, now, was)...)
	}
	return out, true, nil
}

// scarReviewFind is the item id names, or a die naming the report that lists the ids.
func scarReviewFind(c *call, r scarReviewRead, id string) (scarreview.Item, int, bool) {
	it, ok := scarreview.Find(r.items, id)
	if !ok {
		return it, c.die(exitUsage, "_scar-review: no note or line "+id+" names swarm-dev; swarm.sh _scar-review lists the ids"), false
	}
	return it, 0, true
}

// scarReviewPath is the file an item is in.
func scarReviewPath(r scarReviewRead, it scarreview.Item) string {
	if it.Source == scarreview.SourceMemory {
		return filepath.Join(r.memory, it.File)
	}
	return r.files[it.Source]
}

// scarReviewAsk writes shown, what the answer is about, and question in one write, then reads one line
// of stdin: true only for a yes (scarreview.Yes). An empty stdin, or one that ends first, is a no. When
// the write fails it reads nothing and gives the error, so no answer is taken for something the user
// was never shown.
func scarReviewAsk(c *call, shown, question string) (bool, error) {
	if _, err := io.WriteString(c.stdout, shown+question+" [y/N] "); err != nil {
		return false, err
	}
	if c.stdin == nil {
		_, _ = fmt.Fprintln(c.stdout)
		return false, nil
	}
	answer, _ := bufio.NewReader(c.stdin).ReadString('\n')
	if !strings.HasSuffix(answer, "\n") {
		_, _ = fmt.Fprintln(c.stdout)
	}
	return scarreview.Yes(answer), nil
}

// scarReviewDelete shows the note or line id names and, on a yes, keeps a copy of its file under the
// project's .swarm/scar-review/ and deletes it: a note's file, with its line in MEMORY.md (a copy of
// that kept too), or the one line of its CLAUDE.md. A no leaves every file as it was.
func scarReviewDelete(c *call, d scarReviewDeps, r scarReviewRead, id string) int {
	it, code, ok := scarReviewFind(c, r, id)
	if !ok {
		return code
	}
	path := scarReviewPath(r, it)
	where := path
	if it.Line > 0 {
		where += " line " + strconv.Itoa(it.Line)
	}
	var shown strings.Builder
	shown.WriteString(where + ":\n")
	for _, l := range strings.Split(strings.TrimSuffix(it.Text, "\n"), "\n") {
		shown.WriteString("  | " + l + "\n")
	}
	copies := filepath.Join(c.frame.project, scarReviewCopies)
	stamp := d.now().Format(scarReviewStamp)
	yes, err := scarReviewAsk(c, shown.String(), "Delete it? A copy of "+path+" as it is now goes to "+copies+" first, readable by you alone.")
	if err != nil {
		return c.die(scarReviewFailed, "_scar-review: showing "+where+" failed, so nothing was deleted: "+err.Error())
	}
	if !yes {
		_, _ = fmt.Fprintln(c.stdout, "Left "+path+" as it was.")
		return 0
	}
	// Checked again after the answer, so a file swapped for a link while it asked is never read.
	if !scarReviewPlain(c, path, it.Source == scarreview.SourceUser) {
		return c.die(scarReviewFailed, "_scar-review: "+path+" is no longer a regular file; nothing was read or deleted")
	}
	data, err := c.store.ReadFile(path)
	if err != nil {
		return c.die(scarReviewFailed, "_scar-review: reading "+path+": "+err.Error())
	}
	// The note, or the line, must still be what it showed before any copy is made, so a file swapped
	// or retargeted while it asked is never copied.
	if it.Source == scarreview.SourceMemory && strings.ToValidUTF8(string(data), "\uFFFD") != it.Text {
		return c.die(scarReviewFailed, "_scar-review: "+path+" changed while it asked; nothing was copied or deleted")
	}
	lines := strings.Split(string(data), "\n")
	if it.Source != scarreview.SourceMemory && (it.Line > len(lines) || strings.TrimSuffix(lines[it.Line-1], "\r") != it.Text) {
		return c.die(scarReviewFailed, "_scar-review: line "+strconv.Itoa(it.Line)+" of "+path+" changed while it asked; nothing was copied or deleted")
	}
	kept, err := scarReviewKeep(c, copies, stamp+"-"+strings.ReplaceAll(id, ":", "-"), path, data)
	if err != nil {
		return c.die(scarReviewFailed, "_scar-review: keeping a copy of "+path+", so nothing was deleted: "+err.Error())
	}
	if it.Source == scarreview.SourceMemory {
		return scarReviewDropNote(c, r, it, path, kept, copies, stamp)
	}
	rest, _ := scarreview.DropLine(data, it.Line)
	if err := c.store.WriteFile(path, rest); err != nil {
		return c.die(scarReviewFailed, "_scar-review: writing "+path+": "+err.Error()+"; the copy of it as it was is "+kept)
	}
	_, _ = fmt.Fprintln(c.stdout, "Took line "+strconv.Itoa(it.Line)+" out of "+path+"; the copy of the file as it was is "+kept+".")
	return 0
}

// scarReviewDropNote deletes the memory note at path, whose copy is kept, then takes its line out of
// MEMORY.md, keeping a copy of that first.
func scarReviewDropNote(c *call, r scarReviewRead, it scarreview.Item, path, kept, copies, stamp string) int {
	if err := c.store.Remove(path); err != nil {
		return c.die(scarReviewFailed, "_scar-review: deleting "+path+": "+err.Error())
	}
	_, _ = fmt.Fprintln(c.stdout, "Deleted "+path+"; its copy is "+kept+".")
	index := filepath.Join(r.memory, scarReviewIndex)
	if !scarReviewPlain(c, index, false) {
		if _, err := c.store.Lstat(index); err == nil {
			_, _ = fmt.Fprintln(c.stdout, index+" is no regular file, so its line for "+it.File+" was left there.")
		}
		return 0
	}
	data, err := c.store.ReadFile(index)
	if err != nil {
		return c.die(scarReviewFailed, "_scar-review: reading "+index+", so its line for "+it.File+" is still there: "+err.Error())
	}
	rest, n := scarreview.DropIndex(data, it.File)
	if n == 0 {
		return 0
	}
	ikept, err := scarReviewKeep(c, copies, stamp+"-"+scarReviewIndex+"-before-"+it.File, index, data)
	if err != nil {
		return c.die(scarReviewFailed, "_scar-review: keeping a copy of "+index+", so its line for "+it.File+" is still there: "+err.Error())
	}
	if err := c.store.WriteFile(index, rest); err != nil {
		return c.die(scarReviewFailed, "_scar-review: writing "+index+": "+err.Error()+"; the copy of it as it was is "+ikept)
	}
	_, _ = fmt.Fprintln(c.stdout, "Took "+strconv.Itoa(n)+" line(s) naming "+it.File+" out of "+index+"; the copy of it as it was is "+ikept+".")
	return 0
}

// scarReviewKeep writes data, the file at src as it is, to a new file copies/<name>.<random>, mode
// 0600 whatever src's is, since the copy sits in the project and src may be private, and gives its path.
func scarReviewKeep(c *call, copies, name, src string, data []byte) (string, error) {
	stamps, ok := c.store.(iface.StampStore)
	if !ok {
		return "", errors.New("this store cannot make a private file for the copy of " + src)
	}
	if err := c.store.MkdirAll(copies); err != nil {
		return "", err
	}
	return stamps.CreateTemp(filepath.Join(copies, name), data)
}

// scarReviewIssue shows the issue draft for the note or line id names and, on a yes, files it on the
// plugin's repo with gh api, its title and body in a private temp file. A no, or no yes, sends nothing.
func scarReviewIssue(c *call, d scarReviewDeps, r scarReviewRead, id string) int {
	it, code, ok := scarReviewFind(c, r, id)
	if !ok {
		return code
	}
	if r.manifest.Repo == "" {
		return c.die(scarReviewFailed, "_scar-review: the installed plugin.json names no GitHub repository to file the issue on")
	}
	title, body := scarreview.Draft(it, r.manifest.Version)
	shown := "The issue it would file on https://github.com/" + r.manifest.Repo + ", which nothing sends until you say yes:\n" +
		"\nTitle: " + title + "\n\n" + body + "\n"
	yes, err := scarReviewAsk(c, shown, "File this issue on https://github.com/"+r.manifest.Repo+"?")
	if err != nil {
		return c.die(scarReviewFailed, "_scar-review: showing the draft failed, so nothing was filed: "+err.Error())
	}
	if !yes {
		_, _ = fmt.Fprintln(c.stdout, "Not filed: nothing left this machine.")
		return 0
	}
	stamps, ok := c.store.(iface.StampStore)
	if !ok {
		return c.die(scarReviewFailed, "_scar-review: this store cannot make the body's temp file, so nothing was filed")
	}
	if err := c.store.MkdirAll(filepath.Join(c.frame.project, ".swarm")); err != nil {
		return c.die(scarReviewFailed, "_scar-review: making .swarm/ for the body's temp file, so nothing was filed: "+err.Error())
	}
	req, err := scarreview.IssueRequest(title, body)
	if err != nil {
		return c.die(scarReviewFailed, "_scar-review: "+err.Error()+", so nothing was filed")
	}
	// Title and body go in one 0600 file, never on gh's command line, where a process listing shows them.
	tmp, err := stamps.CreateTemp(filepath.Join(c.frame.project, ".swarm", "scar-review-issue"), req)
	if err != nil {
		return c.die(scarReviewFailed, "_scar-review: writing the request's temp file, so nothing was filed: "+err.Error())
	}
	defer func() { _ = c.store.Remove(tmp) }()
	ctx, cancel := context.WithTimeout(context.Background(), scarReviewGhBound)
	defer cancel()
	res := d.host.Run(ctx, "api", "--method", "POST", "--hostname", "github.com", "repos/"+r.manifest.Repo+"/issues", "--input", tmp)
	if res.NoStart != nil || res.CutShort || res.Exit != 0 {
		why := "exit " + strconv.Itoa(res.Exit)
		switch {
		case res.NoStart != nil:
			why = "gh could not start: " + res.NoStart.Error()
		case res.CutShort:
			why = "it ran past " + scarReviewGhBound.String()
		}
		return c.die(scarReviewFailed, "_scar-review: gh api's issue create failed ("+why+"); whether the issue was filed is unknown, so check https://github.com/"+r.manifest.Repo+"/issues before you run it again")
	}
	_, _ = fmt.Fprintln(c.stdout, "Filed: "+scarreview.IssueURL(res.Stdout, r.manifest.Repo))
	return 0
}

// scarReviewOptimise counts the review's verdicts for optimise, against the installed docs alone: it
// reads as _scar-review does and prints nothing. A read that fails is noted in skipped.
func scarReviewOptimise(c *call, skipped []string) (optimise.Notes, []string) {
	d := scarReviewDeps{repo: git.Repo{}, getenv: os.Getenv}
	r, err := scarReviewGather(c, d, "")
	if err == nil && len(r.items) == 0 {
		return optimise.Notes{}, skipped
	}
	var changes []scarreview.Change
	if err == nil {
		_, changes, err = scarReviewChanges(c, r, "")
	}
	if err != nil {
		return optimise.Notes{}, append(skipped, "lead notes: "+err.Error())
	}
	t := scarreview.Counts(scarreview.Review(r.items, changes, r.manifest.Repo, r.words))
	return optimise.Notes{Unclear: t.Unclear, StillNeeded: t.StillNeeded}, skipped
}
