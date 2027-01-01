package main

import (
	"errors"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/plugin"
	"github.com/redscaresu/swarm-dev/internal/release"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// releaseReadsHead is how many arguments every release form takes before its own: the patch gate's
// wait setting (empty when unset), the report's deadline and the report's seconds, as
// bash's release_reader (bin/lib/board.sh) passes them.
const releaseReadsHead = 3

// releaseReadsSeparator ends a release form's own arguments; board_excludes' lines follow it.
const releaseReadsSeparator = "--"

// releaseReadsNoDeadline is the report's deadline outside a report, as release_reader passes it.
const releaseReadsNoDeadline = "-"

// releaseReadsNoSlug is FirstSlug's answer for a value that names no slug.
const releaseReadsNoSlug = "-"

// releaseReadsNanoDigits is how many digits a second's fraction has to the nanosecond.
const releaseReadsNanoDigits = 9

// The board folders whose files board_snap_records writes lines for, and the kind letter each line
// starts with (board_snap_var's).
const (
	releaseReadsEpics   = "epics"
	releaseReadsStories = "stories"
	releaseReadsEpicT   = "e"
	releaseReadsStoryT  = "s"
)

// releaseReadsSnapFields is how many words a snapshot line has before its tab: <e|s> <file name> <key>.
const releaseReadsSnapFields = 3

// releaseReadsUsage starts the error a form's head arguments give when they are wrong.
const releaseReadsUsage = "a release form takes <non-fix wait> <report deadline> <report seconds> [args...] -- [excludes...]"

// releaseReadsSnapKey names one snapshot line: the kind letter, the file's name and the key.
type releaseReadsSnapKey struct {
	kind, name, key string
}

// releaseReads is release.Reads over the frame's board and project: each read answers as the bash
// it stands for, with no gate rule behind it. snap holds the report's snapshot lines
// (board_snap_records) the form was handed on stdin; it is empty outside a report.
type releaseReads struct {
	store                   iface.Store
	fm                      frontmatter.Reader
	home, project, reposDir string
	snap                    map[releaseReadsSnapKey]string
	// ghDir, when not nil, is the patch gate's cache folder in place of SWARM_GH_CACHE: bash's
	// GH_CACHE, as next reads the gates in-process with no release_reader to export it.
	ghDir *string
}

var _ release.Reads = releaseReads{}

// releaseDeps builds release.Deps for a release form from c: the frame, the adapters and the real
// clock (the gates' clock bounds waits, which must run on real time). c.args are the form's
// arguments as release_reader passes them: <non-fix wait> <report deadline> <report seconds>, the
// form's own arguments, then -- and board_excludes' lines. The last -- is the separator, as no
// exclude line is --. The report's deadline is epoch seconds with a fraction (REPORT_END, such as
// 1765000000.250), or - outside a report. stdin holds board_snap_records' lines, or nothing. It
// gives the form's own arguments, and an error for a head that is short or has no --, a deadline
// that does not read, or a snapshot line that does not.
func releaseDeps(c *call) (release.Deps, []string, error) {
	sep := -1
	for i := len(c.args) - 1; i >= releaseReadsHead; i-- {
		if c.args[i] == releaseReadsSeparator {
			sep = i
			break
		}
	}
	if sep < 0 {
		return release.Deps{}, nil, errors.New(releaseReadsUsage + ", and was given " + strconv.Itoa(len(c.args)) + " argument(s) with no -- after the first three")
	}
	end, err := releaseReadsDeadline(c.args[1])
	if err != nil {
		return release.Deps{}, nil, err
	}
	in, err := io.ReadAll(c.stdin)
	if err != nil {
		return release.Deps{}, nil, errors.New("reading the snapshot lines on stdin: " + err.Error())
	}
	snap, err := releaseReadsSnap(string(in))
	if err != nil {
		return release.Deps{}, nil, err
	}
	reads := releaseReads{
		store: c.store,
		fm:    frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		home:  c.frame.home, project: c.frame.project, reposDir: c.frame.setting(reposDirKey),
		snap: snap,
	}
	d := release.Deps{
		Repo: git.Repo{}, Host: waitGithubHost(c, gh.Host{}), Store: c.store, Clock: clock.Real, Reads: reads,
		ProjectDir: c.frame.project, Board: c.frame.board, BoardRel: c.frame.boardRel,
		BoardInRepo: c.frame.boardInRepo,
		Excludes:    append([]string{}, c.args[sep+1:]...),
		NonFixWait:  c.args[0], ReportEnd: end, ReportSeconds: c.args[2],
	}
	return d, append([]string{}, c.args[releaseReadsHead:sep]...), nil
}

// releaseReadsDeadline reads the report's deadline: the zero time for -, else whole epoch seconds
// with an optional fraction of up to nine digits, kept to the nanosecond.
func releaseReadsDeadline(v string) (time.Time, error) {
	if v == releaseReadsNoDeadline {
		return time.Time{}, nil
	}
	whole, frac, _ := strings.Cut(v, ".")
	sec, err := strconv.ParseInt(whole, 10, 64)
	ok := err == nil && whole != "" && releaseReadsDigits(whole) && releaseReadsDigits(frac) &&
		len(frac) <= releaseReadsNanoDigits && (frac != "" || !strings.Contains(v, "."))
	if !ok {
		return time.Time{}, errors.New("the report's deadline is " + strconv.Quote(v) + ", not epoch seconds such as 1765000000.250 or " + releaseReadsNoDeadline)
	}
	nanos := int64(0)
	if frac != "" {
		nanos, _ = strconv.ParseInt(frac+strings.Repeat("0", releaseReadsNanoDigits-len(frac)), 10, 64)
	}
	return time.Unix(sec, nanos), nil
}

// releaseReadsDigits reports whether s is ASCII digits alone; "" is.
func releaseReadsDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// releaseReadsSnap reads board_snap_records' lines, `<e|s> <file name> <key>`, a tab, then the value,
// each ending in a newline. The first line for a file and key wins. A line of any other form is an
// error: the lines come from bash, so one that does not read is a broken pipe, not a value.
func releaseReadsSnap(in string) (map[releaseReadsSnapKey]string, error) {
	snap := map[releaseReadsSnapKey]string{}
	if in == "" {
		return snap, nil
	}
	if !strings.HasSuffix(in, "\n") {
		return nil, errors.New("the snapshot lines on stdin do not end in a newline")
	}
	for _, line := range strings.Split(strings.TrimSuffix(in, "\n"), "\n") {
		head, value, ok := strings.Cut(line, "\t")
		f := strings.Split(head, " ")
		if !ok || len(f) != releaseReadsSnapFields || (f[0] != releaseReadsEpicT && f[0] != releaseReadsStoryT) || f[1] == "" || f[2] == "" {
			return nil, errors.New("a snapshot line on stdin is not <e|s> <file name> <key>, a tab and the value: " + strconv.Quote(line))
		}
		k := releaseReadsSnapKey{kind: f[0], name: f[1], key: f[2]}
		if _, held := snap[k]; !held {
			snap[k] = value
		}
	}
	return snap, nil
}

// FMText is fm_text: GetFMText's value, its trailing newlines off.
func (r releaseReads) FMText(text, key string) string {
	out, _, _ := r.fm.GetFMText([]byte(text), key)
	return strings.TrimRight(string(out), "\n")
}

// FM is get_fm: the snapshot line for file and key when the file is a story or epic on the board, is
// there, and has one (board_snap_read G), else GetFMOrGone over the file and the board state, a file
// that is gone giving no value.
func (r releaseReads) FM(file, key string) (string, error) {
	if v, ok := r.snapValue(file, key); ok {
		return v, nil
	}
	out, _, err := r.fm.GetFMOrGone(file, key)
	if errors.Is(err, frontmatter.ErrGone) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(out), "\n"), nil
}

// snapValue is board_snap_read G's answer from the snapshot lines: found for a file in the board's
// stories or epics folder that is there ([[ -e ]], so a gone file reads as gone) and has a line for
// key.
func (r releaseReads) snapValue(file, key string) (string, bool) {
	if len(r.snap) == 0 {
		return "", false
	}
	i := strings.LastIndexByte(file, '/')
	if i < 0 {
		return "", false
	}
	var kind string
	switch file[:i] {
	case r.fm.Board + "/" + releaseReadsStories:
		kind = releaseReadsStoryT
	case r.fm.Board + "/" + releaseReadsEpics:
		kind = releaseReadsEpicT
	default:
		return "", false
	}
	v, ok := r.snap[releaseReadsSnapKey{kind: kind, name: file[i+1:], key: key}]
	if !ok {
		return "", false
	}
	if _, err := r.store.Stat(file); err != nil {
		return "", false
	}
	return v, true
}

// Files is `board epics` or `board stories` (graph.BoardFiles); any other kind is an error.
func (r releaseReads) Files(kind string) ([]string, error) {
	if kind != releaseReadsEpics && kind != releaseReadsStories {
		return nil, errors.New("the board lists " + releaseReadsEpics + " or " + releaseReadsStories + ", not " + strconv.Quote(kind))
	}
	return graph.BoardFiles(r.store, r.fm.Board, kind)
}

// FirstSlug is what the bash first_slug gave: the first word of slug_list's first line, as
// `read -r v _` splits it, or - for none. graph.SlugList cannot fail, so neither can it: bash's could
// only when the binary did not start.
func (r releaseReads) FirstSlug(value string) (string, error) {
	line, _, _ := strings.Cut(graph.SlugList(value), "\n")
	if w := strings.FieldsFunc(line, func(c rune) bool { return c == ' ' || c == '\t' }); len(w) > 0 {
		return w[0], nil
	}
	return releaseReadsNoSlug, nil
}

// PluginVersion is plugin_version: plugin.Version over b.
func (r releaseReads) PluginVersion(b []byte) (string, bool) {
	return plugin.Version(b)
}

// PluginRepo is plugin_repo: plugin.Repo over plugin.json under the frame's home, read through the
// store. A file that cannot be read, or a frame with no home, is false, as `_reader plugin-repo`
// exits 1 then.
func (r releaseReads) PluginRepo() (string, bool) {
	if r.home == "" {
		return "", false
	}
	b, err := r.store.ReadFile(filepath.Join(r.home, readerPluginJSON))
	if err != nil {
		return "", false
	}
	return plugin.Repo(b)
}

// Touches is the read of a story's touches that bash's port_touches.py made: FrontText's values, each
// trimmed as Python's str.strip() trims, then every entry Entries gives, its repo and file, from the
// project and the repos_dir setting. Entries cannot fail, so neither can it.
func (r releaseReads) Touches(text string) ([]release.TouchesFile, error) {
	fm := touchesrows.FrontText(text)
	for k, v := range fm {
		fm[k] = strings.TrimFunc(v, releaseReadsPySpace)
	}
	var out []release.TouchesFile
	for _, e := range touchesrows.Entries(r.store, fm, r.project, r.reposDir) {
		out = append(out, release.TouchesFile{Repo: e.Repo, File: e.File})
	}
	return out, nil
}

// releaseReadsPySpace is what Python's str.strip() strips: Go's unicode.IsSpace, and also U+001C to
// U+001F, which Python counts as space and Go does not.
func releaseReadsPySpace(c rune) bool {
	return unicode.IsSpace(c) || c >= '\x1c' && c <= '\x1f'
}

// NonFixGet is what `$(non_fix_cache get ...)` gave in bash: GetNonFix's answer, its trailing newlines
// off. ghcache reads the folder and the fresh run itself (ghcache.Root and ghcache.Fresh), from the
// variables release_reader exports.
func (r releaseReads) NonFixGet(key release.NonFixKey) (string, bool) {
	got, ok := ghcache.Cache{Store: r.store, Dir: r.ghDir}.GetNonFix(releaseReadsNonFix(key))
	if !ok {
		return "", false
	}
	return strings.TrimRight(got, "\n"), true
}

// NonFixPut is what bash's `non_fix_cache put ... <<< "<answer>"` did: PutNonFix with the newline <<<
// adds, which it takes off again. It is best effort, as bash's `|| true` made the put.
func (r releaseReads) NonFixPut(key release.NonFixKey, answer string) {
	ghcache.Cache{Store: r.store, Dir: r.ghDir}.PutNonFix(releaseReadsNonFix(key), []byte(answer+"\n"))
}

// releaseReadsNonFix is key as ghcache names the same answer.
func releaseReadsNonFix(key release.NonFixKey) ghcache.NonFix {
	return ghcache.NonFix{Rule: key.Rule, Repo: key.Repo, Board: key.Board, From: key.From, To: key.To}
}
