package initproject

import (
	"os"
	"strings"
	"testing"
)

const (
	swarmFilesState   = ".swarm/brief.md"
	swarmFilesUnstage = "git rm -r -f --cached -- :/.swarm/"
	// swarmFilesChecked is what each hook's own check prints once it runs: make check, or gitleaks.
	swarmFilesChecked = "checked"
)

// If either pre-commit hook lets a file under .swarm/ into a commit, in the main checkout or a linked
// worktree, runs its other check first, names no path or a way to unstage that does not work, or refuses
// the removal of a tracked one or a file under .claude/swarm/, this goes red. Each commit goes through git.
func TestSwarmFilesHooks(t *testing.T) {
	for _, hook := range []string{repoHookTemplate, "scripts/pre-commit"} {
		t.Run(hook, func(t *testing.T) {
			f := writtenProject(t, "docs") // it installs the template's hook
			main, linked := f.root+"/p", f.root+"/linked"
			repoWriteFile(t, main+"/Makefile", writtenCheckOK)
			if hook != repoHookTemplate {
				installed := main + "/.git/hooks/pre-commit"
				repoOK(t, os.WriteFile(installed, []byte(repoRead(t, f.home+"/"+hook)), 0o755))
				repoWriteFile(t, f.root+"/bin/gitleaks", "#!/bin/sh\necho "+swarmFilesChecked+"\n")
				repoOK(t, os.Chmod(f.root+"/bin/gitleaks", 0o755))
				t.Setenv("PATH", f.root+"/bin:"+os.Getenv("PATH"))
			}
			f.git(t, "add", "-A")
			f.git(t, "commit", "-qm", "init", "--no-verify")
			f.git(t, "worktree", "add", "-q", linked)
			for name, dir := range map[string]string{"main checkout": main, "linked worktree": linked} {
				t.Run(name, func(t *testing.T) { swarmFilesHook(t, dir) })
			}
		})
	}
}

// swarmFilesHook makes the commits of TestSwarmFilesHooks in the checkout dir, whose .gitignore has init's lines.
func swarmFilesHook(t *testing.T, dir string) {
	refused := func(what string) {
		t.Helper()
		out, code := writtenRun(t, dir, nil, "git", "commit", "-qm", what)
		if code == 0 || !strings.Contains(out, "\n"+swarmFilesState+"\n") || !strings.Contains(out, swarmFilesUnstage+"\n") || strings.Contains(out, swarmFilesChecked) {
			t.Errorf("%s: git commit exits %d and prints %q; want a refusal before any other check, with the lines %q and %q", what, code, out, swarmFilesState, swarmFilesUnstage)
		}
	}
	passes := func(what string) {
		t.Helper()
		if out, code := writtenRun(t, dir, nil, "git", "commit", "-qm", what); code != 0 || !strings.Contains(out, swarmFilesChecked) {
			t.Errorf("%s: git commit exits %d and prints %q; want it committed after the hook's own check", what, code, out)
		}
	}

	repoWriteFile(t, dir+"/"+swarmFilesState, "state\n")
	repoGit(t, dir, "add", "-f", swarmFilesState)
	refused("a forced add")
	repoWriteFile(t, dir+"/"+swarmFilesState, "state that changed since\n")
	if out, code := writtenRun(t, dir+"/docs", nil, "bash", "-c", swarmFilesUnstage); code != 0 {
		t.Errorf("the unstage command, from a subfolder, exits %d: %s", code, out)
	}
	if staged := repoGit(t, dir, "diff", "--cached", "--name-only"); staged != "" || repoRead(t, dir+"/"+swarmFilesState) == "" {
		t.Errorf("after the unstage command %q is staged, want nothing and the file still on disk", staged)
	}

	ignore := repoRead(t, dir+"/.gitignore")
	repoWriteFile(t, dir+"/.gitignore", "other/\n")
	repoGit(t, dir, "add", "-A")
	refused("an add with no .gitignore line")
	repoWriteFile(t, dir+"/.gitignore", ignore)
	repoGit(t, dir, "reset", "-q")

	repoGit(t, dir, "add", "-f", swarmFilesState)
	repoGit(t, dir, "commit", "-qm", "past the hook", "--no-verify")
	repoWriteFile(t, dir+"/"+swarmFilesState, "a change\n")
	repoGit(t, dir, "add", "-u")
	refused("a change to a tracked file")
	repoGit(t, dir, "rm", "-q", "-f", "--cached", swarmFilesState)
	passes("the removal of a tracked file")
	repoWriteFile(t, dir+"/.claude/swarm/brief.md", "brief\n")
	repoGit(t, dir, "add", ".claude/swarm/brief.md")
	passes("a file under .claude/swarm/")
}
