// Package retro holds the release retro's rules, ported from retro_report (bin/lib/reports.sh). This
// file is the reads the report makes before its sections run: the default tag, the check that a tag
// is there, the window's first day, the swarm.sh that wrote the report, and the memory folder. Each
// read and each stop's text is as retro_report had it, but the day: it is the tag commit's local day,
// where retro_report took the committer's. retro.go is the command around them.
//
// MainCheckout and ClaudeDirName are the one Go copy of main_checkout (bin/swarm.sh) and of the
// `${path//[^A-Za-z0-9]/-}` rule that names a project's Claude folder: other ports reuse them, never
// copy them.
package retro

import (
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/epicguard"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/plugin"
	"github.com/redscaresu/swarm-dev/internal/report"
)

const (
	// readsGitSeconds bounds each git call these reads make. The bash's calls have no bound.
	readsGitSeconds = 30
	readsGitBound   = readsGitSeconds * time.Second
	// readsTagPrefix is the v a release tag's name starts with, which NewestTag leaves off.
	readsTagPrefix = "v"
	// readsTagRefs is where git keeps the tags.
	readsTagRefs = "refs/tags/"
	// readsOriginHead is the ref that names origin's default branch.
	readsOriginHead = "refs/remotes/origin/HEAD"
	// readsPluginJSON is the plugin manifest under the plugin's folder.
	readsPluginJSON = ".claude-plugin/plugin.json"
	// readsUnknown is the version Writer names when the manifest cannot be read.
	readsUnknown = "unknown (no readable .claude-plugin/plugin.json)"
	// readsMemory is the folder under a project's Claude folder that holds its memory.
	readsMemory = "memory"
	// readsDash is what ClaudeDirName puts in place of each character outside A-Za-z0-9.
	readsDash = '-'
)

// ErrNotRepo is MainCheckout's error when git says the folder is in no git repo: main_checkout's
// exit 1. A git that could not start or ran past its bound is another error, so a caller that falls
// back only on errors.Is(err, ErrNotRepo) never takes a hung git for a folder outside git.
var ErrNotRepo = errors.New("not in a git repo")

// DefaultTag is the tag retro reads from when no --since names one: `v` and the newest v<x.y.z>
// (epicguard.NewestTag) merged into origin's default branch, which `git symbolic-ref -q --short
// refs/remotes/origin/HEAD` names in the clone at project. It fetches nothing, so it reads the local
// origin/HEAD. The error is retro_report's stop when origin/HEAD is not set or the branch has no such
// tag, or a git that could not start or ran past its bound, the tag list's included.
func DefaultTag(repo iface.Repo, project string) (string, error) {
	res, err := readsGit(repo, project, "symbolic-ref", "-q", "--short", readsOriginHead)
	if err != nil {
		return "", err
	}
	if res.Code != 0 {
		return "", fmt.Errorf("retro: origin/HEAD is not set in %s, so there is no default branch to find a tag on; name one with --since <tag>", project)
	}
	base := readsOut(res)
	v, err := epicguard.NewestTag(repo, project, base)
	if err != nil {
		// A list cut short could name an older tag as the newest, or none.
		return "", fmt.Errorf("retro: %w", err)
	}
	if v == "" {
		return "", fmt.Errorf("retro: %s has no v<x.y.z> tag; name one with --since <tag>", base)
	}
	return readsTagPrefix + v, nil
}

// CheckTag is nil when the clone at project has tag, a tag that names a commit (`git rev-parse -q
// --verify refs/tags/<tag>^{commit}`). The error is retro_report's stop when it has not, or the
// read's own failure.
func CheckTag(repo iface.Repo, project, tag string) error {
	res, err := readsGit(repo, project, "rev-parse", "-q", "--verify", readsTagRefs+tag+"^{commit}")
	if err != nil {
		return err
	}
	if res.Code != 0 {
		return fmt.Errorf("retro: no tag %s in %s", tag, project)
	}
	return nil
}

// WindowDay is the first day of retro's window: the day of tag's commit as YYYY-MM-DD, in the local
// time zone (`git log -1 --format=%ct refs/tags/<tag>`, its committer time, as report.LocalDay takes
// it). log-finding dates the findings rows in local time, so the window starts on the same kind of
// day. The bash read the committer's own zone (%cs), which could put the window a day off the rows.
// Run it after CheckTag. A git that fails, or that prints no time, is an error, where the bash's set
// -e stopped the report.
func WindowDay(repo iface.Repo, project, tag string) (string, error) {
	args := []string{"log", "-1", "--format=%ct", readsTagRefs + tag}
	res, err := readsGit(repo, project, args...)
	if err != nil {
		return "", err
	}
	if res.Code != 0 {
		return "", readsFailed(project, args, res)
	}
	secs, err := strconv.ParseInt(readsOut(res), 10, 64)
	if err != nil {
		return "", fmt.Errorf("retro: git %s in %s printed %q, not a time in seconds", strings.Join(args, " "), project, readsOut(res))
	}
	return report.LocalDay(time.Unix(secs, 0)).Format(time.DateOnly), nil
}

// Writer names the swarm.sh that wrote the report, from home, SWARM_HOME, as its real path (`cd
// <home> && pwd -P`, Store.RealPath). When that is its git checkout's top, also as a real path, it is
// `commit <git rev-parse --short HEAD>`. Otherwise it is `version <v>, not a git checkout`, with v the
// version in home's .claude-plugin/plugin.json (plugin.Version) with every newline at its end taken
// off, as $( ) takes them, or readsUnknown when that file cannot be read or names none. A home that cannot be entered, or a short HEAD that git cannot give, is an
// error, where the bash's set -e stopped the report.
func Writer(store iface.Store, repo iface.Repo, home string) (string, error) {
	real, err := store.RealPath(home)
	if err != nil {
		return "", fmt.Errorf("retro: cannot enter SWARM_HOME %s: %w", home, err)
	}
	res, err := readsGit(repo, real, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	if top := readsOut(res); res.Code == 0 && top != "" {
		if t, err := store.RealPath(top); err == nil && t == real {
			args := []string{"rev-parse", "--short", "HEAD"}
			res, err := readsGit(repo, real, args...)
			if err != nil {
				return "", err
			}
			if res.Code != 0 {
				return "", readsFailed(real, args, res)
			}
			return "commit " + readsOut(res), nil
		}
	}
	v := readsUnknown
	if b, err := store.ReadFile(real + "/" + readsPluginJSON); err == nil {
		if s, ok := plugin.Version(b); ok {
			// plugin_version prints the version and a newline, and $( ) takes every newline off its end.
			v = strings.TrimRight(s, "\n")
		}
	}
	return "version " + v + ", not a git checkout", nil
}

// MemoryDir is retro's default --memory: Claude Code's memory folder for the project, claudeProjects
// (CLAUDE_PROJECTS), then ClaudeDirName of the project's main checkout (MainCheckout), then memory.
// When git says project is in no repo, the project's own path is named in its place, as the bash
// does. A git that could not start or ran past its bound is an error.
func MemoryDir(repo iface.Repo, project, claudeProjects string) (string, error) {
	main, err := MainCheckout(repo, project)
	if errors.Is(err, ErrNotRepo) {
		main = project
	} else if err != nil {
		return "", err
	}
	return claudeProjects + "/" + ClaudeDirName(main) + "/" + readsMemory, nil
}

// MainCheckout is main_checkout (bin/swarm.sh): dir as it sits in its repo's main checkout, so a
// worktree resolves to the folder of the checkout it came from. That is the folder above `git
// rev-parse --path-format=absolute --git-common-dir`, then dir with `git rev-parse --show-toplevel`
// taken off its start, as ${dir#top} takes it. A top git cannot give is empty, as in the bash, so the
// whole of dir follows. The error wraps ErrNotRepo when the first git exits non-zero.
func MainCheckout(repo iface.Repo, dir string) (string, error) {
	res, err := readsGit(repo, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	if res.Code != 0 {
		return "", fmt.Errorf("retro: %s: %w", dir, ErrNotRepo)
	}
	common := readsOut(res)
	res, err = readsGit(repo, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	// git prints an absolute, clean path, so path.Dir names the folder dirname names.
	return path.Dir(common) + strings.TrimPrefix(dir, readsOut(res)), nil
}

// ClaudeDirName is the name Claude Code gives a project's folder under its projects folder: p with
// each character outside A-Za-z0-9 turned into -, as bash's ${p//[^A-Za-z0-9]/-} does in a UTF-8
// locale whose ranges are ASCII's (C.UTF-8). A UTF-8 character is one character, so it gives one -,
// and each byte that is not part of one gives a - of its own.
func ClaudeDirName(p string) string {
	var b strings.Builder
	for _, r := range p {
		if r < utf8.RuneSelf && (r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteRune(readsDash)
		}
	}
	return b.String()
}

// readsGit runs git -C dir with args, bounded by readsGitBound. The error is for a git that could not
// start or ran past the bound; any exit code is the caller's to read.
func readsGit(repo iface.Repo, dir string, args ...string) (iface.GitResult, error) {
	res, err := repo.Run(iface.GitCall{Dir: dir, Bound: readsGitBound, Args: args})
	if err != nil {
		return res, fmt.Errorf("retro: git %s in %s could not start: %w", strings.Join(args, " "), dir, err)
	}
	if res.TimedOut {
		return res, fmt.Errorf("retro: git %s in %s ran past %d s", strings.Join(args, " "), dir, readsGitSeconds)
	}
	return res, nil
}

// readsOut is git's stdout as $( ) keeps it: every newline at its end taken off.
func readsOut(res iface.GitResult) string {
	return strings.TrimRight(res.Stdout, "\n")
}

// readsFailed is the error for a git that exited non-zero: its arguments, its folder, its exit code
// and the first line of what it printed on stderr.
func readsFailed(dir string, args []string, res iface.GitResult) error {
	why, _, _ := strings.Cut(strings.TrimSpace(res.Stderr), "\n")
	return fmt.Errorf("retro: git %s in %s exited %d: %s", strings.Join(args, " "), dir, res.Code, why)
}
