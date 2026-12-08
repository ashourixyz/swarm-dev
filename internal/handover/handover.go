// This file holds handover's main, as handover.py's main ran it: the order it copies .swarm/ and the
// memory folder in and writes snapshot.md and RESTORE.md, and folder_slugs, the names a Slug part of
// Keep takes.

package handover

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// hldDate is HLD_DATE: the date /hld puts before an HLD's slug in its file name. \p{Nd} is Python's
// \d on a str.
var hldDate = regexp.MustCompile(`\A\p{Nd}{4}-\p{Nd}{2}-\p{Nd}{2}-`)

// hldFolder is the board's folder of HLDs.
const hldFolder = "hld"

// The files and folders main writes into the out folder, or reads there (board.patch). Each copy's
// label is its folder's name.
const (
	outSwarm    = SwarmLabel
	outMemory   = "memory"
	outPatch    = "board.patch"
	outSnapshot = "snapshot.md"
	outRestore  = "RESTORE.md"
)

// FolderSlugs is folder_slugs: the names a Slug part takes. They are known, every HLD file name, less
// .md, the board has held in git log and holds in its hld/ now (a finished HLD is deleted, its plan's
// folder kept), and each of those less its date, the slug /hld names its co-author folder by; less
// README. git runs once, through repo, as KnownSlugs runs it, and its errors are KnownSlugs'.
func (known Slugs) FolderSlugs(repo iface.Repo, st iface.Store, tree Tree) (Slugs, error) {
	hlds, err := gitSlugs(repo, tree, []string{hldFolder})
	if err != nil {
		return nil, err
	}
	if entries, err := st.ReadDir(pyJoin(tree.Board, hldFolder)); err == nil {
		for _, e := range entries {
			if n := e.Name(); strings.HasSuffix(n, slugFile) {
				hlds[strings.TrimSuffix(n, slugFile)] = true
			}
		}
	}
	names := Slugs{}
	for k, in := range known {
		names[k] = in
	}
	for n := range hlds {
		names[n] = true
		names[hldDate.ReplaceAllLiteralString(n, "")] = true
	}
	delete(names, notSlug)
	return names, nil
}

// Args are main's seven arguments, as handover_report (bin/lib/handover.sh) passes them: the out
// folder, which already holds board.patch; the project's .swarm/; the memory folder, or "" for none;
// the board's checkout; the commit and branch board.patch is against; and the project's checkout,
// which is the board's checkout again when the board is in the project's repo.
type Args struct {
	Out, Swarm, Memory, Checkout, Commit, Branch, Project string
}

// Deps are what main reads through: git, the files, the environment (HANDOVER_PRS, HANDOVER_PRS_ERR,
// HANDOVER_AGENTS, HANDOVER_AGENTS_ERR and HANDOVER_BOARD) and the time, as "%Y-%m-%d %H:%M UTC".
type Deps struct {
	Repo  iface.Repo
	Store iface.Store
	Env   Env
	When  string
}

// Write is main: it writes the handover into a.Out and returns the line main printed. With a .swarm/
// (a folder, or a symlink to one), it reads the slugs (KnownSlugs, then FolderSlugs, with
// HANDOVER_BOARD as the board, or the checkout when it is unset), copies .swarm/ into swarm/ and reads
// this project's panes; with none, it makes an empty swarm/, so RESTORE.md's copy still runs. It
// copies the memory folder into memory/ only when one is named. Then it writes snapshot.md and
// RESTORE.md, which names the board's checkout as a repo of its own only when it is not the
// project's. The first error stops it, with what was written by then left in place, as handover.py's
// traceback left it; a note whose text fails is not written, where handover.py left it part written.
func Write(d Deps, a Args) (string, error) {
	f := Facts{When: d.When, Checkout: a.Checkout, Commit: a.Commit, Branch: a.Branch, Memory: a.Memory}
	own := map[string]bool{}
	if info, err := d.Store.Stat(a.Swarm); err == nil && info.IsDir() {
		var err error
		if f.Logs, f.Skipped, own, err = copySwarm(d, a); err != nil {
			return "", err
		}
	} else if err := d.Store.MkdirAll(pyJoin(a.Out, outSwarm)); err != nil {
		return "", err
	}
	if a.Memory != "" {
		// Its session logs are left out uncounted, as main dropped copy_tree's count for it.
		_, skipped, err := CopyTree(d.Store, Copy{Src: a.Memory, Dest: pyJoin(a.Out, outMemory), Label: outMemory,
			Keep: Allowlist{Entries: KeepMemory}, Known: Slugs{}})
		f.Skipped = append(f.Skipped, skipped...)
		if err != nil {
			return "", err
		}
	}
	if err := writeNote(d, pyJoin(a.Out, outSnapshot), func() (string, error) { return Snapshot(f, d.Env, own) }); err != nil {
		return "", err
	}
	patch, err := d.Store.Stat(pyJoin(a.Out, outPatch))
	if err != nil {
		return "", err
	}
	f.PatchSize = patch.Size()
	if a.Checkout != a.Project {
		f.BoardRepo = a.Checkout
	}
	if err := writeNote(d, pyJoin(a.Out, outRestore), func() (string, error) { return Restore(f, d.Env) }); err != nil {
		return "", err
	}
	memory := ""
	if a.Memory != "" {
		memory = ", " + outMemory + "/"
	}
	return fmt.Sprintf("handover: wrote %s (swarm/, board.patch, snapshot.md, RESTORE.md%s); %d session logs left out, %d paths skipped",
		a.Out, memory, f.Logs, len(f.Skipped)), nil
}

// copySwarm is main's arm for a project with a .swarm/: the slugs, the copy into swarm/ and this
// project's panes, in that order.
func copySwarm(d Deps, a Args) (logs int, skipped []Skip, own map[string]bool, err error) {
	board, ok := d.Env("HANDOVER_BOARD")
	if !ok {
		board = a.Checkout
	}
	tree := Tree{Swarm: a.Swarm, Board: board, Checkout: a.Checkout}
	known, err := KnownSlugs(d.Repo, d.Store, tree)
	if err != nil {
		return 0, nil, nil, err
	}
	slugs, err := known.FolderSlugs(d.Repo, d.Store, tree)
	if err != nil {
		return 0, nil, nil, err
	}
	logs, skipped, err = CopyTree(d.Store, Copy{Src: a.Swarm, Dest: pyJoin(a.Out, outSwarm), Label: SwarmLabel,
		Keep: Allowlist{Entries: Keep, Slugs: slugs}, Machine: true, Known: known})
	if err != nil {
		return 0, nil, nil, err
	}
	own, err = known.OwnPanes(d.Store, a.Swarm)
	return logs, skipped, own, err
}

// writeNote writes the note text gives to path. A note text cannot give is not written.
func writeNote(d Deps, path string, text func() (string, error)) error {
	t, err := text()
	if err != nil {
		return err
	}
	return d.Store.WriteFile(path, []byte(t))
}
