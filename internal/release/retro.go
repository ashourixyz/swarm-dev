package release

import (
	"regexp"
	"strconv"
	"strings"
)

// The shapes RetroDone checks, each as bash's [[ =~ ]] matches it: [0-9] is an ASCII digit, and $ is
// the end of the value.
var (
	// retroXYZ is a version or tag argument, x.y.z.
	retroXYZ = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	// retroDay is done:'s value, YYYY-MM-DD.
	retroDay = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	// retroCovers is covers:'s value, v<a.b.c>..v<x.y.z>, with a.b.c and x.y.z as its two groups.
	retroCovers = regexp.MustCompile(`^v([0-9]+\.[0-9]+\.[0-9]+)\.\.v([0-9]+\.[0-9]+\.[0-9]+)$`)
)

const (
	// retroFence is the line that opens a retro file's front matter on line 1, and the next one that
	// closes it.
	retroFence = "---"
	// retroDir is the retro files' folder under the board, with the v that starts each file's name;
	// retroExt ends the name.
	retroDir = "retros/v"
	retroExt = ".md"
	// retroKeyBlanks are what retro_fm's sub(/^[ \t]+/) takes off the front of a value.
	retroKeyBlanks = " \t"
	// retroRefDash starts an argument git would read as an option, which retro_done refuses as a ref.
	retroRefDash = "-"
)

// RetroDone is retro_done <ref> <version> <tag> (bin/lib/board.sh): done is true when
// <BoardRel>retros/v<version>.md at git ref is a done retro covering version. Its first front-matter
// block (from a --- on line 1 to the next ---) has `done: YYYY-MM-DD` and `covers: v<a.b.c>..v<x.y.z>`,
// one line each, no quotes and nothing after the value, with x.y.z equal to version and a.b.c at or
// before tag. On a pass, line is `covers v<a.b.c>..v<x.y.z>, done <date>`; otherwise it says why, and
// it is bash's line for each reason, word for word. A file in retros/ with neither field is a note,
// and fails as one.
//
// It reads the file with one git show <ref>:<path> through d.Git, never the checkout, and reads only
// d.Repo, d.ProjectDir, d.Board, d.BoardRel and d.BoardInRepo. A board outside the repo has no retro
// file at any ref, so there it always fails, naming d.Board, and runs no git. A show cut at gitBound
// gives `git show <ref>:<path> gave no answer within 30 s`, where bash's show had no bound and
// waited: `no <path> at <ref>` would call the file missing. A git that could not start fails as a
// failed show does, with that line, as bash's git did when it could not start. The show does not end
// at the report's deadline (ReportEnd): bash's git show never did, and only the gates' gh calls end
// there.
func (d Deps) RetroDone(ref, version, tag string) (line string, done bool) {
	if ref == "" || strings.HasPrefix(ref, retroRefDash) {
		return "retro_done: '" + ref + "' is not a git ref", false
	}
	if !retroXYZ.MatchString(version) || !retroXYZ.MatchString(tag) {
		return "retro_done: '" + version + "' and '" + tag + "' must each be x.y.z", false
	}
	if !d.BoardInRepo {
		return "no retro file can be read at " + ref + ": the board (" + d.Board + ") is outside the project's repo", false
	}
	path := d.BoardRel + retroDir + version + retroExt
	at := path + " at " + ref
	r, answered := d.Git("show", ref+":"+path)
	if !answered && r.TimedOut {
		return "git show " + ref + ":" + path + " gave no answer within " + strconv.Itoa(int(gitBound.Seconds())) + " s", false
	}
	if !answered || r.Code != 0 {
		return "no " + at, false
	}
	lines := retroLines(r.Stdout)
	day, covers := retroFM(lines, "done"), retroFM(lines, "covers")
	switch {
	case day == "" && covers == "":
		return at + " has neither done: nor covers: in its front matter, so it is a note, not a retro", false
	case day == "":
		return at + " has no done: in its front matter", false
	case !retroDay.MatchString(day):
		return at + ": done: '" + day + "' is not YYYY-MM-DD", false
	case covers == "":
		return at + " has no covers: in its front matter", false
	}
	m := retroCovers.FindStringSubmatch(covers)
	if m == nil {
		return at + ": covers: '" + covers + "' is not v<a.b.c>..v<x.y.z>", false
	}
	from, to := m[1], m[2]
	if to != version {
		return at + ": covers: " + covers + " ends at v" + to + ", not v" + version, false
	}
	if VersionGT(from, tag) {
		return at + ": covers: " + covers + " starts at v" + from + ", after the last tag v" + tag, false
	}
	return "covers " + covers + ", done " + day, true
}

// retroLines is the lines awk reads from `retro_fm <<< "$(git show ...)"`: the command substitution
// takes the trailing newlines off, and the here-string ends the last line with one. A CR stays on its
// line, so a CRLF file's first line is "---\r".
func retroLines(out string) []string {
	return strings.Split(strings.TrimRight(out, "\n"), "\n")
}

// retroFM is retro_fm <key> over lines: key's value in the front matter, the block from a --- on line
// 1 to the next ---, from its first line that starts <key>:, with the spaces and tabs after the colon
// off. It is "" when line 1 is not ---, the block never closes, or no line in it starts <key>:. A
// second block below the first is never read.
func retroFM(lines []string, key string) string {
	if len(lines) == 0 || lines[0] != retroFence {
		return ""
	}
	prefix := key + ":"
	value, seen := "", false
	for _, l := range lines[1:] {
		if l == retroFence {
			return value
		}
		if !seen && strings.HasPrefix(l, prefix) {
			value, seen = strings.TrimLeft(l[len(prefix):], retroKeyBlanks), true
		}
	}
	return ""
}
