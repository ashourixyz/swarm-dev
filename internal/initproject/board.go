package initproject

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// BoardStore is iface.Store with WriteFilePerm, which init-store-methods adds to iface.Store: a new
// file made with perm before the umask, as cp makes its copy with its source's mode, and a file
// already there truncated, keeping its mode.
type BoardStore interface {
	iface.Store
	WriteFilePerm(path string, data []byte, perm fs.FileMode) error
}

// Board is what init's board steps take from their caller: the store, the templates folder
// (<home>/templates/docs), the project's root and the board's folder, both physical paths, the board
// made, and bash's printf %q, which quotes the paths in Board.base's compare line.
type Board struct {
	Store     BoardStore
	Templates string
	Project   string
	Dir       string
	Quote     func(string) string
}

// boardBaseName is the Obsidian view init replaces when it holds an older template nobody edited.
const boardBaseName = "Board.base"

// boardBasePast is bin/lib/lifecycle.sh's BOARD_BASE_PAST: the sha256 of each Board.base the plugin
// shipped before the current one (git log -- templates/docs/Board.base). When the template changes,
// add the outgoing version's sha256 here and to BOARD_BASE_PAST. tests/init_test.sh checks that every
// past version in git history is in BOARD_BASE_PAST, and TestBoardBasePastIsBashs that this list is.
var boardBasePast = []string{
	"2da305247898d622618058c62cd705560ea90b83ce9b225687e565080f255103",
	"302798ca551553b5d24d68577a24630f5d31dd7b6b9d006c66981a0810d02d62",
	"9956edaf77067f1c503bbc52572022998ba127a653c5960ce164a8a8fa6ed102",
	"ec19a467c31c0b2b5a168b1aee132727d8a0e6d5b26d4780d913227d53a5b5f9",
	"ec48da53c63e58b127fbb7aa8b70d14a1f91dfd1b3fae9dcddb0e780ba3bf4c2",
}

// The lines init adds to .claude/swarm/config and .gitignore, and the files they go in.
const (
	boardConfig       = ".claude/swarm/config"
	boardTrailersKey  = "commit_trailers"
	boardTrailersLine = "# commit_trailers = Co-Authored-By: Your Name <you@example.com>"
	boardIgnore       = ".gitignore"
	boardIgnoreState  = ".swarm/"
)

// Templates is board_templates: every regular file under dir, dot folders too, as its path from dir,
// sorted bytewise as LC_ALL=C sort sorts them. A symlink is neither followed nor listed, as find
// -type f leaves it, and a folder that cannot be listed adds nothing, as find goes on past it.
func Templates(store iface.Store, dir string) []string {
	var files []string
	boardWalk(store, dir, "", &files)
	sort.Strings(files)
	return files
}

// boardWalk adds to files each regular file under dir/rel, rel ending in / or empty.
func boardWalk(store iface.Store, dir, rel string, files *[]string) {
	entries, err := store.ReadDir(dir + "/" + rel)
	if err != nil {
		return
	}
	for _, e := range entries {
		switch {
		case e.IsDir():
			boardWalk(store, dir, rel+e.Name()+"/", files)
		case e.Type().IsRegular():
			*files = append(*files, rel+e.Name())
		}
	}
}

// boardRel is board_rel: the board's path from the project with a trailing /, empty for a board at
// the project's root. A board outside the project keeps its whole path.
func (b Board) boardRel() string {
	if b.Dir == b.Project {
		return ""
	}
	return strings.TrimPrefix(b.Dir, b.Project+"/") + "/"
}

// boardInRepo is whether the board is the project's root or under it.
func (b Board) boardInRepo() bool { return strings.HasPrefix(b.Dir+"/", b.Project+"/") }

// Copy is init_project's copy loop over templates, the list Templates gave. A template the board
// lacks is copied there, its folders made first, with its template's mode, as cp gives it; test -e
// reads a dangling symlink as lacking. One the board has is left. Board.base, when it is there or a
// symlink, goes by boardBase's rule. With nothing copied or replaced it ends on the 'copied nothing'
// line. It returns the lines it printed and, at the first step that failed, an error: boardBase's die
// text, or the os error of a copy, where bash's set -e stopped.
func (b Board) Copy(templates []string) ([]string, error) {
	rel := b.boardRel()
	var lines []string
	n := 0
	for _, f := range templates {
		dest := b.Dir + "/" + f
		if f == boardBaseName {
			if _, err := b.Store.Lstat(dest); err == nil {
				line, replaced, err := b.boardBase(rel)
				if err != nil {
					return lines, err
				}
				lines = append(lines, line)
				if replaced {
					n++
				}
				continue
			}
		}
		if _, err := b.Store.Stat(dest); err == nil {
			lines = append(lines, "left   "+rel+f+" (it exists)")
			continue
		}
		if err := b.boardCopy(f, dest); err != nil {
			return lines, err
		}
		lines = append(lines, "copied "+rel+f)
		n++
	}
	if n == 0 {
		lines = append(lines, "copied nothing: the board has every template file")
	}
	return lines, nil
}

// boardCopy copies template f to dest, its folders made first, with the template's mode.
func (b Board) boardCopy(f, dest string) error {
	src := b.Templates + "/" + f
	data, err := b.Store.ReadFile(src)
	if err != nil {
		return err
	}
	info, err := b.Store.Stat(src)
	if err != nil {
		return err
	}
	if err := b.Store.MkdirAll(filepath.Dir(dest)); err != nil {
		return err
	}
	return b.Store.WriteFilePerm(dest, data, info.Mode().Perm())
}

// boardBase is init_board_base for the board's Board.base, which is there or a dangling symlink. A
// symlink is left, as replacing it would drop what the board linked to, and so are a file that is not
// regular (a fifo is never opened), one that cannot be read and one that holds the current template.
// One whose sha256 is in boardBasePast, an older template nobody edited, is replaced by boardReplace,
// and true says so; when that fails, the error is the die text. Any other is edited, and left with
// the diff that compares it with the template, both paths quoted by Quote.
func (b Board) boardBase(rel string) (string, bool, error) {
	have := b.Dir + "/" + boardBaseName
	want := b.Templates + "/" + boardBaseName
	left := "left   " + rel + boardBaseName + " (it exists)"
	info, err := b.Store.Lstat(have)
	if err != nil || !info.Mode().IsRegular() {
		return left, false, nil
	}
	data, err := b.Store.ReadFile(have)
	if err != nil {
		return left, false, nil
	}
	current, readErr := b.Store.ReadFile(want)
	if readErr == nil && bytes.Equal(data, current) {
		return left, false, nil
	}
	sum := sha256.Sum256(data)
	if !slices.Contains(boardBasePast, hex.EncodeToString(sum[:])) {
		return "left   " + rel + boardBaseName + " (edited): the template changed since; compare with diff " +
			b.Quote(rel+boardBaseName) + " " + b.Quote(want), false, nil
	}
	if readErr != nil || b.boardReplace(have, want, current) != nil {
		return "", false, errors.New("init: could not replace " + rel + boardBaseName + " with the current template")
	}
	return "updated " + rel + boardBaseName + " (an older template nobody edited, now the current one)", true, nil
}

// boardReplace writes data, the template want's bytes, over have: into a scratch folder made beside
// have as mktemp -d makes it (Board.base.*), with want's mode, then renamed over have, so a hard link
// to the old file keeps its bytes and no file beside have is written. The folder is then removed; a
// failure to remove it passes, as bash's rmdir in an if did. When a step fails, it removes the folder
// and what it holds, and returns the error.
func (b Board) boardReplace(have, want string, data []byte) error {
	info, err := b.Store.Stat(want)
	if err != nil {
		return err
	}
	dir, err := b.Store.MkdirTemp(filepath.Dir(have), boardBaseName+".*")
	if err != nil {
		return err
	}
	scratch := dir + "/" + boardBaseName
	if err := b.Store.WriteFilePerm(scratch, data, info.Mode().Perm()); err != nil {
		return errors.Join(err, b.Store.RemoveAll(dir))
	}
	if err := b.Store.Rename(scratch, have); err != nil {
		return errors.Join(err, b.Store.RemoveAll(dir))
	}
	_ = b.Store.RemoveDir(dir)
	return nil
}

// Config is init_config: a commented commit_trailers line added to .claude/swarm/config, after a
// newline when the file does not end in one, unless the file names the key anywhere. It returns the
// line it printed, "" when the key is there, or the os error of the write.
func (b Board) Config() (string, error) {
	path := b.Project + "/" + boardConfig
	data, _ := b.Store.ReadFile(path)
	if bytes.Contains(data, []byte(boardTrailersKey)) {
		return "", nil
	}
	if err := boardAppend(b.Store, path, data, boardTrailersLine); err != nil {
		return "", err
	}
	return "added a commented " + boardTrailersKey + " line to " + boardConfig, nil
}

// GitIgnore is init_project's .gitignore lines: .swarm/, then, for a board in the project's repo, its
// .obsidian/* and !.obsidian/app.json; a board outside the repo is not the repo's to ignore. Each is
// added unless a line of .gitignore, its CRs taken out so a CRLF file's lines match, is that line.
// It returns the lines it printed, "already has every line" when it added none, and the os error of a
// write that failed.
func (b Board) GitIgnore() ([]string, error) {
	path := b.Project + "/" + boardIgnore
	want := []string{boardIgnoreState}
	if b.boardInRepo() {
		rel := b.boardRel()
		want = append(want, rel+".obsidian/*", "!"+rel+".obsidian/app.json")
	}
	var lines []string
	for _, line := range want {
		data, _ := b.Store.ReadFile(path)
		if slices.Contains(strings.Split(strings.ReplaceAll(string(data), "\r", ""), "\n"), line) {
			continue
		}
		if err := boardAppend(b.Store, path, data, line); err != nil {
			return lines, err
		}
		lines = append(lines, "added "+line+" to "+boardIgnore)
	}
	if len(lines) == 0 {
		lines = append(lines, boardIgnore+" already has every line")
	}
	return lines, nil
}

// boardAppend adds line and a newline to path, whose bytes were data, with a newline first when data
// does not end in one, as bash's [[ ! -s f || -z "$(tail -c1 f)" ]] || echo >> f did.
func boardAppend(store iface.Store, path string, data []byte, line string) error {
	if len(data) > 0 && data[len(data)-1] != '\n' {
		line = "\n" + line
	}
	return store.AppendLine(path, line)
}
