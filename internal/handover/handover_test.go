package handover

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// mainFile holds what handover.py's folder_slugs and main gave over each tree, recorded once by a
// script that built each tree from its steps (slugsBuild's) and ran folder_slugs in a child python3 -I,
// and main as `python3 -I bin/lib/handover.py <args>` with SWARM_DASH_NOW pinned to when (Python
// 3.14.7). The PR that added it shows the run. This test starts no python3, so it outlives the .py.
// Paths under the tree's root read <root>, and every string is latin-1 text, one code point per byte.
const mainFile = "testdata/main.json"

// rootMark stands for a tree's root in mainFile.
const rootMark = "<root>"

// mainPathArgs are the indexes of main's arguments that name a path under the tree's root: <out>
// <swarm> <memory> <checkout> and <project>.
var mainPathArgs = []int{0, 1, 2, 3, 6}

// folderCase is one tree FolderSlugs reads, as a slugsCase, with the slugs it is given.
type folderCase struct {
	slugsCase
	Known []string `json:"known"`
}

// mainCase is one tree main ran over: its arguments, the HANDOVER_ variables it was given, and what
// it printed, its exit, the last line of its traceback, and the files and folders it left in <out>.
type mainCase struct {
	Name  string            `json:"name"`
	Steps []slugsStep       `json:"steps"`
	Args  []string          `json:"args"`
	Env   map[string]string `json:"env"`
	Want  struct {
		Stdout string            `json:"stdout"`
		Code   int               `json:"code"`
		Error  string            `json:"error"`
		Files  map[string]string `json:"files"`
		Dirs   []string          `json:"dirs"`
	} `json:"want"`
}

// mainRecord is mainFile's shape.
type mainRecord struct {
	RecordedWith string            `json:"recorded_with"`
	When         string            `json:"when"`
	GitEnv       map[string]string `json:"git_env"`
	FolderSlugs  []folderCase      `json:"folder_slugs"`
	Main         []mainCase        `json:"main"`
}

// loadMain reads mainFile, failing on a key the shape does not name, an empty table, a folder case
// with neither or both of a want and an error, and a main case whose exit and error disagree, any of
// which would let a case pass unchecked.
func loadMain(t *testing.T) mainRecord {
	t.Helper()
	data, err := os.ReadFile(mainFile)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var r mainRecord
	if err := dec.Decode(&r); err != nil {
		t.Fatalf("%s: %v", mainFile, err)
	}
	if r.When == "" || len(r.GitEnv) == 0 || len(r.FolderSlugs) == 0 || len(r.Main) == 0 {
		t.Fatalf("%s has an empty table", mainFile)
	}
	for _, c := range r.FolderSlugs {
		if (c.Want == nil) == (c.Error == "") || (c.Git == "fake") != (c.Result != nil) {
			t.Fatalf("%s: folder_slugs case %q needs one of want and error, and a result only for a fake git", mainFile, c.Name)
		}
	}
	for _, c := range r.Main {
		if (c.Want.Code == 0) != (c.Want.Error == "") || len(c.Args) != 7 {
			t.Fatalf("%s: main case %q needs 7 arguments, and an error exactly when it exits non-zero", mainFile, c.Name)
		}
	}
	return r
}

// TestFolderSlugs builds each tree and runs FolderSlugs over it with the case's git. If README is
// kept, a known slug is dropped, git's HLDs or the folder's are left out, a date is not cut (or one in
// ASCII digits alone is), a failed git's output is used, git's bound moves or a git output that is not
// UTF-8 passes, a case goes red.
func TestFolderSlugs(t *testing.T) {
	r := loadMain(t)
	for k, v := range r.GitEnv {
		t.Setenv(k, v)
	}
	for _, c := range r.FolderSlugs {
		t.Run(c.Name, func(t *testing.T) {
			parent := t.TempDir()
			t.Setenv("GIT_CEILING_DIRECTORIES", parent)
			root := filepath.Join(parent, "root")
			if err := os.Mkdir(root, 0o755); err != nil {
				t.Fatal(err)
			}
			slugsBuild(t, root, c.Steps)
			known := Slugs{}
			for _, k := range c.Known {
				known[string(latin1(t, k))] = true
			}
			repo := &slugsGit{t: t, c: c.slugsCase}
			got, err := known.FolderSlugs(repo, store.Files{}, Tree{Board: filepath.Join(root, c.Board),
				Checkout: filepath.Join(root, c.Checkout)})
			var want []string
			for _, w := range c.Want {
				want = append(want, string(latin1(t, w)))
			}
			if c.Want != nil && want == nil {
				want = []string{}
			}
			slugsCheck(t, got, err, want, c.Error)
			if repo.runs != 1 {
				t.Errorf("FolderSlugs ran git %d times, want once", repo.runs)
			}
		})
	}
}

// mainTree is each file under out, as latin-1 text with root as rootMark, and each folder, sorted.
func mainTree(t *testing.T, out, root string) (map[string]string, []string) {
	t.Helper()
	files, dirs := map[string]string{}, []string{}
	err := filepath.WalkDir(out, func(p string, e fs.DirEntry, err error) error {
		if err != nil || p == out {
			return err
		}
		rel, _ := filepath.Rel(out, p)
		if e.IsDir() {
			dirs = append(dirs, rel)
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var text []rune
		for _, b := range bytes.ReplaceAll(data, []byte(root), []byte(rootMark)) {
			text = append(text, rune(b))
		}
		files[rel] = string(text)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(dirs)
	return files, dirs
}

// TestWrite builds each tree and runs Write over it, comparing its line, its error and the out folder
// with what main printed and left. If swarm/ is not made with no .swarm/, a symlinked .swarm/ is not
// copied, HANDOVER_BOARD's default moves, the memory folder's session logs are counted or its skips
// lost, the board repo is named when it is the project's, the summary changes, or snapshot.md is not
// written before board.patch is read, a case goes red.
func TestWrite(t *testing.T) {
	r := loadMain(t)
	for k, v := range r.GitEnv {
		t.Setenv(k, v)
	}
	for _, c := range r.Main {
		t.Run(c.Name, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("GIT_CEILING_DIRECTORIES", root)
			slugsBuild(t, root, c.Steps)
			args := slices.Clone(c.Args)
			for _, i := range mainPathArgs {
				if args[i] != "" {
					args[i] = filepath.Join(root, args[i])
				}
			}
			env := map[string]string{}
			for k, v := range c.Env {
				env[k] = strings.ReplaceAll(v, rootMark, root)
			}
			line, err := Write(Deps{Repo: git.Repo{}, Store: store.Files{}, When: r.When,
				Env: func(k string) (string, bool) { v, ok := env[k]; return v, ok }},
				Args{Out: args[0], Swarm: args[1], Memory: args[2], Checkout: args[3], Commit: args[4], Branch: args[5], Project: args[6]})
			switch {
			case c.Want.Code == 0 && err != nil:
				t.Fatalf("Write: %v, main printed %q", err, c.Want.Stdout)
			case c.Want.Code == 0 && strings.ReplaceAll(line, root, rootMark)+"\n" != c.Want.Stdout:
				t.Errorf("Write's line %q, main printed %q", line, c.Want.Stdout)
			case c.Want.Code != 0 && !(strings.HasPrefix(c.Want.Error, "FileNotFoundError") && errors.Is(err, fs.ErrNotExist)):
				t.Errorf("Write gave %q and error %v, main raised %s", line, err, c.Want.Error)
			}
			files, dirs := mainTree(t, args[0], root)
			if !maps.Equal(files, c.Want.Files) || !slices.Equal(dirs, c.Want.Dirs) {
				t.Errorf("Write left\n%q\n%q\nmain left\n%q\n%q", files, dirs, c.Want.Files, c.Want.Dirs)
			}
		})
	}
}
