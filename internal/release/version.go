package release

import "strings"

const (
	// versionSep splits a version into fields, as IFS=. read -a does.
	versionSep = "."
	// versionCompared is how many fields version_gt compares: 0, 1 and 2. A fourth is never read.
	versionCompared = 3
	// asciiSpace is [:space:] in the C locale: what stage_of takes off a value's end.
	asciiSpace = " \t\n\v\f\r"
	// stageComment starts the part of a stage: value that stage_of drops.
	stageComment = "#"
	// stagePrefix starts a stage: value that names a version.
	stagePrefix = "v"
)

// What StageOf gives for a value that names no version.
const (
	StageNone = "-"   // nothing is left once the comment, the blanks and the quotes are off
	StageBad  = "bad" // anything else that is not v<x.y.z>
)

// VersionGT is version_gt <a> <b> (bin/lib/board.sh): true when the version a is above b, field by
// field, for x.y.z, which every caller passes. On other input it answers as bash 3.2's version_gt
// does under swarm.sh's set -u:
//   - each side is cut at its first newline, the one line the here-string reads, then split at each
//     dot as IFS=. read -a splits it: an empty field between two dots stays, and one trailing dot
//     makes no field;
//   - fields 0, 1 and 2 are compared in turn, and the first that differs decides. A fourth field is
//     never read, so 1.2.3.9 is not above 1.2.3;
//   - a field that either side lacks ends it as false, as bash dies there on the unset array element.
//     So 1.2 is above 1.1.9, where field 1 decides first, and 1.2.0 is not above 1.2;
//   - an empty field reads as 0, as 10# with no digits does;
//   - a field holding anything but ASCII digits is neither above nor below the other side, as both of
//     bash's tests fail on it, so the next field decides: x.0.0 is not above 1.0.0, and 1.x.5 is above
//     1.0.0. Bash's arithmetic would read a sign or a blank in a field as part of an expression; here
//     such a field is not digits, and no caller passes one;
//   - digits read as a 64-bit number that wraps past 2^63-1, as bash's arithmetic reads them.
func VersionGT(a, b string) bool {
	x, y := versionFields(a), versionFields(b)
	for i := range versionCompared {
		if i >= len(x) || i >= len(y) {
			return false
		}
		p, pok := VersionField(x[i])
		q, qok := VersionField(y[i])
		if !pok || !qok || p == q {
			continue
		}
		return p > q
	}
	return false
}

// versionFields is `IFS=. read -r -a f <<< "$s"`: s's first line split at each dot, with no field for
// an empty line or for one trailing dot.
func versionFields(s string) []string {
	s, _, _ = strings.Cut(s, "\n")
	if s == "" {
		return nil
	}
	f := strings.Split(s, versionSep)
	if f[len(f)-1] == "" {
		f = f[:len(f)-1]
	}
	return f
}

// VersionField is $((10#<s>)) for a version field s of ASCII digits, the empty field too, which
// reads as 0: the field's value, wrapping past 2^63-1 as bash's 64-bit arithmetic does. ok is false
// for anything else. It is the one copy of that read: a caller that takes a stage's fields apart
// calls it.
func VersionField(s string) (n int64, ok bool) {
	for i := range len(s) {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int64(c-'0')
	}
	return n, true
}

// StageOf is stage_of <value> (bin/lib/board.sh): what an epic's stage: value names. It cuts the value
// at its first #, a # inside quotes too, takes the trailing whitespace off ([:space:] in the C locale,
// a CR among it), and then one matching pair of double or single quotes around the rest. What is left
// gives x.y.z when it is v<x>.<y>.<z>, each field one or more ASCII digits kept as written, leading
// zeros too; StageNone when nothing is left; and StageBad for anything else, such as a quote with no
// match, a blank before the v, v1.2 or v1.2.3-rc1.
func StageOf(v string) string {
	v, _, _ = strings.Cut(v, stageComment)
	v = strings.TrimRight(v, asciiSpace)
	if n := len(v); n >= 2 && (v[0] == '"' && v[n-1] == '"' || v[0] == '\'' && v[n-1] == '\'') {
		v = v[1 : n-1]
	}
	if v == "" {
		return StageNone
	}
	if xyz, ok := TagVersion(v); ok {
		return xyz
	}
	return StageBad
}

// HighestTag is newest_tag's pick (bin/lib/board.sh) over names: the index of the v<x.y.z> name
// (TagVersion) whose x.y.z is the highest by VersionGT, the first of equal ones, or -1 when no name is
// one. It is the one copy of that rule: epicguard's newest tag and next's stage step call it.
func HighestTag(names []string) int {
	best, bestV := -1, ""
	for i, n := range names {
		if v, ok := TagVersion(n); ok && (best < 0 || VersionGT(v, bestV)) {
			best, bestV = i, v
		}
	}
	return best
}

// TagVersion is bash's [[ <s> =~ ^v([0-9]+\.[0-9]+\.[0-9]+)$ ]]: x.y.z, as written, when s is exactly v
// then three fields of one or more ASCII digits joined by dots; ok is false for anything else. StageOf
// reads a stage: value through it, and newest_tag a tag name, which takes no comment or quotes off.
func TagVersion(s string) (xyz string, ok bool) {
	rest, found := strings.CutPrefix(s, stagePrefix)
	f := strings.Split(rest, versionSep)
	if !found || len(f) != versionCompared {
		return "", false
	}
	for _, d := range f {
		if _, digits := VersionField(d); !digits || d == "" {
			return "", false
		}
	}
	return rest, true
}
