package stable

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The repo, ruleset and names the fixtures use. stableTestLockedID is the real repo's locked ruleset.
const (
	stableTestRepo     = "ashourixyz/swarm-dev"
	stableTestLockedID = "27812633"
	stableTestBin      = "swarm-linux-amd64"
	stableTestSums     = "SHA256SUMS"
	stableTestLicences = "THIRD-PARTY-LICENSES"
	stableTestShort    = "c23820cadfed1ad59793d1c19370140a87132ba" // answersTestCommit short a digit
)

// stableTestCommands are the three commands Before gives for the good facts, written out whole so
// that a change to any of them fails.
var stableTestCommands = []string{
	"gh api --method PUT repos/ashourixyz/swarm-dev/rulesets/27812633 -f enforcement=disabled",
	"git push origin c23820cadfed1ad59793d1c19370140a87132ba8:refs/heads/stable",
	"gh api --method PUT repos/ashourixyz/swarm-dev/rulesets/27812633 -f enforcement=active",
}

// stableTestSha is the sha256 of s, as the reads give a download's.
func stableTestSha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// stableTestBinSha is the sha256 of the fixtures' binary name, its download.
func stableTestBinSha(name string) string { return stableTestSha("the binary " + name) }

// stableTestOtherSha is a sum no fixture's file has.
var stableTestOtherSha = stableTestSha("another file")

// stableTestSumsText is a checksum file in sha256sum's format with one line for each name.
func stableTestSumsText(names []string) string {
	var b strings.Builder
	for _, n := range names {
		b.WriteString(stableTestBinSha(n) + "  " + n + "\n")
	}
	return b.String()
}

// stableTestMust fails t on err, a parse of a fixture that must pass.
func stableTestMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("a fixture does not parse: %v", err)
	}
}

// stableTestAttestations is a binary's gh attestation verify answer, parsed: one attestation per
// certificate, each as answersTestCert gives it.
func stableTestAttestations(t *testing.T, certs ...string) []Attestation {
	t.Helper()
	atts, err := ParseAttestations([]byte("[" + strings.Join(certs, ",") + "]"))
	stableTestMust(t, err)
	return atts
}

// stableTestGoodCert is an attestation from release.yml on main at v0.47.3's commit.
var stableTestGoodCert = answersTestCert(answersTestQ(answersTestSigner), answersTestQ(answersTestMain),
	answersTestQ(answersTestCommit))

// stableTestFacts are a good tag's facts. Each answer is parsed by its parser from text shaped as the
// real one: the contract as scripts/build.sh --list prints it, a release of its eight binaries,
// SHA256SUMS and THIRD-PARTY-LICENSES, one good attestation per binary, ls-remote with stable behind the tag and prerelease on
// it, the real repo's four rulesets and a compare of ahead.
func stableTestFacts(t *testing.T) Facts {
	t.Helper()
	contract, err := ParseContract([]byte(answersTestContract))
	stableTestMust(t, err)
	binaries := map[string]Binary{}
	var names, assets []string
	for _, a := range contract.Assets {
		sum := stableTestBinSha(a.Name)
		binaries[a.Name] = Binary{Sha256: sum, Attestations: stableTestAttestations(t, stableTestGoodCert)}
		names = append(names, a.Name)
		assets = append(assets, answersTestAssetJSON(a.Name, answersTestQ(answersDigestPrefix+sum)))
	}
	sums := stableTestSumsText(names)
	assets = append(assets, answersTestAssetJSON(contract.Checksums, answersTestQ(answersDigestPrefix+stableTestSha(sums))),
		answersTestAssetJSON(stableTestLicences, answersTestQ(answersDigestPrefix+stableTestSha("the licences"))))
	release, err := ParseRelease([]byte(answersTestRelease("false", "["+strings.Join(assets, ",")+"]")))
	stableTestMust(t, err)
	refs, err := ParseRefs(answersTestTag, []byte(answersTestLine(answersTestStable, answersStableRef)+
		answersTestLine(answersTestCommit, answersPrereleaseRef)+answersTestLine(answersTestCommit, "refs/tags/"+answersTestTag)))
	stableTestMust(t, err)
	rulesets, err := ParseRulesets([]byte("[" + answersTestRuleset("24181590", "main", `"active"`) + "," +
		answersTestRuleset(stableTestLockedID, "locked", `"active"`) + "," +
		answersTestRuleset("27812527", "no-delete", `"active"`) + "]"))
	stableTestMust(t, err)
	compare, err := ParseCompare([]byte(`{"url":"x","status":"ahead","ahead_by":12,"behind_by":0,"commits":[]}`))
	stableTestMust(t, err)
	return Facts{Tag: answersTestTag, Repo: stableTestRepo, Contract: contract, Release: release,
		Binaries: binaries, Sums: []byte(sums), Refs: refs, Compare: compare, Rulesets: rulesets}
}

// stableTestAsset is the release's asset of name in f, for a case to change.
func stableTestAsset(t *testing.T, f *Facts, name string) *Asset {
	t.Helper()
	for i := range f.Release.Assets {
		if f.Release.Assets[i].Name == name {
			return &f.Release.Assets[i]
		}
	}
	t.Fatalf("the fixture's release has no %s", name)
	return nil
}

// stableTestDrop removes the release's asset of name from f.
func stableTestDrop(f *Facts, name string) {
	var kept []Asset
	for _, a := range f.Release.Assets {
		if a.Name != name {
			kept = append(kept, a)
		}
	}
	f.Release.Assets = kept
}

// stableTestSetSums makes text f's checksum file, with the release's digest for it to match, so that
// only its lines differ from the good facts'.
func stableTestSetSums(t *testing.T, f *Facts, text string) {
	t.Helper()
	f.Sums = []byte(text)
	stableTestAsset(t, f, stableTestSums).Sha256 = stableTestSha(text)
}

// stableTestAttest sets the attestations of the fixtures' one binary named stableTestBin.
func stableTestAttest(t *testing.T, f *Facts, certs ...string) {
	t.Helper()
	b := f.Binaries[stableTestBin]
	b.Attestations = stableTestAttestations(t, certs...)
	f.Binaries[stableTestBin] = b
}

// stableTestCert is an attestation of signer, ref and commit, each a plain string.
func stableTestCert(signer, ref, commit string) string {
	return answersTestCert(answersTestQ(signer), answersTestQ(ref), answersTestQ(commit))
}

// stableTestWorkflow is the signer for workflow file in the fixtures' repo, at main.
func stableTestWorkflow(file string) string {
	return "https://github.com/ashourixyz/swarm-dev/.github/workflows/" + file + "@refs/heads/main"
}

// stableTestAt names attestation i of n of the fixtures' binary in a miss.
func stableTestAt(i, n string) string { return stableTestBin + "'s attestation " + i + " of " + n }

// The miss texts that cases share.
const (
	stableTestTagCommit = "v0.47.3's commit " + answersTestCommit
	stableTestNoLocked  = "no ruleset is named locked"
	stableTestOrgLocked = `the locked ruleset (id 27812633) has the source_type "Organization", not Repository, ` +
		"so the repository's own ruleset commands cannot change it"
)

func TestBefore(t *testing.T) {
	stableSigner := stableTestWorkflow("release.yml")
	others := []string{"swarm-darwin-arm64", "swarm-darwin-amd64", "swarm-linux-arm64",
		"ghshim-darwin-arm64", "ghshim-darwin-amd64", "ghshim-linux-arm64", "ghshim-linux-amd64"}
	cases := []struct {
		name   string
		change func(t *testing.T, f *Facts)
		want   []Miss // nil for a pass, which gives stableTestCommands
	}{
		{"a good tag", func(*testing.T, *Facts) {}, nil},
		{"an annotated tag, its commit the ^{} line's", func(t *testing.T, f *Facts) {
			refs, err := ParseRefs(answersTestTag, []byte(answersTestLine(answersTestStable, answersStableRef)+
				answersTestLine(answersTestCommit, answersPrereleaseRef)+
				answersTestLine(answersTestObject, "refs/tags/"+answersTestTag)+
				answersTestLine(answersTestCommit, "refs/tags/"+answersTestTag+"^{}")))
			stableTestMust(t, err)
			f.Refs = refs
		}, nil},
		{"two attestations, the second good", func(t *testing.T, f *Facts) {
			stableTestAttest(t, f, stableTestCert(stableTestWorkflow("x.yml"), answersTestMain, answersTestCommit),
				stableTestGoodCert)
		}, nil},
		{"a checksum line in binary mode", func(t *testing.T, f *Facts) {
			stableTestSetSums(t, f, stableTestSumsText(others)+stableTestBinSha(stableTestBin)+" *"+stableTestBin+"\n")
		}, nil},
		{"an asset the contract does not name", func(t *testing.T, f *Facts) {
			f.Release.Assets = append(f.Release.Assets, Asset{Name: "swarm.spdx", State: "open"})
		}, nil},

		{"the release is a draft", func(_ *testing.T, f *Facts) { f.Release.Draft = true },
			[]Miss{{MissDraft, "the release of v0.47.3 is a draft"}}},
		{"a binary missing from the release", func(_ *testing.T, f *Facts) { stableTestDrop(f, stableTestBin) },
			[]Miss{{MissAsset, "the release has no swarm-linux-amd64, the binary the contract names for linux/amd64"}}},
		{"a ghshim missing from the release", func(_ *testing.T, f *Facts) { stableTestDrop(f, "ghshim-linux-amd64") },
			[]Miss{{MissAsset, "the release has no ghshim-linux-amd64, the binary the contract names for linux/amd64"}}},
		{"a binary not uploaded", func(t *testing.T, f *Facts) { stableTestAsset(t, f, stableTestBin).State = "open" },
			[]Miss{{MissNotUploaded, `swarm-linux-amd64's state is "open", not uploaded`}}},
		{"no SHA256SUMS in the release", func(_ *testing.T, f *Facts) { stableTestDrop(f, stableTestSums) },
			[]Miss{{MissChecksums, "the release has no SHA256SUMS, the checksum file the contract names"}}},
		{"SHA256SUMS not uploaded", func(t *testing.T, f *Facts) { stableTestAsset(t, f, stableTestSums).State = "starter" },
			[]Miss{{MissNotUploaded, `SHA256SUMS's state is "starter", not uploaded`}}},
		{"no licences file in the release", func(_ *testing.T, f *Facts) { stableTestDrop(f, stableTestLicences) },
			[]Miss{{MissLicences, "the release has no THIRD-PARTY-LICENSES, the licences file the contract names"}}},
		{"a licences file not uploaded", func(t *testing.T, f *Facts) { stableTestAsset(t, f, stableTestLicences).State = "starter" },
			[]Miss{{MissNotUploaded, `THIRD-PARTY-LICENSES's state is "starter", not uploaded`}}},
		{"no digest for a binary", func(t *testing.T, f *Facts) { stableTestAsset(t, f, stableTestBin).Sha256 = "" },
			[]Miss{{MissNoDigest, "the release gives no digest for swarm-linux-amd64, so its download cannot be checked"}}},
		{"no download of a binary", func(_ *testing.T, f *Facts) { delete(f.Binaries, stableTestBin) },
			[]Miss{{MissUnread, "no download of swarm-linux-amd64 was given to check"}}},
		{"a binary's download that differs from its digest", func(t *testing.T, f *Facts) {
			stableTestAsset(t, f, stableTestBin).Sha256 = stableTestOtherSha
		}, []Miss{{MissDigest, "the download of swarm-linux-amd64 has sha256 " + stableTestBinSha(stableTestBin) +
			", but the release's digest is " + stableTestOtherSha}}},
		{"SHA256SUMS's download that differs from its digest", func(t *testing.T, f *Facts) {
			stableTestAsset(t, f, stableTestSums).Sha256 = stableTestOtherSha
		}, []Miss{{MissDigest, "the download of SHA256SUMS has sha256 " + stableTestSha(stableTestSumsText(slices.Insert(
			slices.Clone(others), 3, stableTestBin))) + ", but the release's digest is " + stableTestOtherSha}}},
		{"a digest that differs from SHA256SUMS", func(t *testing.T, f *Facts) {
			stableTestSetSums(t, f, stableTestSumsText(others)+stableTestOtherSha+"  "+stableTestBin+"\n")
		}, []Miss{{MissSums, "swarm-linux-amd64 has sha256 " + stableTestBinSha(stableTestBin) +
			", but its line in SHA256SUMS says " + stableTestOtherSha}}},
		{"SHA256SUMS with no line for a binary", func(t *testing.T, f *Facts) {
			stableTestSetSums(t, f, stableTestSumsText(others))
		}, []Miss{{MissSumsLine, "SHA256SUMS has no line for swarm-linux-amd64"}}},
		{"SHA256SUMS naming a binary by another path", func(t *testing.T, f *Facts) {
			stableTestSetSums(t, f, stableTestSumsText(others)+stableTestBinSha(stableTestBin)+"  ./"+stableTestBin+"\n")
		}, []Miss{{MissSumsLine, "SHA256SUMS has no line for swarm-linux-amd64"}}},
		{"SHA256SUMS naming a binary twice", func(t *testing.T, f *Facts) {
			stableTestSetSums(t, f, stableTestSumsText(append(append([]string{}, others...), stableTestBin, stableTestBin)))
		}, []Miss{{MissSumsLine, "SHA256SUMS names swarm-linux-amd64 on 2 lines, not one"}}},
		{"an empty SHA256SUMS", func(t *testing.T, f *Facts) { stableTestSetSums(t, f, "") },
			[]Miss{{MissSumsUnreadable, "SHA256SUMS is empty"}}},
		{"a SHA256SUMS line with one space", func(t *testing.T, f *Facts) {
			stableTestSetSums(t, f, stableTestSumsText(others)+stableTestBinSha(stableTestBin)+" "+stableTestBin+"\n")
		}, []Miss{{MissSumsUnreadable, "SHA256SUMS line 8 is not a sha256sum line: \"" +
			stableTestBinSha(stableTestBin) + " " + stableTestBin + "\""}}},
		{"a SHA256SUMS sum in capitals", func(t *testing.T, f *Facts) {
			stableTestSetSums(t, f, strings.ToUpper(stableTestBinSha(stableTestBin))+"  "+stableTestBin+"\n")
		}, []Miss{{MissSumsUnreadable, "SHA256SUMS line 1 is not a sha256sum line: \"" +
			strings.ToUpper(stableTestBinSha(stableTestBin)) + "  " + stableTestBin + "\""}}},
		{"a binary with no attestation", func(_ *testing.T, f *Facts) {
			b := f.Binaries[stableTestBin]
			b.Attestations = nil
			f.Binaries[stableTestBin] = b
		}, []Miss{{MissUnattested, "swarm-linux-amd64 has no attestation"}}},
		{"an attestation from another workflow", func(t *testing.T, f *Facts) {
			stableTestAttest(t, f, stableTestCert(stableTestWorkflow("x.yml"), answersTestMain, answersTestCommit))
		}, []Miss{{MissSigner, stableTestAt("1", "1") + ` is signed by "` + stableTestWorkflow("x.yml") +
			`", not ` + stableSigner}}},
		{"an attestation whose signer only starts as the contract's", func(t *testing.T, f *Facts) {
			stableTestAttest(t, f, stableTestCert(stableSigner+"-x", answersTestMain, answersTestCommit))
		}, []Miss{{MissSigner, stableTestAt("1", "1") + ` is signed by "` + stableSigner + `-x", not ` + stableSigner}}},
		{"an attestation from another repo's workflow", func(t *testing.T, f *Facts) {
			stableTestAttest(t, f, stableTestCert("https://github.com/o/r/.github/workflows/release.yml@refs/heads/main",
				answersTestMain, answersTestCommit))
		}, []Miss{{MissSigner, stableTestAt("1", "1") +
			` is signed by "https://github.com/o/r/.github/workflows/release.yml@refs/heads/main", not ` + stableSigner}}},
		{"an attestation from another ref", func(t *testing.T, f *Facts) {
			stableTestAttest(t, f, stableTestCert(stableSigner, "refs/heads/dev", answersTestCommit))
		}, []Miss{{MissSourceRef, stableTestAt("1", "1") + ` was built from "refs/heads/dev", not refs/heads/main`}}},
		{"an attestation at another commit", func(t *testing.T, f *Facts) {
			stableTestAttest(t, f, stableTestCert(stableSigner, answersTestMain, answersTestStable))
		}, []Miss{{MissSourceCommit, stableTestAt("1", "1") + " was built at " + answersTestStable + ", not " +
			stableTestTagCommit}}},
		{"two attestations, neither good", func(t *testing.T, f *Facts) {
			stableTestAttest(t, f, stableTestCert(stableSigner, "refs/heads/dev", answersTestCommit),
				stableTestCert(stableSigner, answersTestMain, answersTestStable))
		}, []Miss{
			{MissSourceRef, stableTestAt("1", "2") + ` was built from "refs/heads/dev", not refs/heads/main`},
			{MissSourceCommit, stableTestAt("2", "2") + " was built at " + answersTestStable + ", not " + stableTestTagCommit},
		}},
		{"a tag object with no peeled commit", func(_ *testing.T, f *Facts) { f.Refs.TagObject = f.Refs.Commit },
			[]Miss{{MissTagObject, "v0.47.3's tag is the tag object " + answersTestCommit + ", with no peeled commit"}}},
		{"prerelease on another commit", func(_ *testing.T, f *Facts) { f.Refs.Prerelease = answersTestDecoy },
			[]Miss{{MissPrerelease, "prerelease is on " + answersTestDecoy + ", not " + stableTestTagCommit}}},
		{"stable identical to the tag", func(_ *testing.T, f *Facts) {
			f.Refs.Stable, f.Compare.Status = answersTestCommit, "identical"
		}, []Miss{{MissIdentical, "stable is already on v0.47.3's commit, so there is nothing to move"}}},
		{"stable ahead of the tag (compare: behind)", func(_ *testing.T, f *Facts) { f.Compare.Status = "behind" },
			[]Miss{{MissBehind, "stable is ahead of v0.47.3, so moving it there would take commits off it"}}},
		{"stable diverged from the tag", func(_ *testing.T, f *Facts) { f.Compare.Status = "diverged" },
			[]Miss{{MissDiverged, "stable and v0.47.3 have diverged, so stable cannot move there as a fast-forward"}}},
		{"a compare status of none of the four", func(_ *testing.T, f *Facts) { f.Compare.Status = "Ahead" },
			[]Miss{{MissCompare, `the compare of stable with v0.47.3 gives the status "Ahead", not ahead`}}},
		{"no locked ruleset", func(_ *testing.T, f *Facts) { f.Rulesets = f.Rulesets[:1] },
			[]Miss{{MissNoLocked, stableTestNoLocked}}},
		{"a ruleset named Locked, not locked", func(_ *testing.T, f *Facts) { f.Rulesets[1].Name = "Locked" },
			[]Miss{{MissNoLocked, stableTestNoLocked}}},
		{"two locked rulesets", func(_ *testing.T, f *Facts) { f.Rulesets[2].Name = "locked" },
			[]Miss{{MissLockedTwice, "2 rulesets are named locked (ids 27812633, 27812527), not one"}}},
		{"a locked ruleset an organization holds", func(_ *testing.T, f *Facts) { f.Rulesets[1].SourceType = "Organization" },
			[]Miss{{MissLockedSource, stableTestOrgLocked}}},
		{"a locked ruleset with no source_type", func(_ *testing.T, f *Facts) { f.Rulesets[1].SourceType = "" },
			[]Miss{{MissLockedSource, `the locked ruleset (id 27812633) has the source_type "" (empty), not Repository, ` +
				"so the repository's own ruleset commands cannot change it"}}},
		{"three misses, in their order", func(_ *testing.T, f *Facts) {
			f.Rulesets, f.Refs.Prerelease, f.Release.Draft = nil, answersTestDecoy, true
		}, []Miss{
			{MissDraft, "the release of v0.47.3 is a draft"},
			{MissPrerelease, "prerelease is on " + answersTestDecoy + ", not " + stableTestTagCommit},
			{MissNoLocked, stableTestNoLocked},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := stableTestFacts(t)
			tc.change(t, &f)
			misses, cmds, err := Before(f)
			if err != nil {
				t.Fatalf("got error %v, want none", err)
			}
			if !reflect.DeepEqual(misses, tc.want) {
				t.Fatalf("got misses\n%q\nwant\n%q", misses, tc.want)
			}
			wantCmds := stableTestCommands
			if tc.want != nil {
				wantCmds = nil
			}
			if !reflect.DeepEqual(cmds, wantCmds) {
				t.Fatalf("got commands\n%q\nwant\n%q", cmds, wantCmds)
			}
		})
	}
}

// stableTestAfter is the refs and rulesets after a good move: both refs on the tag's commit, and the
// real repo's rulesets with locked active.
func stableTestAfter(t *testing.T) (Refs, []Ruleset) {
	t.Helper()
	f := stableTestFacts(t)
	f.Refs.Stable = f.Refs.Commit
	return f.Refs, f.Rulesets
}

func TestAfter(t *testing.T) {
	cases := []struct {
		name   string
		change func(r *Refs, rs []Ruleset) []Ruleset
		want   []Miss
	}{
		{"both refs on the tag and locked active", func(_ *Refs, rs []Ruleset) []Ruleset { return rs }, nil},
		{"stable elsewhere", func(r *Refs, rs []Ruleset) []Ruleset { r.Stable = answersTestStable; return rs },
			[]Miss{{MissStable, "stable is on " + answersTestStable + ", not " + stableTestTagCommit}}},
		{"prerelease elsewhere", func(r *Refs, rs []Ruleset) []Ruleset { r.Prerelease = answersTestDecoy; return rs },
			[]Miss{{MissPrerelease, "prerelease is on " + answersTestDecoy + ", not " + stableTestTagCommit}}},
		{"enforcement disabled", func(_ *Refs, rs []Ruleset) []Ruleset { rs[1].Enforcement = "disabled"; return rs },
			[]Miss{{MissInactive, `the locked ruleset's enforcement is "disabled", not active`}}},
		{"enforcement evaluate", func(_ *Refs, rs []Ruleset) []Ruleset { rs[1].Enforcement = "evaluate"; return rs },
			[]Miss{{MissInactive, `the locked ruleset's enforcement is "evaluate", not active`}}},
		{"enforcement empty", func(_ *Refs, rs []Ruleset) []Ruleset { rs[1].Enforcement = ""; return rs },
			[]Miss{{MissInactive, `the locked ruleset's enforcement is "" (empty), not active`}}},
		{"enforcement Active", func(_ *Refs, rs []Ruleset) []Ruleset { rs[1].Enforcement = "Active"; return rs },
			[]Miss{{MissInactive, `the locked ruleset's enforcement is "Active", not active`}}},
		{"two locked rulesets, both active", func(_ *Refs, rs []Ruleset) []Ruleset { rs[2].Name = "locked"; return rs },
			[]Miss{{MissLockedTwice, "2 rulesets are named locked (ids 27812633, 27812527), not one"}}},
		{"no locked ruleset", func(_ *Refs, rs []Ruleset) []Ruleset { return rs[:1] },
			[]Miss{{MissNoLocked, stableTestNoLocked}}},
		{"a locked ruleset an organization holds", func(_ *Refs, rs []Ruleset) []Ruleset {
			rs[1].SourceType = "Organization"
			return rs
		}, []Miss{{MissLockedSource, stableTestOrgLocked}}},
		{"no rulesets", func(*Refs, []Ruleset) []Ruleset { return nil }, []Miss{{MissNoLocked, stableTestNoLocked}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			refs, rulesets := stableTestAfter(t)
			rulesets = tc.change(&refs, rulesets)
			misses, err := After(answersTestTag, refs, rulesets)
			if err != nil {
				t.Fatalf("got error %v, want none", err)
			}
			if !reflect.DeepEqual(misses, tc.want) {
				t.Fatalf("got misses\n%q\nwant\n%q", misses, tc.want)
			}
		})
	}
}

// stableTestRefused checks err is an *InputError naming input, with no misses and no commands.
func stableTestRefused(t *testing.T, err error, input string, misses []Miss, cmds []string) {
	t.Helper()
	var ie *InputError
	if !errors.As(err, &ie) {
		t.Fatalf("got error %v, misses %q and commands %q, want an *InputError naming %q", err, misses, cmds, input)
	}
	if ie.Input != input {
		t.Fatalf("got %q refused (%v), want %q", ie.Input, err, input)
	}
	if misses != nil || cmds != nil {
		t.Fatalf("got misses %q and commands %q beside the refusal, want none", misses, cmds)
	}
}

// The inputs the refusals name.
const (
	stableTestTagInput  = "the tag"
	stableTestRepoInput = "the repo"
	stableTestIDInput   = "the ruleset id"
	stableTestCommitIn  = "the tag's commit"
)

// stableTestBadTags are tags the rules refuse.
var stableTestBadTags = []string{"v0.48", "v0.48.0/x", "-v1", "v0.48.0?x", "v0.48.0\n", "0.48.0", "v0.48.0 ", ""}

func TestBeforeRefuses(t *testing.T) {
	cases := []struct {
		name   string
		change func(f *Facts)
		input  string
	}{
		{"a repo with a space", func(f *Facts) { f.Repo = "ashourixyz/swarm dev" }, stableTestRepoInput},
		{"a repo with a ;", func(f *Facts) { f.Repo = "ashourixyz/swarm-dev;x" }, stableTestRepoInput},
		{"a repo with no name", func(f *Facts) { f.Repo = "ashourixyz" }, stableTestRepoInput},
		{"a repo of three parts", func(f *Facts) { f.Repo = "ashourixyz/swarm-dev/x" }, stableTestRepoInput},
		{"a repo whose owner is ..", func(f *Facts) { f.Repo = "../swarm-dev" }, stableTestRepoInput},
		{"a repo whose name is .", func(f *Facts) { f.Repo = "ashourixyz/." }, stableTestRepoInput},
		{"an empty tag commit", func(f *Facts) { f.Refs.Commit = "" }, stableTestCommitIn},
		{"a tag commit of 39 hex", func(f *Facts) { f.Refs.Commit = stableTestShort }, stableTestCommitIn},
		{"a tag commit in capitals", func(f *Facts) { f.Refs.Commit = strings.ToUpper(answersTestCommit) }, stableTestCommitIn},
		{"a stable commit of 39 hex", func(f *Facts) { f.Refs.Stable = stableTestShort }, "refs/heads/stable's commit"},
		{"an empty prerelease commit", func(f *Facts) { f.Refs.Prerelease = "" }, "refs/heads/prerelease's commit"},
		{"a tag object of 39 hex", func(f *Facts) { f.Refs.TagObject = stableTestShort }, "the tag's object"},
		{"an attestation commit of 39 hex", func(f *Facts) {
			b := f.Binaries[stableTestBin]
			b.Attestations[0].SourceCommit = stableTestShort
			f.Binaries[stableTestBin] = b
		}, "swarm-linux-amd64's attestation 1's source commit"},
		{"a download sha256 short a digit", func(f *Facts) {
			f.Binaries[stableTestBin] = Binary{Sha256: stableTestOtherSha[1:]}
		}, "swarm-linux-amd64's sha256"},
		{"a contract with no asset", func(f *Facts) { f.Contract.Assets = nil }, "the contract"},
		{"a contract asset with no name", func(f *Facts) { f.Contract.Assets[0].Name = "" }, "the contract"},
		{"a contract with no checksum file", func(f *Facts) { f.Contract.Checksums = "" }, "the contract"},
		{"a contract with no licences file", func(f *Facts) { f.Contract.Licences = "" }, "the contract"},
		{"a contract with no signer", func(f *Facts) { f.Contract.Signer = "" }, "the contract"},
		{"a release with an asset twice", func(f *Facts) {
			f.Release.Assets = append(f.Release.Assets, Asset{Name: stableTestBin, State: "open"})
		}, "the release"},
		{"a locked ruleset id of 0", func(f *Facts) { f.Rulesets[1].ID = 0 }, stableTestIDInput},
		{"a locked ruleset id below 0", func(f *Facts) { f.Rulesets[1].ID = -27812633 }, stableTestIDInput},
	}
	for _, tag := range stableTestBadTags {
		cases = append(cases, struct {
			name   string
			change func(f *Facts)
			input  string
		}{"the tag " + stableShow(tag), func(f *Facts) { f.Tag = tag }, stableTestTagInput})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := stableTestFacts(t)
			tc.change(&f)
			misses, cmds, err := Before(f)
			stableTestRefused(t, err, tc.input, misses, cmds)
		})
	}
}

func TestAfterRefuses(t *testing.T) {
	cases := []struct {
		name, tag string
		change    func(r *Refs)
		input     string
	}{
		{"an empty tag commit", answersTestTag, func(r *Refs) { r.Commit = "" }, stableTestCommitIn},
		{"a tag commit of 39 hex", answersTestTag, func(r *Refs) { r.Commit = stableTestShort }, stableTestCommitIn},
		{"an empty stable commit", answersTestTag, func(r *Refs) { r.Stable = "" }, "refs/heads/stable's commit"},
	}
	for _, tag := range stableTestBadTags {
		cases = append(cases, struct {
			name, tag string
			change    func(r *Refs)
			input     string
		}{"the tag " + stableShow(tag), tag, func(*Refs) {}, stableTestTagInput})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			refs, rulesets := stableTestAfter(t)
			tc.change(&refs)
			misses, err := After(tc.tag, refs, rulesets)
			stableTestRefused(t, err, tc.input, misses, nil)
		})
	}
}

func TestStableCommands(t *testing.T) {
	cases := []struct {
		name, repo, id, commit string
		input                  string // "" for a pass, which gives stableTestCommands
	}{
		{"good inputs", stableTestRepo, stableTestLockedID, answersTestCommit, ""},
		{"a repo with a space", "ashourixyz/swarm dev", stableTestLockedID, answersTestCommit, stableTestRepoInput},
		{"a repo with a ;", "ashourixyz/swarm-dev;rm", stableTestLockedID, answersTestCommit, stableTestRepoInput},
		{"a repo whose name is ..", "ashourixyz/..", stableTestLockedID, answersTestCommit, stableTestRepoInput},
		{"a ruleset id of 1a", stableTestRepo, "1a", answersTestCommit, stableTestIDInput},
		{"an empty ruleset id", stableTestRepo, "", answersTestCommit, stableTestIDInput},
		{"a ruleset id of 0", stableTestRepo, "0", answersTestCommit, stableTestIDInput},
		{"a ruleset id with a leading zero", stableTestRepo, "027812633", answersTestCommit, stableTestIDInput},
		{"a ruleset id with a sign", stableTestRepo, "+27812633", answersTestCommit, stableTestIDInput},
		{"a ruleset id past an int64", stableTestRepo, "9223372036854775808", answersTestCommit, stableTestIDInput},
		{"an empty commit", stableTestRepo, stableTestLockedID, "", stableTestCommitIn},
		{"a commit of 39 hex", stableTestRepo, stableTestLockedID, stableTestShort, stableTestCommitIn},
		{"a commit and a refspec", stableTestRepo, stableTestLockedID, answersTestCommit + ":refs/heads/main", stableTestCommitIn},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmds, err := stableCommands(tc.repo, tc.id, tc.commit)
			if tc.input != "" {
				stableTestRefused(t, err, tc.input, nil, cmds)
				return
			}
			if err != nil || !reflect.DeepEqual(cmds, stableTestCommands) {
				t.Fatalf("got %q, %v; want\n%q", cmds, err, stableTestCommands)
			}
		})
	}
}

func TestInputErrorText(t *testing.T) {
	_, _, err := Before(Facts{Tag: "v0.48"})
	want := `the tag is "v0.48", not v<major>.<minor>.<patch>, so nothing was judged and no command was built`
	if err == nil || err.Error() != want {
		t.Fatalf("got %v, want %q", err, want)
	}
}

func TestStableShow(t *testing.T) {
	long := strings.Repeat("a", stableShowMax) + "b"
	cases := []struct{ name, v, want string }{
		{"a value that fits", "v0.48", `"v0.48"`},
		{"an empty value", "", `"" (empty)`},
		{"a control character", "x\x1b[2Jy", `"x\x1b[2Jy"`},
		{"a value past the cap", long, `"` + long[:stableShowMax] + `"...`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := stableShow(tc.v); got != tc.want {
				t.Fatalf("stableShow(%q) = %s, want %s", tc.v, got, tc.want)
			}
		})
	}
}
