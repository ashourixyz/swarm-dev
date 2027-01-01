// Package doctor holds swarm.sh doctor's rules: given what each probe found on this machine (a program
// on PATH, a version, gh's login, the origin, the settings), it decides each check's line, which of
// them a first /swarm-dev:swarm needs, and the install or fix command that fits the machine's package
// manager. cmd/swarm's doctor entry runs the probes and prints the lines. It reads and starts nothing.
package doctor

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/codexstart"
	"github.com/redscaresu/swarm-dev/internal/startcheck"
	"github.com/redscaresu/swarm-dev/internal/tidy"
)

// Platform is the package manager the install lines are written for.
type Platform int

// The platforms: Homebrew (macOS, or Linux with brew), apt (Debian and Ubuntu), or neither, which gets
// each project's own install link.
const (
	Other Platform = iota
	Brew
	Apt
)

// PlatformOf picks the platform from the package managers on PATH: brew first, then apt.
func PlatformOf(brew, apt bool) Platform {
	switch {
	case brew:
		return Brew
	case apt:
		return Apt
	}
	return Other
}

// MinHerdr is internal/startcheck's, the oldest herdr that keeps the resume command an agent reports.
const MinHerdr = startcheck.MinHerdr

// MergeRule is the Claude Code permissions.allow rule that lets an agent run swarm.sh merge, as
// bin/lib/lifecycle.sh's MERGE_RULE writes it.
const MergeRule = "Bash(swarm.sh merge *)"

// The setting values the checks read.
const (
	settingOn    = "on"
	settingAgent = "agent"
)

// The bytes in a KB and a GB.
const (
	bytesPerKB = 1 << 10
	bytesPerGB = 1 << 30
)

// Found is what the probes found. A program's field is true when it is on PATH.
type Found struct {
	Platform Platform

	Claude  bool
	Trusted bool   // Claude Code trusts Root (internal/trust's decision)
	Root    string // the folder the trust check read: the project's main checkout

	Herdr        bool
	HerdrVersion string // herdr --version's output, empty when it gave none
	InHerdr      bool   // HERDR_ENV is 1

	Gh       bool
	GhAuthed bool // gh auth status exited 0

	Git    bool
	Origin string // git remote get-url origin, empty when there is none

	Sha  bool // sha256sum or shasum
	Bash bool

	Codex         bool
	CodexSetting  string // the project's codex setting
	CodexProvider string // codexstart.Provider over codex's config.toml, empty when it sets none
	CodexWeb      string // the project's codex_web setting

	MergeSetting string // the project's merge setting
	MergeAllowed bool   // MergeAllowed over the settings files
	UserSettings string // the user's Claude Code settings file, where the fix adds MergeRule

	Go           bool
	GoCacheDir   string // the folder of go's build cache
	GoCacheBytes int64  // its entries' size on disk
	GoCacheErr   string // why the cache could not be read, empty when it could
	GoCacheLimit string // the project's go_cache_gb setting

	Notification Notification
	Outside      Outside
}

// Notification is what doctor found and did about the test notification. At most one of Hidden, Yes, Quiet
// and Err is set; with none, a test was sent on this run and recorded.
type Notification struct {
	Hidden      string // why none can be shown from here, as iface.Desktop's Hidden says it
	SessionOnly bool   // Hidden is about this session (an agent's, or turned off), not the machine
	Yes         string // the date the user said they saw the test
	Quiet       string // when the quiet hours now in force end, as HH:MM
	Err         string // why no test was sent, or why the one sent was not recorded
}

// Status is how a check came out.
type Status int

// A check is ok, missing (the run fails), not needed under the project's settings, or not confirmed: only
// the user can say whether it works. The last two never fail the run.
const (
	OK Status = iota
	Missing
	NotNeeded
	NotConfirmed
)

// Result is one check's outcome. Detail says what was found, or what the missing piece is for; Fix is
// the command that installs or fixes it, set only when Status is Missing.
type Result struct {
	Name   string
	Status Status
	Detail string
	Fix    string
}

// Line is the result's printed line: `ok: <name>: <detail>`, `ok: <name>: not needed (<detail>)`,
// `not confirmed: <name>: <detail>` or `missing: <name>: <detail>. Fix: <fix>`.
func (r Result) Line() string {
	switch r.Status {
	case Missing:
		return "missing: " + r.Name + ": " + r.Detail + ". Fix: " + r.Fix
	case NotNeeded:
		return "ok: " + r.Name + ": not needed (" + r.Detail + ")"
	case NotConfirmed:
		return "not confirmed: " + r.Name + ": " + r.Detail
	}
	return "ok: " + r.Name + ": " + r.Detail
}

// Checks gives every check's result, in the order doctor prints them.
func Checks(f Found) []Result {
	return []Result{
		checkClaude(f), checkTrust(f),
		checkHerdr(f), checkInHerdr(f),
		checkGh(f), checkGhAuth(f),
		checkGit(f), checkOrigin(f),
		checkSha(f), checkBash(f),
		checkCodex(f),
		checkBinary(), checkMergeRule(f),
		checkGoCache(f),
		checkNotification(f.Notification),
		checkOutside(f.Outside),
	}
}

// Exit is doctor's exit code: 1 when any check is missing, 0 otherwise.
func Exit(results []Result) int {
	for _, r := range results {
		if r.Status == Missing {
			return 1
		}
	}
	return 0
}

// install is one program's install command per platform, and its project's install page for Other.
type install struct{ brew, apt, link string }

// The install lines. Where apt has no package (or, for gh, only one older than the 2.68.0 the swarm
// binary's fetch needs), the apt line is the project's own install command or page.
var (
	installClaude = install{
		brew: "brew install --cask claude-code",
		apt:  "curl -fsSL https://claude.ai/install.sh | bash",
		link: "curl -fsSL https://claude.ai/install.sh | bash (https://code.claude.com/docs/en/setup)",
	}
	// herdr's own install page (https://herdr.dev/tui/docs/install/) gives these two.
	installHerdr = install{
		brew: "brew install herdr",
		apt:  "curl -fsSL https://herdr.dev/install.sh | sh",
		link: "curl -fsSL https://herdr.dev/install.sh | sh (https://herdr.dev/tui/docs/install/)",
	}
	installGh = install{
		brew: "brew install gh",
		apt:  "add GitHub's apt repository, then sudo apt install gh: see https://github.com/cli/cli/blob/trunk/docs/install_linux.md",
		link: "see https://cli.github.com",
	}
	installGit   = install{brew: "brew install git", apt: "sudo apt install git", link: "see https://git-scm.com/downloads"}
	installSha   = install{brew: "brew install coreutils", apt: "sudo apt install coreutils", link: "install sha256sum (GNU coreutils) or shasum (Perl)"}
	installBash  = install{brew: "brew install bash", apt: "sudo apt install bash", link: "see https://www.gnu.org/software/bash/"}
	installCodex = install{
		brew: "brew install --cask codex",
		apt:  "npm install -g @openai/codex",
		link: "npm install -g @openai/codex (https://github.com/openai/codex)",
	}
)

// on gives the install line for p.
func (i install) on(p Platform) string {
	switch p {
	case Brew:
		return i.brew
	case Apt:
		return i.apt
	}
	return i.link
}

func ok(name, detail string) Result { return Result{Name: name, Status: OK, Detail: detail} }

func missing(name, detail, fix string) Result {
	return Result{Name: name, Status: Missing, Detail: detail, Fix: fix}
}

func checkClaude(f Found) Result {
	if !f.Claude {
		return missing("claude", "Claude Code is not on PATH; it runs every agent", installClaude.on(f.Platform))
	}
	return ok("claude", "on PATH")
}

func checkTrust(f Found) Result {
	if !f.Trusted {
		return missing("trust", "Claude Code does not trust "+f.Root+" yet, so each agent would stall on its trust prompt",
			"run claude in "+f.Root+" once and accept the prompt")
	}
	return ok("trust", "Claude Code trusts "+f.Root)
}

func checkHerdr(f Found) Result {
	const name = "herdr"
	switch {
	case !f.Herdr:
		return missing(name, "herdr is not on PATH; each agent runs in a herdr pane", installHerdr.on(f.Platform))
	case !AtLeast(strings.TrimPrefix(firstLine(f.HerdrVersion), "herdr "), MinHerdr):
		return missing(name, "herdr --version says '"+firstLine(f.HerdrVersion)+"', and swarm-dev needs "+MinHerdr+
			" or later, which keeps an agent's resume command", "herdr update")
	}
	return ok(name, firstLine(f.HerdrVersion))
}

func checkInHerdr(f Found) Result {
	if !f.InHerdr {
		return missing("herdr session", "this shell is not inside herdr (HERDR_ENV is not 1), and /swarm-dev:swarm opens each agent in a herdr pane",
			"start herdr, then run claude in its pane")
	}
	return ok("herdr session", "this shell is inside herdr")
}

func checkGh(f Found) Result {
	if !f.Gh {
		return missing("gh", "the GitHub CLI is not on PATH; it opens PRs, reads CI checks, merges and fetches the swarm binary",
			installGh.on(f.Platform))
	}
	return ok("gh", "on PATH")
}

func checkGhAuth(f Found) Result {
	const name, login = "gh login", "gh auth login"
	switch {
	case !f.Gh:
		return missing(name, "gh is not on PATH, so its login cannot be read", "install gh, then run "+login)
	case !f.GhAuthed:
		return missing(name, "gh auth status says gh is not logged in", login)
	}
	return ok(name, "gh auth status passes")
}

func checkGit(f Found) Result {
	if !f.Git {
		return missing("git", "git is not on PATH; every story builds in a git worktree", installGit.on(f.Platform))
	}
	return ok("git", "on PATH")
}

// gitHubOrigin is an origin URL whose host is github.com: https (with or without a user part), ssh://
// or scp-like git@github.com:, then <owner>/<repo>.
var gitHubOrigin = regexp.MustCompile(`^(?:https://(?:[^@/]+@)?github\.com/|ssh://git@github\.com/|git@github\.com:)([^/]+)/([^/]+?)(?:\.git)?/*$`)

// mergeOrigin is an origin as internal/allowrule reads one for its PR URLs, kept as loose so both count
// the same rules.
var mergeOrigin = regexp.MustCompile(`github\.com[:/]+([^/]+)/([^/]+?)(?:\.git)?/*$`)

// ownerRepo gives the owner and repo re finds in origin, or false when it finds none.
func ownerRepo(re *regexp.Regexp, origin string) (string, string, bool) {
	m := re.FindStringSubmatch(origin)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

func checkOrigin(f Found) Result {
	const name, fix = "origin", "git remote add origin https://github.com/<owner>/<repo>.git"
	switch {
	case !f.Git:
		return missing(name, "git is not on PATH, so the origin cannot be read", "install git, then "+fix)
	case f.Origin == "":
		return missing(name, "this repo has no origin; swarm.sh takes the GitHub owner and repo from it", fix)
	}
	// The line names only the owner and repo, never the URL, which can carry a token in its user part.
	owner, repo, isGitHub := ownerRepo(gitHubOrigin, f.Origin)
	if !isGitHub {
		return missing(name, "origin is not a GitHub repo, and swarm.sh takes the owner and repo from it",
			"git remote set-url origin https://github.com/<owner>/<repo>.git")
	}
	return ok(name, "github.com/"+owner+"/"+repo)
}

func checkSha(f Found) Result {
	if !f.Sha {
		return missing("sha256", "neither sha256sum nor shasum is on PATH; swarm.sh checks the swarm binary's download with one",
			installSha.on(f.Platform))
	}
	return ok("sha256", "sha256sum or shasum is on PATH")
}

func checkBash(f Found) Result {
	if !f.Bash {
		return missing("bash", "bash is not on PATH; swarm.sh and the hooks run in it", installBash.on(f.Platform))
	}
	return ok("bash", "on PATH")
}

func checkCodex(f Found) Result {
	const name = "codex"
	switch {
	case f.CodexSetting != settingOn:
		return Result{Name: name, Status: NotNeeded, Detail: "codex = " + f.CodexSetting}
	case !f.Codex:
		return missing(name, "the codex CLI is not on PATH; with codex = on it reviews each story, a second model family",
			installCodex.on(f.Platform)+", then codex login")
	}
	return ok(name, codexWebDetail(f.CodexProvider, f.CodexWeb))
}

// The words of the codex line's web search part.
const (
	searchOff       = "off"
	providerUnset   = "not set in config.toml (codex's default)"
	webUnset        = "unset"
	bedrockNoSearch = ", as Bedrock cannot search"
	paneOnly        = " (a pane codex's search; codex exec review never searches)"
)

// codexWebDetail is the codex line's detail once codex is on PATH: `provider <p>, codex_web
// <setting>: <live|off>`, the search a pane codex starts with (codexstart.WebSearch), then why a
// Bedrock provider turned it off (codexstart.SaysWhy), then that the line is about a pane codex, as
// codex exec review never searches. An empty provider or setting says what it means.
func codexWebDetail(provider, setting string) string {
	shownProvider, shownSetting := provider, setting
	if shownProvider == "" {
		shownProvider = providerUnset
	}
	if shownSetting == "" {
		shownSetting = webUnset
	}
	search := codexstart.WebSearch(setting, provider)
	if search == codexstart.Disabled {
		search = searchOff
	}
	detail := "provider " + shownProvider + ", codex_web " + shownSetting + ": " + search
	if codexstart.SaysWhy(setting, provider) {
		detail += bedrockNoSearch
	}
	return detail + paneOnly
}

// checkBinary is the swarm binary's line. swarm.sh fetches or builds the binary before any command runs
// (binary_ensure), and doctor runs in it, so a fetch that failed stops swarm.sh with its own binary:
// line before doctor starts.
func checkBinary() Result {
	return ok("swarm binary", "fetched or built; doctor runs in it")
}

func checkMergeRule(f Found) Result {
	const name = "merge rule"
	switch {
	case f.MergeSetting != settingAgent:
		return Result{Name: name, Status: NotNeeded, Detail: "merge = " + f.MergeSetting + "; an HLD that grants merge needs it"}
	case !f.MergeAllowed:
		return missing(name, "Claude Code's settings have no permissions.allow rule that lets swarm.sh merge run, and under merge = agent each review agent merges with it",
			"add \""+MergeRule+"\" to permissions.allow in "+f.UserSettings)
	}
	return ok(name, "permissions.allow lets swarm.sh merge run")
}

// checkGoCache is the line on go's build cache, which grows with every build and can fill the disk. It
// never fails doctor: a large cache is a thing to know, and only swarm-dev's own make test trims it.
func checkGoCache(f Found) Result {
	const name = "go cache"
	switch {
	case !f.Go:
		return Result{Name: name, Status: NotNeeded, Detail: "go is not on PATH"}
	case f.GoCacheErr != "":
		return ok(name, "size not known, as the cache could not be read: "+f.GoCacheErr)
	case f.GoCacheBytes == 0:
		return ok(name, "no build cached yet in "+f.GoCacheDir)
	}
	detail := tidy.KBSize(f.GoCacheBytes/bytesPerKB) + " in " + f.GoCacheDir
	limit, _ := strconv.ParseInt(f.GoCacheLimit, 10, 64)
	switch {
	case f.GoCacheLimit == "0":
		detail += ", never trimmed (go_cache_gb = 0)"
	case limit > 0 && float64(f.GoCacheBytes)/bytesPerGB > float64(limit):
		detail += ", over go_cache_gb = " + f.GoCacheLimit + "; with no build running, go clean -cache empties it"
	default:
		detail += ", within go_cache_gb = " + f.GoCacheLimit
	}
	return ok(name, detail)
}

// notificationAsk is what the lead does once a test was sent. An exit of 0 from the program that shows it is
// no proof that it showed: a Mac gives it with notifications off too.
const notificationAsk = "a test was sent, and only the user can say whether it showed. Ask them. " +
	"If they saw it, write their words to a file and run swarm.sh doctor --asked-file <file>. " +
	"If not, on a Mac they allow Script Editor in System Settings > Notifications and turn off any Focus, then run swarm.sh doctor again"

// checkNotification is the line on the test notification. It never fails doctor: without notifications the
// user still has the list.
func checkNotification(n Notification) Result {
	const name = "notification"
	notConfirmed := func(detail string) Result { return Result{Name: name, Status: NotConfirmed, Detail: detail} }
	switch {
	case n.Hidden != "" && n.SessionOnly:
		return ok(name, "not checked ("+n.Hidden+")")
	case n.Hidden != "":
		return ok(name, "this machine shows none ("+n.Hidden+"), so you get only the list: swarm.sh waits")
	case n.Yes != "":
		return ok(name, "you said on "+n.Yes+" that you saw the test")
	case n.Quiet != "":
		return notConfirmed("quiet hours until " + n.Quiet + ", so no test was sent")
	case n.Err != "":
		return notConfirmed(n.Err)
	}
	return notConfirmed(notificationAsk)
}

// firstLine is s up to its first newline, with surrounding blanks trimmed.
func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}

// leadingVersion is the dotted number a version text starts with, after any blanks.
var leadingVersion = regexp.MustCompile(`^\s*(\d+(?:\.\d+)*)`)

// AtLeast reports whether text starts (after any blanks) with a dotted version that is min or later.
// A text that starts with anything else, such as a warning, is not.
func AtLeast(text, min string) bool {
	m := leadingVersion.FindStringSubmatch(text)
	if m == nil {
		return false
	}
	have, want := strings.Split(m[1], "."), strings.Split(min, ".")
	for i, w := range want {
		wn, _ := strconv.Atoi(w)
		hn := 0
		if i < len(have) {
			hn, _ = strconv.Atoi(have[i])
		}
		if hn != wn {
			return hn > wn
		}
	}
	return true
}
