package merge

// base_union's tree step (bin/lib/merge.sh:924-963): git's merge of the fetched base into a PR's head,
// with each conflict in an append-only list file resolved by keeping both sides. Nothing runs it yet:
// union-switch's Union will.

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	// unionTreeGitBound bounds each git call. bash bounded none: each is a local read or write.
	unionTreeGitBound = 120 * time.Second
	// unionTreePlain is the stages and modes a conflicted list file must have, as base_union joins
	// them: the base's, ours and theirs, each a plain file.
	unionTreePlain = "100644:1 100644:2 100644:3 "
	// unionTreeContent is the one message git may give a conflict union resolves.
	unionTreeContent = "CONFLICT (content): Merge conflict in "
	// unionTreeConflict starts every other conflict message, each a refusal.
	unionTreeConflict = "CONFLICT"
	// unionTreeTempPattern names the temp folder as base_union's mktemp does.
	unionTreeTempPattern = "swarm-union.*"
	// unionTreeNoWhy is a resolver stop's text when it gave none.
	unionTreeNoWhy = "its conflict cannot be read"
)

var (
	// unionTreeID is merge-tree's tree: a SHA-1 or SHA-256 id, nothing else.
	unionTreeID = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
	// unionTreeMarker finds a line that starts like a conflict marker, as base_union's grep -E does.
	unionTreeMarker = regexp.MustCompile(`(?m)^(<{7}|[|]{7}|={7}|>{7})`)
)

// UnionTreeCall is what UnionTree merges, and how it tells and resolves a list file.
type UnionTreeCall struct {
	Dir     string                              // the clone, passed as git -C <Dir>
	Head    string                              // the PR's head: ours
	Tip     string                              // the fetched base tip: theirs
	Base    string                              // the base branch, as the no-conflict refusal names it
	IsList  func(path string) bool              // the list-file test (listfile.Is, from cmd/swarm)
	Resolve func(merged string) (string, error) // the hunk resolver (UnionHunks); its error is the stop's text
}

// UnionTreeResult is the resolved tree and the files UnionTree resolved, in git's order.
type UnionTreeResult struct {
	Tree  string
	Files []string
}

// unionTreeMerged is merge-tree's output, read as base_union reads it.
type unionTreeMerged struct {
	tree  string
	info  []string // a `<mode> <oid> <stage>\t<path>` line for each version of each conflicted file
	msgs  []string // git's messages, after the blank line
	files []string // each conflicted path once, in git's order
}

// UnionTree merges call.Tip into call.Head with git merge-tree --write-tree and diff3 markers, which
// touches no branch, worktree or index. git must find a conflict, and every conflicted file must pass
// call.IsList, have three plain-file versions (mode 100644) and only content conflicts. No version may
// hold a line that starts like a conflict marker, and each merged file must end in a newline. Each
// file call.Resolve gives back is stored and staged into a temp index read from the merged tree, and
// that index is written as the tree UnionTree gives. Otherwise its error is why, on one line, in
// base_union's words. The temp folder goes on every return.
func UnionTree(repo iface.Repo, store iface.Store, call UnionTreeCall) (UnionTreeResult, error) {
	g := unionTreeGit{repo: repo, dir: call.Dir}
	m, err := unionTreeMerge(g, call)
	if err != nil {
		return UnionTreeResult{}, err
	}
	if err := unionTreeCheck(m, call.IsList); err != nil {
		return UnionTreeResult{}, err
	}
	tmp, err := store.MkdirTemp("", unionTreeTempPattern)
	if err != nil {
		return UnionTreeResult{}, errors.New("cannot make a temp folder for the merge")
	}
	defer func() { _ = store.RemoveAll(tmp) }()
	g.env = []string{"GIT_INDEX_FILE=" + tmp + "/index"}
	if _, ok := g.out("", "read-tree", m.tree); !ok {
		return UnionTreeResult{}, errors.New("git cannot read the merged tree")
	}
	for _, p := range m.files {
		if err := unionTreeResolve(g, m, p, call.Resolve); err != nil {
			return UnionTreeResult{}, err
		}
	}
	tree, ok := g.out("", "write-tree")
	if !ok {
		return UnionTreeResult{}, errors.New("git cannot write the resolved tree")
	}
	return UnionTreeResult{Tree: strings.TrimRight(tree, "\n"), Files: m.files}, nil
}

// unionTreeMerge runs merge-tree, which must exit 1 with a tree, and reads its output.
func unionTreeMerge(g unionTreeGit, call UnionTreeCall) (unionTreeMerged, error) {
	got, err := g.repo.Run(iface.GitCall{Dir: g.dir, Bound: unionTreeGitBound,
		Args: []string{"-c", "merge.conflictStyle=diff3", "merge-tree", "--write-tree", call.Head, call.Tip}})
	switch {
	case err != nil:
		return unionTreeMerged{}, fmt.Errorf("git merge-tree failed: %v", err)
	case got.TimedOut:
		return unionTreeMerged{}, fmt.Errorf("git merge-tree did not finish within %d s", unionTreeGitBound/time.Second)
	case got.Code == 0:
		return unionTreeMerged{}, fmt.Errorf("git merges %s (%s) into %s with no conflict, so GitHub's refusal is no conflict merge can resolve",
			call.Base, droppedShort(call.Tip), droppedShort(call.Head))
	case got.Code != 1:
		return unionTreeMerged{}, fmt.Errorf("git merge-tree failed (exit %d): %s", got.Code, unionCommitLastLine(got.Stdout+got.Stderr))
	}
	// bash reads $( ) with its trailing newlines gone.
	lines := strings.Split(strings.TrimRight(got.Stdout, "\n"), "\n")
	m := unionTreeMerged{tree: lines[0]}
	if !unionTreeID.MatchString(m.tree) {
		return unionTreeMerged{}, errors.New("git merge-tree printed no tree")
	}
	m.info, m.msgs = unionTreeSplit(lines[1:])
	m.files = unionTreeFiles(m.info)
	if len(m.files) == 0 {
		return unionTreeMerged{}, errors.New("git merge-tree listed no conflicted file")
	}
	return m, nil
}

// unionTreeSplit splits the lines after the tree at the first blank one: the conflicted files' lines
// before it, git's messages after it.
func unionTreeSplit(lines []string) (info, msgs []string) {
	for i, l := range lines {
		if l == "" {
			return lines[:i], lines[i+1:]
		}
	}
	return lines, nil
}

// unionTreeFiles is each path the info lines name, once, in their order.
func unionTreeFiles(info []string) []string {
	var files []string
	seen := map[string]bool{}
	for _, l := range info {
		if p := unionTreePath(l); l != "" && !seen[p] {
			seen[p] = true
			files = append(files, p)
		}
	}
	return files
}

// unionTreePath is an info line's path: awk -F'\t' '$2', empty when the line has no tab.
func unionTreePath(line string) string {
	return strings.Split(line+"\t", "\t")[1]
}

// unionTreeCheck refuses a file that is no list file or whose versions are not three plain files, in
// git's order, then any conflict git reports that is not a content conflict.
func unionTreeCheck(m unionTreeMerged, isList func(string) bool) error {
	for _, p := range m.files {
		if !isList(p) {
			return fmt.Errorf("%s conflicts too, and it is not one of the append-only list files", p)
		}
		if unionTreeModes(m.info, p) != unionTreePlain {
			return fmt.Errorf("%s's conflict is not one between three plain-file versions of it", p)
		}
	}
	for _, msg := range m.msgs {
		if strings.HasPrefix(msg, unionTreeConflict) && !strings.HasPrefix(msg, unionTreeContent) {
			return fmt.Errorf("git reports %s", msg)
		}
	}
	return nil
}

// unionTreeModes joins `<mode>:<stage> ` for each version of p, as base_union's awk does.
func unionTreeModes(info []string, p string) string {
	var s strings.Builder
	for _, l := range info {
		if unionTreePath(l) == p {
			f := strings.Fields(strings.Split(l, "\t")[0])
			s.WriteString(unionTreeField(f, 0) + ":" + unionTreeField(f, 2) + " ")
		}
	}
	return s.String()
}

// unionTreeField is f[i], or empty past its end, as awk gives a field that is not there.
func unionTreeField(f []string, i int) string {
	if i < len(f) {
		return f[i]
	}
	return ""
}

// unionTreeResolve checks p's three versions and its merge, resolves it and stages what it gives.
func unionTreeResolve(g unionTreeGit, m unionTreeMerged, p string, resolve func(string) (string, error)) error {
	for _, l := range m.info {
		if unionTreePath(l) != p {
			continue
		}
		side, ok := g.out("", "cat-file", "blob", unionTreeField(strings.Fields(strings.Split(l, "\t")[0]), 1))
		if !ok {
			return fmt.Errorf("git cannot read a version of %s", p)
		}
		if unionTreeMarker.MatchString(side) {
			return fmt.Errorf("%s holds a line that starts like a conflict marker, so its conflict cannot be read", p)
		}
	}
	merged, ok := g.out("", "cat-file", "blob", m.tree+":"+p)
	if !ok {
		return fmt.Errorf("git cannot read the merge of %s", p)
	}
	// The resolver ends every line it gives with a newline.
	if !strings.HasSuffix(merged, "\n") {
		return fmt.Errorf("the merge of %s does not end in a newline", p)
	}
	resolved, err := resolve(merged)
	if err != nil {
		return fmt.Errorf("%s: %s", p, unionTreeWhy(err))
	}
	oid, ok := g.out(resolved, "hash-object", "-w", "--stdin")
	if !ok {
		return fmt.Errorf("git cannot store the resolved %s", p)
	}
	if _, ok := g.out("", "update-index", "--cacheinfo", "100644,"+strings.TrimRight(oid, "\n")+","+p); !ok {
		return fmt.Errorf("git cannot stage the resolved %s", p)
	}
	return nil
}

// unionTreeWhy is a resolver stop's text as bash's $( ) reads it, or unionTreeNoWhy when that is empty.
func unionTreeWhy(err error) string {
	if why := strings.TrimRight(err.Error(), "\n"); why != "" {
		return why
	}
	return unionTreeNoWhy
}

// unionTreeGit runs git in the clone, with the temp index once env names it.
type unionTreeGit struct {
	repo iface.Repo
	dir  string
	env  []string // GIT_INDEX_FILE=<temp>/index, once the temp folder is made
}

// out runs git with args and stdin under g.env, and gives its stdout and whether it exited 0 within
// unionTreeGitBound.
func (g unionTreeGit) out(stdin string, args ...string) (string, bool) {
	got, err := g.repo.Run(iface.GitCall{Dir: g.dir, Env: g.env, Bound: unionTreeGitBound, Args: args, Stdin: stdin})
	return got.Stdout, err == nil && !got.TimedOut && got.Code == 0
}
