// Package swarms is swarm.sh swarms' rules: every swarm herdr runs on this machine, from herdr's
// workspace, pane and agent lists, as bin/lib/agents.sh's swarms printed them. It reads files only
// through iface.Store, and takes HOME, the workspace label separator, the lead-agents record's name
// and the path hash as arguments, so it starts no process and reads no environment.
package swarms

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

const (
	// swarmsLeadWord starts a lead's workspace label, before the separator: `swarm-lead · <label>`.
	swarmsLeadWord = "swarm-lead"
	// swarmsWorktreeEnd ends the folder that holds a project's story worktrees: <dir>-wt/<slug>.
	swarmsWorktreeEnd = "-wt"
	// swarmsBoardKey is the config key that names a project's board.
	swarmsBoardKey = "board_dir"
	// swarmsRecordDir is where a project keeps its lead-agents record, under the project's dir.
	swarmsRecordDir = ".swarm/lead"
	// swarmsNoName follows a pane id for an agent herdr gives no name.
	swarmsNoName = " (no name)"
	// swarmsNoAgents stands for a workspace's agents when herdr lists none in it.
	swarmsNoAgents = "no agents"
	// swarmsNoPane stands for a lead's dir when none of its panes has one.
	swarmsNoPane = "(no pane)"
)

// swarmsConfigPath is a project's swarm config, under its dir.
var swarmsConfigPath = []string{".claude", "swarm", "config"}

// In is what Swarms reads.
type In struct {
	Store iface.Store
	// Home is $HOME, which a board_dir of ~ or ~/<path> starts from.
	Home string
	// Sep is WORKSPACE_SEP, between a project's label and the rest of a workspace label (" · ").
	Sep string
	// Record is internal/nextpane's record (bash's LEAD_AGENTS_RECORD): the file under a project's .swarm/lead that holds the lead
	// agents' workspace as "<id>\t<label>" lines.
	Record string
	// Hash is a dir's path hash, as project_label puts it after the dir's name.
	Hash func(dir string) string
	// Workspaces, Panes and Agents are herdr's three lists, as `herdr <kind> list` printed them.
	Workspaces, Panes, Agents []byte
}

// workspace is one entry of herdr's workspace list that has an id.
type workspace struct{ id, label string }

// lead is one `swarm-lead · <label>` workspace: its id, its label part and its dir.
type lead struct{ id, own, dir string }

// candidate is a dir a workspace may be owned from.
type candidate struct{ label, dir string }

// swarmsRun holds one run's lists and the reads it keeps, as the bash's lru_cache keeps them.
type swarmsRun struct {
	in       In
	isFile   map[string]bool
	projects map[string]string
	boards   map[string]string
}

// Swarms is the swarms program bin/lib/agents.sh had, rule for rule; the binary's swarms entry
// (cmd/swarm/swarms.go) runs it. It prints each lead (a
// workspace labelled `swarm-lead<Sep><label>`) as `<label>  <dir>`, then its workspaces, its own
// first, each as `  <label>: <agents>`. Its error is the line to print after "swarm: ", as the
// program's stop: a list that is not JSON, or a field the program would have crashed on.
//
// A pane's dir is its cwd taken up to the nearest folder with .claude/swarm/config. A story
// worktree's <dir>-wt/<slug> is <dir>'s when <dir> has that config, and a worktree of a repo with
// no config is skipped. A workspace no lead owns is left out, and so is one with no Sep in its
// label. Swarms differs from the bash in four cases herdr does not give:
//   - an id, label, name, cwd or pane id that is not a string, which Swarms fails on where the
//     bash failed on most and took a number as an id;
//   - a list that is not UTF-8, which Swarms calls not JSON where the bash read a bad byte inside a
//     string as it is;
//   - a cwd that starts with //, where the bash's climb to / never ends;
//   - one workspace owned from the records of two projects, which Swarms reads in the order of
//     their dirs where the bash read them in its set's order.
func Swarms(in In) (string, error) {
	r := &swarmsRun{in: in, isFile: map[string]bool{}, projects: map[string]string{}, boards: map[string]string{}}
	return r.print()
}

func (r *swarmsRun) print() (string, error) {
	// The bash reads all three lists before it goes through any, so a list that is not JSON stops it
	// before a bad field in another list does.
	wsItems, err := swarmsItems(r.in.Workspaces, "workspaces")
	if err != nil {
		return "", err
	}
	paneItems, err := swarmsItems(r.in.Panes, "panes")
	if err != nil {
		return "", err
	}
	agentItems, err := swarmsItems(r.in.Agents, "agents")
	if err != nil {
		return "", err
	}
	dirs, err := r.dirs(paneItems)
	if err != nil {
		return "", err
	}
	held, err := swarmsHeld(agentItems)
	if err != nil {
		return "", err
	}
	records, err := r.records(dirs)
	if err != nil {
		return "", err
	}
	workspaces, err := swarmsWorkspaces(wsItems)
	if err != nil {
		return "", err
	}
	prefix := swarmsLeadWord + r.in.Sep
	var leads []lead
	for _, w := range workspaces {
		if strings.HasPrefix(w.label, prefix) {
			leads = append(leads, lead{w.id, w.label[len(prefix):], swarmsFirst(dirs[w.id])})
		}
	}
	if len(leads) == 0 {
		return "no swarm runs here: herdr has no " + prefix + "<project> workspace\n", nil
	}
	owned := map[string][]string{}
	for _, w := range workspaces {
		owner, err := r.owner(w, leads, dirs, records)
		if err != nil {
			return "", err
		}
		if owner != "" {
			owned[owner] = append(owned[owner], w.id)
		}
	}
	labels := map[string]string{}
	for _, w := range workspaces {
		labels[w.id] = w.label
	}
	var b strings.Builder
	for _, l := range leads {
		b.WriteString(l.own + "  " + swarmsOr(l.dir, swarmsNoPane) + "\n")
		for _, id := range append([]string{l.id}, owned[l.id]...) {
			b.WriteString("  " + labels[id] + ": " + swarmsOr(strings.Join(held[id], ", "), swarmsNoAgents) + "\n")
		}
	}
	return b.String(), nil
}

// owner is the id of the first lead that owns w, or "". A lead owns it when w's label part fits
// the lead, and one of w's dirs (its first pane's, then each project's whose record names w with
// its label) is the lead's dir or holds it in its board.
func (r *swarmsRun) owner(w workspace, leads []lead, dirs map[string][]string, records map[string][]candidate) (string, error) {
	if strings.HasPrefix(w.label, swarmsLeadWord+r.in.Sep) || !strings.Contains(w.label, r.in.Sep) {
		return "", nil
	}
	part, _, _ := strings.Cut(w.label, r.in.Sep)
	var cands []string
	if ds := dirs[w.id]; len(ds) > 0 {
		cands = append(cands, ds[0])
	}
	for _, c := range records[w.id] {
		if c.label == w.label {
			cands = append(cands, c.dir)
		}
	}
	for _, d := range cands {
		for _, l := range leads {
			if l.dir == "" || !r.fits(part, l.own, d) {
				continue
			}
			home, err := r.home(l.dir, d)
			if err != nil {
				return "", err
			}
			if home {
				return l.id, nil
			}
		}
	}
	return "", nil
}

// fits reports whether a workspace label's part names the project at d led as own: it is own, d's
// name, or d's name and d's path hash, never a prefix of one.
func (r *swarmsRun) fits(part, own, d string) bool {
	base := swarmsBase(d)
	return part == own || part == base || part == base+"-"+r.in.Hash(d)
}

// home reports whether the lead at ld runs in d's project: ld is d, or is d's board or under it.
func (r *swarmsRun) home(ld, d string) (bool, error) {
	b, err := r.board(d)
	if err != nil {
		return false, err
	}
	return ld == d || b != "" && (ld == b || strings.HasPrefix(ld, b+"/")), nil
}

// board is the last board_dir line of d's config, a # and what follows it cut, with a leading ~ read
// as Home, taken from d and made real. It is "" when the config cannot be read or names no board.
func (r *swarmsRun) board(d string) (string, error) {
	if b, ok := r.boards[d]; ok {
		return b, nil
	}
	path := swarmsConfig(d)
	data, err := r.in.Store.ReadFile(path)
	if err != nil {
		r.boards[d] = ""
		return "", nil
	}
	text, err := pytext.Strict(data)
	if err != nil {
		return "", fmt.Errorf("swarms: %s: %w", path, err)
	}
	b := ""
	for _, line := range pytext.Lines(text) {
		before, _, _ := strings.Cut(line, "#")
		k, v, _ := strings.Cut(before, "=")
		if swarmsStrip(k) == swarmsBoardKey && swarmsStrip(v) != "" {
			b = swarmsStrip(v)
		}
	}
	if b == "~" || strings.HasPrefix(b, "~/") {
		b = r.in.Home + b[1:]
	}
	if b != "" {
		b = swarmsRealPath(r.in.Store, swarmsJoin(d, b))
	}
	r.boards[d] = b
	return b, nil
}

// swarmsWorkspaces is herdr's workspace list, each entry with an id, in its order.
func swarmsWorkspaces(items []pyjson.Object) ([]workspace, error) {
	var out []workspace
	for _, w := range items {
		idv, _ := w.Get("workspace_id")
		if !swarmsTruthy(idv) {
			continue
		}
		id, err := swarmsText(idv, "workspace", "workspace_id")
		if err != nil {
			return nil, err
		}
		lv, _ := w.Get("label")
		label, err := swarmsText(lv, "workspace", "label")
		if err != nil {
			return nil, err
		}
		out = append(out, workspace{id, label})
	}
	return out, nil
}

// dirs is each workspace's panes' dirs, by the workspace's id, in the pane list's order. A pane with
// no cwd is left out, and so is one in a worktree of a repo with no swarm config.
func (r *swarmsRun) dirs(items []pyjson.Object) (map[string][]string, error) {
	dirs := map[string][]string{}
	for _, p := range items {
		cv, _ := p.Get("cwd")
		c, err := swarmsText(cv, "pane", "cwd")
		if err != nil {
			return nil, err
		}
		c = strings.TrimRight(c, "/")
		if c == "" {
			continue
		}
		d := r.project(c)
		if !r.file(swarmsConfig(d)) && strings.HasSuffix(swarmsDirname(d), swarmsWorktreeEnd) {
			continue
		}
		ws, err := swarmsWorkspaceOf(p, "pane")
		if err != nil {
			return nil, err
		}
		dirs[ws] = append(dirs[ws], d)
	}
	return dirs, nil
}

// swarmsHeld is each workspace's agents' names, by the workspace's id, in the agent list's order: an
// agent herdr gives no name is `<pane> (no name)`, and one with neither is left out.
func swarmsHeld(items []pyjson.Object) (map[string][]string, error) {
	held := map[string][]string{}
	for _, a := range items {
		nv, _ := a.Get("name")
		pv, _ := a.Get("pane_id")
		if !swarmsTruthy(nv) && !swarmsTruthy(pv) {
			continue
		}
		ws, err := swarmsWorkspaceOf(a, "agent")
		if err != nil {
			return nil, err
		}
		name, err := swarmsText(nv, "agent", "name")
		if err != nil {
			return nil, err
		}
		if name == "" {
			pane, err := swarmsText(pv, "agent", "pane_id")
			if err != nil {
				return nil, err
			}
			name = pane + swarmsNoName
		}
		held[ws] = append(held[ws], name)
	}
	return held, nil
}

// records is each lead-agents record row's label and its project's dir, by the row's workspace id,
// read from each project some pane is in, the dirs in order. A row needs a tab, and a record that
// cannot be read gives none. One that is not UTF-8 fails, naming it, where the bash stopped.
func (r *swarmsRun) records(dirs map[string][]string) (map[string][]candidate, error) {
	seen := map[string]bool{}
	var all []string
	for _, ds := range dirs {
		for _, d := range ds {
			if !seen[d] {
				seen[d] = true
				all = append(all, d)
			}
		}
	}
	sort.Strings(all)
	records := map[string][]candidate{}
	for _, d := range all {
		path := swarmsJoin(swarmsJoin(d, swarmsRecordDir), r.in.Record)
		data, err := r.in.Store.ReadFile(path)
		if err != nil {
			continue
		}
		text, err := pytext.Strict(data)
		if err != nil {
			return nil, fmt.Errorf("swarms: %s: %w", path, err)
		}
		for _, line := range pytext.Lines(text) {
			row := strings.Split(strings.TrimRight(line, "\n"), "\t")
			if len(row) > 1 {
				records[row[0]] = append(records[row[0]], candidate{row[1], d})
			}
		}
	}
	return records, nil
}

// project is the dir the pane cwd c is in: c taken up to the nearest folder with a swarm config,
// else to a story worktree's own folder (<dir>-wt/<slug>), else c. A story worktree is <dir>'s when
// <dir> has a config.
func (r *swarmsRun) project(c string) string {
	if p, ok := r.projects[c]; ok {
		return p
	}
	p := swarmsUp(c, func(d string) bool { return r.file(swarmsConfig(d)) })
	if p == "" {
		p = swarmsUp(c, func(d string) bool { return strings.HasSuffix(swarmsDirname(d), swarmsWorktreeEnd) })
	}
	if p == "" {
		p = c
	}
	if parent := swarmsDirname(p); strings.HasSuffix(parent, swarmsWorktreeEnd) {
		if main := strings.TrimSuffix(parent, swarmsWorktreeEnd); r.file(swarmsConfig(main)) {
			p = main
		}
	}
	r.projects[c] = p
	return p
}

// file is Store.IsFile, read once a path for the run.
func (r *swarmsRun) file(path string) bool {
	if f, ok := r.isFile[path]; ok {
		return f
	}
	r.isFile[path] = r.in.Store.IsFile(path)
	return r.isFile[path]
}

// swarmsItems is the objects in herdr's list under result.<key>, in order, skipping each entry that
// is not an object. It fails, naming the list, when the text is not JSON, has no result.<key>, or
// holds there what the bash could not go through: a result.<key> that is an object or a string has
// no entries, as the bash went through their keys or letters and found no object.
func swarmsItems(text []byte, key string) ([]pyjson.Object, error) {
	bad := fmt.Errorf("swarms: herdr gave a %s list that is not JSON", strings.TrimSuffix(key, "s"))
	v, err := pyjson.Decode(text)
	if err != nil {
		return nil, bad
	}
	top, ok := v.(pyjson.Object)
	if !ok {
		return nil, bad
	}
	result, _ := top.Get("result")
	inner, ok := result.(pyjson.Object)
	if !ok {
		return nil, bad
	}
	list, ok := inner.Get(key)
	if !ok {
		return nil, bad
	}
	switch l := list.(type) {
	case []any:
		var out []pyjson.Object
		for _, x := range l {
			if o, ok := x.(pyjson.Object); ok {
				out = append(out, o)
			}
		}
		return out, nil
	case pyjson.Object, string:
		return nil, nil
	}
	return nil, bad
}

// swarmsWorkspaceOf is the workspace an entry of the <kind> list is in: its workspace_id, else its
// pane_id up to the first colon, else "".
func swarmsWorkspaceOf(x pyjson.Object, kind string) (string, error) {
	if v, _ := x.Get("workspace_id"); swarmsTruthy(v) {
		return swarmsText(v, kind, "workspace_id")
	}
	v, _ := x.Get("pane_id")
	pane, err := swarmsText(v, kind, "pane_id")
	if err != nil {
		return "", err
	}
	ws, _, _ := strings.Cut(pane, ":")
	return ws, nil
}

// swarmsText is a field's value as text: "" for one Python reads as false (missing, null, false, 0
// or empty), the string itself, and a failure naming the field for anything else.
func swarmsText(v any, kind, field string) (string, error) {
	if !swarmsTruthy(v) {
		return "", nil
	}
	if s, ok := v.(string); ok {
		return s, nil
	}
	return "", fmt.Errorf("swarms: herdr gave a %s list with a %s that is not a string", kind, field)
}

// swarmsTruthy is Python's truth of a decoded JSON value.
func swarmsTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case int64:
		return x != 0
	case float64:
		return x != 0
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	case pyjson.Object:
		return len(x) > 0
	}
	return true // a BigInt is past int64, never 0
}

// swarmsUp is d, or the nearest folder above it, that found takes; "" when the climb reaches / or
// "" first, or a folder that is its own parent (a path that starts with //).
func swarmsUp(d string, found func(string) bool) string {
	for d != "" && d != "/" && !found(d) {
		parent := swarmsDirname(d)
		if parent == d {
			return ""
		}
		d = parent
	}
	if d == "" || d == "/" {
		return ""
	}
	return d
}

// swarmsDirname is os.path.dirname(p): p up to its last slash, with trailing slashes dropped unless
// that leaves nothing. Unlike filepath.Dir it cleans nothing, and gives "" for a path with no slash.
func swarmsDirname(p string) string {
	head := p[:strings.LastIndex(p, "/")+1]
	if trimmed := strings.TrimRight(head, "/"); trimmed != "" {
		return trimmed
	}
	return head
}

// swarmsBase is os.path.basename(p): p after its last slash.
func swarmsBase(p string) string { return p[strings.LastIndex(p, "/")+1:] }

// swarmsJoin is os.path.join(a, b): b alone when it is absolute, else b after a and a slash, with no
// slash added after an empty a or one that ends with a slash.
func swarmsJoin(a, b string) string {
	switch {
	case strings.HasPrefix(b, "/"):
		return b
	case a == "" || strings.HasSuffix(a, "/"):
		return a + b
	}
	return a + "/" + b
}

// swarmsConfig is the swarm config of the project at d.
func swarmsConfig(d string) string {
	for _, part := range swarmsConfigPath {
		d = swarmsJoin(d, part)
	}
	return d
}

// swarmsRealPath is p with its symlinks resolved, as os.path.realpath gives it: one name at a time,
// from the left, so a symlink is resolved before a .. after it takes its parent, where bash's cd takes
// the .. first. A name that is missing, or a file, is kept as written, and a .. after it drops it.
// Unlike os.path.realpath, it keeps a symlink to a file as written: the store resolves only folders.
// A relative p starts from the folder the store resolves "." to, and stays as it is when that fails.
func swarmsRealPath(store iface.Store, p string) string {
	cur := "/"
	if !strings.HasPrefix(p, "/") {
		wd, err := store.RealPath(".")
		if err != nil {
			return p
		}
		cur = wd
	}
	// cur never holds a .., and each name in it that the store could resolve is resolved, so a .. on
	// it is its parent, as a physical .. is.
	for _, name := range strings.Split(p, "/") {
		switch name {
		case "", ".":
			continue
		case "..":
			cur = swarmsDirname(cur)
			continue
		}
		cur = swarmsJoin(cur, name)
		if r, err := store.RealPath(cur); err == nil {
			cur = r
		}
	}
	return cur
}

// swarmsStrip is Python's str.strip(): s without its leading and trailing whitespace, as
// str.isspace takes it (Go's unicode.IsSpace and the four separators 0x1c to 0x1f).
func swarmsStrip(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f })
}

// swarmsFirst is ds' first dir, or "".
func swarmsFirst(ds []string) string {
	if len(ds) == 0 {
		return ""
	}
	return ds[0]
}

// swarmsOr is s, or alt when s is "".
func swarmsOr(s, alt string) string {
	if s == "" {
		return alt
	}
	return s
}
