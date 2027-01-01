// Package outsidejob holds the job that the system's scheduler runs every 5 minutes to check the
// projects from outside any Claude session: its files' text and paths, the environment it gets, the
// folder it lives in and the record of its last run. iface.Desktop loads and unloads it.
package outsidejob

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Label is the job's name in the scheduler, and its files' names less their suffix.
const Label = "swarm-dev.outside-check"

// RunCommand is the binary's entry the job runs.
const RunCommand = "_outside-run"

// The modes of what the job's folder holds: the program's, and every other file's.
const (
	programMode = 0o700
	fileMode    = 0o600
)

// othersWrite is the mode bits that let another user write.
const othersWrite = 0o022

// homeVar and pathVar are the two variables the job always gets.
const (
	homeVar = "HOME"
	pathVar = "PATH"
)

// passed are the other variables the job gets, each when it is set, an empty value too: SWARM_PROJECTS
// set empty is off. notify-send finds the desktop through the last two.
var passed = []string{
	"HERDR_SOCKET_PATH", "GH_CONFIG_DIR", "XDG_CONFIG_HOME", "SWARM_PROJECTS", "DISPLAY", "WAYLAND_DISPLAY",
	"XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS",
}

// Lookup reads one variable, as os.LookupEnv does.
type Lookup func(name string) (value string, set bool)

// Store is the Store's methods this package needs: whose a folder is, a folder made only where nothing
// is, and a temp file.
type Store interface {
	iface.OwnerStore
	iface.StableStore
	iface.StampStore
}

// Env is the job's whole environment as NAME=value, in a fixed order. The scheduler adds its own
// manager's environment to the job's, so the job gives its children this list again. PATH is in it even
// when no part of it is left, as the manager's own PATH would reach the job in its place.
func Env(lookup Lookup) []string {
	home, _ := lookup(homeVar)
	path, _ := lookup(pathVar)
	env := []string{homeVar + "=" + home, pathVar + "=" + cleanPath(path)}
	for _, name := range passed {
		if value, set := lookup(name); set {
			env = append(env, name+"="+value)
		}
	}
	return env
}

// cleanPath is a PATH less each part that is empty or not absolute, a gh shim's folder, and a folder in
// Claude Code's plugin cache, which the plugin's next update removes.
func cleanPath(path string) string {
	var kept []string
	for _, dir := range strings.Split(path, ":") {
		clean := filepath.Clean(dir) + "/"
		if !filepath.IsAbs(dir) || strings.HasSuffix(clean, "/gh-shim/") || strings.Contains(clean, "/plugins/cache/") {
			continue
		}
		kept = append(kept, dir)
	}
	return strings.Join(kept, ":")
}

// Folder is the folder of the job's program and its last-run file.
func Folder(home string) string { return filepath.Join(home, ".swarm", "outside-check") }

// Program is the file the job runs, a copy of the swarm binary that no plugin update removes.
func Program(home string) string { return filepath.Join(Folder(home), "swarm") }

// RunFile is the record of the last run.
func RunFile(home string) string { return filepath.Join(Folder(home), "ran") }

// JobFiles are the scheduler's files for the job: a plist for launchd with mac set, otherwise systemd's
// service and then its timer. The last one is what iface.Desktop's LoadJob takes.
func JobFiles(mac bool, home string) []string {
	if mac {
		return []string{filepath.Join(home, "Library", "LaunchAgents", Label+".plist")}
	}
	units := filepath.Join(home, ".config", "systemd", "user", Label)
	return []string{units + ".service", units + ".timer"}
}

// JobLinks are the links the scheduler itself makes beside JobFiles as it loads the job: systemd's for a
// timer that a login starts, and none for launchd.
func JobLinks(mac bool, home string) []string {
	if mac {
		return nil
	}
	dir, unit := filepath.Split(JobFiles(mac, home)[1])
	return []string{filepath.Join(dir, "timers.target.wants", unit)}
}

// File is one file's path and text.
type File struct{ Path, Text string }

// Files are JobFiles with their text, for a job that runs Program with RunCommand, the plugin's id and
// record, the path of Claude Code's installed_plugins.json. Its environment is Env's, and its working
// directory is HOME. It refuses a HOME that is not absolute, a PATH with no folder the job
// can use, and a value that is not UTF-8 or holds a control character, naming where it is and never the
// value.
func Files(mac bool, lookup Lookup, id, record string) ([]File, error) {
	home, _ := lookup(homeVar)
	if !filepath.IsAbs(home) {
		return nil, errors.New("HOME is not an absolute path")
	}
	argv, env := []string{Program(home), RunCommand, id, record}, Env(lookup)
	for i, name := range []string{"the program's path", "the command", "the plugin's id", "the path of the plugin record"} {
		if err := plain(name, argv[i]); err != nil {
			return nil, err
		}
	}
	for _, v := range env {
		name, value, _ := strings.Cut(v, "=")
		if err := plain(name, value); err != nil {
			return nil, err
		}
	}
	if slices.Contains(env, pathVar+"=") {
		return nil, errors.New("PATH names no folder that the job can use")
	}
	paths := JobFiles(mac, home)
	if mac {
		return []File{{paths[0], plist(home, argv, env)}}, nil
	}
	return []File{{paths[0], service(home, argv, env)}, {paths[1], timer}}, nil
}

// plain refuses a value that a job file cannot hold as it is.
func plain(name, value string) error {
	if !utf8.ValidString(value) || strings.ContainsFunc(value, unicode.IsControl) {
		return fmt.Errorf("%s holds a control character or is not UTF-8, so no job file can name it", name)
	}
	return nil
}

// xmlText escapes a value for an XML element's text.
var xmlText = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// plist is launchd's file: a run as it is loaded, and one each 300 seconds.
func plist(home string, argv, env []string) string {
	str := func(s string) string { return "<string>" + xmlText.Replace(s) + "</string>\n" }
	var args, vars strings.Builder
	for _, arg := range argv {
		args.WriteString("\t\t" + str(arg))
	}
	for _, v := range env {
		name, value, _ := strings.Cut(v, "=")
		vars.WriteString("\t\t<key>" + name + "</key>\n\t\t" + str(value))
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	` + str(Label) + `	<key>ProgramArguments</key>
	<array>
` + args.String() + `	</array>
	<key>EnvironmentVariables</key>
	<dict>
` + vars.String() + `	</dict>
	<key>WorkingDirectory</key>
	` + str(home) + `	<key>StartInterval</key>
	<integer>300</integer>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>
`
}

// unitPercent escapes the one character systemd expands in every value. unitWord also escapes a value
// for the double quotes of a word, and unitArg an argument of ExecStart, where a $ starts a variable.
// systemd expands no variable in ExecStart's first word, the program, so a $$ there would stay two.
var (
	unitPercent = strings.NewReplacer("%", "%%")
	unitWord    = strings.NewReplacer("%", "%%", `\`, `\\`, `"`, `\"`)
	unitArg     = strings.NewReplacer("%", "%%", `\`, `\\`, `"`, `\"`, "$", "$$")
)

// service is systemd's file for one run. WorkingDirectory takes its value as it is, quotes and all, so
// it is not quoted; the / at its end keeps a last space or backslash from being read as the line's own.
func service(home string, argv, env []string) string {
	var b strings.Builder
	b.WriteString("[Unit]\nDescription=swarm-dev's check outside any session\n\n[Service]\nType=oneshot\n")
	b.WriteString("WorkingDirectory=" + unitPercent.Replace(home) + "/\n")
	for _, v := range env {
		b.WriteString(`Environment="` + unitWord.Replace(v) + "\"\n")
	}
	b.WriteString(`ExecStart="` + unitWord.Replace(argv[0]) + `"`)
	for _, arg := range argv[1:] {
		b.WriteString(` "` + unitArg.Replace(arg) + `"`)
	}
	b.WriteString("\n")
	return b.String()
}

// timer is systemd's file that starts the service of the same name every 5 minutes.
const timer = `[Unit]
Description=swarm-dev's check outside any session, every 5 minutes

[Timer]
OnCalendar=*:0/5
AccuracySec=10s

[Install]
WantedBy=timers.target
`

// folders are the folders that CheckFolder judges, from the top: ~/.swarm and Folder.
func folders(home string) []string { return []string{filepath.Dir(Folder(home)), Folder(home)} }

// CheckFolder fails, naming the folder, unless ~/.swarm and Folder are each a folder of this user's, no
// symlink, that nobody else can write. It changes nothing. Its error wraps fs.ErrNotExist for one that
// is missing.
func CheckFolder(st iface.OwnerStore, home string) error {
	for _, dir := range folders(home) {
		if err := checkOne(st, dir); err != nil {
			return err
		}
	}
	return nil
}

func checkOne(st iface.OwnerStore, dir string) error {
	info, err := st.Lstat(dir)
	if err != nil {
		return err
	}
	own, err := st.Owned(dir)
	switch {
	case err != nil:
		return err
	case !info.IsDir():
		return fmt.Errorf("%s is not safe to use: it is a symlink or no folder", dir)
	case !own:
		return fmt.Errorf("%s is not safe to use: another user owns it", dir)
	case info.Mode().Perm()&othersWrite != 0:
		return fmt.Errorf("%s is not safe to use: other users can write to it (mode %#o)", dir, info.Mode().Perm())
	}
	return nil
}

// makeFolder makes ~/.swarm and Folder at 0700, each where nothing is, and fails as CheckFolder does for
// one already there, whose mode it never changes.
func makeFolder(st Store, home string) error {
	for _, dir := range folders(home) {
		if err := errors.Join(makeOne(st, dir), checkOne(st, dir)); err != nil {
			return err
		}
	}
	return nil
}

// makeOne makes dir at 0700 where nothing is, and leaves what is there as it is.
func makeOne(st Store, dir string) error {
	if err := st.CreatePrivateDir(dir); !errors.Is(err, fs.ErrExist) {
		return err
	}
	return nil
}

// makeScheduler makes each folder from home down to file's own, at 0700 where nothing is, and fails on
// one that others could change, as they could then put their own job there. Unlike the job's folder one
// may be a symlink, as a dotfiles manager leaves ~/.config, and the folder it leads to is then checked.
func makeScheduler(st Store, home, file string) error {
	return eachScheduler(st, home, file, func(dir string) error { return makeOne(st, dir) })
}

// CheckScheduler fails, naming the folder, unless WriteFiles would take each folder from home down to
// file's own. It changes nothing. Its error wraps fs.ErrNotExist for one that is missing, and not for a
// symlink that leads nowhere, which WriteFiles refuses.
func CheckScheduler(st iface.OwnerStore, home, file string) error {
	return eachScheduler(st, home, file, func(dir string) error { _, err := st.Lstat(dir); return err })
}

// eachScheduler runs first on each folder from home down to file's own, then checks that folder, or the one
// a symlink there leads to. It stops at the first error.
func eachScheduler(st iface.OwnerStore, home, file string, first func(dir string) error) error {
	below, err := filepath.Rel(home, filepath.Dir(file))
	if err != nil {
		return err
	}
	dir := home
	for _, name := range strings.Split(below, "/") {
		dir = filepath.Join(dir, name)
		if err := first(dir); err != nil {
			return err
		}
		real, err := st.RealPath(dir)
		if err != nil {
			return fmt.Errorf("%s is not safe to use: %v", dir, err)
		}
		if err := checkOne(st, real); err != nil {
			return err
		}
	}
	return nil
}

// WriteProgram makes Program hold data, a swarm binary.
func WriteProgram(st Store, home string, data []byte) error {
	return write(st, home, Program(home), data, programMode)
}

// WriteFiles writes the scheduler's files, making or checking their folder (makeScheduler). It makes or
// checks the job's own folder first, so a refusal of that leaves the scheduler's as it was.
func WriteFiles(st Store, home string, files []File) error {
	if err := makeFolder(st, home); err != nil {
		return err
	}
	for _, f := range files {
		if err := makeScheduler(st, home, f.Path); err != nil {
			return err
		}
		if err := write(st, home, f.Path, []byte(f.Text), fileMode); err != nil {
			return err
		}
	}
	return nil
}

// write is every write of this package. It makes or checks the job's folder first, then writes a temp
// file beside path and renames it over path, so a symlink at path is replaced and never followed.
func write(st Store, home, path string, data []byte, mode fs.FileMode) error {
	if err := makeFolder(st, home); err != nil {
		return err
	}
	temp, err := st.CreateTemp(path, data)
	if err != nil {
		return err
	}
	if err = st.Chmod(temp, mode); err == nil {
		err = st.Rename(temp, path)
	}
	if err != nil {
		return errors.Join(err, st.Remove(temp))
	}
	return nil
}

// Run is the record of the last run. Whole is when the last run that was not cut short ended, which can
// be an earlier one, and is zero when none has. Missed has a line for each thing this run could not check.
type Run struct {
	Began, Whole time.Time
	Missed       []string
}

// noWhole stands in the last-run file for a Whole that is zero.
const noWhole = "none"

// WriteRun makes RunFile hold run: when it began and the last whole one's end, parted by a tab, then
// Missed, a line each. A control character in one is written as a space, so each stays one line.
func WriteRun(st Store, home string, run Run) error {
	whole := noWhole
	if !run.Whole.IsZero() {
		whole = run.Whole.UTC().Format(time.RFC3339)
	}
	text := run.Began.UTC().Format(time.RFC3339) + "\t" + whole + "\n"
	for _, missed := range run.Missed {
		text += strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, missed) + "\n"
	}
	return write(st, home, RunFile(home), []byte(text), fileMode)
}

// ReadRun reads RunFile, from a folder that passes CheckFolder alone. Its error wraps fs.ErrNotExist when
// no run has written one.
func ReadRun(st iface.OwnerStore, home string) (Run, error) {
	if err := CheckFolder(st, home); err != nil {
		return Run{}, err
	}
	text, err := st.ReadFile(RunFile(home))
	if err != nil {
		return Run{}, err
	}
	lines := strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
	began, whole, _ := strings.Cut(lines[0], "\t")
	run := Run{Missed: lines[1:]}
	run.Began, err = time.Parse(time.RFC3339, began)
	if err == nil && whole != noWhole {
		run.Whole, err = time.Parse(time.RFC3339, whole)
	}
	if err != nil {
		return Run{}, fmt.Errorf("the first line of %s does not hold its two times: %w", RunFile(home), err)
	}
	return run, nil
}
