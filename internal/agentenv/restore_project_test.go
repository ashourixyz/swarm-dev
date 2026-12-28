package agentenv_test

// This file is in package agentenv_test, outside the package, as it runs release.AgentProjects, and
// internal/release imports internal/agentenv.

import (
	"io"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/release"
)

// restoreProjectStore is a store of files held in memory, for release.AgentProjects' reads.
type restoreProjectStore struct {
	iface.Store
	files map[string]string
}

func (s restoreProjectStore) ReadFile(path string) ([]byte, error) {
	if b, ok := s.files[path]; ok {
		return []byte(b), nil
	}
	return nil, fs.ErrNotExist
}

func (s restoreProjectStore) IsFile(path string) bool { _, ok := s.files[path]; return ok }

// restoreProjectHerdr is a herdr whose agent list is list.
type restoreProjectHerdr struct {
	iface.AgentRunner
	list string
}

func (h restoreProjectHerdr) Agents(time.Duration) ([]byte, error) { return []byte(h.list), nil }

// TestRestoreProjectReadsBack: release.AgentProjects, agent_projects' Go, finds each agent's project in
// its restore data file. It reads each project EncodeRestore wrote back as it was: both quote kinds, an
// apostrophe alone, a backslash at the end, a space, a carriage return, a DEL and other control
// characters, and printable and unprintable non-ASCII. herdr's list names one session per project, and
// no agent has a cwd to fall back on.
func TestRestoreProjectReadsBack(t *testing.T) {
	l, err := agentenv.Load()
	if err != nil {
		t.Fatal(err)
	}
	projects := []string{`/home/it's "q" back\slash é/proj`, `/p/it's`, `/p/"dq"`, `/p/ends\`, "/p/cr\rdel\x7fbell\a\x1b",
		"/p/\u0085\u00a0\u200b\U000e0001 日本🙂", "/p/plain"}
	store := restoreProjectStore{files: map[string]string{}}
	var agents []string
	for i, p := range projects {
		session := "s-" + string(rune('a'+i))
		text, err := agentenv.EncodeRestore(l.RestoreData(agentenv.Restore{Project: p, Resume: "/r/" + session + ".argv",
			Shell: "/bin/zsh -f", Zdotdir: "/r/" + session + ".zdotdir", Name: "a1", GhShim: "/plug/bin/gh-shim"}))
		if err != nil {
			t.Fatal(err)
		}
		store.files[agentenv.RestoreFile("/r", session)] = string(text)
		store.files[p+"/.claude/swarm/config"] = ""
		agents = append(agents, `{"name":"a`+session+`","agent_session":{"value":"`+session+`"}}`)
	}
	herdr := restoreProjectHerdr{list: `{"result":{"agents":[` + strings.Join(agents, ",") + `]}}`}
	got := release.AgentProjects(release.Deps{Store: store, ProjectDir: "/lead"}, release.AgentsIn{Herdr: herdr, ResumeDir: "/r",
		Find: func(string) (string, bool) { return "", false }, Stderr: io.Discard})
	if !slices.Equal(got, projects) {
		t.Errorf("AgentProjects read %q back, want %q", got, projects)
	}
}
