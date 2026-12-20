package main

// The heads pass's open-PR and base reads run here: bin/lib/lifecycle.sh's open_story_prs,
// lead_bases and lead_nwo, whose rules are internal/prqueue's (repos.go and bases.go). bash keeps
// the run's memory in four variables (LEAD_REPOS, LEAD_PRS_FAILS, LEAD_BASE_OF and LEAD_BASE_FAILS),
// so each entry reads it on stdin and prints it back (prqueue.Memory). stdin is the memory's four
// values, each after the one before by a 0x1e byte, then that byte and the entry's input with one
// newline after it, as a bash here-string gives it. The memory comes first, as no value of it holds
// the byte, so an input that holds one is still read whole. The entry prints its own output, then
// the memory, each value after the byte; bash's lead_exchange takes the memory from the end. An
// entry that fails prints no memory, and bash then keeps its own.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/prqueue"
)

// The entries' usage lines, each naming its arguments and its stdin.
const (
	leadBasesStdinUsage = ", with the run's memory, a 0x1e byte and its input on stdin"
	leadBasesOpenUsage  = "_open-story-prs takes <wait seconds> <warn after>" + leadBasesStdinUsage + " (stories_fm repo's lines)"
	leadBasesBasesUsage = "_lead-bases takes <wait seconds> <warn after> <head wait seconds> <ci wait seconds> <bases file>" +
		leadBasesStdinUsage + " (red_mains' rows)"
	leadBasesNwoUsage = "_lead-nwo takes <wait seconds> <name>" + leadBasesStdinUsage + " (none)"
)

// How many arguments each entry takes.
const (
	leadBasesOpenArgs  = 2
	leadBasesBasesArgs = 5
	leadBasesNwoArgs   = 2
)

// leadBasesStdinValues is how many values stdin holds: the memory's four, then the input.
const leadBasesStdinValues = 5

// leadBasesReadsForm is the bridge's form that answers the reads still in bash (lead_reads.go).
const leadBasesReadsForm = "_lead-reads"

// errLeadBasesStdin is a stdin that is not the memory's four values and an input.
var errLeadBasesStdin = errors.New("stdin is not the run's memory's four values and an input, each after a 0x1e byte")

// leadBasesHost is the gh every entry here reads through: in a process group of its own, which the end of
// a read's bound kills whole, as bash's within killed every gh these reads started and all it ran.
var leadBasesHost = gh.Host{Group: true}

func init() {
	// wait --lead's heads pass (lead_wake in bin/lib/lifecycle.sh) runs _open-story-prs and _lead-bases
	// through their bash wrappers. No bash runs _lead-nwo: _fix-main (fix_main.go) asks Nwo in process.
	register("_open-story-prs", entry{needsFrame: true, run: func(c *call) int { return leadBasesOpen(c, leadBasesHost, git.Repo{}) }})
	register("_lead-bases", entry{needsFrame: true, run: func(c *call) int { return leadBasesBases(c, leadBasesHost, git.Repo{}) }})
	register("_lead-nwo", entry{needsFrame: true, run: func(c *call) int { return leadBasesNwo(c, leadBasesHost, git.Repo{}) }})
}

// leadBasesOpen is the _open-story-prs entry, `<wait seconds> <warn after>`: open_story_prs
// (prqueue's OpenStoryPRs) over the stories on stdin, `stories_fm repo`'s lines, with each gh read
// bounded by <wait seconds> (LEAD_PRS_WAIT) and a repo's warning at <warn after> failed passes in a
// row (LEAD_PRS_WARN_AFTER), on stderr. It prints the lines bash writes to LEAD_PRS, then the memory,
// and exits 0. Bad arguments or a stdin it cannot read exit exitUsage, and printing that fails exits
// 1; either prints no memory.
func leadBasesOpen(c *call, host iface.CodeHost, repo iface.Repo) int {
	if len(c.args) != leadBasesOpenArgs {
		return c.die(exitUsage, leadBasesOpenUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	r, err := leadBasesRepoReads(c, host, repo, c.args[0], c.args[1])
	if err != nil {
		return c.die(exitUsage, leadBasesOpenUsage+": "+err.Error())
	}
	m, stories, err := leadBasesStdin(c.stdin)
	if err != nil {
		return c.die(exitUsage, "_open-story-prs: "+err.Error())
	}
	// The rows first: they change the memory that is printed after them.
	rows := r.OpenStoryPRs(&m, stories)
	return leadBasesPrint(c, "_open-story-prs", m, []byte(rows))
}

// leadBasesBases is the _lead-bases entry, `<wait seconds> <warn after> <head wait seconds> <ci wait
// seconds> <bases file>`: lead_bases (prqueue's Bases) over red_mains' rows on stdin. A repo's name is
// read within <wait seconds> (LEAD_PRS_WAIT), a base and its head within <head wait seconds>
// (BASE_HEAD_WAIT), and its CI within <ci wait seconds> (BASE_CI_WAIT); a base's warning comes at <warn
// after> failed passes in a row (LEAD_PRS_WARN_AFTER), on stderr. It writes <bases file> (LEAD_BASES)
// through <bases file>.new and prints only the memory. A red line's checks are read through the bridge
// (`_lead-reads red-checks`), and so is a red main's clear (`_lead-reads clear-red`), whose answer is
// dropped, as lead_bases dropped clear_red_main's. When a red-checks read fails, the pass's file never
// replaces <bases file> (leadBasesStore), and the entry exits 1 with no memory, as it does when the
// file cannot be written. Bad arguments or a stdin it cannot read exit exitUsage.
func leadBasesBases(c *call, host iface.CodeHost, repo iface.Repo) int {
	if len(c.args) != leadBasesBasesArgs {
		return c.die(exitUsage, leadBasesBasesUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	rr, err := leadBasesRepoReads(c, host, repo, c.args[0], c.args[1])
	if err != nil {
		return c.die(exitUsage, leadBasesBasesUsage+": "+err.Error())
	}
	headWait, err := leadBasesSeconds(c.args[2])
	if err != nil {
		return c.die(exitUsage, leadBasesBasesUsage+": "+err.Error())
	}
	ciWait, err := leadBasesSeconds(c.args[3])
	if err != nil {
		return c.die(exitUsage, leadBasesBasesUsage+": "+err.Error())
	}
	file := c.args[4] // outcome-scan: ok the fifth argument, the bases file, not events.tsv's column
	if file == "" {
		return c.die(exitUsage, leadBasesBasesUsage+": <bases file> is empty")
	}
	m, reds, err := leadBasesStdin(c.stdin)
	if err != nil {
		return c.die(exitUsage, "_lead-bases: "+err.Error())
	}
	var failed error
	reads := leadBasesRunner(c)
	rr.Store = leadBasesStore{Store: c.store, file: file, failed: &failed}
	r := prqueue.BaseReads{
		RepoReads: rr, Gate: ciGateDeps(c), HeadWait: headWait, CIWait: ciWait,
		Branches: c.frame.setting(baseBranchesKey), BasesFile: file, Now: clock.Real,
		RedChecks: func(first string) string {
			got, err := leadReadsRedChecks(reads, []string{first})
			if err != nil {
				failed = errors.Join(failed, err)
				return ""
			}
			return got[0]
		},
		ClearRed: func(key, sha, why string) { _, _ = leadReadsClearRed(reads, key, sha, why) },
	}
	if err := r.Bases(&m, reds); err != nil {
		return c.die(1, "_lead-bases: "+err.Error()+"; "+file+" stands as the last pass left it")
	}
	return leadBasesPrint(c, "_lead-bases", m, nil)
}

// leadBasesNwo is the _lead-nwo entry, `<wait seconds> <name>`: lead_nwo (prqueue's Nwo), the
// owner/repo of the repo a story names (<name>, `.` for the project's own), from the memory or one gh
// read within <wait seconds> (LEAD_PRS_WAIT). It prints the owner/repo, "" when there is none, then
// the memory, and exits Nwo's code: 0 found, 1 when gh fails or names no owner/repo, 2 for a repo with
// no clone or no origin. bash counts that code only when the memory comes back after it, since a bad
// argument or a stdin it cannot read exits exitUsage, which is 2 too, and prints no memory.
func leadBasesNwo(c *call, host iface.CodeHost, repo iface.Repo) int {
	if len(c.args) != leadBasesNwoArgs {
		return c.die(exitUsage, leadBasesNwoUsage+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	r, err := leadBasesRepoReads(c, host, repo, c.args[0], "0")
	if err != nil {
		return c.die(exitUsage, leadBasesNwoUsage+": "+err.Error())
	}
	m, in, err := leadBasesStdin(c.stdin)
	if err == nil && in != "" {
		err = errors.New("_lead-nwo takes no input after the memory")
	}
	if err != nil {
		return c.die(exitUsage, "_lead-nwo: "+err.Error())
	}
	nwo, code := r.Nwo(&m, c.args[1])
	if rc := leadBasesPrint(c, "_lead-nwo", m, []byte(nwo)); rc != 0 {
		return rc
	}
	return code
}

// leadBasesRepoReads is what Nwo and OpenStoryPRs read through: the code host and git given, the
// call's store and stderr, the frame's project and repos_dir, wait as a gh read's bound and warn as
// the failed passes after which a repo warns. A wait or warn bash cannot have meant is an error.
func leadBasesRepoReads(c *call, host iface.CodeHost, repo iface.Repo, wait, warn string) (prqueue.RepoReads, error) {
	w, err := leadBasesSeconds(wait)
	if err != nil {
		return prqueue.RepoReads{}, err
	}
	n, err := strconv.Atoi(warn)
	if err != nil || n < 0 {
		return prqueue.RepoReads{}, fmt.Errorf("<warn after> is not a count of passes: %q", warn)
	}
	return prqueue.RepoReads{Host: host, Repo: repo, Store: c.store, Project: c.frame.project,
		ReposDir: c.frame.setting(reposDirKey), Wait: w, WarnAfter: n, Stderr: c.stderr}, nil
}

// leadBasesSeconds is a bound in seconds as bash's within takes it: a number, a fraction too. prqueue
// floors a bound under a second at a second, as within does.
func leadBasesSeconds(s string) (time.Duration, error) {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || math.Abs(f) > math.MaxInt64/float64(time.Second) {
		return 0, fmt.Errorf("a wait is not a number of seconds: %q", s)
	}
	return time.Duration(f * float64(time.Second)), nil
}

// leadBasesStdin reads stdin: the memory's four values, then the input with the one newline a
// here-string adds after it taken off. A stdin with fewer than five values is errLeadBasesStdin.
func leadBasesStdin(r io.Reader) (prqueue.Memory, string, error) {
	if r == nil {
		return prqueue.Memory{}, "", errLeadBasesStdin
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return prqueue.Memory{}, "", fmt.Errorf("reading stdin: %w", err)
	}
	v := bytes.SplitN(b, []byte{prqueue.RunSep}, leadBasesStdinValues)
	if len(v) != leadBasesStdinValues {
		return prqueue.Memory{}, "", errLeadBasesStdin
	}
	m, err := prqueue.ReadMemory(bytes.NewReader(bytes.Join(v[:leadBasesStdinValues-1], []byte{prqueue.RunSep})))
	if err != nil {
		return prqueue.Memory{}, "", err
	}
	return m, strings.TrimSuffix(string(v[leadBasesStdinValues-1]), "\n"), nil // outcome-scan: ok stdin's fifth value, not events.tsv's column
}

// leadBasesPrint prints out and then the memory, and gives 0, or 1 with name's line when that fails.
func leadBasesPrint(c *call, name string, m prqueue.Memory, out []byte) int {
	if err := m.Write(c.stdout, out); err != nil {
		return c.die(1, name+": printing the run's memory: "+err.Error())
	}
	return 0
}

// leadBasesRunner starts `_lead-reads <args...>` through the bridge, with its own stdin and stdout,
// as lead_reads.go's funcs ask it: the call's frame, with no die or fields file, which are the
// entry's own, so a read that fails leaves no outcome line for the run.
func leadBasesRunner(c *call) leadReadsRunner {
	return func(stdin io.Reader, stdout io.Writer, args ...string) int {
		sub := *c
		sub.args, sub.stdin = nil, stdin
		sub.frame.dieFile, sub.frame.fieldsFile = "", ""
		return sub.swarm(stdout, leadBasesReadsForm, args...)
	}
}

// leadBasesStore is the store _lead-bases' pass writes through: the call's own, except that once a
// read of the pass has failed (failed), its rename of the pass's file over file removes the pass's
// file and fails, so file stands as the last pass left it and no line of this pass lands with its
// red checks unread.
type leadBasesStore struct {
	iface.Store
	file   string
	failed *error
}

// Rename is the store's, but for the pass's last rename once a read has failed.
func (s leadBasesStore) Rename(oldpath, newpath string) error {
	if *s.failed != nil && newpath == s.file {
		// The read's error is what the entry reports; a pass's file left behind is rewritten next pass.
		_ = s.Store.Remove(oldpath)
		return fmt.Errorf("a read of the red checks failed: %w", *s.failed)
	}
	return s.Store.Rename(oldpath, newpath)
}
