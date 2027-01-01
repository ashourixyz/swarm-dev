package stable

import (
	"context"
	"errors"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The commits and sums the fixtures name. answersTestCommit and answersTestStable are v0.47.3's and
// v0.47.2's commits; answersTestObject stands for an annotated tag's object.
const (
	answersTestCommit = "c23820cadfed1ad59793d1c19370140a87132ba8"
	answersTestStable = "751121babffe57631fe294d6a3cd6821e4829b01"
	answersTestObject = "0123456789abcdef0123456789abcdef01234567"
	answersTestDecoy  = "ffffffffffffffffffffffffffffffffffffffff"
	answersTestSum    = "a80240d5df2aa085174f26e1814b744ee4ffb28bbc6c9e1ab9327c3581f7ef34"
	answersTestSums   = "3eae6d30300852bc3b557452d850a39b88750a36be81c46a70a7ec29c00d8004"
	answersTestTag    = "v0.47.3"
	answersTestSigner = "https://github.com/ashourixyz/swarm-dev/.github/workflows/release.yml@refs/heads/main"
	answersTestMain   = "refs/heads/main"
)

// answersTestTimeout bounds the one run of scripts/build.sh --list.
const answersTestTimeout = time.Minute

// answersTestBuild is scripts/build.sh from this package's folder.
const answersTestBuild = "../../scripts/build.sh"

// answersTestWant checks err against a parse that should fail: an *AnswerError naming answer, whose
// reason is why. A nil want (answer "") is a parse that should pass.
func answersTestWant(t *testing.T, err error, answer, why string) {
	t.Helper()
	if answer == "" {
		if err != nil {
			t.Fatalf("got error %q, want none", err)
		}
		return
	}
	var ae *AnswerError
	if !errors.As(err, &ae) {
		t.Fatalf("got error %v, want an *AnswerError naming %q", err, answer)
	}
	if ae.Answer != answer || ae.Why != why {
		t.Fatalf("got %q / %q, want %q / %q", ae.Answer, ae.Why, answer, why)
	}
	if !strings.HasPrefix(err.Error(), answer+": ") {
		t.Fatalf("error %q does not start with the answer's name %q", err, answer)
	}
}

// answersTestContract is scripts/build.sh --list as it prints today.
const answersTestContract = "asset\tdarwin/arm64\tswarm-darwin-arm64\n" +
	"asset\tdarwin/amd64\tswarm-darwin-amd64\n" +
	"asset\tlinux/arm64\tswarm-linux-arm64\n" +
	"asset\tlinux/amd64\tswarm-linux-amd64\n" +
	"asset\tdarwin/arm64\tghshim-darwin-arm64\n" +
	"asset\tdarwin/amd64\tghshim-darwin-amd64\n" +
	"asset\tlinux/arm64\tghshim-linux-arm64\n" +
	"asset\tlinux/amd64\tghshim-linux-amd64\n" +
	"checksums\tSHA256SUMS\tsha256\n" +
	"licences\tTHIRD-PARTY-LICENSES\n" +
	"signer\t.github/workflows/release.yml\n"

// answersTestBinaries is how many binaries scripts/build.sh --list names.
const answersTestBinaries = 8

// The contract's lines, for cases that change one of them.
const (
	answersTestAsset  = "asset\tlinux/amd64\tswarm-linux-amd64\n"
	answersTestSumsLn = "checksums\tSHA256SUMS\tsha256\n"
	answersTestLicLn  = "licences\tTHIRD-PARTY-LICENSES\n"
	answersTestSignLn = "signer\t.github/workflows/release.yml\n"
)

func TestParseContract(t *testing.T) {
	good := Contract{
		Assets: []ContractAsset{
			{"darwin/arm64", "swarm-darwin-arm64"}, {"darwin/amd64", "swarm-darwin-amd64"},
			{"linux/arm64", "swarm-linux-arm64"}, {"linux/amd64", "swarm-linux-amd64"},
			{"darwin/arm64", "ghshim-darwin-arm64"}, {"darwin/amd64", "ghshim-darwin-amd64"},
			{"linux/arm64", "ghshim-linux-arm64"}, {"linux/amd64", "ghshim-linux-amd64"},
		},
		Checksums: "SHA256SUMS",
		Licences:  "THIRD-PARTY-LICENSES",
		Signer:    ".github/workflows/release.yml",
	}
	cases := []struct {
		name, text string
		want       Contract
		why        string // "" for a parse that passes
	}{
		{"today's contract", answersTestContract, good, ""},
		{"no newline at the end", strings.TrimSuffix(answersTestContract, "\n"), good, ""},
		{"a .yaml signer", answersTestAsset + answersTestSumsLn + answersTestLicLn + "signer\t.github/workflows/r.yaml\n",
			Contract{Assets: []ContractAsset{{"linux/amd64", "swarm-linux-amd64"}}, Checksums: "SHA256SUMS",
				Licences: "THIRD-PARTY-LICENSES", Signer: ".github/workflows/r.yaml"}, ""},
		{"an empty answer", "", Contract{}, "the answer is empty"},
		{"a blank answer", "\n \n", Contract{}, "the answer is empty"},
		{"no asset line", answersTestSumsLn + answersTestSignLn, Contract{}, "it has no asset line"},
		{"two signer lines", answersTestContract + "signer\t.github/workflows/other.yml\n", Contract{},
			"it has 2 signer lines, not one"},
		{"no signer line", answersTestAsset + answersTestSumsLn, Contract{}, "it has 0 signer lines, not one"},
		{"two checksums lines", answersTestContract + "checksums\tSUMS2\tsha256\n", Contract{},
			"it has 2 checksums lines, not one"},
		{"no checksums line", answersTestAsset + answersTestSignLn, Contract{}, "it has 0 checksums lines, not one"},
		{"a checksums line of another algorithm", answersTestAsset + "checksums\tMD5SUMS\tmd5\n" + answersTestSignLn,
			Contract{}, `line 2 names the algorithm "md5", not sha256`},
		{"two licences lines", answersTestContract + "licences\tNOTICES\n", Contract{}, "it has 2 licences lines, not one"},
		{"no licences line", answersTestAsset + answersTestSumsLn + answersTestSignLn, Contract{}, "it has 0 licences lines, not one"},
		{"a licences line with a field more", answersTestAsset + "licences\tTHIRD-PARTY-LICENSES\tx\n", Contract{},
			`line 2 has 3 fields, where a line of kind licences has 2: "licences\tTHIRD-PARTY-LICENSES\tx"`},
		{"a licences name with a slash", answersTestAsset + "licences\t../LICENSES\n", Contract{},
			`line 2 names "../LICENSES", which is not a plain file name`},
		{"licences named as the checksums", answersTestAsset + answersTestSumsLn + "licences\tSHA256SUMS\n", Contract{},
			`line 3 names "SHA256SUMS", which an earlier line names`},
		{"a line of no kind", answersTestContract + "sbom\tswarm.spdx\n", Contract{},
			`line 12 is of no kind the contract has: "sbom\tswarm.spdx"`},
		{"a blank line inside", answersTestAsset + "\n" + answersTestSumsLn + answersTestSignLn, Contract{},
			`line 2 is of no kind the contract has: ""`},
		{"an asset line short a field", "asset\tswarm-linux-amd64\n" + answersTestSumsLn + answersTestSignLn,
			Contract{}, `line 1 has 2 fields, where a line of kind asset has 3: "asset\tswarm-linux-amd64"`},
		{"a signer line with a field more", answersTestAsset + answersTestSumsLn + answersTestSignLn[:len(answersTestSignLn)-1] + "\tx\n",
			Contract{}, `line 3 has 3 fields, where a line of kind signer has 2: "signer\t.github/workflows/release.yml\tx"`},
		{"an asset name that is a glob", "asset\tlinux/amd64\tswarm-*\n" + answersTestSumsLn + answersTestSignLn,
			Contract{}, `line 1 names "swarm-*", which is not a plain file name`},
		{"an asset name with a slash", "asset\tlinux/amd64\t../swarm\n" + answersTestSumsLn + answersTestSignLn,
			Contract{}, `line 1 names "../swarm", which is not a plain file name`},
		{"a checksums name that is empty", answersTestAsset + "checksums\t\tsha256\n" + answersTestSignLn,
			Contract{}, `line 2 names "", which is not a plain file name`},
		{"two assets of one name", answersTestAsset + "asset\tlinux/arm64\tswarm-linux-amd64\n" + answersTestSumsLn +
			answersTestSignLn, Contract{}, `line 2 names "swarm-linux-amd64", which an earlier line names`},
		{"checksums named as an asset", answersTestAsset + "checksums\tswarm-linux-amd64\tsha256\n" + answersTestSignLn,
			Contract{}, `line 2 names "swarm-linux-amd64", which an earlier line names`},
		{"two assets of one program and platform", answersTestAsset + "asset\tlinux/amd64\tswarm-2\n" + answersTestSumsLn +
			answersTestSignLn, Contract{}, `line 2 names the platform "linux/amd64" for swarm, which an earlier line names`},
		{"two assets of the second program for one platform", answersTestContract + "asset\tlinux/amd64\tghshim-2\n", Contract{},
			`line 12 names the platform "linux/amd64" for ghshim, which an earlier line names`},
		{"a platform with no arch", "asset\tlinux\tswarm-linux\n" + answersTestSumsLn + answersTestSignLn,
			Contract{}, `line 1 names the platform "linux", not <os>/<arch>`},
		{"an empty signer", answersTestAsset + answersTestSumsLn + "signer\t\n", Contract{},
			`line 3 names the signer "", not a workflow file directly under .github/workflows/`},
		{"a signer that is only the folder", answersTestAsset + answersTestSumsLn + "signer\t.github/workflows/\n",
			Contract{}, `line 3 names the signer ".github/workflows/", not a workflow file directly under .github/workflows/`},
		{"a signer with no extension", answersTestAsset + answersTestSumsLn + "signer\t.github/workflows/release\n",
			Contract{}, `line 3 names the signer ".github/workflows/release", not a workflow file directly under .github/workflows/`},
		{"a signer that is only the extension", answersTestAsset + answersTestSumsLn + "signer\t.github/workflows/.yml\n",
			Contract{}, `line 3 names the signer ".github/workflows/.yml", not a workflow file directly under .github/workflows/`},
		{"a signer in a folder below", answersTestAsset + answersTestSumsLn + "signer\t.github/workflows/x/r.yml\n",
			Contract{}, `line 3 names the signer ".github/workflows/x/r.yml", not a workflow file directly under .github/workflows/`},
		{"a signer outside the folder", answersTestAsset + answersTestSumsLn + "signer\trelease.yml\n", Contract{},
			`line 3 names the signer "release.yml", not a workflow file directly under .github/workflows/`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseContract([]byte(tc.text))
			if tc.why == "" {
				answersTestWant(t, err, "", "")
				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("got %+v, want %+v", got, tc.want)
				}
				return
			}
			answersTestWant(t, err, ContractAnswer, tc.why)
		})
	}
}

// TestParseContractReal reads the contract scripts/build.sh --list prints in this tree, so a change to
// its form that the parser refuses goes red here. The count is the binaries a release holds beside its
// checksum and licences files: swarm and ghshim, each for four platforms.
func TestParseContractReal(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), answersTestTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "bash", answersTestBuild, "--list").Output()
	if err != nil {
		t.Fatalf("scripts/build.sh --list: %v", err)
	}
	c, err := ParseContract(out)
	if err != nil {
		t.Fatalf("the tree's contract does not parse: %v", err)
	}
	var assets []string
	licences, signer := "", ""
	for _, line := range strings.Split(strings.TrimSuffix(string(out), "\n"), "\n") {
		f := strings.Split(line, "\t")
		switch f[0] {
		case "asset":
			assets = append(assets, f[2])
		case "licences":
			licences = f[1]
		case "signer":
			signer = f[1]
		}
	}
	var got []string
	for _, a := range c.Assets {
		got = append(got, a.Name)
	}
	if len(got) != answersTestBinaries {
		t.Errorf("the tree's contract names %d binaries, want %d", len(got), answersTestBinaries)
	}
	if !reflect.DeepEqual(got, assets) || c.Licences != licences || c.Signer != signer {
		t.Fatalf("parsed assets %v, licences %q and signer %q, the text names %v, %q and %q",
			got, c.Licences, c.Signer, assets, licences, signer)
	}
}

// answersTestAssetJSON is one release asset's JSON, digest given as JSON text (a string or null).
func answersTestAssetJSON(name, digest string) string {
	return `{"url":"https://api.github.com/x","id":1,"name":"` + name + `","label":"","state":"uploaded",` +
		`"content_type":"application/octet-stream","size":8,"digest":` + digest + `}`
}

// answersTestRelease is a release answer with draft and assets as JSON text.
func answersTestRelease(draft, assets string) string {
	return `{"url":"https://api.github.com/r","tag_name":"v0.47.3","draft":` + draft +
		`,"prerelease":false,"assets":` + assets + `,"body":"notes"}`
}

func TestParseRelease(t *testing.T) {
	two := "[" + answersTestAssetJSON("SHA256SUMS", `"sha256:`+answersTestSums+`"`) + "," +
		answersTestAssetJSON("swarm-linux-amd64", `"sha256:`+answersTestSum+`"`) + "]"
	goodAssets := []Asset{
		{Name: "SHA256SUMS", State: "uploaded", Sha256: answersTestSums},
		{Name: "swarm-linux-amd64", State: "uploaded", Sha256: answersTestSum},
	}
	cases := []struct {
		name, text string
		want       Release
		why        string
	}{
		{"a published release", answersTestRelease("false", two), Release{Assets: goodAssets}, ""},
		{"a draft", answersTestRelease("true", two), Release{Draft: true, Assets: goodAssets}, ""},
		{"no assets", answersTestRelease("false", "[]"), Release{}, ""},
		{"an asset still uploading", answersTestRelease("false",
			`[{"name":"a","state":"open","digest":"sha256:`+answersTestSum+`"}]`),
			Release{Assets: []Asset{{Name: "a", State: "open", Sha256: answersTestSum}}}, ""},
		{"an asset whose digest is null", answersTestRelease("false", "["+answersTestAssetJSON("a", "null")+"]"),
			Release{Assets: []Asset{{Name: "a", State: "uploaded"}}}, ""},
		{"an empty answer", "", Release{}, "the answer is empty"},
		{"malformed JSON", `{"draft":false,"assets":[`, Release{}, "the answer is not JSON"},
		{"an array", "[]", Release{}, "the answer is not a JSON object"},
		{"null", "null", Release{}, "the answer is not a JSON object"},
		{"no draft", `{"assets":[]}`, Release{}, "the release has no draft"},
		{"a draft key in capitals", `{"Draft":false,"assets":[]}`, Release{}, "the release has no draft"},
		{"a draft that is a string", answersTestRelease(`"false"`, "[]"), Release{}, "the release's draft is not true or false"},
		{"a draft that is null", answersTestRelease("null", "[]"), Release{}, "the release's draft is null"},
		{"no assets key", `{"draft":false}`, Release{}, "the release has no assets"},
		{"assets that are an object", answersTestRelease("false", "{}"), Release{},
			"the release's assets is not a JSON array"},
		{"an asset that is a string", answersTestRelease("false", `["a"]`), Release{}, "asset 1 is not an object"},
		{"an asset with no name", answersTestRelease("false", `[{"state":"uploaded","digest":null}]`), Release{},
			"asset 1 has no name"},
		{"an asset whose state is a number", answersTestRelease("false", `[{"name":"a","state":1,"digest":null}]`),
			Release{}, "asset 1's state is not a string"},
		{"an asset with no digest", answersTestRelease("false", `[{"name":"a","state":"uploaded"}]`), Release{},
			"asset 1 has no digest"},
		{"a digest in capitals", answersTestRelease("false", "["+answersTestAssetJSON("a",
			`"sha256:`+strings.ToUpper(answersTestSum)+`"`)+"]"), Release{},
			`asset 1's digest is "sha256:A80240D5DF2AA085174F26E1814B744EE4FFB28BBC6C9E1AB9327C3581F7EF34", not sha256: and 64 lowercase hex`},
		{"a digest of another algorithm", answersTestRelease("false", "["+answersTestAssetJSON("a",
			`"sha512:`+answersTestSum+`"`)+"]"), Release{},
			`asset 1's digest is "sha512:` + answersTestSum + `", not sha256: and 64 lowercase hex`},
		{"a digest short a digit", answersTestRelease("false", "["+answersTestAssetJSON("a",
			`"sha256:`+answersTestSum[1:]+`"`)+"]"), Release{},
			`asset 1's digest is "sha256:` + answersTestSum[1:] + `", not sha256: and 64 lowercase hex`},
		{"two assets of one name", answersTestRelease("false", "["+answersTestAssetJSON("a", "null")+","+
			answersTestAssetJSON("a", "null")+"]"), Release{}, `asset 2 is named "a", as an earlier asset is`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseRelease([]byte(tc.text))
			if tc.why == "" {
				answersTestWant(t, err, "", "")
				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("got %+v, want %+v", got, tc.want)
				}
				return
			}
			answersTestWant(t, err, ReleaseAnswer, tc.why)
		})
	}
}

// answersTestCert is one element of gh attestation verify --format json, its certificate's fields as
// JSON text, shaped as gh 2.101.0 prints it.
func answersTestCert(san, ref, commit string) string {
	return `{"attestation":{"bundle":{}},"verificationResult":{"mediaType":"x","signature":{"certificate":{` +
		`"certificateIssuer":"CN=sigstore-intermediate,O=sigstore.dev","subjectAlternativeName":` + san +
		`,"issuer":"https://token.actions.githubusercontent.com","buildSignerURI":` + san +
		`,"sourceRepositoryDigest":` + commit + `,"sourceRepositoryRef":` + ref +
		`}},"statement":{},"verifiedIdentity":{},"verifiedTimestamps":[]}}`
}

// answersTestQ is s as a JSON string.
func answersTestQ(s string) string { return `"` + s + `"` }

func TestParseAttestations(t *testing.T) {
	good := answersTestCert(answersTestQ(answersTestSigner), answersTestQ(answersTestMain), answersTestQ(answersTestCommit))
	other := answersTestCert(answersTestQ("https://github.com/o/r/.github/workflows/x.yml@refs/heads/dev"),
		answersTestQ("refs/heads/dev"), answersTestQ(answersTestStable))
	const certAt = "attestation 1's verificationResult's signature's certificate"
	cases := []struct {
		name, text string
		want       []Attestation
		why        string
	}{
		{"one attestation", "[" + good + "]",
			[]Attestation{{Signer: answersTestSigner, SourceRef: answersTestMain, SourceCommit: answersTestCommit}}, ""},
		{"two attestations", "[" + good + "," + other + "]", []Attestation{
			{Signer: answersTestSigner, SourceRef: answersTestMain, SourceCommit: answersTestCommit},
			{Signer: "https://github.com/o/r/.github/workflows/x.yml@refs/heads/dev", SourceRef: "refs/heads/dev",
				SourceCommit: answersTestStable},
		}, ""},
		{"an empty answer", "", nil, "the answer is empty"},
		{"malformed JSON", "[" + good, nil, "the answer is not JSON"},
		{"an object", good, nil, "the answer is not a JSON array"},
		{"no attestation", "[]", nil, "the answer lists no attestation"},
		{"an element that is null", "[null]", nil, "attestation 1 is not an object"},
		{"no verificationResult", `[{"attestation":{}}]`, nil, "attestation 1 has no verificationResult"},
		{"a signature that is a string", `[{"verificationResult":{"signature":"x"}}]`, nil,
			"attestation 1's verificationResult's signature is not an object"},
		{"no certificate", `[{"verificationResult":{"signature":{}}}]`, nil,
			"attestation 1's verificationResult's signature has no certificate"},
		{"no signer", "[" + strings.Replace(good, `"subjectAlternativeName"`, `"san"`, 1) + "]", nil,
			certAt + " has no subjectAlternativeName"},
		{"a source ref that is a number", "[" + answersTestCert(answersTestQ(answersTestSigner), "1",
			answersTestQ(answersTestCommit)) + "]", nil, certAt + "'s sourceRepositoryRef is not a string"},
		{"no source commit", "[" + strings.Replace(good, `"sourceRepositoryDigest"`, `"digest"`, 1) + "]", nil,
			certAt + " has no sourceRepositoryDigest"},
		{"a commit short a digit", "[" + answersTestCert(answersTestQ(answersTestSigner), answersTestQ(answersTestMain),
			answersTestQ(answersTestCommit[1:])) + "]", nil,
			certAt + `'s sourceRepositoryDigest is "` + answersTestCommit[1:] + `", not a commit (40 lowercase hex)`},
		{"a commit in capitals", "[" + answersTestCert(answersTestQ(answersTestSigner), answersTestQ(answersTestMain),
			answersTestQ(strings.ToUpper(answersTestCommit))) + "]", nil,
			certAt + `'s sourceRepositoryDigest is "` + strings.ToUpper(answersTestCommit) + `", not a commit (40 lowercase hex)`},
		{"a commit that is a sha256 sum", "[" + answersTestCert(answersTestQ(answersTestSigner), answersTestQ(answersTestMain),
			answersTestQ(answersTestSum)) + "]", nil,
			certAt + `'s sourceRepositoryDigest is "` + answersTestSum + `", not a commit (40 lowercase hex)`},
		{"a second attestation with an empty commit", "[" + good + "," + answersTestCert(answersTestQ(answersTestSigner),
			answersTestQ(answersTestMain), `""`) + "]", nil,
			`attestation 2's verificationResult's signature's certificate's sourceRepositoryDigest is "", not a commit (40 lowercase hex)`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseAttestations([]byte(tc.text))
			if tc.why == "" {
				answersTestWant(t, err, "", "")
				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("got %+v, want %+v", got, tc.want)
				}
				return
			}
			answersTestWant(t, err, AttestationAnswer, tc.why)
			if got != nil {
				t.Fatalf("a failed parse gave %+v, want nil", got)
			}
		})
	}
}

// answersTestLine is one git ls-remote line.
func answersTestLine(commit, ref string) string { return commit + "\t" + ref + "\n" }

func TestParseRefs(t *testing.T) {
	stable := answersTestLine(answersTestStable, "refs/heads/stable")
	pre := answersTestLine(answersTestCommit, "refs/heads/prerelease")
	tag := answersTestLine(answersTestCommit, "refs/tags/"+answersTestTag)
	light := Refs{Stable: answersTestStable, Prerelease: answersTestCommit, Commit: answersTestCommit}
	cases := []struct {
		name, text string
		want       Refs
		why        string
	}{
		{"a lightweight tag", pre + stable + tag, light, ""},
		{"an annotated tag", pre + stable + answersTestLine(answersTestObject, "refs/tags/"+answersTestTag) +
			answersTestLine(answersTestCommit, "refs/tags/"+answersTestTag+"^{}"),
			Refs{Stable: answersTestStable, Prerelease: answersTestCommit, Commit: answersTestCommit,
				TagObject: answersTestObject}, ""},
		{"the ^{} line before the tag's", pre + stable + answersTestLine(answersTestCommit, "refs/tags/"+answersTestTag+"^{}") +
			answersTestLine(answersTestObject, "refs/tags/"+answersTestTag),
			Refs{Stable: answersTestStable, Prerelease: answersTestCommit, Commit: answersTestCommit,
				TagObject: answersTestObject}, ""},
		{"decoys that end as the asked refs do", answersTestLine(answersTestDecoy, "refs/heads/x/stable") +
			answersTestLine(answersTestDecoy, "refs/tags/stable") + answersTestLine(answersTestDecoy, "refs/tags/stable^{}") +
			answersTestLine(answersTestDecoy, "refs/heads/x/refs/heads/prerelease") +
			answersTestLine(answersTestDecoy, "refs/tags/x/"+answersTestTag) +
			answersTestLine(answersTestDecoy, "refs/tags/x/"+answersTestTag+"^{}") + pre + stable + tag, light, ""},
		{"decoys that start as the asked refs do", pre + stable + tag + answersTestLine(answersTestDecoy, "refs/heads/stable2") +
			answersTestLine(answersTestDecoy, "refs/tags/"+answersTestTag+"0") +
			answersTestLine(answersTestDecoy, "refs/tags/"+answersTestTag+"0^{}"), light, ""},
		{"no newline at the end", strings.TrimSuffix(pre+stable+tag, "\n"), light, ""},
		{"an empty answer", "", Refs{}, "the answer is empty"},
		{"only a decoy for stable", pre + answersTestLine(answersTestDecoy, "refs/heads/x/stable") + tag, Refs{},
			`it has no "refs/heads/stable" line`},
		{"no prerelease line", stable + tag, Refs{}, `it has no "refs/heads/prerelease" line`},
		{"no tag line", pre + stable, Refs{}, `it has no "refs/tags/v0.47.3" line`},
		{"a ^{} line with no tag line", pre + stable + answersTestLine(answersTestCommit, "refs/tags/"+answersTestTag+"^{}"),
			Refs{}, `it has no "refs/tags/v0.47.3" line`},
		{"two stable lines", pre + stable + stable + tag, Refs{}, `line 3 names "refs/heads/stable" a second time`},
		{"a line with no tab", pre + answersTestStable + " refs/heads/stable\n" + tag, Refs{},
			`line 2 is not a commit, a tab and a ref: "` + answersTestStable + ` refs/heads/stable"`},
		{"a line with no ref", pre + answersTestStable + "\t\n" + tag, Refs{},
			`line 2 is not a commit, a tab and a ref: "` + answersTestStable + `\t"`},
		{"a line with two tabs", pre + stable + answersTestCommit + "\trefs/tags/" + answersTestTag + "\tx\n", Refs{},
			`line 3 is not a commit, a tab and a ref: "` + answersTestCommit + `\trefs/tags/v0.47.3\tx"`},
		{"a blank line", pre + "\n" + stable + tag, Refs{}, `line 2 is not a commit, a tab and a ref: ""`},
		{"a commit short a digit", pre + answersTestLine(answersTestStable[1:], "refs/heads/stable") + tag, Refs{},
			`line 2 names "` + answersTestStable[1:] + `", not a commit (40 lowercase hex)`},
		{"a commit in capitals", pre + stable + answersTestLine(strings.ToUpper(answersTestCommit), "refs/tags/"+answersTestTag),
			Refs{}, `line 3 names "` + strings.ToUpper(answersTestCommit) + `", not a commit (40 lowercase hex)`},
		{"a decoy whose commit is not one", pre + stable + tag + answersTestLine("x", "refs/heads/x"), Refs{},
			`line 4 names "x", not a commit (40 lowercase hex)`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseRefs(answersTestTag, []byte(tc.text))
			if tc.why == "" {
				answersTestWant(t, err, "", "")
				if got != tc.want {
					t.Fatalf("got %+v, want %+v", got, tc.want)
				}
				return
			}
			answersTestWant(t, err, RefsAnswer, tc.why)
		})
	}
	t.Run("no tag given", func(t *testing.T) {
		_, err := ParseRefs("", []byte(pre+stable+tag))
		answersTestWant(t, err, RefsAnswer, "no tag was given to read its line by")
	})
}

// answersTestRuleset is one ruleset of the list, its id and enforcement as JSON text.
func answersTestRuleset(id, name, enforcement string) string {
	return `{"id":` + id + `,"name":"` + name + `","target":"branch","source_type":"Repository",` +
		`"source":"ashourixyz/swarm-dev","enforcement":` + enforcement + `,"node_id":"RRS_x","_links":{}}`
}

func TestParseRulesets(t *testing.T) {
	locked := answersTestRuleset("27812633", "locked", `"active"`)
	cases := []struct {
		name, text string
		want       []Ruleset
		why        string
	}{
		{"two rulesets", "[" + locked + "," + answersTestRuleset("24181590", "main", `"evaluate"`) + "]", []Ruleset{
			{ID: 27812633, Name: "locked", Enforcement: "active", SourceType: "Repository"},
			{ID: 24181590, Name: "main", Enforcement: "evaluate", SourceType: "Repository"},
		}, ""},
		{"none", "[]", []Ruleset{}, ""},
		{"an empty enforcement, for the rules to judge", "[" + answersTestRuleset("1", "locked", `""`) + "]",
			[]Ruleset{{ID: 1, Name: "locked", Enforcement: "", SourceType: "Repository"}}, ""},
		{"no source_type, which the docs allow", `[{"id":5,"name":"locked","enforcement":"disabled"}]`,
			[]Ruleset{{ID: 5, Name: "locked", Enforcement: "disabled"}}, ""},
		{"an empty answer", "", nil, "the answer is empty"},
		{"malformed JSON", "[" + locked, nil, "the answer is not JSON"},
		{"an object", locked, nil, "the answer is not a JSON array"},
		{"null", "null", nil, "the answer is not a JSON array"},
		{"no id", `[{"name":"locked","enforcement":"active"}]`, nil, "ruleset 1 has no id"},
		{"an id that is a string", "[" + answersTestRuleset(`"27812633"`, "locked", `"active"`) + "]", nil,
			`ruleset 1's id is "\"27812633\"", not a positive whole number`},
		{"an id with a fraction", "[" + answersTestRuleset("1.5", "locked", `"active"`) + "]", nil,
			`ruleset 1's id is "1.5", not a positive whole number`},
		{"an id of 0", "[" + answersTestRuleset("0", "locked", `"active"`) + "]", nil,
			`ruleset 1's id is "0", not a positive whole number`},
		{"a negative id", "[" + answersTestRuleset("-3", "locked", `"active"`) + "]", nil,
			`ruleset 1's id is "-3", not a positive whole number`},
		{"no name", `[{"id":1,"enforcement":"active"}]`, nil, "ruleset 1 has no name"},
		{"an enforcement that is null", "[" + locked + "," + answersTestRuleset("2", "x", "null") + "]", nil,
			"ruleset 2's enforcement is null"},
		{"a source_type that is a number", `[{"id":5,"name":"locked","enforcement":"active","source_type":1}]`, nil,
			"ruleset 1's source_type is not a string"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseRulesets([]byte(tc.text))
			if tc.why == "" {
				answersTestWant(t, err, "", "")
				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("got %+v, want %+v", got, tc.want)
				}
				return
			}
			answersTestWant(t, err, RulesetsAnswer, tc.why)
		})
	}
}

func TestParseCompare(t *testing.T) {
	cases := []struct {
		name, text string
		want       Compare
		why        string
	}{
		{"ahead", `{"status":"ahead","ahead_by":8,"behind_by":0,"base_commit":{"sha":"` + answersTestStable + `"}}`,
			Compare{Status: "ahead"}, ""},
		{"diverged, for the rules to judge", `{"status":"diverged"}`, Compare{Status: "diverged"}, ""},
		{"an empty answer", "", Compare{}, "the answer is empty"},
		{"malformed JSON", `{"status":"ahead"`, Compare{}, "the answer is not JSON"},
		{"an array", `[{"status":"ahead"}]`, Compare{}, "the answer is not a JSON object"},
		{"no status", `{"ahead_by":8}`, Compare{}, "the comparison has no status"},
		{"a status in capitals", `{"Status":"ahead"}`, Compare{}, "the comparison has no status"},
		{"a status that is a number", `{"status":1}`, Compare{}, "the comparison's status is not a string"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseCompare([]byte(tc.text))
			if tc.why == "" {
				answersTestWant(t, err, "", "")
				if got != tc.want {
					t.Fatalf("got %+v, want %+v", got, tc.want)
				}
				return
			}
			answersTestWant(t, err, CompareAnswer, tc.why)
		})
	}
}

// TestAnswersShow pins how an error quotes a value from an answer: escaped, and cut short.
func TestAnswersShow(t *testing.T) {
	long := strings.Repeat("a", answersShowMax+5)
	cases := []struct{ in, want string }{
		{"x\x1b[2Jy", `"x\x1b[2Jy"`},
		{long, `"` + long[:answersShowMax] + `"...`},
	}
	for _, tc := range cases {
		if got := answersShow(tc.in); got != tc.want {
			t.Fatalf("answersShow(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
}
