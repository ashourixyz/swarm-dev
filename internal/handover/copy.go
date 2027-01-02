package handover

// This file holds copy_tree, handover.py's copy of .swarm/ and the memory folder, and KEEP and
// KEEP_MEMORY, the allowlist it copies by. Each pattern is anchored at both ends, as re.fullmatch
// matches, and spells Python's \d on a str as \p{Nd}: any Unicode decimal digit, where Go's \d is
// ASCII alone.

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// SLUG and GH_REPO: the two KEEP folder parts that are not names. Slug takes a slug in the
// Allowlist's Slugs in its place (hld-<slug> is "hld-" and a slug), and GHRepo a gh-cache repo folder.
const (
	Slug   = "<slug>"
	GHRepo = "<owner>--<repo>"
)

// SwarmLabel is the label main gives the copy of .swarm/, the one copy whose agents.tsv is scrubbed
// as the agents log.
const SwarmLabel = "swarm"

// StoreDB is the project's store, at the top of .swarm/ and of its copy.
const StoreDB = "store.db"

// storeFiles are the files CopyTree leaves out at the top of .swarm/ and does not list as skipped, since a
// copy of one by hand would be torn: the store, the journal SQLite keeps beside it, and its lock.
// ReportDeps' CopyStore copies the store. A store moved aside as damaged is none of them.
var storeFiles = []string{StoreDB, StoreDB + "-journal", "store.lock"}

// NotKept is NOT_KEPT: why a file no KEEP entry names was skipped.
const NotKept = "not a record handover copies, so it was not read; copy it by hand if the new machine needs it"

// The reasons the copy gives for a folder it skips. couldNotRead's %s is Python's strerror text.
const (
	whyCredentialDir = "its name looks like a credential, so nothing in it was read"
	whySymlinkDir    = "a symlink, not a folder of its own"
	couldNotRead     = "could not be read (%s), so nothing in it was copied"
)

// ghRepoName is GH_REPO_NAME: gh_cache.path's folder for owner/repo, in lower case.
var ghRepoName = regexp.MustCompile(`\A(?:[a-z0-9._-]+--[a-z0-9._-]+)\z`)

// slugName is NAME: a story, epic or agent slug. Board slugs are a-z, 0-9 and -; agent_name
// (swarm.sh) adds _.
const slugName = `[a-z0-9][a-z0-9_-]*`

// planners is PLANNERS: the planners' agents (commands/plan-epic.md, plan-hld.md), each with its brief,
// briefs/<plan>/<name>.md, and its answer, <plan>/<name>.json.
const planners = `survey(-(lands|constraints|overlaps|code))?|lead|hld-lead|skeptic-` + slugName + `|codex|critic|split-critic`

// ghAsOf is GH_AS_OF: as_of's <n>-<updated_at>, or <n>, as gh-cache names a record.
const ghAsOf = `\p{Nd}+(-(\p{Nd}{4}-\p{Nd}{2}-\p{Nd}{2}T\p{Nd}{2}:\p{Nd}{2}:\p{Nd}{2}Z)?)?\.json`

// KeepEntry is one entry of KEEP or KEEP_MEMORY: a file is kept when its folder is Folder, part by
// part, or AnyDepth is set, and its name matches Name.
type KeepEntry struct {
	Folder   []string       // the folder's parts under the copied root, none at the root
	AnyDepth bool           // ANY_DEPTH: a file in any folder; Folder is then unused
	Name     *regexp.Regexp // the file name's pattern, matched as re.fullmatch matches
}

// at is the KeepEntry for a file in folder whose name matches name.
func at(name *regexp.Regexp, folder ...string) KeepEntry {
	return KeepEntry{Folder: folder, Name: name}
}

// Keep is KEEP: each record swarm.sh writes under .swarm/, the files copy_tree copies from it. The
// comment on each entry names what writes it. Left out, with no entry: what a write leaves for a
// moment (*.tmp, *.new, *.drop, mktemp's .XXXXXX, a .$$ suffix); the work of a process on this machine
// (tells/<agent>.<kind>.{sending,claimed,direct}.*, .tries, .listfail, .stuck and <agent>.later;
// inbox/<conductor>.later; main-waits/, whose records name a merge wait's pid; lead/reads/,
// this poll's reads of this machine's panes); gh-graphql-spent, a wait of an hour at most; zdotdir/, each agent's shell files, made again at its start; first-green/, whose markers are empty folders.
// gh-switched, the resets this machine's commands last named for a spent GitHub budget, is left out too.
// So is notified.tsv, what this machine's desktop showed the user (internal/notify): on a new machine what still waits notifies again.
// So are logins, the logins of this machine that stopped a build (internal/logins), and logins.checked, when a poll last checked them.
var Keep = keep()

func keep() []KeepEntry {
	entries := []KeepEntry{
		// The logs and records at the top: agent_log (agents.sh), append_event (agents.sh, hooks/),
		// log-finding, bin/gh-shim/gh, run-times.tsv (internal/runtimes), OUTCOMES_PRS_CACHE
		// (reports.sh), red-heads.tsv (cmd/swarm/red_scan.go), RETIRED_LOG (agents.sh), GH_RATE (merge.sh, gh-shim),
		// USAGE_READING (lifecycle.sh), pull-failed (internal/boardpull), release_memo and origin_repo (board.sh).
		at(regexp.MustCompile(`\A(?:(agents|events|findings|gh-calls|run-times|outcomes-prs|red-heads|retired)\.tsv)\z`)),
		at(regexp.MustCompile(`\A(?:gh-rate|usage-reading|release-memo|origin-repo|pull-failed)\z`)),
		// conduct (build.sh).
		at(regexp.MustCompile(`\A(?:conduct-` + slugName + `\.report\.md)\z`)),
		// A conductor's handover for upgrade (lifecycle.sh).
		at(regexp.MustCompile(`\A(?:handover-` + slugName + `-\p{Nd}{4}-\p{Nd}{2}-\p{Nd}{2}(-\p{Nd}+)?\.md)\z`)),
		// upgrade's detached run (lifecycle.sh).
		at(regexp.MustCompile(`\A(?:upgrade-\p{Nd}[0-9A-Za-z.+-]*\.log)\z`)),
		// set_state (board.sh).
		at(regexp.MustCompile(`\A(?:`+slugName+`)\z`), "board-state", "stories"),
		at(regexp.MustCompile(`\A(?:`+slugName+`)\z`), "board-state", "epics"),
		// build.sh, lifecycle.sh.
		at(regexp.MustCompile(`\A(?:`+slugName+`(\.md|\.goal\.md|\.findings\.md|\.held-findings\.md|\.step-up|\.unsent))\z`),
			"briefs"),
		// codex_fallback (swarm.sh).
		at(regexp.MustCompile(`\A(?:`+slugName+`\.md)\z`), "briefs", "fallback"),
		// The planners' briefs (commands/plan-epic.md, plan-hld.md).
		at(regexp.MustCompile(`\A(?:(`+planners+`)\.md)\z`), "briefs", Slug),
		// build.sh, agents.sh.
		at(regexp.MustCompile(`\A(?:`+slugName+
			`(\.md|\.md\.prev|\.head|\.round\.md|\.stop\.md|\.stop\.md\.prev|\.stop\.told|\.nudge\.md))\z`), "reviews"),
		// codex_fallback (swarm.sh).
		at(regexp.MustCompile(`\A(?:`+slugName+`\.md)\z`), "reviews", "fallback"),
		// lifecycle.sh, hooks/lead-stop.sh.
		at(regexp.MustCompile(`\A(?:seen|next-seen|green|heads|events-at|merges|held|prs|bases|fixes|pr-heads|stuck|resend|`+
			`usage-pending|usage-warned|stop-step|fix-main-[0-9a-f]+\.log|review-`+slugName+`\.restart)\z`), "lead"),
		// LEAD_MANUAL (lifecycle.sh).
		at(regexp.MustCompile(`\A(?:`+slugName+`)\z`), "lead", "manual"),
		// wait --lead's resumes (internal/leadstart's resume.go).
		at(regexp.MustCompile(`\A(?:`+slugName+`\.(md|out))\z`), "lead", "resume"),
		// PANE_DIR (agents.sh).
		at(regexp.MustCompile(`\A(?:`+slugName+`)\z`), "panes"),
		// TELL_QUEUE (agents.sh, build.sh).
		at(regexp.MustCompile(`\A(?:`+slugName+`\.(findings|nudge|resume)(\.sent|\.undelivered|\.undelivered\.md)?)\z`), "tells"),
		// conductor_inbox (build.sh, agents.sh).
		at(regexp.MustCompile(`\A(?:conduct-`+slugName+`(\.md|\.reading\.md|\.woke|\.upgrade))\z`), "inbox"),
		// The close waiter's log (idleclose's Start): a review pane or a conductor.
		at(regexp.MustCompile(`\A(?:(review|conduct)-`+slugName+`\.log)\z`), "closing"),
		// codex_keep_tail (swarm.sh): a slug, or the base it names.
		at(regexp.MustCompile(`\A(?:[A-Za-z0-9.-]+\.tail)\z`), "codex"),
		// escalated_file (lifecycle.sh).
		at(regexp.MustCompile(`\A(?:`+slugName+`)\z`), "escalated"),
		// internal/restack's record and nudge; an older swarm.sh left the .tell.out.
		at(regexp.MustCompile(`\A(?:`+slugName+`(\.nudge\.md|\.tell\.out)?)\z`), "restack"),
		// VERSIONS_DIR (agents.sh, lifecycle.sh).
		at(regexp.MustCompile(`\A(?:`+slugName+`)\z`), "versions"),
		// optimise --file (cmd/swarm/optimise.go).
		at(regexp.MustCompile(`\A(?:`+slugName+`\.md)\z`), "optimise"),
		// A listing's state (gh_cache.py, internal/ghcache).
		at(regexp.MustCompile(`\A(?:(merged|runs)\.json)\z`), "gh-cache", GHRepo),
	}
	// gh-cache's records, by kind, as gh_cache.py and internal/ghcache name them: a PR's number,
	// ghAsOf, a run's <id>-<attempt>, and NonFix.Key's rule<rule>-<board>-<from>-<to>.
	for _, k := range []struct {
		kind   string
		record *regexp.Regexp
	}{
		{"pulls", regexp.MustCompile(`\A(?:\p{Nd}+\.json)\z`)},
		{"created", regexp.MustCompile(`\A(?:\p{Nd}+\.json)\z`)},
		{"head", regexp.MustCompile(`\A(?:\p{Nd}+\.json)\z`)},
		{"commits", regexp.MustCompile(`\A(?:` + ghAsOf + `)\z`)},
		{"runs", regexp.MustCompile(`\A(?:` + ghAsOf + `)\z`)},
		{"attempts", regexp.MustCompile(`\A(?:\p{Nd}+-\p{Nd}+\.json)\z`)},
		{"jobs", regexp.MustCompile(`\A(?:\p{Nd}+-\p{Nd}+\.json)\z`)},
		{"logs", regexp.MustCompile(`\A(?:\p{Nd}+-\p{Nd}+\.json)\z`)},
		{"non-fix", regexp.MustCompile(`\A(?:rule\p{Nd}+-[a-z0-9._%A-F-]*-[0-9a-f]+-[0-9a-f]+\.json)\z`)},
	} {
		entries = append(entries, at(k.record, "gh-cache", GHRepo, k.kind))
	}
	return append(entries,
		// The poll cache's entries (internal/merge's PollCache).
		at(regexp.MustCompile(`\A(?:[0-9a-f]+\.json)\z`), "poll-cache"),
		// bin/gh-shim/gh.
		at(regexp.MustCompile(`\A(?:\p{Nd}+-\p{Nd}+\.etag)\z`), "gh-etag"),
		// A plan's folder, by its epic's or HLD's slug: the planners' answers and their .partial
		// (commands/plan-epic.md, plan-hld.md), board-pr's split-pr (lifecycle.sh), base-rev
		// (commands/plan-hld.md), writing-epics (commands/plan-hld.md, internal/hld's planMarker), and
		// the start marks internal/codexstart's Mark writes.
		at(regexp.MustCompile(`\A(?:(`+planners+`)\.json(\.partial)?|base-rev|split-pr|writing-epics)\z`), Slug),
		at(regexp.MustCompile(`\A(?:`+slugName+`)\z`), Slug, "started"),
		// An HLD's or epic's co-author folder (commands/hld.md, commands/epic.md).
		at(regexp.MustCompile(`\A(?:ready|agreed|review\.md|review-stale\.md)\z`), "hld-"+Slug),
		at(regexp.MustCompile(`\A(?:ready|agreed|review\.md|review-stale\.md)\z`), "epic-"+Slug),
	)
}

// KeepMemory is KEEP_MEMORY: what copy_tree copies from the memory folder, Claude Code's notes at any
// depth.
var KeepMemory = []KeepEntry{{AnyDepth: true, Name: regexp.MustCompile(`\A(?:.+\.md)\z`)}}

// Allowlist is copy_tree's keep: the entries a file must match, and the names a Slug part takes
// (folder_slugs' set for .swarm/, none for the memory folder).
type Allowlist struct {
	Entries []KeepEntry
	Slugs   Slugs
}

// Kept is kept: an entry names file name in folder parts, its names under the copied root, none at
// the root.
func (a Allowlist) Kept(parts []string, name string) bool {
	for _, e := range a.Entries {
		if (e.AnyDepth || a.folderIs(e.Folder, parts)) && e.Name.MatchString(name) {
			return true
		}
	}
	return false
}

// folderIs reports whether parts is folder, part by part, as part_is takes each.
func (a Allowlist) folderIs(folder, parts []string) bool {
	if len(folder) != len(parts) {
		return false
	}
	for i, want := range folder {
		if !a.partIs(want, parts[i]) {
			return false
		}
	}
	return true
}

// partIs is part_is: folder name got is KEEP's part want, equal to it, or with Slug in it a slug in
// a.Slugs in that place; GHRepo, a gh-cache repo folder.
func (a Allowlist) partIs(want, got string) bool {
	if want == GHRepo {
		return ghRepoName.MatchString(got)
	}
	if head, _, ok := strings.Cut(want, Slug); ok {
		return strings.HasPrefix(got, head) && a.Slugs[got[len(head):]]
	}
	return want == got
}

// pyStrerror is Python's strerror text for each errno a folder's listing can give, keyed by the text
// Go gives that errno. Go has no strerror(3): its syscall table holds the text lower-cased.
var pyStrerror = map[string]string{
	"permission denied":                 "Permission denied",                 // EACCES
	"operation not permitted":           "Operation not permitted",           // EPERM, as macOS's privacy checks give
	"no such file or directory":         "No such file or directory",         // ENOENT
	"not a directory":                   "Not a directory",                   // ENOTDIR
	"too many levels of symbolic links": "Too many levels of symbolic links", // ELOOP
	"too many open files":               "Too many open files",               // EMFILE
	"file name too long":                "File name too long",                // ENAMETOOLONG
	"input/output error":                "Input/output error",                // EIO
}

// strerror is Python's err.strerror for a listing's error: pyStrerror's text for its errno, or Go's
// own text for an errno pyStrerror does not hold.
func strerror(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	if text, ok := pyStrerror[err.Error()]; ok {
		return text
	}
	return err.Error()
}

// Copy is one copy_tree call's arguments.
type Copy struct {
	Src, Dest string
	Label     string    // the copied root's name in a skipped path, such as SwarmLabel
	Keep      Allowlist // what a file must match to be copied
	Machine   bool      // .swarm/: what LocalWhy names is left out too
	Known     Slugs     // the slugs CredentialNamed exempts
}

// copier is one CopyTree run.
type copier struct {
	st      iface.Store
	c       Copy
	logs    int
	skipped []Skip
}

// CopyTree is copy_tree: it copies c.Src into c.Dest under the rules in names.go and c.Keep, and
// returns how many session logs it left out and each path it skipped, in os.walk's top-down order. A
// folder's subfolders and files are each taken in name order, its folder skips before its file
// skips, then each kept subfolder in turn. A symlink is never walked into. A sessions folder's files,
// at any depth, are counted and never read. The storeFiles of .swarm/ are neither read nor in what it
// returns. A folder it cannot list is one skipped path. c.Dest is
// made first, and a folder under it only when a file is copied into it. A file that cannot be read,
// or a write that fails, ends the copy with the os error, as handover.py's traceback does; what was
// copied by then stays.
func CopyTree(st iface.Store, c Copy) (logs int, skipped []Skip, err error) {
	w := &copier{st: st, c: c}
	if err := st.MkdirAll(c.Dest); err != nil {
		return 0, nil, err
	}
	err = w.walk(".", nil)
	return w.logs, w.skipped, err
}

// skip adds shown, a path under the label, with why.
func (w *copier) skip(shown, why string) {
	w.skipped = append(w.skipped, Skip{Path: shown, Why: why})
}

// isDir is os.walk's entry.is_dir(): a folder, or a symlink to one. A symlink that cannot be followed
// is no folder.
func (w *copier) isDir(dir string, e fs.DirEntry) bool {
	if e.Type()&fs.ModeSymlink == 0 {
		return e.IsDir()
	}
	info, err := w.st.Stat(filepath.Join(dir, e.Name()))
	return err == nil && info.IsDir()
}

// walk copies folder rel of c.Src, then each subfolder it keeps. parts is rel's names, none at the
// root.
func (w *copier) walk(rel string, parts []string) error {
	dir := filepath.Join(w.c.Src, rel)
	entries, err := w.st.ReadDir(dir)
	if err != nil {
		w.skip(path.Join(w.c.Label, rel)+"/", fmt.Sprintf(couldNotRead, strerror(err)))
		return nil
	}
	var dirs []fs.DirEntry
	var files []string
	for _, e := range entries {
		if w.isDir(dir, e) {
			dirs = append(dirs, e)
		} else {
			files = append(files, e.Name())
		}
	}
	keepDirs := w.folders(rel, dirs)
	for _, name := range files {
		if err := w.file(rel, parts, name); err != nil {
			return err
		}
	}
	for _, d := range keepDirs {
		if err := w.walk(path.Join(rel, d), append(parts[:len(parts):len(parts)], d)); err != nil {
			return err
		}
	}
	return nil
}

// folders skips each of dirs, the folders in rel, that is not walked into, and returns the names of
// the rest. A sessions folder is counted, never skipped.
func (w *copier) folders(rel string, dirs []fs.DirEntry) []string {
	var keep []string
	for _, e := range dirs {
		d := e.Name()
		var why string
		switch {
		case d == SessionsDir:
			w.logs += w.count(filepath.Join(w.c.Src, rel, d))
			continue
		case w.c.Machine && LocalWhy(rel, d) != "":
			why = LocalWhy(rel, d)
		case w.c.Known.CredentialNamed(d):
			why = whyCredentialDir
		case e.Type()&fs.ModeSymlink != 0:
			why = whySymlinkDir
		default:
			keep = append(keep, d)
			continue
		}
		w.skip(path.Join(w.c.Label, rel, d)+"/", why)
	}
	return keep
}

// count is how many files os.walk finds under dir: every entry that is no folder, at any depth, never
// through a symlinked folder below dir. A folder it cannot list adds none. dir itself may be a
// symlink, which is followed, as os.walk(dir) follows it.
func (w *copier) count(dir string) int {
	entries, err := w.st.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	var sub []string
	for _, e := range entries {
		switch {
		case !w.isDir(dir, e):
			n++
		case e.Type()&fs.ModeSymlink == 0:
			sub = append(sub, e.Name())
		}
	}
	for _, s := range sub {
		n += w.count(filepath.Join(dir, s))
	}
	return n
}

// file copies the file name in folder rel, or counts it as a session log, or skips it, or leaves out one
// of the storeFiles. Its name is judged before the store is asked anything about it, and it is read only
// once every check passes.
func (w *copier) file(rel string, parts []string, name string) error {
	if SessionLog.MatchString(name) {
		w.logs++
		return nil
	}
	if w.c.Machine && rel == "." && slices.Contains(storeFiles, name) {
		return nil
	}
	src := filepath.Join(w.c.Src, rel, name)
	why := w.c.Known.Readable(w.st, src, name)
	if why == "" && w.c.Machine {
		why = LocalWhy(rel, name)
	}
	if why == "" && !w.c.Keep.Kept(parts, name) {
		why = NotKept
	}
	if why != "" {
		w.skip(path.Join(w.c.Label, rel, name), why)
		return nil
	}
	target := filepath.Join(w.c.Dest, rel, name)
	if err := w.st.MkdirAll(filepath.Dir(target)); err != nil {
		return err
	}
	data, err := w.st.ReadFile(src)
	if err != nil {
		return err
	}
	if err := w.st.WriteFile(target, Scrub(data, w.c.Label == SwarmLabel && rel == "." && name == AgentsTSV)); err != nil {
		return err
	}
	// Its own times, which readers compare (epic_report_stale: a conductor report against the epic's
	// last merge); RESTORE.md's cp -Rp keeps them.
	return w.st.KeepMeta(src, target)
}
