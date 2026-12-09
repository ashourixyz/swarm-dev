package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// goSiblingsTestCall is a call whose frame names project and repos_dir repos, over the real store.
func goSiblingsTestCall(project, repos string) *call {
	return &call{store: store.Files{}, frame: frame{project: project,
		settings: []setting{{key: reposDirKey, value: repos}}}}
}

// A repo: named as the project's own folder is the project only when the project is a git repo, as
// bash's repo_dir picks it. If goSiblingsCheckout drops the .git check, a board kept outside git in
// a folder named like its repo runs git in the board's folder, and this goes red.
func TestGoSiblingsCheckout(t *testing.T) {
	root := t.TempDir()
	project, repos := filepath.Join(root, "svc"), filepath.Join(root, "repos")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	c := goSiblingsTestCall(project, repos)
	for _, tc := range []struct{ repo, want string }{{"", project}, {"svc", repos + "/svc"}, {"api", repos + "/api"}} {
		if got := goSiblingsCheckout(c, tc.repo); got != tc.want {
			t.Errorf("no .git: goSiblingsCheckout(%q) = %q; want %q", tc.repo, got, tc.want)
		}
	}
	if err := os.Mkdir(filepath.Join(project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := goSiblingsCheckout(c, "svc"); got != project {
		t.Errorf("with .git: goSiblingsCheckout(svc) = %q; want %q", got, project)
	}
}
