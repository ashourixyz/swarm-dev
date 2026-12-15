package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/stable"
)

// stableEntry is the entry's name: swarm.sh stable, which bin/swarm.sh's dispatch runs in the binary
// through its marker bin/ported/stable.
const stableEntry = "stable"

// stableUsage is the line a wrong number of arguments dies with.
const stableUsage = "usage: swarm.sh stable [--after] <tag>"

// stableAfterFlag asks for the check after the three commands have run.
const stableAfterFlag = "--after"

// The entry's exits: 0 on a pass, 1 with a miss, and 2, as exitUsage is, for a bad argument, a read
// that failed or was cut, or an answer the rules refuse.
const (
	stableMissed = 1
	stableFailed = exitUsage
)

// stableUploaded is a release asset's state once its upload has ended. Files downloads only those: a
// file still uploading, or not in the release, is the rules' miss to name, not a failed download.
const stableUploaded = "uploaded"

// The two args that start gh attestation verify, the call stableVerifyHost watches.
var stableVerifyArgs = []string{"attestation", "verify"}

// stableDeps is what the entry runs on: gh, the git its stop's context gives, the store, and the
// signal catch with the exit it calls, which a test swaps for its own.
type stableDeps struct {
	gh    iface.CodeHost
	git   func(stop context.Context) iface.Repo
	store iface.StableStore
	catch func(parent context.Context, cleanup func(), exit func(int)) (context.Context, func())
	exit  func(int)
}

func init() {
	register(stableEntry, entry{needsFrame: true, run: func(c *call) int {
		return stableRun(c, stableDeps{
			gh:    gh.Host{Group: true},
			git:   func(stop context.Context) iface.Repo { return git.Repo{Group: true, Stop: stop} },
			store: store.Files{},
			catch: signalsReportCatch,
			exit:  os.Exit,
		})
	}})
}

// stableRun is `swarm.sh stable <tag>` and `swarm.sh stable --after <tag>`. A tag that is not
// v<major>.<minor>.<patch> exits stableFailed before any call. Else it makes stable_reads.go's reads
// for the plugin's repo, under a catch of TERM, HUP and INT that kills each read in flight, parses each
// answer (internal/stable) and judges them. <tag> prints each miss of stable.Before, `<kind>: <text>`,
// and exits stableMissed, or prints the three commands that move stable and exits 0. --after prints
// each miss of stable.After and exits stableMissed, or one line saying stable is on the tag and exits 0.
// A read that fails or is cut, and an answer or input the rules refuse, exits stableFailed naming it.
// It runs none of the commands it prints, and writes nothing but Files' temp folder, which Files removes.
func stableRun(c *call, d stableDeps) int {
	after := len(c.args) == 2 && c.args[0] == stableAfterFlag
	if len(c.args) != 1 && !after {
		return c.die(stableFailed, stableEntry+": "+stableUsage)
	}
	tag := c.args[len(c.args)-1]
	if err := stableReadsTag(stableEntry, tag); err != nil {
		return c.die(stableFailed, err.Error())
	}
	ctx, stop := d.catch(context.Background(), func() {}, d.exit)
	defer stop()
	v := &stableVerifyHost{CodeHost: d.gh, failed: map[string]string{}}
	r, err := stableReadsFrom(c, v, d.git(ctx), d.store)
	if err != nil {
		return c.die(stableFailed, stableEntry+": "+err.Error())
	}
	var lines []string
	var pass bool
	if after {
		lines, pass, err = stableAfter(ctx, r, tag)
	} else {
		lines, pass, err = stableBefore(ctx, r, v, tag)
	}
	if err != nil {
		return c.die(stableFailed, stableEntry+": "+err.Error())
	}
	for _, l := range lines {
		_, _ = io.WriteString(c.stdout, l+"\n")
	}
	if pass {
		return 0
	}
	return stableMissed
}

// stableAfter makes --after's reads for tag and judges them: the pass line and true, or a line per
// miss and false.
func stableAfter(ctx context.Context, r stableReads, tag string) ([]string, bool, error) {
	refs, err := stableRefs(r, tag)
	if err != nil {
		return nil, false, err
	}
	rulesets, err := stableRulesets(ctx, r)
	if err != nil {
		return nil, false, err
	}
	misses, err := stable.After(tag, refs, rulesets)
	if err != nil {
		return nil, false, err
	}
	if len(misses) == 0 {
		return []string{"stable and prerelease are on " + tag + "'s commit " + refs.Commit + ", and the locked ruleset is active"}, true, nil
	}
	return stableMissLines(misses), false, nil
}

// stableBefore makes <tag>'s reads and judges them: the three commands and true, or a line per verify
// that failed and per miss, and false.
func stableBefore(ctx context.Context, r stableReads, v *stableVerifyHost, tag string) ([]string, bool, error) {
	f, err := stableFacts(ctx, r, tag)
	if err != nil {
		return nil, false, err
	}
	if err := stableFiles(ctx, r, v, &f); err != nil {
		return nil, false, err
	}
	misses, cmds, err := stable.Before(f)
	if err != nil {
		return nil, false, err
	}
	if len(misses) == 0 {
		return cmds, true, nil
	}
	var lines []string
	for _, ca := range f.Contract.Assets {
		if why, ok := v.failed[ca.Name]; ok {
			lines = append(lines, "verify-failed: gh attestation verify "+ca.Name+" "+why)
		}
	}
	return append(lines, stableMissLines(misses)...), false, nil
}

// stableFacts reads and parses the contract, the release, the refs, the compare of stable with the
// tag's commit and the rulesets, in that order, stopping at the first that fails.
func stableFacts(ctx context.Context, r stableReads, tag string) (stable.Facts, error) {
	f := stable.Facts{Tag: tag, Repo: r.repo}
	out, err := r.Contract()
	if err != nil {
		return f, err
	}
	if f.Contract, err = stable.ParseContract(out); err != nil {
		return f, err
	}
	if out, err = r.Release(ctx, tag); err != nil {
		return f, err
	}
	if f.Release, err = stable.ParseRelease(out); err != nil {
		return f, err
	}
	if f.Refs, err = stableRefs(r, tag); err != nil {
		return f, err
	}
	if out, err = r.Compare(ctx, f.Refs.Stable, f.Refs.Commit); err != nil {
		return f, err
	}
	if f.Compare, err = stable.ParseCompare(out); err != nil {
		return f, err
	}
	f.Rulesets, err = stableRulesets(ctx, r)
	return f, err
}

// stableFiles downloads the contract's files that the release holds uploaded, and verifies each
// binary's attestations, into f. With the checksum file or every binary missing, it downloads nothing,
// and the rules name what is missing. A binary whose verify failed gets no attestation, so it misses.
func stableFiles(ctx context.Context, r stableReads, v *stableVerifyHost, f *stable.Facts) error {
	up := map[string]bool{}
	for _, a := range f.Release.Assets {
		up[a.Name] = a.State == stableUploaded
	}
	var names []string
	for _, ca := range f.Contract.Assets {
		if up[ca.Name] {
			names = append(names, ca.Name)
		}
	}
	if len(names) == 0 || !up[f.Contract.Checksums] {
		return nil
	}
	got, err := r.Files(ctx, f.Tag, names, f.Contract.Checksums, f.Contract.Signer)
	if err != nil {
		return err
	}
	f.Sums = got.Checksums
	f.Binaries = map[string]stable.Binary{}
	for _, name := range names {
		b := stable.Binary{Sha256: got.Sums[name]}
		if _, failed := v.failed[name]; !failed {
			if b.Attestations, err = stable.ParseAttestations(got.Attestations[name]); err != nil {
				return err
			}
		}
		f.Binaries[name] = b
	}
	return nil
}

// stableRefs is git ls-remote's answer for tag, parsed.
func stableRefs(r stableReads, tag string) (stable.Refs, error) {
	out, err := r.Refs(tag)
	if err != nil {
		return stable.Refs{}, err
	}
	return stable.ParseRefs(tag, out)
}

// stableRulesets is the repo's rulesets, parsed.
func stableRulesets(ctx context.Context, r stableReads) ([]stable.Ruleset, error) {
	out, err := r.Rulesets(ctx)
	if err != nil {
		return nil, err
	}
	return stable.ParseRulesets(out)
}

// stableMissLines is one `<kind>: <text>` line per miss.
func stableMissLines(misses []stable.Miss) []string {
	lines := make([]string, 0, len(misses))
	for _, m := range misses {
		lines = append(lines, string(m.Kind)+": "+m.Text)
	}
	return lines
}

// stableVerifyHost is the gh the entry's reads run, which passes each call to CodeHost. A gh
// attestation verify that exits non-zero, as gh does when no attestation verifies, is kept in failed by
// the binary's name, with its exit and first stderr line, and given back as an empty answer, so Files
// goes on to the next binary and every miss is named. stableFiles gives that binary no attestation, so
// it can never pass. A verify that could not start, was cut or was killed is passed back as it is,
// for Files to fail on.
type stableVerifyHost struct {
	iface.CodeHost
	failed map[string]string
}

func (h *stableVerifyHost) Run(ctx context.Context, args ...string) iface.GhResult {
	res := h.CodeHost.Run(ctx, args...)
	verify := len(args) > len(stableVerifyArgs) && args[0] == stableVerifyArgs[0] && args[1] == stableVerifyArgs[1]
	if !verify || res.NoStart != nil || res.CutShort || res.Signal != 0 || res.Exit == 0 {
		return res
	}
	h.failed[filepath.Base(args[len(stableVerifyArgs)])] = "exited " + strconv.Itoa(res.Exit) + stableReadsWhy(res.Stderr)
	return iface.GhResult{}
}
