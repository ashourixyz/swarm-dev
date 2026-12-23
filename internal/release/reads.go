package release

import (
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// gitBound is the one bound on every git call in this package, made through Deps.Git. bash's git
// calls had none. A call cut there reads as that git call failing, so each rule gives the line bash
// gives when that call fails.
const gitBound = 30 * time.Second

// Reads holds the reads the gates take from outside the protected packages, raw: each answers as the
// bash it stands for answers, and no gate rule sits behind it. cmd/swarm implements it over
// frontmatter, graph, plugin, touchesrows and ghcache. A read that gives text gives it as a command
// substitution of the bash would, its trailing newlines off.
type Reads interface {
	// FMText is fm_text <key> with text on stdin (frontmatter's GetFMText): the value of the first
	// `<key>:` line in text's front matter, its leading spaces off, or "" for none.
	FMText(text, key string) string
	// FM is get_fm <file> <key>: the report's snapshot first, then the file with the board state. The
	// error is a read that failed, such as a state file that is there and cannot be read.
	FM(file, key string) (string, error)
	// Files is `board epics` or `board stories` (kind epics or stories): the board's files of that
	// kind, README.md left out, in board order.
	Files(kind string) ([]string, error)
	// FirstSlug is the first slug slug_list finds in a front-matter value, or - for none, as the bash
	// first_slug gave it. The error is a value slug_list cannot read.
	FirstSlug(value string) (string, error)
	// PluginVersion is plugin_version with b, a plugin.json's bytes, on stdin. ok is false when b
	// names no version.
	PluginVersion(b []byte) (version string, ok bool)
	// PluginRepo is plugin_repo: this plugin's GitHub repo as internal/plugin's Repo gives it. ok is
	// false when plugin.json cannot be read or names no GitHub repo.
	PluginRepo() (repo string, ok bool)
	// Touches is each entry of story text's touches, its repo and file, as touchesrows.Entries gives
	// them, every repo's entries kept. The error is a touches that cannot be read.
	Touches(text string) ([]TouchesFile, error)
	// NonFixGet is non_fix_cache get: the cached answer for key, and true; false when there is none,
	// or the run is fresh.
	NonFixGet(key NonFixKey) (answer string, ok bool)
	// NonFixPut is non_fix_cache put: answer kept for key. A put that fails is no error, as bash's
	// `|| true` makes it none.
	NonFixPut(key NonFixKey, answer string)
}

// TouchesFile is one touches entry's repo and file: Repo is "" for the project's own repo.
type TouchesFile struct {
	Repo, File string
}

// NonFixKey names one cached answer of the patch gate: the rule's version (NonFixRule), the repo as
// owner/name, the board's path from the repo root (BoardRel), and the two commits asked about.
type NonFixKey struct {
	Rule, Repo, Board, From, To string
}

// Deps is what the gates work through. cmd/swarm builds it from the frame, the adapters and the
// clock.
type Deps struct {
	Repo  iface.Repo
	Host  iface.CodeHost
	Store iface.Store
	Clock func() time.Time // the time now; a rules package may not read it itself
	Reads Reads
	// ProjectDir is the project's git root, where every git call runs (PROJECT_DIR).
	ProjectDir string
	// Board is the board's path (BOARD).
	Board string
	// BoardRel is board_rel: the board's path from the repo root with its trailing /, "" for a board
	// at the root.
	BoardRel string
	// BoardInRepo is BOARD_IN_REPO == 1: the board is inside the project's repo.
	BoardInRepo bool
	// Excludes are board_excludes' lines: the :(exclude) pathspecs that leave the board's files out
	// of a git walk from the repo root.
	Excludes []string
	// NonFixWait is the raw value of the patch gate's gh wait setting (its wait in non_fix_change), ""
	// when it is unset. The gate checks it.
	NonFixWait string
	// ReportEnd is the report's deadline (REPORT_END), the zero time outside a report.
	ReportEnd time.Time
	// ReportSeconds is REPORT_SECONDS as bash holds it, for the line that names the deadline.
	ReportSeconds string
	// NonFixEnd, when set, is the one wait the gates' gh calls share outside a report (nonfixWaitLeft):
	// the zero time until the first call sets it NonFixWait seconds on, so each later call gets only
	// what is left. nil gives each call a wait of its own. Under a report ReportEnd rules, and it is
	// not read. The calls run one after another: nothing guards it against two at once.
	NonFixEnd *time.Time
	// Tags is the run's one read of origin's tags, shared with next's stage step. nil gives each
	// ReleaseDue and OriginTag a read of its own over the fields above.
	Tags *OriginTagRead
}

// Git runs git -C ProjectDir with args, no stdin, within gitBound. answered is false when git could
// not start or was cut at gitBound, so a caller reads it as that git call failing; else r holds
// git's exit status and output.
func (d Deps) Git(args ...string) (r iface.GitResult, answered bool) {
	r, err := d.Repo.Run(iface.GitCall{Dir: d.ProjectDir, Bound: gitBound, Args: args})
	return r, err == nil && !r.TimedOut
}
