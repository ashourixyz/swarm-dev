---
kind: code
status: blocked
epic: port-release
risk: high
port: true
depends_on: [lead-session-go, retro-reads-go, patch-rules-go, readers-exit]
needs: lead-session-go: AgentRunner.ListAgents(bound); retro-reads-go: retro.MainCheckout; patch-rules-go: Deps; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/release/agents.go, internal/release/agents_test.go, internal/release/testdata/agents.json, internal/project/find.go, internal/project/find_test.go, scripts/test-map.tsv:internal/project row, docs/port/swarm-names.tsv:SWARM_PROJECT row]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: which swarm projects herdr runs agents in, read from each agent's restore wrapper or its cwd

Needs lead-session-go (port-reports): AgentRunner.ListAgents(bound), the one `herdr agent list` call; retro-reads-go (port-reports): retro.MainCheckout, the one Go copy of main_checkout, bounded by RETRO_GIT_SECONDS; patch-rules-go (port-release-gates): Deps. Listed for the user with release_upgrade's port (the epic's carve-out note). (1) New internal/project/find.go, an ordinary rules package: Find(dir), find_project's walk as agent_projects runs it with SWARM_PROJECT empty (bin/swarm.sh:374-388, after `[[ -d dir ]] && cd dir`): Store.RealPath(dir), as cd and pwd -P resolve it (a missing or non-dir cwd has no answer); up to the first dir with .claude/swarm/config, then retro.MainCheckout of it, or that dir; with none, retro.MainCheckout of the real dir, or no answer. It runs no git of its own. (2) internal/release/agents.go: AgentProjects, rule for rule from agent_projects (bin/lib/merge.sh:3616-3647): ListAgents within HERDR_LIST_WAIT (30 s); result.agents' agent_session.value; a session id of word characters and - names <RESUME_DIR>/<session>.py, read through iface.Store; SWARM_PROJECT= then one single- or double-quoted Python string literal, decoded as ast.literal_eval decodes it: \\, \', \", \n, \r, \t, \xhh, \uhhhh, \Uhhhhhhhh (the escapes repr writes, bin/lib/agents.sh:644), \a, \b, \f, \v, octal \o to \ooo and a backslash-newline, and an unknown escape kept with its backslash. A cut-short \x, \u or \U escape, any \N{...} (contradictions), a lone surrogate (print's encode fails), or a .py that is not UTF-8 ends the read as the Python's exception does: the rows printed so far are kept, every later agent is dropped, and why is `herdr's agent list could not be read`; an OSError alone (a missing .py) is no match. Else the agent's cwd, through a func the caller gives (project.Find, which internal/release may not import); each project with a .claude/swarm/config once, in herdr's order; the two warnings on stderr and this project as the fallback. RESUME_DIR comes from the caller: bin/lib/agents.sh:584 keeps its one copy. This is the one Go reader of the wrapper's SWARM_PROJECT (P3): restore-wrapper-go writes the wrapper in Go and plans a test that reads it back (contradictions). agents.go names SWARM_PROJECT, so docs/port/swarm-names.tsv's SWARM_PROJECT row gains it. Unexported names start with agents. Testdata from the Python into internal/release/testdata/agents.json: each quote form, an escaped quote, a backslash, \n, \a, an octal escape, an unknown escape, non-ASCII kept, \x, a cut-short \x between two good agents with a cwd agent after, a session id with a dot, a missing .py, agent_session null, a cwd in a project's subdir, in no project, in a worktree, behind a symlink, duplicates, herdr failing, JSON with no result. Add a scripts/test-map.tsv row mapping internal/project/** to tests/merge_rules_own_release_test.sh.

**Done when:**
- `go test ./internal/release/ ./internal/project/` passes with each recorded want.
- On a worktree copy without .git each break fails a case, and the PR quotes the FAIL lines: escapes kept raw; the read carrying on past a bad literal; the config check dropped; the dedupe dropped; a worktree cwd not mapped to its main checkout; the RealPath step skipped (the symlink case).
- `go test ./internal/layers/` and tests/port_swarm_names_test.sh pass.
