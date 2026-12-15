package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// storyprsRepoTestHost answers gh api repos/<name> with its own answers, or fails for a name it lacks,
// and logs each call.
type storyprsRepoTestHost struct {
	names map[string]string
	calls *[]string
}

func (h storyprsRepoTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, strings.Join(args, " "))
	name, ok := h.names[strings.TrimPrefix(args[1], "repos/")]
	if !ok {
		return iface.GhResult{Stderr: []byte("gh: Not Found (HTTP 404)"), Exit: 1}
	}
	return iface.GhResult{Stdout: []byte(name + "\n")}
}

// If storyprsRepo took another field than the repo's full name, asked about origin's own name, read
// origin more than once, or took a failed read as origin's, a moved repo's old URL would miss or
// another repo's URL would match. Origin is AshouriXYZ/swarm-dev; GitHub answers the old owner with
// the new name and another/swarm-dev with itself, and fails for any other.
func TestStoryprsRepo(t *testing.T) {
	var calls []string
	host := storyprsRepoTestHost{names: map[string]string{
		"redscaresu/swarm-dev": "AshouriXYZ/swarm-dev",
		"another/swarm-dev":    "another/swarm-dev",
	}, calls: &calls}
	c := &call{frame: frame{project: t.TempDir()}}
	repo := storyprsRepo(c, host, grantsTestGit{origin: "https://github.com/AshouriXYZ/swarm-dev.git", calls: &calls})
	for name, want := range map[string]string{
		"ashourixyz/swarm-dev": "ashourixyz/swarm-dev",
		"redscaresu/swarm-dev": "ashourixyz/swarm-dev",
		"another/swarm-dev":    "another/swarm-dev",
		"gone/swarm-dev":       "gone/swarm-dev",
	} {
		if got := repo(name); got != want {
			t.Errorf("repo(%q) = %q; want %q", name, got, want)
		}
	}
	slices.Sort(calls)
	want := []string{
		"api repos/another/swarm-dev --jq .full_name",
		"api repos/gone/swarm-dev --jq .full_name",
		"api repos/redscaresu/swarm-dev --jq .full_name",
		"git remote get-url origin",
	}
	if !slices.Equal(calls, want) {
		t.Errorf("calls = %q; want %q", calls, want)
	}
}
