package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The fakes' values: the tag, the commits stable, prerelease and the tag are on, and the locked
// ruleset's id. The repo is o/r, from the plugin.json each test writes.
const (
	stableTestTag    = "v1.2.3"
	stableTestStable = "1111111111111111111111111111111111111111"
	stableTestCommit = "2222222222222222222222222222222222222222"
	stableTestOther  = "3333333333333333333333333333333333333333"
	stableTestSums   = "SHA256SUMS"
	stableTestLic    = "THIRD-PARTY-LICENSES"
	stableTestURL    = "https://github.com/o/r.git"
)

// stableTestBins is the two binaries the fake contract names.
var stableTestBins = []string{"swarm-darwin-arm64", "swarm-linux-amd64"}

// stableTestContract is the fake scripts/build.sh --list.
const stableTestContract = "asset\tdarwin/arm64\tswarm-darwin-arm64\nasset\tlinux/amd64\tswarm-linux-amd64\n" +
	"checksums\tSHA256SUMS\tsha256\nlicences\tTHIRD-PARTY-LICENSES\nsigner\t.github/workflows/release.yml\n"

// stableTestFile is what the fake gh downloads as name: each binary's bytes, and a checksum file that
// gives each binary's sum.
func stableTestFile(name string) []byte {
	if name != stableTestSums {
		return []byte("the bytes of " + name + "\n")
	}
	var b strings.Builder
	for _, bin := range stableTestBins {
		b.WriteString(stableTestSum(stableTestFile(bin)) + "  " + bin + "\n")
	}
	return []byte(b.String())
}

func stableTestSum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// stableTestRelease is a release answer holding names, each uploaded with its download's digest.
func stableTestRelease(names ...string) string {
	var assets []string
	for _, n := range names {
		assets = append(assets, `{"name":"`+n+`","state":"uploaded","digest":"sha256:`+stableTestSum(stableTestFile(n))+`"}`)
	}
	return `{"draft":false,"assets":[` + strings.Join(assets, ",") + `]}`
}

// stableTestAttested is gh attestation verify's answer for a binary built by release.yml on main at
// stableTestCommit.
const stableTestAttested = `[{"verificationResult":{"signature":{"certificate":{` +
	`"subjectAlternativeName":"https://github.com/o/r/.github/workflows/release.yml@refs/heads/main",` +
	`"sourceRepositoryRef":"refs/heads/main","sourceRepositoryDigest":"` + stableTestCommit + `"}}}}]`

// stableTestRulesets is a rulesets answer with the locked ruleset, id 7, at enforcement.
func stableTestRulesets(enforcement string) string {
	return `[{"id":3,"name":"main","enforcement":"active","source_type":"Repository"},` +
		`{"id":7,"name":"locked","enforcement":"` + enforcement + `","source_type":"Repository"}]`
}

// stableTestRefs is git ls-remote's answer with stable and prerelease on those commits and the tag on
// stableTestCommit.
func stableTestRefs(stable, prerelease string) string {
	return stable + "\trefs/heads/stable\n" + prerelease + "\trefs/heads/prerelease\n" +
		stableTestCommit + "\trefs/tags/" + stableTestTag + "\n"
}

// stableTestHost is the fake gh. Every call is logged to calls as "gh <args>". A gh api call gives
// api's result for its endpoint, its last argument; a release download writes stableTestFile into
// --dir; a verify gives verify's result for its binary, or stableTestAttested.
type stableTestHost struct {
	calls  *[]string
	api    map[string]iface.GhResult
	verify map[string]iface.GhResult
}

func (h stableTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, "gh "+strings.Join(args, " "))
	switch args[0] {
	case "api":
		if res, ok := h.api[args[len(args)-1]]; ok {
			return res
		}
		return iface.GhResult{Exit: 1, Stderr: []byte("no stub for " + args[len(args)-1])}
	case "release":
		name := stableReadsTestFlag(args, "--pattern")
		if err := os.WriteFile(filepath.Join(stableReadsTestFlag(args, "--dir"), name), stableTestFile(name), 0o600); err != nil {
			return iface.GhResult{Exit: 1, Stderr: []byte(err.Error())}
		}
		return iface.GhResult{}
	}
	if res, ok := h.verify[filepath.Base(args[2])]; ok {
		return res
	}
	return iface.GhResult{Stdout: []byte(stableTestAttested)}
}

// stableTestGit is the fake git: it logs each call to calls as "git <args>" and gives res.
type stableTestGit struct {
	calls *[]string
	res   iface.GitResult
}

func (g stableTestGit) Run(call iface.GitCall) (iface.GitResult, error) {
	*g.calls = append(*g.calls, "git "+strings.Join(call.Args, " "))
	return g.res, nil
}
func (stableTestGit) RunSigner(iface.SignerCall) (iface.SignerResult, error) {
	panic("stable ran a signer")
}
func (stableTestGit) LookPath(string) (string, error) { panic("stable looked up a program") }

// stableTestStore is the real store with the fake contract.
type stableTestStore struct{ store.Files }

func (stableTestStore) ReleaseContract(string, time.Duration) ([]byte, error) {
	return []byte(stableTestContract), nil
}

// stableTestCase is one run of the entry: its args, what the fakes give, and what it must print, exit
// and call. A want line ending in ... matches a line that starts with the rest.
type stableTestCase struct {
	name   string
	args   []string
	api    map[string]iface.GhResult
	verify map[string]iface.GhResult
	git    iface.GitResult
	exit   int
	stdout []string
	stderr string
	calls  []string
}

// The gh api endpoints the entry reads.
const (
	stableTestReleaseAt  = "repos/o/r/releases/tags/" + stableTestTag
	stableTestCompareAt  = "repos/o/r/compare/" + stableTestStable + "..." + stableTestCommit
	stableTestRulesetsAt = "repos/o/r/rulesets?per_page=100"
)

// stableTestAPI is the gh api answers of a good tag, with the release holding assets, and over the
// rulesets at enforcement.
func stableTestAPI(enforcement string, assets ...string) map[string]iface.GhResult {
	return map[string]iface.GhResult{
		stableTestReleaseAt:  {Stdout: []byte(stableTestRelease(assets...))},
		stableTestCompareAt:  {Stdout: []byte(`{"status":"ahead"}`)},
		stableTestRulesetsAt: {Stdout: []byte(stableTestRulesets(enforcement))},
	}
}

// stableTestGet is the gh api call for endpoint, and stableTestLsRemote the git call.
func stableTestGet(endpoint string) string {
	return "gh api --hostname github.com --method GET " + endpoint
}

var stableTestLsRemote = "git ls-remote " + stableTestURL + " refs/heads/stable refs/heads/prerelease refs/tags/" +
	stableTestTag + " refs/tags/" + stableTestTag + "^{}"

// stableTestReads is every call the reads before the files make, in order.
var stableTestReads = []string{stableTestGet(stableTestReleaseAt), stableTestLsRemote,
	stableTestGet(stableTestCompareAt), stableTestGet(stableTestRulesetsAt)}

// stableTestFilesCalls is every call Files makes for the two binaries and the checksum file.
func stableTestFilesCalls() []string {
	var want []string
	for _, n := range append(slices.Clone(stableTestBins), stableTestSums) {
		want = append(want, "gh release download "+stableTestTag+" --repo github.com/o/r --pattern "+n+" --dir <dir>")
	}
	for _, n := range stableTestBins {
		want = append(want, "gh attestation verify <dir>/"+n+" --hostname github.com --repo o/r --signer-workflow "+
			"github.com/o/r/.github/workflows/release.yml --source-ref refs/heads/main --format json")
	}
	return want
}

// stableTestRun runs the entry over tc's fakes, with a plugin.json naming o/r and a TMPDIR of the
// test's own, and checks its exit, stdout, stderr and calls, and that every call only reads.
func stableTestRun(t *testing.T, tc stableTestCase) {
	t.Helper()
	home, tmp := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", tmp)
	if err := os.MkdirAll(filepath.Join(home, ".claude-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude-plugin", "plugin.json"), []byte(`{"repository": "https://github.com/o/r"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var calls []string
	git := tc.git
	if git.Stdout == "" && git.Code == 0 && !git.TimedOut {
		git.Stdout = stableTestRefs(stableTestStable, stableTestCommit)
	}
	var out, errs bytes.Buffer
	c := &call{args: tc.args, stdout: &out, stderr: &errs, store: store.Files{}, frame: frame{home: home, project: home}}
	code := stableRun(c, stableDeps{
		gh:    stableTestHost{calls: &calls, api: tc.api, verify: tc.verify},
		git:   func(context.Context) iface.Repo { return stableTestGit{calls: &calls, res: git} },
		store: stableTestStore{},
		catch: func(p context.Context, _ func(), _ func(int)) (context.Context, func()) { return p, func() {} },
		exit:  func(int) { t.Error("the entry called exit") },
	})
	if code != tc.exit {
		t.Errorf("exit %d, want %d\nstdout:\n%s\nstderr:\n%s", code, tc.exit, out.String(), errs.String())
	}
	stableTestLines(t, "stdout", out.String(), tc.stdout)
	if !strings.Contains(errs.String(), tc.stderr) || (tc.stderr == "") != (errs.Len() == 0) {
		t.Errorf("stderr %q, want it to hold %q", errs.String(), tc.stderr)
	}
	dir := filepath.Join(tmp, "swarm-stable."+strconv.Itoa(os.Getpid())+".0")
	for i := range calls {
		calls[i] = strings.ReplaceAll(calls[i], dir, "<dir>")
	}
	if !slices.Equal(calls, tc.calls) {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(calls, "\n"), strings.Join(tc.calls, "\n"))
	}
	stableTestReadOnly(t, calls)
	if entries, _ := os.ReadDir(tmp); len(entries) != 0 {
		t.Errorf("TMPDIR holds %d entries after the run, want none: the temp folder was left", len(entries))
	}
}

// stableTestLines fails the test unless text's lines are want's, where a want line ending in ...
// matches a line that starts with the rest.
func stableTestLines(t *testing.T, stream, text string, want []string) {
	t.Helper()
	got := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if text == "" {
		got = nil
	}
	ok := len(got) == len(want)
	for i := 0; ok && i < len(got); i++ {
		if head, cut := strings.CutSuffix(want[i], "..."); cut {
			ok = strings.HasPrefix(got[i], head)
		} else {
			ok = got[i] == want[i]
		}
	}
	if !ok {
		t.Errorf("%s:\n%s\nwant:\n%s", stream, text, strings.Join(want, "\n"))
	}
}

// stableTestReadOnly fails the test for a call that could change anything: a gh call with a field or
// an input, a gh api call that is not a GET, a gh call but api, release download and attestation
// verify, and a git call but ls-remote.
func stableTestReadOnly(t *testing.T, calls []string) {
	t.Helper()
	for _, c := range calls {
		f := strings.Fields(c)
		switch {
		case f[0] == "git" && f[1] != "ls-remote":
			t.Errorf("%s: a git call but ls-remote", c)
		case f[0] != "gh":
		case slices.ContainsFunc(f, func(a string) bool {
			return slices.Contains([]string{"-f", "-F", "--field", "--raw-field", "--input"}, a)
		}):
			t.Errorf("%s: a gh call with a field or an input", c)
		case f[1] == "api" && !strings.Contains(c, " --method GET "):
			t.Errorf("%s: a gh api call that is not a GET", c)
		case f[1] != "api" && f[1]+" "+f[2] != "release download" && f[1]+" "+f[2] != "attestation verify":
			t.Errorf("%s: a gh call that is none of api, release download and attestation verify", c)
		}
	}
}

// If the entry printed a pass for a tag with a miss, or misread an answer into a pass, the lead would
// run commands that move stable onto a release no one checked: this goes red.
func TestStableBefore(t *testing.T) {
	all := append(slices.Clone(stableTestBins), stableTestSums, stableTestLic)
	good := append(slices.Clone(stableTestReads), stableTestFilesCalls()...)
	for _, tc := range []stableTestCase{
		{name: "a good tag prints the three commands", args: []string{stableTestTag}, api: stableTestAPI("active", all...),
			exit: 0, calls: good, stdout: []string{
				"gh api --method PUT repos/o/r/rulesets/7 -f enforcement=disabled",
				"git push origin " + stableTestCommit + ":refs/heads/stable",
				"gh api --method PUT repos/o/r/rulesets/7 -f enforcement=active",
			}},
		{name: "a tag with no assets names each", args: []string{stableTestTag}, api: stableTestAPI("active"),
			exit: 1, calls: stableTestReads, stdout: []string{
				"checksums-missing: the release has no SHA256SUMS, the checksum file the contract names",
				"licences-missing: the release has no THIRD-PARTY-LICENSES, the licences file the contract names",
				"asset-missing: the release has no swarm-darwin-arm64, the binary the contract names for darwin/arm64",
				"asset-missing: the release has no swarm-linux-amd64, the binary the contract names for linux/amd64",
			}},
		{name: "a binary whose verify fails is named", args: []string{stableTestTag}, api: stableTestAPI("active", all...),
			verify: map[string]iface.GhResult{"swarm-linux-amd64": {Exit: 1, Stderr: []byte("\nno attestations matched\n")}},
			exit:   1, calls: good, stdout: []string{
				`verify-failed: gh attestation verify swarm-linux-amd64 exited 1: "no attestations matched"`,
				"unattested: swarm-linux-amd64 has no attestation",
			}},
		{name: "prerelease elsewhere is named", args: []string{stableTestTag}, api: stableTestAPI("active", all...),
			git:  iface.GitResult{Stdout: stableTestRefs(stableTestStable, stableTestOther)},
			exit: 1, calls: good, stdout: []string{
				"prerelease: prerelease is on " + stableTestOther + ", not " + stableTestTag + "'s commit " + stableTestCommit,
			}},
	} {
		t.Run(tc.name, func(t *testing.T) { stableTestRun(t, tc) })
	}
}

// If --after passed with stable still elsewhere or the ruleset left in evaluate, the lead would end
// the move with stable unlocked or not moved: this goes red.
func TestStableAfter(t *testing.T) {
	reads := []string{stableTestLsRemote, stableTestGet(stableTestRulesetsAt)}
	for _, tc := range []stableTestCase{
		{name: "both refs on the tag and the ruleset active pass", args: []string{"--after", stableTestTag},
			api: stableTestAPI("active"), git: iface.GitResult{Stdout: stableTestRefs(stableTestCommit, stableTestCommit)},
			exit: 0, calls: reads, stdout: []string{
				"stable and prerelease are on " + stableTestTag + "'s commit " + stableTestCommit + ", and the locked ruleset is active",
			}},
		{name: "stable elsewhere is named", args: []string{"--after", stableTestTag}, api: stableTestAPI("active"),
			exit: 1, calls: reads, stdout: []string{
				"stable: stable is on " + stableTestStable + ", not " + stableTestTag + "'s commit " + stableTestCommit,
			}},
		{name: "the ruleset in evaluate is named", args: []string{"--after", stableTestTag}, api: stableTestAPI("evaluate"),
			git:  iface.GitResult{Stdout: stableTestRefs(stableTestCommit, stableTestCommit)},
			exit: 1, calls: reads, stdout: []string{
				`not-active: the locked ruleset's enforcement is "evaluate", not active`,
			}},
	} {
		t.Run(tc.name, func(t *testing.T) { stableTestRun(t, tc) })
	}
}

// If a failed or cut read, or a tag that is a path, passed as a judged run, or a bad tag reached a
// call, the entry would judge bytes no read gave, or ask GitHub for another path: this goes red.
func TestStableFails(t *testing.T) {
	failed := stableTestAPI("active")
	failed[stableTestReleaseAt] = iface.GhResult{Exit: 1, Stderr: []byte("HTTP 404: Not Found")}
	cut := stableTestAPI("active")
	cut[stableTestRulesetsAt] = iface.GhResult{Exit: -1, CutShort: true}
	for _, tc := range []stableTestCase{
		{name: "a failed read is named", args: []string{stableTestTag}, api: failed, exit: 2,
			calls:  []string{stableTestGet(stableTestReleaseAt)},
			stderr: `swarm: stable: gh api ` + stableTestReleaseAt + `: gh exited 1: "HTTP 404: Not Found"`},
		{name: "a cut gh read is named", args: []string{"--after", stableTestTag}, api: cut, exit: 2,
			git:    iface.GitResult{Stdout: stableTestRefs(stableTestCommit, stableTestCommit)},
			calls:  []string{stableTestLsRemote, stableTestGet(stableTestRulesetsAt)},
			stderr: `swarm: stable: gh api ` + stableTestRulesetsAt + `: no answer within 60 s`},
		{name: "a cut git read is named", args: []string{stableTestTag}, api: stableTestAPI("active"), exit: 2,
			git:    iface.GitResult{Code: -1, TimedOut: true},
			calls:  []string{stableTestGet(stableTestReleaseAt), stableTestLsRemote},
			stderr: `swarm: stable: git ls-remote ` + stableTestURL + `: no answer within 60 s`},
		{name: "a tag that is a path makes no call", args: []string{"v1/../x"}, exit: 2,
			stderr: `swarm: stable: the tag "v1/../x" is not v<major>.<minor>.<patch>, so no call was made`},
		{name: "--after with a tag that is a path makes no call", args: []string{"--after", "v1/../x"}, exit: 2,
			stderr: `swarm: stable: the tag "v1/../x" is not v<major>.<minor>.<patch>, so no call was made`},
		{name: "no tag is a usage error", exit: 2, stderr: "swarm: stable: " + stableUsage},
		{name: "two tags are a usage error", args: []string{stableTestTag, stableTestTag}, exit: 2, stderr: "swarm: stable: " + stableUsage},
	} {
		t.Run(tc.name, func(t *testing.T) { stableTestRun(t, tc) })
	}
}
