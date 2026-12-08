// Package finished reads which finished stories left a board, for bin/lib/board.sh's stories_finished.
// A finished story's file is deleted, so it reads the story files deleted on the first-parent history
// of the board's repo, each from its deleting commit's parent, through one git log and one git cat-file
// --batch. It is the port of bin/lib/finished.py, rule for rule.
package finished

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// GitSeconds bounds each of the two git runs (FINISHED_GIT_SECONDS). finished.py's had no bound; a run
// it cuts fails as a git that failed does, and stories_finished counts nothing then.
const GitSeconds = 60 * time.Second

// noValue is what a row holds for an empty kind or after.
const noValue = "-"

// rowTag starts each row, as stories_finished reads it.
const rowTag = "story"

// headSep is the front matter's opening and closing line.
const headSep = "---"

// missing ends cat-file --batch's line for a spec that names no object, such as a root commit's ^1.
const missing = " missing"

// storiesDir is the board's folder of story files, under the repo's prefix and under the board.
const storiesDir = "stories/"

// readme is the slug of the stories folder's README, never a story.
const readme = "README"

// storyExt ends a story file's name.
const storyExt = ".md"

// storyBranch starts a story branch's name: a subject that names story/<slug> merged its own PR.
const storyBranch = "story/"

// bookkeeping are the branches whose commits are never a story's own work: a board, close or epic
// branch, each named in a subject at its start or after whitespace or a slash.
var bookkeeping = []string{"board/", "close/", "epic/"}

// boardOwn are the board's own files, under the repo's prefix: a folder by its trailing slash, a file
// exactly.
var boardOwn = []string{"stories/", "epics/", "hld/", "Board.base", "README.md", ".obsidian/"}

// The events.tsv rows that finish a story: a finish whose outcome is ok, or a reconcile whose outcome
// says finished.
const (
	eventCols      = 5
	eventKind      = 1
	eventSlug      = 2
	finishEvent    = "finish"
	finishOK       = "ok"
	reconcileEvent = "reconcile"
	reconcileDone  = "finished"
)

// statusDone are the last statuses that finish a deleted story: reconcile finishes only items in
// review.
var statusDone = []string{"done", "review"}

// Input names what Rows reads.
type Input struct {
	Board  string // the board's folder, where git runs and stories/<slug>.md says a slug is open
	Prefix string // the board's path in its repo, as git rev-parse --show-prefix prints it
	Ref    string // the base branch's tip; HEAD is read beside it unless it is HEAD
	Events string // events.tsv's path; a file that cannot be read finishes nothing
}

// Row is one finished story: its epic, and its kind and after: values, "-" for an empty one.
type Row struct{ Epic, Kind, After string }

// Line is the row as finished.py printed it, with no line end.
func (r Row) Line() string { return strings.Join([]string{rowTag, r.Epic, r.Kind, r.After}, "\t") }

// deletion is one story file a commit deleted: its slug, the cat-file spec of the file as it was, and
// whether the deleting commit closed the story.
type deletion struct {
	slug, spec string
	own        bool
}

// Rows gives one row per finished story, newest deletion first. A slug counts once, and not at all
// while its file is on the board (an unpulled checkout, or a slug added again). It counts when one of
// its deletions closed the story (named its story branch, was the story's own work, or events.tsv
// finished it), or when the deleted file's last status was done or review or it listed prs, and only
// with an epic. The error is for a git that failed, was cut at GitSeconds or gave output Rows cannot
// read; the rows read before the cat-file output stopped making sense come with it.
func Rows(repo iface.Repo, store iface.Store, in Input) ([]Row, error) {
	log, err := gitRun(repo, in.Board, "", logArgs(in.Ref))
	if err != nil {
		return nil, err
	}
	todo := deletions(store, in, pytext.DecodeReplace([]byte(log)), finishedHere(store, in.Events))
	if len(todo) == 0 {
		return nil, nil
	}
	var specs strings.Builder
	for _, d := range todo {
		specs.WriteString(d.spec + "\n")
	}
	out, err := gitRun(repo, in.Board, specs.String(), []string{"cat-file", "--batch"})
	if err != nil {
		return nil, err
	}
	return readBatch(todo, []byte(out))
}

// logArgs is the one git log: first-parent, names only, each commit's id and subject after a NUL, so
// no diff text, color or prefix setting can change what is read.
func logArgs(ref string) []string {
	args := []string{"log", "--first-parent", "--diff-merges=first-parent", "--no-color", "--no-renames",
		"--name-status", "--format=%x00%H%x09%s", ref}
	if ref != "HEAD" {
		args = append(args, "HEAD")
	}
	return append(args, "--")
}

// gitRun runs git -c core.quotePath=false with args in board, stdin on its stdin, and gives its
// stdout. A git that fails or is cut short is an error, as finished.py's check=True made it.
func gitRun(repo iface.Repo, board, stdin string, args []string) (string, error) {
	res, err := repo.Run(iface.GitCall{
		Dir: board, Bound: GitSeconds, Stdin: stdin,
		Args: append([]string{"-c", "core.quotePath=false"}, args...),
	})
	if err != nil {
		return "", err
	}
	if res.TimedOut {
		return "", errors.New("git " + args[0] + " did not end within " + GitSeconds.String())
	}
	if res.Code != 0 {
		return "", errors.New("git " + args[0] + " exited " + strconv.Itoa(res.Code))
	}
	return res.Stdout, nil
}

// finishedHere is the slugs events.tsv says the swarm finished. The file is read as finished.py's open
// read it: bad UTF-8 replaced, and a line ended by \n, \r\n or a lone \r.
func finishedHere(store iface.Store, events string) map[string]bool {
	here := map[string]bool{}
	b, err := store.ReadFile(events)
	if err != nil {
		return here
	}
	text := strings.ReplaceAll(strings.ReplaceAll(pytext.DecodeReplace(b), "\r\n", "\n"), "\r", "\n")
	for _, l := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != eventCols {
			continue
		}
		o := eventsoutcome.Outcome(f)
		if (f[eventKind] == finishEvent && o == finishOK) || (f[eventKind] == reconcileEvent && strings.Contains(o, reconcileDone)) {
			here[f[eventSlug]] = true
		}
	}
	return here
}

// deletions reads the log's commits, newest first, and gives each story file one deleted that is not
// on the board now.
func deletions(store iface.Store, in Input, log string, here map[string]bool) []deletion {
	stories := in.Prefix + storiesDir
	var todo []deletion
	chunks := strings.Split(log, "\x00")
	for _, chunk := range chunks[1:] {
		head, changes, _ := strings.Cut(chunk, "\n")
		commit, subject, _ := strings.Cut(head, "\t")
		lines := splitLines(changes)
		work := !isBookkeeping(subject) && ownWork(in.Prefix, lines)
		for _, c := range lines {
			st, path, _ := strings.Cut(c, "\t")
			if st != "D" || !strings.HasPrefix(path, stories) || !strings.HasSuffix(path, storyExt) ||
				strings.Contains(path[len(stories):], "/") {
				continue
			}
			slug := path[len(stories) : len(path)-len(storyExt)]
			if slug == readme || exists(store, pyJoin(in.Board, storiesDir+slug+storyExt)) {
				continue
			}
			todo = append(todo, deletion{slug: slug, spec: commit + "^1:" + path,
				own: namesStory(subject, slug) || work || here[slug]})
		}
	}
	return todo
}

// ownWork reports whether a commit's changed paths hold the story's own work: a path that is not the
// board's own and is not a repo-root *.md file, such as a STATUS.md note.
func ownWork(prefix string, lines []string) bool {
	for _, c := range lines {
		_, p, ok := strings.Cut(c, "\t")
		if ok && !isBoardOwn(prefix, p) && (strings.Contains(p, "/") || !strings.HasSuffix(p, ".md")) {
			return true
		}
	}
	return false
}

// isBoardOwn reports whether p is one of the board's own files: under a folder of boardOwn, or one of
// its files exactly (Board.base, not Board.base.py), as on_board_paths (merge.sh) has it.
func isBoardOwn(prefix, p string) bool {
	for _, o := range boardOwn {
		if o = prefix + o; strings.HasSuffix(o, "/") {
			if strings.HasPrefix(p, o) {
				return true
			}
		} else if p == o {
			return true
		}
	}
	return false
}

// isBookkeeping reports whether subject names a board, close or epic branch: one of bookkeeping at the
// subject's start, or after whitespace or a slash.
func isBookkeeping(subject string) bool {
	for _, b := range bookkeeping {
		for off := 0; ; {
			i := strings.Index(subject[off:], b)
			if i < 0 {
				break
			}
			at := off + i
			if r, _ := utf8.DecodeLastRuneInString(subject[:at]); at == 0 || r == '/' || isPySpace(r) {
				return true
			}
			off = at + 1
		}
	}
	return false
}

// namesStory reports whether subject names story/<slug>, followed by whitespace or the subject's end.
func namesStory(subject, slug string) bool {
	name := storyBranch + slug
	for off := 0; ; {
		i := strings.Index(subject[off:], name)
		if i < 0 {
			return false
		}
		end := off + i + len(name)
		if r, _ := utf8.DecodeRuneInString(subject[end:]); end == len(subject) || isPySpace(r) {
			return true
		}
		off += i + 1
	}
}

// isPySpace reports whether Python's re \s matches r in a str: Unicode whitespace, which also holds
// the separators \x1c to \x1f that Go's unicode.IsSpace leaves out.
func isPySpace(r rune) bool { return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f }

// splitLines is Python's str.splitlines: a line ends at each line break it knows, \r\n counting as
// one, and the text's last line break ends its last line.
func splitLines(s string) []string {
	var lines []string
	start := 0
	for i, r := range s {
		if i < start || !isLineBreak(r) {
			continue
		}
		lines = append(lines, s[start:i])
		start = i + utf8.RuneLen(r)
		if r == '\r' && strings.HasPrefix(s[start:], "\n") {
			start++
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

// isLineBreak reports whether Python's str.splitlines ends a line at r.
func isLineBreak(r rune) bool {
	switch r {
	case '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
		return true
	}
	return false
}

// pyJoin is Python's os.path.join(dir, name) for a name with no leading slash: dir and name joined by
// one slash, with none added when dir is empty or already ends in one. Unlike filepath.Join it cleans
// nothing, so a .. in dir is left for the system to resolve.
func pyJoin(dir, name string) string {
	if dir == "" || strings.HasSuffix(dir, "/") {
		return dir + name
	}
	return dir + "/" + name
}

// exists reports whether path is there, its symlinks followed, as os.path.exists does.
func exists(store iface.Store, path string) bool {
	_, err := store.Stat(path)
	return err == nil
}

// readBatch reads cat-file --batch's answer for each deletion, in order, and gives the rows. A spec
// with no object is skipped. An answer it cannot read stops it, with the rows read so far.
func readBatch(todo []deletion, out []byte) ([]Row, error) {
	var rows []Row
	done := map[string]bool{}
	pos := 0
	for _, d := range todo {
		nl := bytes.IndexByte(out[pos:], '\n')
		if nl < 0 {
			return rows, errors.New("git cat-file --batch gave no line for " + d.spec)
		}
		head := out[pos : pos+nl]
		pos += nl + 1
		if bytes.HasSuffix(head, []byte(missing)) {
			continue
		}
		size, err := strconv.Atoi(string(head[bytes.LastIndexByte(head, ' ')+1:]))
		if err != nil || size < 0 || bytes.IndexByte(head, ' ') < 0 {
			return rows, errors.New("git cat-file --batch gave a line with no size for " + d.spec)
		}
		body := out[pos:min(pos+size, len(out))]
		pos = min(pos+size+1, len(out))
		fm := front(pytext.DecodeReplace(body))
		if done[d.slug] || fm["epic"] == "" || !(d.own || isDone(fm["status"]) || fm["prs"] != "") {
			continue
		}
		done[d.slug] = true
		rows = append(rows, Row{Epic: fm["epic"], Kind: orNone(fm["kind"]), After: orNone(fm["after"])})
	}
	return rows, nil
}

// isDone reports whether status is one of statusDone.
func isDone(status string) bool {
	for _, s := range statusDone {
		if status == s {
			return true
		}
	}
	return false
}

// orNone is v, or noValue for an empty v.
func orNone(v string) string {
	if v == "" {
		return noValue
	}
	return v
}

// front reads a story file's front matter: only after a leading ---, up to the next; a key's first
// line wins, an empty value too; a line's trailing \r is dropped. A line is key: value, the key of
// ASCII letters and underscores, any spaces after the colon skipped. No state file is read: these are
// deleted versions, and a slug's state file may be a later story's.
func front(text string) map[string]string {
	keys := map[string]string{}
	lines := strings.Split(text, "\n")
	if strings.TrimRight(lines[0], "\r") != headSep {
		return keys
	}
	for _, l := range lines[1:] {
		l = strings.TrimRight(l, "\r")
		if l == headSep {
			break
		}
		if k, v, ok := keyLine(l); ok {
			if _, seen := keys[k]; !seen {
				keys[k] = v
			}
		}
	}
	return keys
}

// keyLine splits a front-matter line into its key and value: ASCII letters and underscores, a colon,
// any spaces, then the rest of the line. ok is false for a line of another shape.
func keyLine(l string) (key, value string, ok bool) {
	n := 0
	for n < len(l) && (l[n] == '_' || l[n] >= 'a' && l[n] <= 'z' || l[n] >= 'A' && l[n] <= 'Z') {
		n++
	}
	if n == 0 || n == len(l) || l[n] != ':' {
		return "", "", false
	}
	return l[:n], strings.TrimLeft(l[n+1:], " "), true
}
