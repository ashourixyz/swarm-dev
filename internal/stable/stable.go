package stable

// stable.go judges a release tag from the parsed answers, before the stable branch moves to it and
// after, as bin/binary.sh's binary_attest judges a binary. Every input is checked first, and an
// input that fails its check is an *InputError: no rule runs on it and no command is built from it.
// Each rule that fails is a Miss, named by its kind. Before gives the three commands that move stable
// only when it finds no miss, and it runs none of them.

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The tag and the repo as the rules take them: a tag is v<major>.<minor>.<patch>, as a release's tag
// is, and a repo is owner/name in the letters, digits, '.', '_' and '-' GitHub allows in a name.
// Go's $ matches only at the end of the text, so a trailing newline fails too.
const (
	stableTagPattern  = `^v[0-9]+\.[0-9]+\.[0-9]+$`
	stableRepoPattern = `^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`
)

var (
	stableTagRE  = regexp.MustCompile(stableTagPattern)
	stableRepoRE = regexp.MustCompile(stableRepoPattern)
)

// stableDotNames are the two names that are a step in a path, not a name: repos/../x/rulesets/1 is
// another path. GitHub allows neither as an owner or a repo.
var stableDotNames = []string{".", ".."}

// The values the rules match, as GitHub and git give them.
const (
	stableUploaded = "uploaded" // an asset whose upload has ended (the release's asset state)
	stableLocked   = "locked"   // the ruleset that keeps stable from moving
	stableActive   = "active"   // a ruleset that is enforced
	stableDisabled = "disabled" // a ruleset that is not
	// stableRepoSource is the source_type of a ruleset the repo holds itself. The rulesets list also
	// gives each ruleset an organization or enterprise holds over the repo, which a PUT to
	// repos/<repo>/rulesets/<id> cannot change.
	stableRepoSource = "Repository"
	// stableSignerAt starts a signing certificate's subject alternative name for a build on GitHub
	// Actions: https://github.com/<owner>/<repo>/<workflow path>@<ref>.
	stableSignerAt = "https://github.com/"
	// stableSourceRef is the ref a release binary's build runs from, bin/binary.sh's
	// BINARY_SOURCE_REF. release.yml runs on a push to main, so its signing certificate names the
	// workflow at this ref too.
	stableSourceRef = "refs/heads/main"
)

// The compare answer's statuses, for compare/<stable>...<the tag's commit>: ahead is the tag's
// commit ahead of stable, so stable moves there as a fast-forward.
const (
	stableAhead     = "ahead"
	stableIdentical = "identical"
	stableBehind    = "behind"
	stableDiverged  = "diverged"
)

// The parts of a line of the checksum file, in sha256sum's format: the sum, a space, then a space
// (text mode) or a * (binary mode), then the file's name, as bin/binary.sh's BINARY_SUM_RE reads it.
const (
	stableSumSep   = " "
	stableSumModes = " *"
)

// InputError is an input the rules refuse before any rule runs or any command is built.
type InputError struct {
	Input string // what was refused, such as "the tag" or "refs/heads/stable's commit"
	Why   string // what is wrong with it
}

func (e *InputError) Error() string {
	return e.Input + " " + e.Why + ", so nothing was judged and no command was built"
}

// stableShowMax is how many bytes of a value a miss or a refusal quotes. It holds a whole signer or
// checksum line, which answersShowMax cuts before the part that differs, and still bounds a value
// that came over the network.
const stableShowMax = 256

// stableEmpty follows an empty value in a miss or a refusal, so that "" reads as nothing given.
const stableEmpty = " (empty)"

// stableShow is v quoted, its control characters escaped, and cut to stableShowMax bytes. An empty v
// is "" (empty).
func stableShow(v string) string {
	if v == "" {
		return strconv.Quote(v) + stableEmpty
	}
	if len(v) > stableShowMax {
		return strconv.Quote(v[:stableShowMax]) + "..."
	}
	return strconv.Quote(v)
}

// stableRefuse is an *InputError for input, with why.
func stableRefuse(input, why string) error { return &InputError{Input: input, Why: why} }

// MissKind names a rule that failed.
type MissKind string

// The kinds of miss. Before gives every kind but MissStable and MissInactive, and After gives those
// two, MissPrerelease, MissNoLocked, MissLockedTwice and MissLockedSource.
const (
	MissDraft          MissKind = "draft"             // the release is a draft
	MissAsset          MissKind = "asset-missing"     // the release has no asset of a name the contract gives a binary
	MissChecksums      MissKind = "checksums-missing" // the release has no checksum file
	MissLicences       MissKind = "licences-missing"  // the release has no licences file
	MissNotUploaded    MissKind = "not-uploaded"      // an asset's state is not uploaded
	MissNoDigest       MissKind = "no-digest"         // the release gives no digest for an asset
	MissUnread         MissKind = "unread"            // no download of a binary was given
	MissDigest         MissKind = "digest-differs"    // a download's sha256 is not its asset's digest
	MissSumsUnreadable MissKind = "sums-unreadable"   // the checksum file is empty, or a line is not sha256sum's
	MissSumsLine       MissKind = "sums-line"         // the checksum file has no line for a binary, or more than one
	MissSums           MissKind = "sums-differs"      // a binary's sha256 is not its checksum line's
	MissUnattested     MissKind = "unattested"        // a binary was given no attestation
	MissSigner         MissKind = "signer"            // an attestation is signed by another workflow
	MissSourceRef      MissKind = "source-ref"        // an attestation's build ran from another ref
	MissSourceCommit   MissKind = "source-commit"     // an attestation's build ran at another commit
	MissTagObject      MissKind = "tag-object"        // the tag is a tag object with no peeled commit
	MissPrerelease     MissKind = "prerelease"        // prerelease is not on the tag's commit
	MissIdentical      MissKind = "compare-identical" // stable is already on the tag's commit
	MissBehind         MissKind = "compare-behind"    // the tag's commit is behind stable: stable is past the tag
	MissDiverged       MissKind = "compare-diverged"  // stable and the tag each have commits the other lacks
	MissCompare        MissKind = "compare-status"    // compare gives a status that is none of GitHub's four
	MissNoLocked       MissKind = "no-locked"         // no ruleset is named locked
	MissLockedTwice    MissKind = "locked-twice"      // more than one ruleset is named locked
	MissLockedSource   MissKind = "locked-source"     // the locked ruleset is not known to be the repo's own
	MissStable         MissKind = "stable"            // after the move: stable is not on the tag's commit
	MissInactive       MissKind = "not-active"        // after the move: the locked ruleset is not active
)

// Miss is one rule that failed, with one line for a person that names what it found.
type Miss struct {
	Kind MissKind
	Text string
}

// Binary is what the reads give for one binary the contract names.
type Binary struct {
	Sha256       string        // the downloaded file's SHA-256, 64 lowercase hex digits
	Attestations []Attestation // gh attestation verify's answer for the file, parsed
}

// Facts are the parsed answers Before judges for one tag.
type Facts struct {
	Tag      string // the release's tag, v<major>.<minor>.<patch>
	Repo     string // the repo the release is in, owner/name
	Contract Contract
	Release  Release
	Binaries map[string]Binary // by the asset name the contract gives each
	Sums     []byte            // the checksum file the contract names, as downloaded
	Refs     Refs              // parsed for Tag
	Compare  Compare           // compare/<Refs.Stable>...<Refs.Commit>
	Rulesets []Ruleset
}

// Before judges whether stable may move to f.Tag. It refuses f with an *InputError when an input
// fails its check. Else it gives each miss, in a fixed order, and no commands; or, with no miss, the
// three commands that move stable, in order: turn the locked ruleset off, push the tag's commit to
// stable, turn the ruleset on again. The push is plain, with no --force and no + refspec, so git
// refuses a move that is not a fast-forward. Before runs none of them.
func Before(f Facts) ([]Miss, []string, error) {
	if err := stableCheckFacts(f); err != nil {
		return nil, nil, err
	}
	j := &stableJudge{f: f, assets: map[string]Asset{}}
	for _, a := range f.Release.Assets {
		j.assets[a.Name] = a
	}
	if f.Release.Draft {
		j.miss(MissDraft, "the release of "+f.Tag+" is a draft")
	}
	j.checksums()
	j.uploaded(f.Contract.Licences, MissLicences, "the licences file the contract names")
	for _, a := range f.Contract.Assets {
		j.binary(a)
	}
	j.refs()
	locked, _ := stableLockedOne(&j.misses, f.Rulesets)
	if len(j.misses) > 0 {
		return j.misses, nil, nil
	}
	cmds, err := stableCommands(f.Repo, strconv.FormatInt(locked.ID, 10), f.Refs.Commit)
	return nil, cmds, err
}

// After judges whether stable has moved to tag: stable and prerelease on the tag's commit, and one
// ruleset named locked, whose enforcement is active. refs are parsed for tag. It refuses an input
// that fails its check with an *InputError, and else gives each miss, none on a pass.
func After(tag string, refs Refs, rulesets []Ruleset) ([]Miss, error) {
	if err := stableCheckTag(tag); err != nil {
		return nil, err
	}
	if err := stableCheckRefs(refs); err != nil {
		return nil, err
	}
	var misses []Miss
	if refs.Stable != refs.Commit {
		misses = append(misses, Miss{MissStable, "stable is on " + refs.Stable + ", not " + tag + "'s commit " + refs.Commit})
	}
	if refs.Prerelease != refs.Commit {
		misses = append(misses, stablePrereleaseMiss(tag, refs))
	}
	if locked, ok := stableLockedOne(&misses, rulesets); ok && locked.Enforcement != stableActive {
		misses = append(misses, Miss{MissInactive, "the locked ruleset's enforcement is " +
			stableShow(locked.Enforcement) + ", not " + stableActive})
	}
	return misses, nil
}

// stableCommands gives the three commands that move stable to commit through repo's ruleset id, in
// order. It checks each argument first, and builds no command when one fails.
func stableCommands(repo, id, commit string) ([]string, error) {
	if err := stableCheckRepo(repo); err != nil {
		return nil, err
	}
	if err := stableCheckID(id); err != nil {
		return nil, err
	}
	if err := stableCheckCommit("the tag's commit", commit); err != nil {
		return nil, err
	}
	ruleset := "gh api --method PUT repos/" + repo + "/rulesets/" + id + " -f enforcement="
	return []string{
		ruleset + stableDisabled,
		"git push origin " + commit + ":" + answersStableRef,
		ruleset + stableActive,
	}, nil
}

// --- The input checks --------------------------------------------------------------------------

// stableCheckTag refuses a tag that is not v<major>.<minor>.<patch>.
func stableCheckTag(tag string) error {
	if !stableTagRE.MatchString(tag) {
		return stableRefuse("the tag", "is "+stableShow(tag)+", not v<major>.<minor>.<patch>")
	}
	return nil
}

// stableCheckRepo refuses a repo that is not owner/name, or whose owner or name is . or ..
func stableCheckRepo(repo string) error {
	owner, name, _ := strings.Cut(repo, "/")
	for _, dots := range stableDotNames {
		if owner == dots || name == dots {
			return stableRefuse("the repo", "is "+stableShow(repo)+", which names "+dots+" in place of a name")
		}
	}
	if !stableRepoRE.MatchString(repo) {
		return stableRefuse("the repo", "is "+stableShow(repo)+", not owner/name in letters, digits, '.', '_' and '-'")
	}
	return nil
}

// stableCheckID refuses a ruleset id that is not a positive whole number in decimal, as GitHub
// gives it: no sign, no leading zero, and no more than an int64 holds.
func stableCheckID(id string) error {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 || strconv.FormatInt(n, 10) != id {
		return stableRefuse("the ruleset id", "is "+stableShow(id)+", not a positive whole number in decimal")
	}
	return nil
}

// stableCheckCommit refuses a commit, which input names, that is not 40 lowercase hex.
func stableCheckCommit(input, commit string) error {
	if !answersCommit(commit) {
		return stableRefuse(input, "is "+stableShow(commit)+", not a commit (40 lowercase hex)")
	}
	return nil
}

// stableCheckRefs refuses refs whose stable, prerelease or tag commit is not a commit, or whose tag
// object is set and not one.
func stableCheckRefs(r Refs) error {
	for _, c := range []struct{ input, commit string }{
		{answersStableRef + "'s commit", r.Stable},
		{answersPrereleaseRef + "'s commit", r.Prerelease},
		{"the tag's commit", r.Commit},
	} {
		if err := stableCheckCommit(c.input, c.commit); err != nil {
			return err
		}
	}
	if r.TagObject != "" {
		return stableCheckCommit("the tag's object", r.TagObject)
	}
	return nil
}

// stableCheckFacts checks every input of f before Before judges it: the tag, the repo, the contract,
// the release's asset names, every commit and every download's sha256.
func stableCheckFacts(f Facts) error {
	if err := stableCheckTag(f.Tag); err != nil {
		return err
	}
	if err := stableCheckRepo(f.Repo); err != nil {
		return err
	}
	if err := stableCheckContract(f.Contract); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, a := range f.Release.Assets {
		if seen[a.Name] {
			return stableRefuse("the release", "names the asset "+stableShow(a.Name)+" twice")
		}
		seen[a.Name] = true
	}
	if err := stableCheckRefs(f.Refs); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(f.Binaries)) {
		b := f.Binaries[name]
		if len(b.Sha256) != answersSumLen || !answersLowerHex(b.Sha256) {
			return stableRefuse(name+"'s sha256", "is "+stableShow(b.Sha256)+", not 64 lowercase hex")
		}
		for i, a := range b.Attestations {
			at := name + "'s attestation " + strconv.Itoa(i+1) + "'s source commit"
			if err := stableCheckCommit(at, a.SourceCommit); err != nil {
				return err
			}
		}
	}
	return nil
}

// stableCheckContract refuses a contract with no asset, a name that is empty, or no checksum file,
// licences file or signer: with nothing to check, every asset rule would pass.
func stableCheckContract(c Contract) error {
	if len(c.Assets) == 0 {
		return stableRefuse("the contract", "names no asset")
	}
	for _, a := range c.Assets {
		if a.Name == "" {
			return stableRefuse("the contract", "names an asset for "+stableShow(a.Platform)+" with no name")
		}
	}
	if c.Checksums == "" {
		return stableRefuse("the contract", "names no checksum file")
	}
	if c.Licences == "" {
		return stableRefuse("the contract", "names no licences file")
	}
	if c.Signer == "" {
		return stableRefuse("the contract", "names no signer")
	}
	return nil
}

// --- The rules ---------------------------------------------------------------------------------

// stableJudge gathers Before's misses over one set of facts.
type stableJudge struct {
	f      Facts
	assets map[string]Asset // the release's assets, by name
	// sums are the checksum file's sums, by the name each line gives. sumsRead is false when the
	// file is missing, unfinished or unreadable, which a miss already names, so no binary's line
	// is checked against it.
	sums     map[string][]string
	sumsRead bool
	misses   []Miss
}

// miss adds a miss of kind.
func (j *stableJudge) miss(kind MissKind, text string) { j.misses = append(j.misses, Miss{kind, text}) }

// uploaded gives the release's asset of name, and true. It adds a miss and gives false when the
// release has no such asset, a miss of kind missing, or its upload has not ended. what says what the
// contract names the asset as.
func (j *stableJudge) uploaded(name string, missing MissKind, what string) (Asset, bool) {
	a, ok := j.assets[name]
	if !ok {
		j.miss(missing, "the release has no "+name+", "+what)
		return a, false
	}
	if a.State != stableUploaded {
		j.miss(MissNotUploaded, name+"'s state is "+stableShow(a.State)+", not "+stableUploaded)
		return a, false
	}
	return a, true
}

// digest adds a miss when the release gives no digest for asset a, or one that is not got, the
// download's sha256.
func (j *stableJudge) digest(a Asset, got string) {
	switch {
	case a.Sha256 == "":
		j.miss(MissNoDigest, "the release gives no digest for "+a.Name+", so its download cannot be checked")
	case a.Sha256 != got:
		j.miss(MissDigest, "the download of "+a.Name+" has sha256 "+got+", but the release's digest is "+a.Sha256)
	}
}

// checksums checks the checksum file: in the release and uploaded, its download its digest, and
// every line in sha256sum's format. It then reads the lines into j.sums.
func (j *stableJudge) checksums() {
	name := j.f.Contract.Checksums
	a, ok := j.uploaded(name, MissChecksums, "the checksum file the contract names")
	if !ok {
		return
	}
	sum := sha256.Sum256(j.f.Sums)
	j.digest(a, hex.EncodeToString(sum[:]))
	if answersEmpty(j.f.Sums) {
		j.miss(MissSumsUnreadable, name+" is empty")
		return
	}
	j.sums = map[string][]string{}
	for n, line := range answersLines(j.f.Sums) {
		sum, file, ok := stableSumLine(line)
		if !ok {
			j.miss(MissSumsUnreadable, name+" line "+strconv.Itoa(n+1)+" is not a sha256sum line: "+stableShow(line))
			return
		}
		j.sums[file] = append(j.sums[file], sum)
	}
	j.sumsRead = true
}

// stableSumLine reads one line of the checksum file: 64 lowercase hex digits, a space, a space or a
// *, and a name that is not empty.
func stableSumLine(line string) (sum, name string, ok bool) {
	if len(line) < answersSumLen+len(stableSumSep)+2 {
		return "", "", false
	}
	sum, rest := line[:answersSumLen], line[answersSumLen:]
	rest, sep := strings.CutPrefix(rest, stableSumSep)
	if !answersLowerHex(sum) || !sep || !strings.ContainsRune(stableSumModes, rune(rest[0])) {
		return "", "", false
	}
	return sum, rest[1:], true
}

// binary checks the binary the contract's asset ca names: in the release and uploaded, its download
// given, its sha256 its digest and its checksum line, and an attestation from the contract's signer.
func (j *stableJudge) binary(ca ContractAsset) {
	a, ok := j.uploaded(ca.Name, MissAsset, "the binary the contract names for "+ca.Platform)
	if !ok {
		return
	}
	b, given := j.f.Binaries[ca.Name]
	if !given {
		j.miss(MissUnread, "no download of "+ca.Name+" was given to check")
		return
	}
	j.digest(a, b.Sha256)
	if j.sumsRead {
		file := j.f.Contract.Checksums
		switch lines := j.sums[ca.Name]; {
		case len(lines) == 0:
			j.miss(MissSumsLine, file+" has no line for "+ca.Name)
		case len(lines) > 1:
			j.miss(MissSumsLine, file+" names "+ca.Name+" on "+strconv.Itoa(len(lines))+" lines, not one")
		case lines[0] != b.Sha256:
			j.miss(MissSums, ca.Name+" has sha256 "+b.Sha256+", but its line in "+file+" says "+lines[0])
		}
	}
	j.attested(ca.Name, b.Attestations)
}

// attested adds a miss for each check each of a binary's attestations fails, when none passes all
// three: signed by the contract's signer at stableSourceRef, built from stableSourceRef, and built at
// the tag's commit. These are binary_attest's three checks (bin/binary.sh).
func (j *stableJudge) attested(name string, atts []Attestation) {
	if len(atts) == 0 {
		j.miss(MissUnattested, name+" has no attestation")
		return
	}
	signer := stableSignerAt + j.f.Repo + "/" + j.f.Contract.Signer + "@" + stableSourceRef
	commit := j.f.Refs.Commit
	var found []Miss
	for i, a := range atts {
		at := name + "'s attestation " + strconv.Itoa(i+1) + " of " + strconv.Itoa(len(atts))
		var fails []Miss
		if a.Signer != signer {
			fails = append(fails, Miss{MissSigner, at + " is signed by " + stableShow(a.Signer) + ", not " + signer})
		}
		if a.SourceRef != stableSourceRef {
			fails = append(fails, Miss{MissSourceRef, at + " was built from " + stableShow(a.SourceRef) + ", not " + stableSourceRef})
		}
		if a.SourceCommit != commit {
			fails = append(fails, Miss{MissSourceCommit, at + " was built at " + a.SourceCommit + ", not " +
				j.f.Tag + "'s commit " + commit})
		}
		if len(fails) == 0 {
			return
		}
		found = append(found, fails...)
	}
	j.misses = append(j.misses, found...)
}

// refs checks the refs and the compare answer: the tag peeled to a commit, prerelease on that
// commit, and stable behind it, so that it moves there as a fast-forward.
func (j *stableJudge) refs() {
	r, tag := j.f.Refs, j.f.Tag
	// ParseRefs never gives a tag object as the commit: it takes the ^{} line's commit for an
	// annotated tag. This holds for refs read another way.
	if r.TagObject != "" && r.TagObject == r.Commit {
		j.miss(MissTagObject, tag+"'s tag is the tag object "+r.TagObject+", with no peeled commit")
	}
	if r.Prerelease != r.Commit {
		j.misses = append(j.misses, stablePrereleaseMiss(tag, r))
	}
	switch status := j.f.Compare.Status; status {
	case stableAhead:
	case stableIdentical:
		j.miss(MissIdentical, "stable is already on "+tag+"'s commit, so there is nothing to move")
	case stableBehind:
		j.miss(MissBehind, "stable is ahead of "+tag+", so moving it there would take commits off it")
	case stableDiverged:
		j.miss(MissDiverged, "stable and "+tag+" have diverged, so stable cannot move there as a fast-forward")
	default:
		j.miss(MissCompare, "the compare of stable with "+tag+" gives the status "+stableShow(status)+", not "+stableAhead)
	}
}

// stablePrereleaseMiss is the miss for prerelease on another commit than tag's.
func stablePrereleaseMiss(tag string, r Refs) Miss {
	return Miss{MissPrerelease, "prerelease is on " + r.Prerelease + ", not " + tag + "'s commit " + r.Commit}
}

// stableLockedOne gives the one ruleset named exactly locked, and true. With none, more than one, or
// one whose source_type is not Repository, it adds that miss to misses and gives false. A ruleset
// with no source_type is not known to be the repo's own, so it misses too.
func stableLockedOne(misses *[]Miss, rulesets []Ruleset) (Ruleset, bool) {
	var locked []Ruleset
	var ids []string
	for _, r := range rulesets {
		if r.Name == stableLocked {
			locked = append(locked, r)
			ids = append(ids, strconv.FormatInt(r.ID, 10))
		}
	}
	switch len(locked) {
	case 1:
		r := locked[0]
		if r.SourceType == stableRepoSource {
			return r, true
		}
		*misses = append(*misses, Miss{MissLockedSource, "the locked ruleset (id " + ids[0] + ") has the source_type " +
			stableShow(r.SourceType) + ", not " + stableRepoSource + ", so the repository's own ruleset commands cannot change it"})
	case 0:
		*misses = append(*misses, Miss{MissNoLocked, "no ruleset is named " + stableLocked})
	default:
		*misses = append(*misses, Miss{MissLockedTwice, strconv.Itoa(len(locked)) + " rulesets are named " +
			stableLocked + " (ids " + strings.Join(ids, ", ") + "), not one"})
	}
	return Ruleset{}, false
}
