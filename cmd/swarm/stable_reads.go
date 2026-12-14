package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/plugin"
)

// swarm.sh stable's reads. Each is a function that gives the raw answer of its gh, git or bash calls,
// or a *stableReadsError that names the read. Nothing calls them yet: the stable entry will, and
// internal/stable reads and judges what they give. Each input is checked before any call is built: a
// tag is v<major>.<minor>.<patch>, a commit is 40 lowercase hex, a file name is plain, and the repo is
// the plugin's own owner/name. Every gh api call is a GET with no fields, the only other gh calls are
// release download and attestation verify, and the only git call is ls-remote, so no read changes
// anything on GitHub.

// stableReadsHost is the host every call names, so GH_HOST cannot send one to another host.
const stableReadsHost = "github.com"

// The deadline each call gets, made where the call is made. Nothing in gh bounds a call
// (bin/lib/binary.sh's BINARY_ATTEST_SECONDS says why), so a network that drops packets would hold
// a call with none for ever.
const (
	// stableReadsCallBound bounds one gh api read, one gh attestation verify and git ls-remote, as
	// BINARY_ATTEST_SECONDS bounds binary_attest's gh calls.
	stableReadsCallBound = 60 * time.Second
	// stableReadsDownloadBound bounds the download of one release file, a binary of some 10 MB.
	stableReadsDownloadBound = 5 * time.Minute
	// stableReadsContractBound bounds scripts/build.sh --list, which prints its lines and builds nothing.
	stableReadsContractBound = 10 * time.Second
)

// stableReadsSourceRef is the ref a release binary's build must have run from, bin/lib/binary.sh's
// BINARY_SOURCE_REF: release.yml runs on a push to main.
const stableReadsSourceRef = "refs/heads/main"

// The refs Refs asks git ls-remote for: the two branches, then the tag's ref and its peeled form,
// which names the commit an annotated tag points at.
const (
	stableReadsStableRef     = "refs/heads/stable"
	stableReadsPrereleaseRef = "refs/heads/prerelease"
	stableReadsTagPrefix     = "refs/tags/"
	stableReadsPeeled        = "^{}"
)

// stableReadsGitEnv keeps git from asking for a login on the terminal, so a repo that needs one fails
// at once and not at the deadline.
const stableReadsGitEnv = "GIT_TERMINAL_PROMPT=0"

// Where Files' temp folder goes: TMPDIR, or /tmp when that is unset or empty, as mktemp's
// "${TMPDIR:-/tmp}" does. The folder is named swarm-stable.<pid>.<n>, for the first n of
// stableReadsDirTries whose mkdir finds nothing there.
const (
	stableReadsTmpEnv     = "TMPDIR"
	stableReadsTmpDefault = "/tmp"
	stableReadsDirPrefix  = "swarm-stable."
	stableReadsDirTries   = 100
)

// stableReadsRulesetsPage is the page size Rulesets asks for: 100, the most GitHub's list of a repo's
// rulesets gives on a page, where it gives 30 unasked.
const stableReadsRulesetsPage = 100

// stableReadsWhyMax is how many bytes of a program's first stderr line an error quotes.
const stableReadsWhyMax = 200

var (
	// stableReadsTagRE is a release tag. Go's $ ends the text, never a line, so a tag with a LF fails.
	stableReadsTagRE = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
	// stableReadsCommitRE is a commit as GitHub's API gives it, bin/lib/binary.sh's BINARY_COMMIT_RE.
	stableReadsCommitRE = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// stableReadsNameRE is a release file's name, bin/lib/binary.sh's BINARY_NAME_RE. gh's --pattern is
	// a glob, so a name with *, ? or [ could fetch more than one file, and a / could name a file
	// outside the folder.
	stableReadsNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	// stableReadsPartRE is one part of the repo's owner/name, or of the signer workflow's path.
	stableReadsPartRE = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

// stableReadsError is a read's error. Read names the read, mostly as the call it makes, and Why says
// what went wrong. Err is what it wraps, such as context.DeadlineExceeded for a call its deadline
// cut, or nil.
type stableReadsError struct {
	Read, Why string
	Err       error
}

func (e *stableReadsError) Error() string { return e.Read + ": " + e.Why }

func (e *stableReadsError) Unwrap() error { return e.Err }

// stableReads makes the reads for the plugin's repo. gh runs every gh call; git runs ls-remote, in
// project; store runs the contract and holds Files' temp folder. The caller that wires them in gives
// gh and git the stop of its own signals, as gh.Host{Group: true} and git.Repo{Stop: ...} take it:
// each call's deadline is made here.
type stableReads struct {
	gh    iface.CodeHost
	git   iface.Repo
	store iface.StableStore
	root  string // the plugin root: its scripts/build.sh is the contract
	repo  string // the plugin's repo, owner/name
	// project is the folder git runs in, tmp the folder Files' temp folder goes in, and pid this
	// process's id, which names that folder.
	project, tmp string
	pid          int
}

// stableReadsFiles is what Files gave for one release.
type stableReadsFiles struct {
	// Sums maps each file Files downloaded, by its name, to its sha256 in lowercase hex.
	Sums map[string]string
	// Checksums is the checksum file's bytes.
	Checksums []byte
	// Attestations maps each binary, by its name, to what gh attestation verify --format json printed.
	Attestations map[string][]byte
}

// stableReadsFrom gives the reads for the plugin c's frame names: its root (SWARMDEV_HOME), the repo its
// plugin.json names (internal/plugin's Repo, the one bin/lib/binary.sh's binary_repo names too), the
// project git runs in, TMPDIR and this process's id. A frame with no home, a plugin.json that cannot
// be read or names no GitHub repo, and a repo that is not owner/name of [A-Za-z0-9._-] are errors.
func stableReadsFrom(c *call, gh iface.CodeHost, git iface.Repo, st iface.StableStore) (stableReads, error) {
	const read = "the plugin's repo"
	if c.frame.home == "" {
		return stableReads{}, &stableReadsError{Read: read, Why: "the frame names no plugin root (SWARMDEV_HOME)"}
	}
	path := filepath.Join(c.frame.home, readerPluginJSON)
	data, err := st.ReadFile(path)
	if err != nil {
		return stableReads{}, &stableReadsError{Read: read, Why: path + " cannot be read: " + err.Error(), Err: err}
	}
	repo, ok := plugin.Repo(data)
	if !ok {
		return stableReads{}, &stableReadsError{Read: read, Why: path + " names no GitHub repo"}
	}
	if !stableReadsPath(repo, 2) {
		return stableReads{}, &stableReadsError{Read: read, Why: path + " names " + strconv.Quote(repo) + ", not owner/name of [A-Za-z0-9._-]"}
	}
	tmp := os.Getenv(stableReadsTmpEnv)
	if tmp == "" {
		tmp = stableReadsTmpDefault
	}
	return stableReads{gh: gh, git: git, store: st, root: c.frame.home, repo: repo,
		project: c.frame.project, tmp: tmp, pid: os.Getpid()}, nil
}

// Contract is the release contract: what bash <root>/scripts/build.sh --list printed, as
// bin/lib/binary.sh's binary_fetch_steps runs it.
func (r stableReads) Contract() ([]byte, error) {
	out, err := r.store.ReleaseContract(r.root, stableReadsContractBound)
	if err != nil {
		return nil, &stableReadsError{Read: "the release contract", Why: err.Error(), Err: err}
	}
	return out, nil
}

// Release is gh api's answer for the release at tag.
func (r stableReads) Release(ctx context.Context, tag string) ([]byte, error) {
	const endpoint = "repos/<repo>/releases/tags/<tag>"
	if err := stableReadsTag("gh api "+endpoint, tag); err != nil {
		return nil, err
	}
	return r.api(ctx, "repos/"+r.repo+"/releases/tags/"+tag)
}

// Rulesets is gh api's answer for the repo's rulesets, on one page of the most GitHub gives. An answer
// that fills that page is an error, as more rulesets may be on the next: a ruleset named locked there
// would go unseen, and so would a second one. An answer that is no JSON list is given as it is, for
// its parser to refuse.
func (r stableReads) Rulesets(ctx context.Context) ([]byte, error) {
	endpoint := "repos/" + r.repo + "/rulesets?per_page=" + strconv.Itoa(stableReadsRulesetsPage)
	out, err := r.api(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	var list []json.RawMessage
	if json.Unmarshal(out, &list) == nil && len(list) >= stableReadsRulesetsPage {
		return nil, &stableReadsError{Read: "gh api " + endpoint, Why: "it lists " + strconv.Itoa(len(list)) + " rulesets, a full page, so more may be on a page not read"}
	}
	return out, nil
}

// Compare is gh api's answer for the compare of commit with stable, two commits.
func (r stableReads) Compare(ctx context.Context, stable, commit string) ([]byte, error) {
	const read = "gh api repos/<repo>/compare/<stable>...<commit>"
	for _, c := range []string{stable, commit} {
		if !stableReadsCommitRE.MatchString(c) {
			return nil, &stableReadsError{Read: read, Why: strconv.Quote(c) + " is not a commit of 40 lowercase hex, so no call was made"}
		}
	}
	return r.api(ctx, "repos/"+r.repo+"/compare/"+stable+"..."+commit)
}

// Refs is git ls-remote's answer for stable, prerelease, the tag and the tag peeled, from the repo's
// URL on github.com.
func (r stableReads) Refs(tag string) ([]byte, error) {
	url := "https://" + stableReadsHost + "/" + r.repo + ".git"
	read := "git ls-remote " + url
	if err := stableReadsTag(read, tag); err != nil {
		return nil, err
	}
	ref := stableReadsTagPrefix + tag
	res, err := r.git.Run(iface.GitCall{Dir: r.project, Env: []string{stableReadsGitEnv}, Bound: stableReadsCallBound,
		Args: []string{"ls-remote", url, stableReadsStableRef, stableReadsPrereleaseRef, ref, ref + stableReadsPeeled}})
	switch {
	case err != nil:
		return nil, &stableReadsError{Read: read, Why: "git could not start: " + err.Error(), Err: err}
	case res.TimedOut:
		return nil, stableReadsCut(read, stableReadsCallBound, nil)
	case res.Code < 0:
		return nil, &stableReadsError{Read: read, Why: "git was killed by signal " + strconv.Itoa(-res.Code)}
	case res.Code != 0:
		return nil, &stableReadsError{Read: read, Why: "git exited " + strconv.Itoa(res.Code) + stableReadsWhy([]byte(res.Stderr))}
	}
	return []byte(res.Stdout), nil
}

// Files downloads tag's release files into a temp folder, one gh release download each: each binary
// in assets and the checksum file sums, the names the contract gives. It gives each file's sha256
// and the checksum file's bytes. Then it runs gh attestation verify on each binary, as
// bin/lib/binary.sh's binary_attested_at does: built in the repo on github.com, signed by its workflow
// at signer (the contract's signer line), run from refs/heads/main. It stops at the first call that
// fails. The folder is made through the store at 0700 under TMPDIR, and removed before Files returns,
// on every path.
func (r stableReads) Files(ctx context.Context, tag string, assets []string, sums, signer string) (got stableReadsFiles, err error) {
	names := append(append([]string{}, assets...), sums)
	if err := stableReadsFilesCheck(tag, names, signer); err != nil {
		return stableReadsFiles{}, err
	}
	dir, err := r.tempDir()
	if err != nil {
		return stableReadsFiles{}, err
	}
	defer func() {
		if rerr := r.store.RemoveAll(dir); rerr != nil {
			got, err = stableReadsFiles{}, errors.Join(err, &stableReadsError{Read: "the temp folder " + dir, Why: "it could not be removed: " + rerr.Error(), Err: rerr})
		}
	}()
	got = stableReadsFiles{Sums: map[string]string{}, Attestations: map[string][]byte{}}
	for _, name := range names {
		data, err := r.download(ctx, dir, tag, name)
		if err != nil {
			return stableReadsFiles{}, err
		}
		sum := sha256.Sum256(data)
		got.Sums[name] = hex.EncodeToString(sum[:])
		if name == sums {
			got.Checksums = data
		}
	}
	workflow := stableReadsHost + "/" + r.repo + "/" + signer
	for _, name := range assets {
		out, err := r.run(ctx, stableReadsCallBound, "gh attestation verify "+name, "attestation", "verify", filepath.Join(dir, name),
			"--hostname", stableReadsHost, "--repo", r.repo, "--signer-workflow", workflow, "--source-ref", stableReadsSourceRef, "--format", "json")
		if err != nil {
			return stableReadsFiles{}, err
		}
		got.Attestations[name] = out
	}
	return got, nil
}

// download runs gh release download for the one file name of tag's release into dir, and gives its
// bytes. --repo names the host, as bin/lib/binary.sh's binary_download's does, since release download
// has no --hostname.
func (r stableReads) download(ctx context.Context, dir, tag, name string) ([]byte, error) {
	read := "gh release download " + tag + " " + name
	if _, err := r.run(ctx, stableReadsDownloadBound, read, "release", "download", tag,
		"--repo", stableReadsHost+"/"+r.repo, "--pattern", name, "--dir", dir); err != nil {
		return nil, err
	}
	data, err := r.store.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return nil, &stableReadsError{Read: read, Why: "it left no " + name + " in " + dir + ": " + err.Error(), Err: err}
	}
	return data, nil
}

// api runs one gh api GET of endpoint on github.com, with no fields.
func (r stableReads) api(ctx context.Context, endpoint string) ([]byte, error) {
	return r.run(ctx, stableReadsCallBound, "gh api "+endpoint, "api", "--hostname", stableReadsHost, "--method", "GET", endpoint)
}

// run makes one gh call with args under a deadline of bound from now, made here inside ctx, and gives
// its stdout. Its error names read: for a gh that could not start, that the deadline or ctx cut short,
// that a signal killed, or that exited non-zero, with its first stderr line quoted.
func (r stableReads) run(ctx context.Context, bound time.Duration, read string, args ...string) ([]byte, error) {
	call, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	res := r.gh.Run(call, args...)
	switch {
	case res.NoStart != nil:
		return nil, &stableReadsError{Read: read, Why: "gh could not start: " + res.NoStart.Error(), Err: res.NoStart}
	case res.CutShort:
		return nil, stableReadsCut(read, bound, call.Err())
	case res.Signal != 0:
		return nil, &stableReadsError{Read: read, Why: "gh was killed by signal " + strconv.Itoa(res.Signal)}
	case res.Exit != 0:
		return nil, &stableReadsError{Read: read, Why: "gh exited " + strconv.Itoa(res.Exit) + stableReadsWhy(res.Stderr)}
	}
	return res.Stdout, nil
}

// tempDir makes Files' folder under tmp through the store's CreatePrivateDir, at 0700 from its first
// moment: swarm-stable.<pid>.<n>, for the first n whose mkdir finds nothing there. So no other user
// can put a file in it, and it never takes another run's folder, or one a killed run left, which
// could hold files this run did not download. tmp must be an absolute path, so the files' paths,
// which go to gh as arguments, never start with a -.
func (r stableReads) tempDir() (string, error) {
	const read = "the temp folder"
	if !filepath.IsAbs(r.tmp) {
		return "", &stableReadsError{Read: read, Why: stableReadsTmpEnv + " is " + strconv.Quote(r.tmp) + ", not an absolute path, so nothing was downloaded"}
	}
	for n := range stableReadsDirTries {
		dir := filepath.Join(r.tmp, stableReadsDirPrefix+strconv.Itoa(r.pid)+"."+strconv.Itoa(n))
		err := r.store.CreatePrivateDir(dir)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", &stableReadsError{Read: read + " " + dir, Why: "it could not be made at 0700: " + err.Error(), Err: err}
		}
		return dir, nil
	}
	return "", &stableReadsError{Read: read, Why: "every name " + stableReadsDirPrefix + strconv.Itoa(r.pid) + ".<n> under " + r.tmp + " is taken, so nothing was downloaded"}
}

// stableReadsFilesCheck checks Files' inputs before any call: the tag, each file name (plain, and
// none twice), and the signer, a path in the repo. An empty signer matters most: an older gh would read
// github.com/<repo>/ as a prefix that every workflow in the repo matches (bin/lib/binary.sh's
// binary_attest says so).
func stableReadsFilesCheck(tag string, names []string, signer string) error {
	const read = "gh release download <tag>"
	if err := stableReadsTag(read, tag); err != nil {
		return err
	}
	if len(names) < 2 {
		return &stableReadsError{Read: read, Why: "no binary was named, so nothing was downloaded"}
	}
	seen := map[string]bool{}
	for _, name := range names {
		if !stableReadsNameRE.MatchString(name) {
			return &stableReadsError{Read: read, Why: "the file name " + strconv.Quote(name) + " is not a plain name, so nothing was downloaded"}
		}
		if seen[name] {
			return &stableReadsError{Read: read, Why: "the file name " + strconv.Quote(name) + " is named twice, so nothing was downloaded"}
		}
		seen[name] = true
	}
	if !stableReadsPath(signer, 0) {
		return &stableReadsError{Read: "gh attestation verify", Why: "the signer workflow " + strconv.Quote(signer) + " is not a path in the repo, so nothing was downloaded"}
	}
	return nil
}

// stableReadsTag gives read's error for a tag that is not v<major>.<minor>.<patch>, or nil.
func stableReadsTag(read, tag string) error {
	if stableReadsTagRE.MatchString(tag) {
		return nil
	}
	return &stableReadsError{Read: read, Why: "the tag " + strconv.Quote(tag) + " is not v<major>.<minor>.<patch>, so no call was made"}
}

// stableReadsPath reports whether p is a path of /-separated parts of [A-Za-z0-9._-], none of them . or
// .., with exactly parts parts, or with any number when parts is 0.
func stableReadsPath(p string, parts int) bool {
	split := strings.Split(p, "/")
	if parts != 0 && len(split) != parts {
		return false
	}
	for _, part := range split {
		if !stableReadsPartRE.MatchString(part) || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// stableReadsCut is read's error for a call cut short: by its deadline of bound, or, when err is
// context.Canceled, by the caller's stop.
func stableReadsCut(read string, bound time.Duration, err error) error {
	if errors.Is(err, context.Canceled) {
		return &stableReadsError{Read: read, Why: "it was stopped before it answered", Err: err}
	}
	return &stableReadsError{Read: read, Why: "no answer within " + strconv.Itoa(int(bound/time.Second)) + " s", Err: context.DeadlineExceeded}
}

// stableReadsWhy is ": " and stderr's first line that is not blank, quoted with its control bytes
// escaped and cut to stableReadsWhyMax bytes, or "" when every line is blank.
func stableReadsWhy(stderr []byte) string {
	for line := range bytes.SplitSeq(stderr, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		if len(line) > stableReadsWhyMax {
			line = line[:stableReadsWhyMax]
		}
		return ": " + strconv.Quote(string(line))
	}
	return ""
}
