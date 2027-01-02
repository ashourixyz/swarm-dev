// Package stable holds the rules of swarm.sh stable <tag>, which checks a release tag before the
// stable branch moves to it and after.
//
// answers.go reads each raw answer the command's reads give into an exact record: the build contract
// (scripts/build.sh --list), the release, each binary's attestations, the refs git ls-remote names,
// the rulesets list and the compare answer. A parser never passes on what it cannot read. An empty
// answer, text that is not JSON, a field that is missing or of another type, and a commit that is not
// 40 lowercase hex are each an *AnswerError naming the answer. A value GitHub gives from a set, such as
// an asset's state or a ruleset's enforcement, is kept as GitHub gives it, for the rules to judge.
package stable

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// The answers, each named for the read that gives it. Every *AnswerError names one of them.
const (
	ContractAnswer    = "scripts/build.sh --list"
	ReleaseAnswer     = "gh api releases/tags/<tag>"
	AttestationAnswer = "gh attestation verify"
	RefsAnswer        = "git ls-remote"
	RulesetsAnswer    = "gh api rulesets"
	CompareAnswer     = "gh api compare"
)

// AnswerError is an answer that does not read as the record its read gives.
type AnswerError struct {
	Answer string // one of the *Answer names above
	Why    string // what is wrong with it
}

func (e *AnswerError) Error() string { return e.Answer + ": " + e.Why }

// answersFail is an *AnswerError for answer, with why.
func answersFail(answer, why string) error { return &AnswerError{Answer: answer, Why: why} }

// answersShowMax is how many bytes of a value an error quotes. An answer comes over the network, so
// an error never prints all of a value, and strconv.Quote escapes its control characters.
const answersShowMax = 80

// answersShow is v quoted for an error, cut to answersShowMax bytes.
func answersShow(v string) string {
	if len(v) > answersShowMax {
		return strconv.Quote(v[:answersShowMax]) + "..."
	}
	return strconv.Quote(v)
}

// answersCommitLen is a commit's length as GitHub's API, a signing certificate and git ls-remote
// give it: 40 hex digits, as bin/binary.sh's BINARY_COMMIT_RE has it.
const answersCommitLen = 40

// answersCommit reports whether s is a commit: answersCommitLen lowercase hex digits.
func answersCommit(s string) bool {
	return len(s) == answersCommitLen && answersLowerHex(s)
}

// answersLowerHex reports whether every byte of s is a lowercase hex digit.
func answersLowerHex(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// answersPlainName reports whether s is a plain file name, as bin/binary.sh's BINARY_NAME_RE
// has it: a letter or digit, then letters, digits, '.', '_' or '-'. gh's --pattern is a glob, so a
// name with *, ? or [ could fetch more than one file, and a / could name a file outside the folder.
func answersPlainName(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		alnum := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		if !alnum && (i == 0 || (c != '.' && c != '_' && c != '-')) {
			return false
		}
	}
	return s != ""
}

// answersLines splits text into its lines, the newline that ends the last one dropped. An empty
// line inside the text is kept, for the parser to refuse.
func answersLines(text []byte) []string {
	return strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
}

// answersWhole names a whole answer in an error, where a field is named by its key.
const answersWhole = "the answer"

// answersEmpty reports whether text holds nothing but white space.
func answersEmpty(text []byte) bool { return len(bytes.TrimSpace(text)) == 0 }

// --- The build contract -------------------------------------------------------------------------

// The line kinds of scripts/build.sh --list, and how many tab-separated fields each line has, its
// kind included: asset<TAB><os>/<arch><TAB><name>, checksums<TAB><name><TAB><algorithm>,
// licences<TAB><name> and signer<TAB><workflow path>.
const (
	answersAssetKind       = "asset"
	answersAssetFields     = 3
	answersChecksumsKind   = "checksums"
	answersChecksumsFields = 3
	answersLicencesKind    = "licences"
	answersLicencesFields  = 2
	answersSignerKind      = "signer"
	answersSignerFields    = 2
)

// answersSumAlgorithm is the one checksum algorithm a contract may name: the rules compare each
// binary's SHA-256 with its line in the checksum file.
const answersSumAlgorithm = "sha256"

// A signer is a workflow file: GitHub runs only those directly under answersWorkflowDir that end in
// one of answersWorkflowExts. A shorter signer would be a prefix every workflow in the repo matches
// on a gh before 2.102.0 (bin/binary.sh's BINARY_GH_MIN comment).
const answersWorkflowDir = ".github/workflows/"

var answersWorkflowExts = []string{".yml", ".yaml"}

// Contract is the release contract scripts/build.sh --list prints. It keeps every name the contract
// gives, so no name of it is kept in Go.
type Contract struct {
	Assets    []ContractAsset // one per program and platform, in the contract's order; never empty
	Checksums string          // the checksum file's name, a file in sha256sum's format
	Licences  string          // the name of the file that holds the licences of the modules the binaries link
	Signer    string          // the workflow that signs each binary's attestation, a path in the repo
}

// ContractAsset is one asset line of the contract.
type ContractAsset struct {
	Platform string // <os>/<arch>, as GOOS/GOARCH
	Name     string // the binary's file name in the release
}

// ParseContract reads scripts/build.sh --list. Every line must be one of the four kinds with its
// fields, and every name a plain file name that no other line names. A platform has at most one asset
// of each program, the part of a name before its first -, as swarm-linux-amd64 and ghshim-linux-amd64
// have. It is an error when no asset line, or other than one line of each other kind, is there.
func ParseContract(text []byte) (Contract, error) {
	if answersEmpty(text) {
		return Contract{}, answersFail(ContractAnswer, answersWhole+" is empty")
	}
	var c Contract
	sums, licences, signers := 0, 0, 0
	names, builds := map[string]bool{}, map[string]bool{}
	for n, line := range answersLines(text) {
		f := strings.Split(line, "\t")
		where := "line " + strconv.Itoa(n+1)
		var err error
		switch f[0] {
		case answersAssetKind:
			err = answersContractAsset(&c, f, where, names, builds)
		case answersChecksumsKind:
			sums++
			err = answersContractSums(&c, f, where, names)
		case answersLicencesKind:
			licences++
			err = answersContractLicences(&c, f, where, names)
		case answersSignerKind:
			signers++
			err = answersContractSigner(&c, f, where)
		default:
			err = answersFail(ContractAnswer, where+" is of no kind the contract has: "+answersShow(line))
		}
		if err != nil {
			return Contract{}, err
		}
	}
	switch {
	case len(c.Assets) == 0:
		return Contract{}, answersFail(ContractAnswer, "it has no asset line")
	case sums != 1:
		return Contract{}, answersFail(ContractAnswer, "it has "+strconv.Itoa(sums)+" checksums lines, not one")
	case signers != 1:
		return Contract{}, answersFail(ContractAnswer, "it has "+strconv.Itoa(signers)+" signer lines, not one")
	case licences != 1:
		return Contract{}, answersFail(ContractAnswer, "it has "+strconv.Itoa(licences)+" licences lines, not one")
	}
	return c, nil
}

// answersFields is the error for contract line f when it has other than want fields, the count
// for its kind.
func answersFields(f []string, want int, where string) error {
	if len(f) == want {
		return nil
	}
	return answersFail(ContractAnswer, where+" has "+strconv.Itoa(len(f))+" fields, where a line of kind "+
		f[0]+" has "+strconv.Itoa(want)+": "+answersShow(strings.Join(f, "\t")))
}

// answersName is the error for a file name on a contract line that is not plain, or that an earlier
// line named; else it records name in names.
func answersName(name, where string, names map[string]bool) error {
	if !answersPlainName(name) {
		return answersFail(ContractAnswer, where+" names "+answersShow(name)+", which is not a plain file name")
	}
	if names[name] {
		return answersFail(ContractAnswer, where+" names "+answersShow(name)+", which an earlier line names")
	}
	names[name] = true
	return nil
}

// answersContractAsset adds asset line f to c. builds holds each program and platform seen.
func answersContractAsset(c *Contract, f []string, where string, names, builds map[string]bool) error {
	if err := answersFields(f, answersAssetFields, where); err != nil {
		return err
	}
	platform, name := f[1], f[2]
	goos, goarch, ok := strings.Cut(platform, "/")
	if !ok || !answersPlainName(goos) || !answersPlainName(goarch) {
		return answersFail(ContractAnswer, where+" names the platform "+answersShow(platform)+", not <os>/<arch>")
	}
	if err := answersName(name, where, names); err != nil {
		return err
	}
	program, _, _ := strings.Cut(name, "-")
	build := program + " " + platform // a plain name holds no space
	if builds[build] {
		return answersFail(ContractAnswer, where+" names the platform "+answersShow(platform)+" for "+program+", which an earlier line names")
	}
	builds[build] = true
	c.Assets = append(c.Assets, ContractAsset{Platform: platform, Name: name})
	return nil
}

// answersContractSums sets c's checksum file from checksums line f.
func answersContractSums(c *Contract, f []string, where string, names map[string]bool) error {
	if err := answersFields(f, answersChecksumsFields, where); err != nil {
		return err
	}
	if f[2] != answersSumAlgorithm {
		return answersFail(ContractAnswer, where+" names the algorithm "+answersShow(f[2])+", not "+answersSumAlgorithm)
	}
	if err := answersName(f[1], where, names); err != nil {
		return err
	}
	c.Checksums = f[1]
	return nil
}

// answersContractLicences sets c's licences file from licences line f.
func answersContractLicences(c *Contract, f []string, where string, names map[string]bool) error {
	if err := answersFields(f, answersLicencesFields, where); err != nil {
		return err
	}
	if err := answersName(f[1], where, names); err != nil {
		return err
	}
	c.Licences = f[1]
	return nil
}

// answersContractSigner sets c's signer from signer line f.
func answersContractSigner(c *Contract, f []string, where string) error {
	if err := answersFields(f, answersSignerFields, where); err != nil {
		return err
	}
	file, inDir := strings.CutPrefix(f[1], answersWorkflowDir)
	ext := ""
	for _, e := range answersWorkflowExts {
		if strings.HasSuffix(file, e) && len(file) > len(e) {
			ext = e
		}
	}
	if !inDir || ext == "" || !answersPlainName(file) {
		return answersFail(ContractAnswer, where+" names the signer "+answersShow(f[1])+
			", not a workflow file directly under "+answersWorkflowDir)
	}
	c.Signer = f[1]
	return nil
}

// --- JSON --------------------------------------------------------------------------------------

// answersObj is a JSON object read with its keys exact: encoding/json would match a struct's field
// to a key in any case, so "Draft" would be read as draft.
type answersObj map[string]json.RawMessage

// answersNull reports whether raw is JSON's null, which encoding/json reads into a string, a bool, a
// map or a slice as no change and no error.
func answersNull(raw json.RawMessage) bool { return bytes.Equal(bytes.TrimSpace(raw), []byte("null")) }

// answersDecode reads text into v (an answersObj or a []json.RawMessage). subject names text in the
// error ("the answer", or the field it is), and what names v's kind ("a JSON object", "a JSON array").
func answersDecode(answer, subject string, text []byte, what string, v any) error {
	if answersEmpty(text) {
		return answersFail(answer, subject+" is empty")
	}
	if !json.Valid(text) {
		return answersFail(answer, subject+" is not JSON")
	}
	if answersNull(text) || json.Unmarshal(text, v) != nil {
		return answersFail(answer, subject+" is not "+what)
	}
	return nil
}

// answersValue is the value at key in o, which where names in the error when it is missing or null.
func answersValue(answer, where string, o answersObj, key string) (json.RawMessage, error) {
	raw, ok := o[key]
	if !ok {
		return nil, answersFail(answer, where+" has no "+key)
	}
	if answersNull(raw) {
		return nil, answersFail(answer, where+"'s "+key+" is null")
	}
	return raw, nil
}

// answersTyped reads o's key into v, named what ("a string", "true or false") in the error.
func answersTyped(answer, where string, o answersObj, key, what string, v any) error {
	raw, err := answersValue(answer, where, o, key)
	if err != nil {
		return err
	}
	if json.Unmarshal(raw, v) != nil {
		return answersFail(answer, where+"'s "+key+" is not "+what)
	}
	return nil
}

// answersString is o's key, which must be a string.
func answersString(answer, where string, o answersObj, key string) (string, error) {
	var s string
	err := answersTyped(answer, where, o, key, "a string", &s)
	return s, err
}

// answersObject is o's key, which must be an object.
func answersObject(answer, where string, o answersObj, key string) (answersObj, error) {
	var v answersObj
	err := answersTyped(answer, where, o, key, "an object", &v)
	return v, err
}

// answersCommitAt is o's key, which must be a string that is a commit.
func answersCommitAt(answer, where string, o answersObj, key string) (string, error) {
	s, err := answersString(answer, where, o, key)
	if err == nil && !answersCommit(s) {
		err = answersFail(answer, where+"'s "+key+" is "+answersShow(s)+", not a commit (40 lowercase hex)")
	}
	return s, err
}

// answersEach reads text, which subject names, as a JSON array, and calls read on each element as an
// object, named by where and its number from 1. It gives how many elements there are.
func answersEach(answer, subject string, text []byte, where string, read func(answersObj, string) error) (int, error) {
	var list []json.RawMessage
	if err := answersDecode(answer, subject, text, "a JSON array", &list); err != nil {
		return 0, err
	}
	for i, raw := range list {
		at := where + " " + strconv.Itoa(i+1)
		var o answersObj
		if answersNull(raw) || json.Unmarshal(raw, &o) != nil {
			return 0, answersFail(answer, at+" is not an object")
		}
		if err := read(o, at); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}

// --- The release -------------------------------------------------------------------------------

// The keys of the release answer (GitHub's REST docs, "Get a release by tag name"): the release's
// draft and assets, each asset's name, state and digest. Every one is required there; a digest is
// a string or null.
const (
	answersDraftKey  = "draft"
	answersAssetsKey = "assets"
	answersNameKey   = "name"
	answersStateKey  = "state"
	answersDigestKey = "digest"
)

// answersDigestPrefix starts an asset's digest; its hex sum follows.
const answersDigestPrefix = "sha256:"

// answersSumLen is a SHA-256 sum's length in hex digits.
const answersSumLen = 64

// Release is a release as gh api repos/<o>/<r>/releases/tags/<tag> gives it.
type Release struct {
	Draft  bool
	Assets []Asset // in the answer's order, each name once
}

// Asset is one asset of a release.
type Asset struct {
	Name   string
	State  string // as GitHub gives it: uploaded, or open while its upload runs
	Sha256 string // its digest's 64 lowercase hex digits, or "" where GitHub gives the digest as null
}

// ParseRelease reads the release answer.
func ParseRelease(text []byte) (Release, error) {
	var top answersObj
	if err := answersDecode(ReleaseAnswer, answersWhole, text, "a JSON object", &top); err != nil {
		return Release{}, err
	}
	var r Release
	if err := answersTyped(ReleaseAnswer, "the release", top, answersDraftKey, "true or false", &r.Draft); err != nil {
		return Release{}, err
	}
	raw, err := answersValue(ReleaseAnswer, "the release", top, answersAssetsKey)
	if err != nil {
		return Release{}, err
	}
	seen := map[string]bool{}
	_, err = answersEach(ReleaseAnswer, "the release's "+answersAssetsKey, raw, "asset", func(o answersObj, at string) error {
		a, err := answersAsset(o, at)
		if err == nil && seen[a.Name] {
			err = answersFail(ReleaseAnswer, at+" is named "+answersShow(a.Name)+", as an earlier asset is")
		}
		seen[a.Name] = true
		r.Assets = append(r.Assets, a)
		return err
	})
	if err != nil {
		return Release{}, err
	}
	return r, nil
}

// answersAsset reads one asset object.
func answersAsset(o answersObj, at string) (Asset, error) {
	var a Asset
	var err error
	if a.Name, err = answersString(ReleaseAnswer, at, o, answersNameKey); err != nil {
		return a, err
	}
	if a.State, err = answersString(ReleaseAnswer, at, o, answersStateKey); err != nil {
		return a, err
	}
	raw, ok := o[answersDigestKey]
	if !ok {
		return a, answersFail(ReleaseAnswer, at+" has no "+answersDigestKey)
	}
	if answersNull(raw) {
		return a, nil
	}
	digest, err := answersString(ReleaseAnswer, at, o, answersDigestKey)
	if err != nil {
		return a, err
	}
	sum, ok := strings.CutPrefix(digest, answersDigestPrefix)
	if !ok || len(sum) != answersSumLen || !answersLowerHex(sum) {
		return a, answersFail(ReleaseAnswer, at+"'s "+answersDigestKey+" is "+answersShow(digest)+
			", not "+answersDigestPrefix+" and 64 lowercase hex")
	}
	a.Sha256 = sum
	return a, nil
}

// --- The attestations --------------------------------------------------------------------------

// The path to each attestation's signing certificate in gh attestation verify --format json, as
// bin/binary.sh's binary_attest reads it, and the certificate's keys the rules read.
const (
	answersResultKey      = "verificationResult"
	answersSignatureKey   = "signature"
	answersCertificateKey = "certificate"
	answersSignerKey      = "subjectAlternativeName"
	answersSourceRefKey   = "sourceRepositoryRef"
	answersSourceKey      = "sourceRepositoryDigest"
)

// Attestation is one attestation gh attestation verify verified, as its signing certificate names it.
type Attestation struct {
	// Signer is the certificate's subject alternative name, the identity gh matched against
	// --signer-workflow: https://github.com/<owner>/<repo>/<workflow path>@<ref> for a build on
	// GitHub Actions. It is kept whole, since a gh before 2.102.0 matched it only by its start.
	Signer       string
	SourceRef    string // the git ref the build ran from, such as refs/heads/main
	SourceCommit string // the commit the build ran at
}

// ParseAttestations reads one binary's gh attestation verify --format json answer. An answer that
// lists no attestation is an error: gh exits non-zero when it verifies none.
func ParseAttestations(text []byte) ([]Attestation, error) {
	var out []Attestation
	n, err := answersEach(AttestationAnswer, answersWhole, text, "attestation", func(o answersObj, at string) error {
		a, err := answersAttestation(o, at)
		out = append(out, a)
		return err
	})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, answersFail(AttestationAnswer, answersWhole+" lists no attestation")
	}
	return out, nil
}

// answersAttestation reads one element of the verify answer.
func answersAttestation(o answersObj, at string) (Attestation, error) {
	var a Attestation
	cert := o
	where := at
	for _, key := range []string{answersResultKey, answersSignatureKey, answersCertificateKey} {
		next, err := answersObject(AttestationAnswer, where, cert, key)
		if err != nil {
			return a, err
		}
		cert, where = next, where+"'s "+key
	}
	var err error
	if a.Signer, err = answersString(AttestationAnswer, where, cert, answersSignerKey); err != nil {
		return a, err
	}
	if a.SourceRef, err = answersString(AttestationAnswer, where, cert, answersSourceRefKey); err != nil {
		return a, err
	}
	a.SourceCommit, err = answersCommitAt(AttestationAnswer, where, cert, answersSourceKey)
	return a, err
}

// --- The refs ----------------------------------------------------------------------------------

// The refs git ls-remote is asked for, by exact name. answersPeeled ends the line git prints for an
// annotated tag's commit, after the line for the tag object itself.
const (
	answersStableRef     = "refs/heads/stable"
	answersPrereleaseRef = "refs/heads/prerelease"
	answersTagsDir       = "refs/tags/"
	answersPeeled        = "^{}"
)

// Refs are the commits git ls-remote <repo URL> refs/heads/stable refs/heads/prerelease
// refs/tags/<tag> refs/tags/<tag>^{} names.
type Refs struct {
	Stable     string // the commit refs/heads/stable is on
	Prerelease string // the commit refs/heads/prerelease is on
	// Commit is the commit the tag is on: its ^{} line's for an annotated tag, else its own line's.
	Commit string
	// TagObject is an annotated tag's object, from the tag's own line, which is never a commit to
	// check. It is "" for a lightweight tag, as a published release's tag is: there, the tag's line
	// is Commit and git prints no ^{} line.
	TagObject string
}

// ParseRefs reads git ls-remote's answer for tag. Each line must be a commit, a tab and a ref name.
// A line is taken only by its exact name, so refs/heads/x/stable or refs/tags/stable is passed over,
// never matched by its tail as git ls-remote's own patterns match. It is an error when stable,
// prerelease or the tag has no line, when a name has two, or when a ^{} line has no tag line.
func ParseRefs(tag string, text []byte) (Refs, error) {
	if tag == "" {
		return Refs{}, answersFail(RefsAnswer, "no tag was given to read its line by")
	}
	if answersEmpty(text) {
		return Refs{}, answersFail(RefsAnswer, answersWhole+" is empty")
	}
	tagRef := answersTagsDir + tag
	want := map[string]string{answersStableRef: "", answersPrereleaseRef: "", tagRef: "", tagRef + answersPeeled: ""}
	for n, line := range answersLines(text) {
		where := "line " + strconv.Itoa(n+1)
		commit, ref, ok := strings.Cut(line, "\t")
		if !ok || ref == "" || strings.Contains(ref, "\t") {
			return Refs{}, answersFail(RefsAnswer, where+" is not a commit, a tab and a ref: "+answersShow(line))
		}
		if !answersCommit(commit) {
			return Refs{}, answersFail(RefsAnswer, where+" names "+answersShow(commit)+", not a commit (40 lowercase hex)")
		}
		got, asked := want[ref]
		if !asked {
			continue
		}
		if got != "" {
			return Refs{}, answersFail(RefsAnswer, where+" names "+answersShow(ref)+" a second time")
		}
		want[ref] = commit
	}
	for _, ref := range []string{answersStableRef, answersPrereleaseRef, tagRef} {
		if want[ref] == "" {
			return Refs{}, answersFail(RefsAnswer, "it has no "+answersShow(ref)+" line")
		}
	}
	r := Refs{Stable: want[answersStableRef], Prerelease: want[answersPrereleaseRef], Commit: want[tagRef]}
	if peeled := want[tagRef+answersPeeled]; peeled != "" {
		r.Commit, r.TagObject = peeled, want[tagRef]
	}
	return r, nil
}

// --- The rulesets ------------------------------------------------------------------------------

// The keys of each ruleset in the rulesets list (GitHub's REST docs, "Get all repository rulesets").
// id, name and enforcement are required there; source_type is not.
const (
	answersIDKey          = "id"
	answersEnforcementKey = "enforcement"
	answersSourceTypeKey  = "source_type"
)

// Ruleset is one ruleset of gh api repos/<o>/<r>/rulesets.
type Ruleset struct {
	ID          int64  // a positive whole number
	Name        string // as GitHub gives it, such as locked
	Enforcement string // as GitHub gives it: active, evaluate or disabled
	// SourceType is what holds the ruleset: Repository, Organization or Enterprise. It is "" where
	// the answer has no source_type, which GitHub's docs allow.
	SourceType string
}

// ParseRulesets reads the rulesets list. An empty list is a list: the rules name a missing ruleset.
func ParseRulesets(text []byte) ([]Ruleset, error) {
	out := []Ruleset{}
	_, err := answersEach(RulesetsAnswer, answersWhole, text, "ruleset", func(o answersObj, at string) error {
		r, err := answersRuleset(o, at)
		out = append(out, r)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// answersRuleset reads one ruleset object.
func answersRuleset(o answersObj, at string) (Ruleset, error) {
	var r Ruleset
	raw, err := answersValue(RulesetsAnswer, at, o, answersIDKey)
	if err != nil {
		return r, err
	}
	if r.ID, err = strconv.ParseInt(string(bytes.TrimSpace(raw)), 10, 64); err != nil || r.ID <= 0 {
		return r, answersFail(RulesetsAnswer, at+"'s "+answersIDKey+" is "+answersShow(string(raw))+", not a positive whole number")
	}
	if r.Name, err = answersString(RulesetsAnswer, at, o, answersNameKey); err != nil {
		return r, err
	}
	if r.Enforcement, err = answersString(RulesetsAnswer, at, o, answersEnforcementKey); err != nil {
		return r, err
	}
	if _, ok := o[answersSourceTypeKey]; ok {
		r.SourceType, err = answersString(RulesetsAnswer, at, o, answersSourceTypeKey)
	}
	return r, err
}

// --- The compare answer ------------------------------------------------------------------------

// answersStatusKey is the compare answer's status (GitHub's REST docs, "Compare two commits"): one of
// diverged, ahead, behind and identical, required there.
const answersStatusKey = "status"

// Compare is gh api repos/<o>/<r>/compare/<stable>...<tag commit>'s answer.
type Compare struct {
	Status string // as GitHub gives it: ahead, behind, identical or diverged
}

// ParseCompare reads the compare answer.
func ParseCompare(text []byte) (Compare, error) {
	var top answersObj
	if err := answersDecode(CompareAnswer, answersWhole, text, "a JSON object", &top); err != nil {
		return Compare{}, err
	}
	status, err := answersString(CompareAnswer, "the comparison", top, answersStatusKey)
	if err != nil {
		return Compare{}, err
	}
	return Compare{Status: status}, nil
}
