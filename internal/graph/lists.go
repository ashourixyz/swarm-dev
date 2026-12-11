// Package graph reads the board's dependency lists as bin/lib/board.sh does: slug_list, fm_list and
// story_deps, and raw_status and epic_heading, which read a file's bytes. It reads only through
// frontmatter.Reader, so a list's value is the one fm and get_fm give. cmd/swarm/reader_lists.go runs
// SlugList, FMList and StoryDeps for bash's slug_list, fm_list and story_deps; RawStatus and
// EpicHeading have no caller yet.
//
// Each answer is the text bash prints, as `$( )` hands it back: the slugs joined as bash joins them,
// with the same runs of spaces. A caller that wants words splits it with strings.Fields, as `for b in
// $deps` does. [:space:] is ASCII whitespace (space, \t, \n, \v, \f, \r), as bash reads it in the C
// locale.
package graph

import (
	"errors"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

const (
	// whitespace is bash's [:space:] for ASCII.
	whitespace = " \t\n\v\f\r"
	// comment starts the part of a front-matter value that slug_list drops.
	comment = "#"
	// stackedOn is the key build_story writes to a story's state file, and story_deps reads.
	stackedOn = "stacked_on"
	// dependsOn is the key story_deps lists first.
	dependsOn = "depends_on"
	// statusPrefix is the start of the line raw_status reads.
	statusPrefix = "status:"
	// headingPrefix is the start of the line epic_heading prints.
	headingPrefix = "# "
	// delimiter is the line that opens and closes front matter.
	delimiter = "---"
)

// The parts of a state file's path: ProjectDir/.swarm/board-state/<stories|epics>/<slug>.
const (
	stateDir   = "/.swarm/board-state"
	itemSuffix = ".md"
)

// SlugList is `slug_list <value>`: a front-matter value's slugs, space-separated. It cuts the value
// at its first #, drops the trailing whitespace (a CR too), one leading [ and one trailing ], turns
// each comma into a space, and drops every " and '. Leading whitespace stays, and so do the spaces
// a comma or a bracket leaves: "[a, b]" is "a  b".
func SlugList(v string) string {
	v, _, _ = strings.Cut(v, comment)
	v = strings.TrimRight(v, whitespace)
	v = strings.TrimPrefix(v, "[")
	v = strings.TrimSuffix(v, "]")
	v = strings.ReplaceAll(v, ",", " ")
	v = strings.ReplaceAll(v, `"`, "")
	return strings.ReplaceAll(v, "'", "")
}

// FMList is `fm_list <file> <key>`: SlugList of get_fm's value for <key>. A read that fails is what
// bash prints a die message for and then reads as no value: FMList returns "" and the error.
func FMList(r frontmatter.Reader, file, key string) (string, error) {
	out, _, err := r.GetFM(file, key)
	if err != nil {
		return "", err
	}
	return SlugList(strings.TrimRight(string(out), "\n")), nil
}

// StoryDeps is `story_deps <story>`: its depends_on slugs (FMList), then, when its state file has a
// `stacked_on:` line (build_story wrote one when stack_on_clash stacked the story), a space and its
// stacked_on slugs (FMList). A state file that cannot be read is no line, as bash reads it. Each read
// that fails adds its error to the result, as FMList does, and the other still gives its slugs.
func StoryDeps(r frontmatter.Reader, story string) (string, error) {
	deps, err := FMList(r, story, dependsOn)
	if !stackedByState(r, story) {
		return deps, err
	}
	stacked, serr := FMList(r, story, stackedOn)
	return deps + " " + stacked, errors.Join(err, serr)
}

// stackedByState says whether the story's state file has a line that starts `stacked_on:`. The state
// path is frontmatter's rule (its statePath is not exported): a file that ends .md directly under
// Board/stories or Board/epics and is a regular file has ProjectDir/.swarm/board-state/<folder>/<slug>.
func stackedByState(r frontmatter.Reader, story string) bool {
	i := strings.LastIndexByte(story, '/')
	if i < 0 || !strings.HasSuffix(story, itemSuffix) {
		return false
	}
	dir, name := story[:i], story[i+1:]
	if dir != r.Board+"/stories" && dir != r.Board+"/epics" {
		return false
	}
	if info, err := r.Store.Stat(story); err != nil || !info.Mode().IsRegular() {
		return false
	}
	folder := dir[strings.LastIndexByte(dir, '/')+1:]
	state, err := r.Store.ReadFile(r.ProjectDir + stateDir + "/" + folder + "/" + strings.TrimSuffix(name, itemSuffix))
	if err != nil {
		return false
	}
	for _, l := range strings.Split(string(state), "\n") {
		if strings.HasPrefix(l, stackedOn+":") {
			return true
		}
	}
	return false
}

// RawStatus is `raw_status` with b on stdin: SlugList of what follows `status:` and its spaces on the
// first line that starts so, anywhere in b, front matter or not. It reads no state file.
func RawStatus(b []byte) string {
	for _, l := range strings.Split(string(b), "\n") {
		if rest, ok := strings.CutPrefix(l, statusPrefix); ok {
			return SlugList(strings.TrimLeft(rest, " "))
		}
	}
	return ""
}

// EpicHeading is `epic_heading` with b on stdin: the first line that starts "# " outside the front
// matter, which is the lines from a first line of exactly --- to the next line of exactly ---, or the
// whole of b when that line is not a ---. It keeps the line's CR, and gives "" when there is none.
func EpicHeading(b []byte) string {
	inFrontMatter := false
	for n, l := range strings.Split(string(b), "\n") {
		switch {
		case n == 0 && l == delimiter:
			inFrontMatter = true
		case inFrontMatter && l == delimiter:
			inFrontMatter = false
		case !inFrontMatter && strings.HasPrefix(l, headingPrefix):
			return l
		}
	}
	return ""
}
