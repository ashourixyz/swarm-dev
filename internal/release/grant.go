package release

// grant.go is what bash's release_grant, release_done and release_story (bin/lib/merge.sh) were,
// rule for rule: under merge = human, which stories merged into the base since the tag, and whether
// an agreed HLD grants release over each. merge --release runs it through `_reader release-grant`
// (cmd/swarm/reader_release_grant.go).

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/merge"
)

const (
	// grantListWait bounds release_done's gh pr list, which bash ran with no bound (contradictions): a
	// hung gh then reads as gh unable to list the story's PRs.
	grantListWait = 30 * time.Second
	// grantTempPattern names the view folder as mktemp -d names its own, tmp.XXXXXXXXXX.
	grantTempPattern = "tmp.*"
	// The view's folders: stories and epics hold the deleted stories and their commit's epics, and
	// origin holds origin's board.
	grantStories = "stories"
	grantEpics   = "epics"
	grantHLDs    = "hld"
	grantOrigin  = "origin"
	// grantExt ends every board file's name, and grantReadme is the stories folder's file that is no story.
	grantExt    = ".md"
	grantReadme = "README.md"
	// grantDoneStatus is the status of a story reconcile marked done; grantRelease is the grant Grant looks for.
	grantDoneStatus = "done"
	grantRelease    = "release"
	// grantBlob and grantSymlink are ls-tree's type of a file and mode of a symlink.
	grantBlob    = "blob"
	grantSymlink = "120000"
)

// grantCommitRE is a commit's line in the deleted stories' list, as bash's =~ ^[0-9a-f]{40,}$ reads it.
var grantCommitRE = regexp.MustCompile(`^[0-9a-f]{40,}$`)

// GrantIn is what Grant reads beside Deps: release_grant's arguments, RELEASE_BASE, and the three
// reads it makes through the board's own code, which internal/release may not import.
type GrantIn struct {
	// Repo is the repo as owner/name, where gh lists a story's PRs.
	Repo string
	// Base is the base branch, and Version the version of origin's tag v<Version>, as the lines name them.
	Base, Version string
	// Tag is the commit of origin's tag v<Version>, and Checked origin/<Base>'s commit, which the
	// release check read (RELEASE_BASE).
	Tag, Checked string
	// Status is `BOARD=<board> get_fm <file> status`, its trailing newlines off: the story's state
	// file under the project's .swarm/board-state, as state_path finds it for that board, then file's
	// front matter (frontmatter.Reader with board and the project dir). A read that fails is "".
	Status func(board, file string) string
	// ItemHLD is item_hld <item> <epics dir> <hld dir> (hld.ItemHLD): the agreed HLD file over item, or "".
	ItemHLD func(item, epicsDir, hldDir string) string
	// Grants is hld_grants <hld file> (hld.Grants): its grants, and ok false where it dies on a grants:
	// it cannot read. A file that cannot be read has no grants, and is ok.
	Grants func(hld string) (grants []string, ok bool)
}

// grantMerged is release_done's answer: its exit status 0, 1 or 2.
type grantMerged int

const (
	grantMergedSince   grantMerged = iota // a PR from story/<slug> merged since the tag
	grantMergedNone                       // none did
	grantMergedUnknown                    // gh cannot list them
)

// Grant is release_grant: why agreed HLDs do not cover the release, or "" when they do. At least one
// story must have merged since the tag, and each must be under an agreed HLD that grants release.
//
// A story merged when the base's own commits (--first-parent; a merge's deletions against its first
// parent) deleted its file since the tag; it is read at its deleting commit's parent, with that
// parent's epics under origin's. A story origin's board still holds as done (its state file over its
// front matter, by Status) merged when release_done finds a PR from story/<slug> merged since the tag,
// and is then checked too; when gh cannot list its PRs it is checked, and not counted. Every HLD is
// origin's, so a grant the user took off, or an HLD they deleted, no longer counts.
//
// The board is read as origin/<Base> has it, never the checkout, into a view folder MkdirTemp makes
// and RemoveAll removes on every return, as the trap did. Its files come from git ls-tree and git
// show, each within gitBound: only the top-level .md files a folder holds, which is all the board's
// reads take; a symlink is left out.
func (d Deps) Grant(in GrantIn) string {
	if !d.BoardInRepo {
		return "the board is outside the project's repo, so the stories merged since v" + in.Version + " cannot be read"
	}
	view, err := d.Store.MkdirTemp("", grantTempPattern)
	if err != nil {
		return "mktemp -d failed, so the stories merged since v" + in.Version + " cannot be read"
	}
	defer func() { _ = d.Store.RemoveAll(view) }()
	origin := view + "/" + grantOrigin
	for _, dir := range []string{view + "/" + grantStories,
		origin + "/" + grantEpics, origin + "/" + grantHLDs, origin + "/" + grantStories} {
		_ = d.Store.MkdirAll(dir) // a folder not made leaves its files unwritten, as bash's mkdir -p
	}
	var overlay map[string][]byte
	for _, s := range []string{grantEpics, grantHLDs, grantStories} {
		files := d.grantTree(in.Checked+":"+d.BoardRel+s, nil)
		d.grantWrite(origin+"/"+s, files)
		if s == grantEpics {
			overlay = grantOverlay(files)
		}
	}
	why, n := d.grantDeleted(in, view, overlay)
	if why != "" {
		return why
	}
	why, m := d.grantDoneStories(in, origin)
	if why != "" || n+m > 0 {
		return why
	}
	return "no story was merged into " + in.Base + " since v" + in.Version + ", so no HLD covers it"
}

// grantDeleted is release_grant's first loop: the stories deleted from Tag to Checked, each read at
// its deleting commit's parent into the view's stories, with that parent's epics in the view's epics
// and overlay laid over them. It gives the first story's why, or the list's or a story's read that
// failed, and how many stories it read.
func (d Deps) grantDeleted(in GrantIn, view string, overlay map[string][]byte) (why string, n int) {
	since := " since v" + in.Version
	r, ok := d.Git("log", "-z", "--first-parent", "--diff-merges=first-parent", "--no-renames", "--diff-filter=D",
		"--name-only", "--format=%H", in.Tag+".."+in.Checked, "--", d.BoardRel+grantStories+"/")
	if !ok || r.Code != 0 {
		return "git cannot list the stories deleted on origin/" + in.Base + since, 0
	}
	epics, c, last := view+"/"+grantEpics, "", ""
	recs := strings.Split(r.Stdout, "\x00")
	for _, p := range recs[:len(recs)-1] { // read -d '' drops what follows the last NUL
		p = strings.TrimPrefix(p, "\n") // each commit's first path follows a newline
		if grantCommitRE.MatchString(p) {
			c = p
			continue
		}
		slug, ok := grantSlug(p, d.BoardRel)
		if !ok {
			continue
		}
		if c != last {
			last = c
			d.grantEpicsAt(epics, c, overlay)
		}
		s := view + "/" + grantStories + "/" + slug + grantExt
		b, ok := d.grantShow(c + "^:" + p)
		if !ok || d.Store.WriteFile(s, b) != nil {
			return "git cannot read " + p + " before " + nonfixRulesCut(c), n
		}
		n++
		if why := grantStory(in, slug, in.ItemHLD(s, epics, view+"/"+grantOrigin+"/"+grantHLDs), "merged"+since); why != "" {
			return why, n
		}
	}
	return "", n
}

// grantDoneStories is release_grant's second loop: each story on origin's board whose status is done,
// in board order, checked when release_done finds it merged since the tag or cannot tell. It gives the
// first story's why, and how many it found merged since the tag.
func (d Deps) grantDoneStories(in GrantIn, origin string) (why string, n int) {
	files, _ := d.Store.Glob(origin+"/"+grantStories, "*"+grantExt) // the pattern is a constant, so no error
	for _, s := range files {
		name := s[strings.LastIndexByte(s, '/')+1:]
		if name == grantReadme || in.Status(origin, s) != grantDoneStatus {
			continue
		}
		slug := strings.TrimSuffix(name, grantExt)
		merged := d.grantDone(slug, in.Repo, in.Tag, in.Checked)
		if merged == grantMergedNone {
			continue
		}
		when := "done on the board since v" + in.Version
		if merged == grantMergedUnknown {
			when = "done on the board (gh cannot list its PRs, so it may have merged since v" + in.Version + ")"
		}
		if why := grantStory(in, slug, in.ItemHLD(s, origin+"/"+grantEpics, origin+"/"+grantHLDs), when); why != "" {
			return why, n
		}
		if merged == grantMergedSince {
			n++
		}
	}
	return "", n
}

// grantDone is release_done <slug> <repo> <tag>: whether a PR from story/<slug>, the branch each of
// its builds pushes, merged since tag: its merge commit is an ancestor of checked and not of tag. A gh
// that fails, is cut at grantListWait or gives an answer the json helper cannot read is unknown.
func (d Deps) grantDone(slug, repo, tag, checked string) grantMerged {
	ctx, cancel := context.WithTimeout(context.Background(), grantListWait)
	defer cancel()
	r := d.Host.Run(ctx, "pr", "list", "--repo", repo, "--head", "story/"+slug, "--state", "merged", "--limit", "100", "--json", "mergeCommit")
	if r.NoStart != nil || r.CutShort || r.Signal != 0 || r.Exit != 0 {
		return grantMergedUnknown
	}
	oids, ok := grantOIDs(r.Stdout)
	if !ok {
		return grantMergedUnknown
	}
	for _, oid := range oids {
		if !d.grantAncestor(oid, checked) {
			continue
		}
		if !d.grantAncestor(oid, tag) {
			return grantMergedSince
		}
	}
	return grantMergedNone
}

// grantOIDs is the json helper's `' '.join((p.get('mergeCommit') or {}).get('oid') or "" for p in d)`
// over gh's stdout, read back by `read -r -a`: the first line's words. ok is false where Python
// raises: stdout not UTF-8 or not JSON, d not iterable (None, a number or a bool), an item that is no
// dict (so a non-empty string or dict, whose items are strings), a truthy mergeCommit that is no dict,
// or a truthy oid that is no string.
func grantOIDs(stdout []byte) ([]string, bool) {
	if !utf8.Valid(stdout) {
		return nil, false
	}
	v, err := merge.Loads(string(stdout))
	if err != nil {
		return nil, false
	}
	list, ok := v.([]any)
	if !ok {
		_, iterable := v.(string)
		if _, dict := v.(*merge.Object); !(iterable || dict) || agentsTruthy(v) {
			return nil, false
		}
	}
	var oids []string
	for _, p := range list {
		o, ok := p.(*merge.Object)
		if !ok {
			return nil, false
		}
		oid, ok := grantOID(o)
		if !ok {
			return nil, false
		}
		oids = append(oids, oid)
	}
	line, _, _ := strings.Cut(strings.Join(oids, " "), "\n")
	return strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' }), true
}

// grantOID is one PR's `(p.get('mergeCommit') or {}).get('oid') or ""`; ok is false where Python raises.
func grantOID(p *merge.Object) (string, bool) {
	mc, _ := p.Get("mergeCommit")
	if !agentsTruthy(mc) {
		return "", true
	}
	o, ok := mc.(*merge.Object)
	if !ok {
		return "", false
	}
	oid, _ := o.Get("oid")
	if !agentsTruthy(oid) {
		return "", true
	}
	s, ok := oid.(string)
	return s, ok
}

// grantAncestor is git merge-base --is-ancestor a b: false when git says no, fails or is cut at gitBound.
func (d Deps) grantAncestor(a, b string) bool {
	r, ok := d.Git("merge-base", "--is-ancestor", a, b)
	return ok && r.Code == 0
}

// grantStory is release_story <slug> <hld> <when>: why the story (when: how it is in the release)
// leaves the release uncovered, or "" when hld, item_hld's answer for it, grants release. A grants:
// that cannot be read leaves it uncovered, naming the HLD.
func grantStory(in GrantIn, slug, hld, when string) string {
	if hld != "" {
		g, ok := in.Grants(hld)
		if !ok {
			return "the grants: of hld/" + hld[strings.LastIndexByte(hld, '/')+1:] + ", over story " + slug + ", cannot be read"
		}
		if slices.Contains(g, grantRelease) {
			return ""
		}
	}
	return "story " + slug + ", " + when + ", is under no agreed HLD that grants release"
}

// grantSlug is the story's slug for p, a path the deleted stories' list names: ok only for a .md file
// right under <rel>stories/ that is not its README.
func grantSlug(p, rel string) (string, bool) {
	slug := strings.TrimPrefix(p, rel+grantStories+"/")
	if !strings.HasSuffix(slug, grantExt) || strings.Contains(slug, "/") || slug == grantReadme {
		return "", false
	}
	return strings.TrimSuffix(slug, grantExt), true
}

// grantEpicsAt makes dir hold commit's parent's epics with overlay, origin's, laid over them: it reads
// only the parent's names overlay lacks, so a commit whose epics origin all has costs one ls-tree.
func (d Deps) grantEpicsAt(dir, commit string, overlay map[string][]byte) {
	_ = d.Store.RemoveAll(dir)
	_ = d.Store.MkdirAll(dir)
	d.grantWrite(dir, d.grantTree(commit+"^:"+d.BoardRel+grantEpics, overlay))
	d.grantWrite(dir, overlay)
}

// grantOverlay is what cp <origin>/epics/*.md copies: origin's epics but those with a dot name.
func grantOverlay(epics map[string][]byte) map[string][]byte {
	out := map[string][]byte{}
	for name, b := range epics {
		if !strings.HasPrefix(name, ".") {
			out[name] = b
		}
	}
	return out
}

// grantTree is the top-level .md files of the tree tree names, such as <commit>:docs/epics, but those
// in skip, each by name: one git ls-tree, then one git show for each file. A tree git cannot list
// gives none, and a file it cannot show is left out, as a failed archive left the folder empty.
func (d Deps) grantTree(tree string, skip map[string][]byte) map[string][]byte {
	files := map[string][]byte{}
	r, ok := d.Git("ls-tree", "-z", tree)
	if !ok || r.Code != 0 {
		return files
	}
	for _, e := range strings.Split(r.Stdout, "\x00") {
		meta, name, found := strings.Cut(e, "\t")
		f := strings.Fields(meta)
		if _, have := skip[name]; !found || have || len(f) < 2 || f[1] != grantBlob || f[0] == grantSymlink || !strings.HasSuffix(name, grantExt) {
			continue
		}
		if b, ok := d.grantShow(tree + "/" + name); ok {
			files[name] = b
		}
	}
	return files
}

// grantShow is git show spec: the blob's bytes, and ok false when git fails or is cut at gitBound.
func (d Deps) grantShow(spec string) ([]byte, bool) {
	r, ok := d.Git("show", spec)
	return []byte(r.Stdout), ok && r.Code == 0
}

// grantWrite writes each file into dir. A write that fails leaves that file out, as tar's || true did.
func (d Deps) grantWrite(dir string, files map[string][]byte) {
	for name, b := range files {
		_ = d.Store.WriteFile(dir+"/"+name, b)
	}
}
