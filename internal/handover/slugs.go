// This file holds handover.py's known_slugs and own_panes: the slugs swarm.sh names its records by,
// which decide CredentialNamed's slug exemption, and the pane ids this project's pane records name.
// Files are read as Python's text mode reads them: bad UTF-8 replaced, and \r\n and a lone \r each
// ending a line.

package handover

import (
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// GitSeconds is HANDOVER_GIT_SECONDS: how long KnownSlugs' git log may run before it is killed.
// handover.py's git has no bound; Repo.Run needs one. A git cut short counts as a git that failed.
const GitSeconds = 60

// The board's folders whose file names are slugs, and the suffix such a file has.
var slugFolders = []string{"stories", "epics"}

const slugFile = ".md"

// agentColumn is the agents.tsv field, counted from 0, that holds an agent's name.
const agentColumn = 2

// notSlug is the one name a board folder holds that is no slug: its README.md.
const notSlug = "README"

// Tree names the folders KnownSlugs reads, as handover.py's main gives them: the project's .swarm/,
// the board's folder and the checkout that holds the board. Each is absolute, as handover.sh passes
// them.
type Tree struct {
	Swarm, Board, Checkout string
}

// KnownSlugs is known_slugs: the slugs swarm.sh names its records by. It holds every story and epic
// file name the board has held in git log, then those in its folders now (untracked ones too), then
// every agent name in agents.tsv, less README. git runs once, through repo, for GitSeconds at most.
// A git that could not start, failed or was cut short adds no name, never what it printed. A missing
// folder or agents.tsv adds none either. The error is for git output that is not UTF-8, where
// handover.py's text-mode run raises, and for a board path filepath.Rel cannot make relative to the
// checkout.
func KnownSlugs(repo iface.Repo, st iface.Store, tree Tree) (Slugs, error) {
	names, err := gitSlugs(repo, tree, slugFolders)
	if err != nil {
		return nil, err
	}
	for _, k := range slugFolders {
		entries, err := st.ReadDir(pyJoin(tree.Board, k))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if n := e.Name(); strings.HasSuffix(n, slugFile) {
				names[strings.TrimSuffix(n, slugFile)] = true
			}
		}
	}
	if data, err := st.ReadFile(pyJoin(tree.Swarm, AgentsTSV)); err == nil {
		for _, line := range pytext.Lines(pytext.Text(data, pytext.DecodeReplace)) {
			cols := strings.Split(strings.TrimRight(line, "\n"), "\t")
			if len(cols) > agentColumn && cols[agentColumn] != "" {
				names[cols[agentColumn]] = true
			}
		}
	}
	delete(names, notSlug)
	return names, nil
}

// gitSlugs is the name, less .md, of each .md file in git log --name-only over folders, the board's
// folders by name, from the checkout: the stories and epics for KnownSlugs, the HLDs for FolderSlugs.
// git quotes a path that is not plain ASCII, and the quote then ends it, so such a path adds no name,
// as in handover.py. Both of git's outputs are decoded as subprocess's text=True decodes them, stdout
// first, before its exit is looked at.
func gitSlugs(repo iface.Repo, tree Tree, folders []string) (Slugs, error) {
	names := Slugs{}
	rel, err := filepath.Rel(tree.Checkout, tree.Board)
	if err != nil {
		return nil, fmt.Errorf("handover: the board %s from the checkout %s: %w", tree.Board, tree.Checkout, err)
	}
	args := []string{"log", "--format=", "--name-only", "--"}
	for _, k := range folders {
		args = append(args, path.Join(rel, k))
	}
	got, err := repo.Run(iface.GitCall{Dir: tree.Checkout, Bound: GitSeconds * time.Second, Args: args})
	if err != nil || got.TimedOut {
		return names, nil
	}
	log, err := pytext.Strict([]byte(got.Stdout))
	if err != nil {
		return nil, fmt.Errorf("handover: git log's stdout in %s: %w", tree.Checkout, err)
	}
	if _, err := pytext.Strict([]byte(got.Stderr)); err != nil {
		return nil, fmt.Errorf("handover: git log's stderr in %s: %w", tree.Checkout, err)
	}
	if got.Code != 0 {
		return names, nil
	}
	for _, p := range strings.Split(log, "\n") {
		if strings.HasSuffix(p, slugFile) {
			base := p[strings.LastIndex(p, "/")+1:]
			names[strings.TrimSuffix(base, slugFile)] = true
		}
	}
	return names, nil
}

// OwnPanes is own_panes: the pane ids this project's pane records in swarm's state/ name, read from
// each file Readable allows, so a name that looks like a credential's is never opened. A state/ that
// is a symlink, which could name another project's, or no folder, gives no panes. The error is for a
// state/ that cannot be listed and a pane record that cannot be read, where handover.py raises.
func (known Slugs) OwnPanes(st iface.Store, swarm string) (map[string]bool, error) {
	panes := map[string]bool{}
	state := pyJoin(swarm, StateDir)
	if info, err := st.Lstat(state); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return panes, nil
	}
	if info, err := st.Stat(state); err != nil || !info.IsDir() {
		return panes, nil
	}
	entries, err := st.ReadDir(state)
	if err != nil {
		return nil, fmt.Errorf("handover: listing the pane records: %w", err)
	}
	for _, e := range entries {
		p := pyJoin(state, e.Name())
		if known.Readable(st, p, e.Name()) != "" {
			continue
		}
		data, err := st.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("handover: reading a pane record: %w", err)
		}
		for _, p := range RecordPanes(data) {
			panes[p] = true
		}
	}
	return panes, nil
}

// RecordPanes is the pane of each line of data, a pane record file's bytes, that PaneRecord matches,
// in the file's order, repeats kept. data is read as Python's text mode reads it (see the file's
// header).
func RecordPanes(data []byte) []string {
	var panes []string
	for _, line := range pytext.Lines(pytext.Text(data, pytext.DecodeReplace)) {
		if m := PaneRecord.FindStringSubmatch(line); m != nil {
			panes = append(panes, m[1])
		}
	}
	return panes
}

// pyJoin is os.path.join(dir, name) for a relative name: no cleaning, so the os resolves each .. after
// the symlinks before it, as it does for handover.py's paths.
func pyJoin(dir, name string) string {
	if dir == "" || strings.HasSuffix(dir, "/") {
		return dir + name
	}
	return dir + "/" + name
}
