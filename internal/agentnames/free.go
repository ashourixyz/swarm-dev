// This file holds read_state, free_agent_name and retire_agent (bin/lib/agents.sh): an agent's state for
// a reader that does not wait, the freeing of a name a new agent needs, and the retirement that frees
// it by renaming its holder <name>-done.

package agentnames

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// freeRenameWait bounds herdr's rename, as HERDR_LIST_WAIT (bin/lib/merge.sh) bounds a list.
const freeRenameWait = 30 * time.Second

// freeHerdr starts the state ReadState gives for an agent herdr answers for (codex, or no session).
const freeHerdr = "herdr:"

// freeCwd is the key of where an agent of herdr's list runs.
const freeCwd = "cwd"

// freeConductor is the name a conductor's tab record holds, which RETIRED_LOG never takes as the old name.
const freeConductor = "conductor"

// The cut of a name before its -done suffix: the first suffix, and those with a number after them.
const (
	freeKeepFirst = 27
	freeKeepNth   = 26
	freeSuffix    = "-done"
	freeFirstNth  = 2
	freeLastNth   = 9
)

// Deps is what ReadState, FreeName and Retire read and change. List gives herdr's agent list as herdr
// printed it, whatever its exit; Sessions gives what `claude agents --json` printed, and false when it
// failed. State, Panes, Retired and Agents are bash's STATE_DIR, PANE_DIR, RETIRED_LOG and AGENTS_LOG,
// and Max is AGENT_NAME_MAX.
type Deps struct {
	Store    iface.Store
	Names    iface.Names
	List     func() []byte
	Sessions func() (string, bool)

	State, Panes, Retired, Agents string
	Max                           int
}

// field is agent_field: Field over a fresh herdr list and this project's panes, "" when the list
// cannot be read. Each call reads herdr's list again, as each agent_field did.
func (d Deps) field(name, field string, anyPane bool) string {
	v, err := Field(d.List(), OwnPanes(d.Store, d.State), Query{Name: name, Field: field, Any: anyPane})
	if err != nil {
		return ""
	}
	return v
}

// ReadState is read_state: the state Claude Code gives name's recorded session (session_state's word:
// busy, idle, gone, unknown, or waiting with ": <what>" after it when Claude Code says), or "herdr:"
// and herdr's status for this project's agent called name when no session answers for it (codex, or
// none recorded). Claude Code's list is read first in every case, as session_state read it.
func ReadState(d Deps, name string) string {
	listing, ok := d.Sessions()
	if !ok {
		listing = ""
	}
	st, has := sessions.SessionState(sessions.Sessions{Store: d.Store}.SessionID(d.Agents, name), listing)
	if !has {
		return freeHerdr + d.field(name, FieldStatus, false)
	}
	if st.Why != "" {
		return st.Status + ": " + st.Why
	}
	return st.Status
}

// FreeName is free_agent_name: herdr refuses a name in use, so a start frees its name before any pane
// opens. With no holder the name is free. A holder in another project is refused, never retired. A
// holder this project started is retired (Retire) only when it has finished (freeFinished), and
// refused in any other state, naming it. The error is the refusal line, as die printed it.
func FreeName(d Deps, name string) error {
	if d.field(name, FieldPane, false) == "" {
		if d.field(name, FieldStatus, true) == "" {
			return nil
		}
		where := ""
		if cwd := d.field(name, freeCwd, true); cwd != "" {
			where = "; it runs in " + cwd
		}
		return errors.New(name + ": an agent this project did not start (no tab record in .swarm/state) holds this name (herdr agent list" +
			where + "); it is never retired from here. Wait for it to finish, or close its pane")
	}
	if err := freeFinished(name, ReadState(d, name)); err != nil {
		return err
	}
	if _, err := Retire(d, name); err != nil {
		return err
	}
	if d.field(name, FieldPane, false) != "" {
		return errors.New(name + ": the name is still taken after retiring it; close its pane (herdr agent list), or use another name")
	}
	return nil
}

// FreeNameUnclashed is FreeName after name_clash: it refuses, retiring nothing, when another of this
// project's agents runs under s's cut name with another full name (NameClash, the holder read through c),
// and frees name otherwise. The check reads herdr's agent list once and FreeName's first read is that
// list, so it adds no herdr call. The error is the refusal line.
func FreeNameUnclashed(d Deps, name string, s Start, c Conductors) error {
	list := d.List()
	if line := NameClash(s, Holder(d.Store, d.State, list, Cut(s.Name, s.Max), c)); line != "" {
		return errors.New(line)
	}
	read, more := false, d.List
	d.List = func() []byte {
		if read {
			return more()
		}
		read = true
		return list
	}
	return FreeName(d, name)
}

// freeFinished is free_agent_name's case over state: nil for a finished holder (idle, gone, herdr's
// idle or done), the only ones retired, and the refusal for any other.
func freeFinished(name, state string) error {
	look := "; look at it (herdr agent read " + name + "), or use another name"
	switch {
	case state == "idle" || state == "gone" || state == "herdr:idle" || state == "herdr:done":
		return nil
	case state == "busy" || state == "herdr:working":
		return errors.New(name + ": an agent with this name is still working; wait for it, or use another name")
	case strings.HasPrefix(state, "waiting") || state == "herdr:blocked":
		return errors.New(name + ": an agent with this name is waiting on " + freeWaitingFor(state) +
			"; answer it (herdr agent read " + name + "), or use another name")
	case state == "unknown":
		return errors.New(name + ": Claude Code gives no state for the session holding this name (unknown)" + look)
	case state == "herdr:unknown":
		return errors.New(name + ": herdr gives no state for the agent holding this name (unknown)" + look)
	}
	return errors.New(name + ": the agent holding this name is '" + strings.TrimPrefix(state, freeHerdr) + "', not finished, so it is not retired" + look)
}

// freeWaitingFor is waiting_for (bin/lib/agents.sh): what a waiting state says it waits for, or
// "a prompt" when it does not say.
func freeWaitingFor(state string) string {
	if w, ok := strings.CutPrefix(state, "waiting: "); ok {
		return w
	}
	return "a prompt"
}

// Retire is retire_agent: the pane of this project's agent called given (cut to d.Max) stays open, and
// herdr renames that agent <name>-done, or -done2 to -done9 when that is held in any project, so the
// name is free. Then that pane's tab record line, and no other line, takes the new name in each record
// file, RETIRED_LOG gets "<pane>\t<new>\t<old>" (old: the name the record held, or given), and the
// pane's record in PANE_DIR moves to the new name. The line is what retire_agent printed; with no such
// agent it says nothing was retired. The error is the refusal when herdr does not rename it.
func Retire(d Deps, given string) (string, error) {
	name := Cut(given, d.Max)
	next := freeHead(name, freeKeepFirst) + freeSuffix
	for i := freeFirstNth; i <= freeLastNth; i++ {
		if d.field(next, FieldStatus, true) == "" {
			break
		}
		next = freeHead(name, freeKeepNth) + freeSuffix + strconv.Itoa(i)
	}
	pane := d.field(name, FieldPane, false)
	if pane == "" {
		return "no agent this project started is called " + given + "; nothing to retire", nil
	}
	if err := d.Names.RenameAgent(pane, next, freeRenameWait); err != nil {
		return "", errors.New(given + ": herdr could not rename it to " + next + ", so its name is not free; close its pane (herdr agent list)")
	}
	old := freeRecords(d.Store, d.State, pane, next)
	if old == "" || old == freeConductor {
		old = given
	}
	// A log or pane record that cannot be written never fails the retirement, as in bash.
	if d.Store.MkdirAll(filepath.Dir(d.Retired)) == nil {
		_ = d.Store.AppendLine(d.Retired, pane+"\t"+next+"\t"+old)
	}
	_ = d.Store.Rename(filepath.Join(d.Panes, name), filepath.Join(d.Panes, next))
	return "retired " + given + " as " + next, nil
}

// freeHead is name's first n bytes, or all of it, as bash's ${name:0:n} gives a name Cut made.
func freeHead(name string, n int) string {
	return name[:min(n, len(name))]
}

// freeRecords is retire_agent's pass over the record files in state (each regular file, a symlink to
// one too, in name order): each is written again through <file>.tmp, as its awk did, with every line
// of two blank-separated words whose first is pane given next as its second, and every other line as
// it was, each ended by a newline. It gives the second word of the first such line, before the
// rewrite, or "" when no file has one. Codex briefs live there too: their prose has no such line.
func freeRecords(st iface.Store, state, pane, next string) string {
	paths, err := st.Glob(state, recordFile)
	if err != nil {
		return ""
	}
	old := ""
	for _, p := range paths {
		if !st.IsFile(p) {
			continue
		}
		data, err := st.ReadFile(p)
		if err != nil {
			continue
		}
		out, held := freeRewrite(string(data), pane, next)
		if old == "" {
			old = held
		}
		if st.WriteFilePerm(p+".tmp", []byte(out), freeTmpPerm) == nil {
			_ = st.Rename(p+".tmp", p)
		}
	}
	return old
}

// freeTmpPerm is the mode a shell's > gives a new file before the umask.
const freeTmpPerm = 0o666

// freeRewrite is retire_agent's awk over one file's text: every line of two blank-separated words
// whose first is pane becomes "<pane> <next>", the others stay, and each line ends in a newline. It
// gives the text and the second word of the first such line, "" for none.
func freeRewrite(text, pane, next string) (string, string) {
	if text == "" {
		return "", ""
	}
	var b strings.Builder
	held := ""
	for line := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
		w := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
		if len(w) == recordWords && w[0] == pane {
			if held == "" {
				held = w[1]
			}
			line = pane + " " + next
		}
		b.WriteString(line + "\n")
	}
	return b.String(), held
}
