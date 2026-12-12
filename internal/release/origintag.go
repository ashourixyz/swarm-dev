package release

// origintag.go reads the release tags as origin has them, the way merge --release's gate reads its tag
// (release_tag, bin/lib/merge.sh): one `git ls-remote origin refs/tags/v*`, each tag's peeled ^{}
// commit taken over its tag object's. next's release and stage steps read it, so a tag that is only in
// this clone never counts, and next never offers a release that the gate would refuse. No local tag
// ref is written.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// OriginTagsWait bounds the read outside a report, as under swarm.sh _step, which the lead's Stop
	// hook runs: well under that hook's 45 s budget.
	OriginTagsWait = 10 * time.Second
	// originTagsKeep is how long a kept answer is read: NON_FIX_RETRY's age. release.yml tags the
	// bump commit when it publishes, without moving the base, so the age, not the base's SHA, lets a
	// new tag show.
	originTagsKeep = fixesRetry
	// originTagsFile is the kept answer's file under the project's .swarm/.
	originTagsFile = "origin-tags"
	// originTagsPattern is the refs the read asks origin for.
	originTagsPattern = "refs/tags/v*"
	// originTagsRef starts a tag's full ref name.
	originTagsRef = "refs/tags/"
	// originTagsPeeled ends the line ls-remote gives for an annotated tag's commit.
	originTagsPeeled = "^{}"
	// originTagsNoPrompt stops git from asking for a credential.
	originTagsNoPrompt = "GIT_TERMINAL_PROMPT=0"
	// originTagsSSHEnv names the ssh command git runs, and originTagsSSH is the one it runs by default.
	originTagsSSHEnv = "GIT_SSH_COMMAND"
	originTagsSSH    = "ssh"
	// originTagsBatch is what the read adds to the ssh command, so ssh fails rather than asks for a
	// passphrase or a host key.
	originTagsBatch = " -o BatchMode=yes"
	// originTagsScheme splits a URL's scheme from its host, ahead of any user and password.
	originTagsScheme = "://"
	// originTagsHeld starts the release-held: line for a read that failed.
	originTagsHeld = "release-held: origin's tags could not be read, so next names no release or stage from them: "
)

// originTagsSHA is an object name as ls-remote prints it: SHA-1's 40 hex digits, or SHA-256's 64.
var originTagsSHA = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// OriginTag is one tag origin has: its name past refs/tags/, and the commit git walks from, the peeled
// commit of an annotated tag.
type OriginTag struct{ Name, Commit string }

// ReadOriginTags is the one read of origin's tags: `git ls-remote origin refs/tags/v*` in dir, killed
// once bound passes, that never prompts: no credential prompt, and ssh in batch mode (originTagsBatchSSH).
// Each tag's peeled line (<name>^{}) gives its commit
// when there is one, so an annotated tag counts at its commit even when its tag object was never
// fetched. A bound that is not positive, a git that could not start, ran past bound or exited non-zero,
// and a line that is not <sha> TAB refs/tags/<name> are errors: then there is no answer.
func ReadOriginTags(repo iface.Repo, dir string, bound time.Duration) ([]OriginTag, error) {
	what := "git ls-remote origin " + originTagsPattern
	if bound <= 0 {
		return nil, errors.New(what + " had no time left before the report's deadline")
	}
	env := []string{originTagsNoPrompt, originTagsSSHEnv + "=" + originTagsBatchSSH(repo, dir, bound)}
	r, err := repo.Run(iface.GitCall{Dir: dir, Env: env, Bound: bound, Args: []string{"ls-remote", "origin", originTagsPattern}})
	switch {
	case err != nil:
		return nil, fmt.Errorf("%s could not start: %w", what, err)
	case r.TimedOut:
		return nil, fmt.Errorf("%s ran past %d s", what, int(bound.Round(time.Second)/time.Second))
	case r.Code != 0:
		return nil, fmt.Errorf("%s exited %d", what, r.Code)
	}
	tags, ok := originTagsParse(r.Stdout, "\t")
	if !ok {
		return nil, errors.New(what + " gave a line that is not <sha> TAB refs/tags/<name>")
	}
	return tags, nil
}

// originTagsBatchSSH is the ssh command the read hands git, as internal/report's BatchSSH makes it: the
// user's GIT_SSH_COMMAND, else dir's core.sshCommand (read within bound), else ssh, with
// originTagsBatch after it.
func originTagsBatchSSH(repo iface.Repo, dir string, bound time.Duration) string {
	ssh := os.Getenv(originTagsSSHEnv)
	if ssh == "" {
		r, err := repo.Run(iface.GitCall{Dir: dir, Bound: bound, Args: []string{"config", "core.sshCommand"}})
		if err == nil && !r.TimedOut && r.Code == 0 {
			ssh = strings.TrimSpace(r.Stdout)
		}
	}
	if ssh == "" {
		ssh = originTagsSSH
	}
	return ssh + originTagsBatch
}

// originTagsParse reads lines of "<sha><sep><ref>", the form ls-remote prints with a tab and the kept
// answer holds with a blank, in their order: one tag a name, a peeled line's commit over the other's.
// ok is false for any line of another form.
func originTagsParse(text, sep string) ([]OriginTag, bool) {
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil, true
	}
	var tags []OriginTag
	at := map[string]int{}
	peeled := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		sha, ref, cut := strings.Cut(line, sep)
		name, isTag := strings.CutPrefix(ref, originTagsRef)
		if !cut || !isTag || name == "" || !originTagsSHA.MatchString(sha) {
			return nil, false
		}
		name, peel := strings.CutSuffix(name, originTagsPeeled)
		i, seen := at[name]
		switch {
		case !seen:
			at[name] = len(tags)
			tags = append(tags, OriginTag{Name: name, Commit: sha})
		case peel || !peeled[name]:
			tags[i].Commit = sha
		}
		peeled[name] = peeled[name] || peel
	}
	return tags, true
}

// OriginTagCommit is the commit of origin's tag name in tags, and false when origin has no such tag.
func OriginTagCommit(tags []OriginTag, name string) (string, bool) {
	for _, t := range tags {
		if t.Name == name {
			return t.Commit, true
		}
	}
	return "", false
}

// OriginTagsHeld is the release-held: line next prints when origin's tags could not be read, naming
// the read that failed.
func OriginTagsHeld(err error) string {
	return originTagsHeld + err.Error()
}

// OriginTagRead is origin's tags as one run reads them, the release arm and the stage step alike. An
// answer is kept in .swarm/origin-tags, keyed on the origin URL (its user and password left out) and
// origin/<base>'s commit, and read from there for originTagsKeep after the file was written; its age
// is the file's time, so the file holds no clock. A failed read is never kept, so the next run reads
// again. Within one run, the first answer for a key, a failure too, is the answer, so two steps never
// make two reads.
type OriginTagRead struct {
	Repo       iface.Repo
	Store      iface.Store      // where the answer is kept; nil keeps none
	Clock      func() time.Time // the time now, for the kept answer's age and the report's deadline
	ProjectDir string           // the project's git root, where git runs and .swarm/ is
	// End is the report's deadline, the zero time outside a report. The read's bound is the time
	// left to it, else OriginTagsWait.
	End time.Time

	done bool
	key  originTagsKey
	tags []OriginTag
	err  error
}

// originTagsKey names one kept answer: the origin URL and origin/<base>'s commit.
type originTagsKey struct{ url, base string }

// Tags is origin's tags for a run on base: the run's first answer for the same key, else the kept
// answer while it is fresh, else ReadOriginTags. The error is a read that failed, or an origin URL or
// origin/<base> that git cannot read: there is then no answer, and a caller names no step from it.
func (o *OriginTagRead) Tags(base string) ([]OriginTag, error) {
	key, err := o.keyFor(base)
	if err != nil {
		return nil, err
	}
	if o.done && o.key == key {
		return o.tags, o.err
	}
	tags, ok := o.kept(key)
	if !ok {
		tags, err = ReadOriginTags(o.Repo, o.ProjectDir, o.bound())
		if err == nil {
			o.keep(key, tags)
		}
	}
	o.done, o.key, o.tags, o.err = true, key, tags, err
	return tags, err
}

// keyFor is the kept answer's key for base: `git remote get-url origin`, with any user and password
// left out, and origin/<base>'s commit.
func (o *OriginTagRead) keyFor(base string) (originTagsKey, error) {
	url, ok := o.git("remote", "get-url", "origin")
	if !ok {
		return originTagsKey{}, errors.New(fixesNoOrigin)
	}
	sha, ok := o.git("rev-parse", "-q", "--verify", fixesOriginRef+base+"^{commit}")
	if !ok {
		return originTagsKey{}, errors.New("git cannot read " + fixesOriginRef + base + "'s commit")
	}
	return originTagsKey{url: originTagsURL(url), base: sha}, nil
}

// git runs a local git call within gitBound: its stdout with the trailing newlines off, and ok only
// when git answered and exited 0.
func (o *OriginTagRead) git(args ...string) (string, bool) {
	r, err := o.Repo.Run(iface.GitCall{Dir: o.ProjectDir, Bound: gitBound, Args: args})
	if err != nil || r.TimedOut || r.Code != 0 {
		return "", false
	}
	return strings.TrimRight(r.Stdout, "\n"), true
}

// originTagsURL is url with the user and password after a scheme's :// left out, so a token in an
// https origin never reaches the kept file. A URL with no scheme, such as git@host:o/r, is kept whole.
func originTagsURL(url string) string {
	scheme, rest, ok := strings.Cut(url, originTagsScheme)
	if !ok {
		return url
	}
	host, path, slash := strings.Cut(rest, "/")
	if i := strings.LastIndexByte(host, '@'); i >= 0 {
		host = host[i+1:]
	}
	if slash {
		return scheme + originTagsScheme + host + "/" + path
	}
	return scheme + originTagsScheme + host
}

// bound is the read's bound: the time left to End under a report, else OriginTagsWait. With End set
// and no clock to tell how far it is, it is 0, so the read is cut at once.
func (o *OriginTagRead) bound() time.Duration {
	if o.End.IsZero() {
		return OriginTagsWait
	}
	if o.Clock == nil {
		return 0
	}
	return o.End.Sub(o.Clock())
}

// path is the kept answer's file.
func (o *OriginTagRead) path() string {
	return filepath.Join(o.ProjectDir, fixesSwarmDir, originTagsFile)
}

// kept is the kept answer for key while it is fresh: a regular file written under originTagsKeep ago
// and not ahead of the clock, whose first two lines are key's URL and commit and whose every other
// line is "<sha> refs/tags/<name>". Anything else, or no store or clock, is no answer.
func (o *OriginTagRead) kept(key originTagsKey) ([]OriginTag, bool) {
	if o.Store == nil || o.Clock == nil {
		return nil, false
	}
	info, err := o.Store.Stat(o.path())
	if err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	if age := o.Clock().Sub(info.ModTime()); age < 0 || age >= originTagsKeep {
		return nil, false
	}
	b, err := o.Store.ReadFile(o.path())
	if err != nil {
		return nil, false
	}
	url, rest, ok := strings.Cut(string(b), "\n")
	if !ok || url != key.url {
		return nil, false
	}
	base, rest, ok := strings.Cut(rest, "\n")
	if !ok || base != key.base {
		return nil, false
	}
	return originTagsParse(rest, " ")
}

// keep writes tags for key to the kept file, through a temp file renamed over it, so a reader never
// sees half of one. With no store, no .swarm/ folder, or a URL holding a newline, nothing is written,
// and a write that fails is no error: the next run reads origin again.
func (o *OriginTagRead) keep(key originTagsKey, tags []OriginTag) {
	if o.Store == nil || strings.Contains(key.url, "\n") {
		return
	}
	if info, err := o.Store.Stat(filepath.Join(o.ProjectDir, fixesSwarmDir)); err != nil || !info.IsDir() {
		return
	}
	var b strings.Builder
	b.WriteString(key.url + "\n" + key.base + "\n")
	for _, t := range tags {
		b.WriteString(t.Commit + " " + originTagsRef + t.Name + "\n")
	}
	_ = o.Store.WriteAtomic(o.path(), []byte(b.String()))
}
