---
kind: code
status: blocked
epic: port-board-pr
risk: high
port: true
depends_on: [board-pr-start-go, readers-exit]
needs: board-pr-start-go: Deps, Refusal, Bare and the bounded helpers.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/boardpr/publish.go, internal/boardpr/publish_test.go, internal/boardpr/testdata/publish/]
estimate_lines: 270
easy: false
---

# Go that nothing runs yet: board-pr open's commit, push and PR, in internal/boardpr

Needs board-pr-start-go's Deps, Refusal, Bare and helpers. risk high: it pushes to origin, opens PRs, and holds the refusal that keeps a merged PR's commits from being applied again. internal/boardpr/publish.go (no package comment), rule for rule from bin/lib/lifecycle.sh:189-219. Its input is PublishIn (Worktree, Base, Branch, Name, Title, BodyFile, Trailers, SignCommits, SplitDir), the one type it declares. remote get-url origin, whose failure is Bare as under set -e. gh pr list -R <url> --head board/<name> --state all --json state,url,headRefOid, dying 'gh cannot list the PRs on'. An OPEN PR's URL is used. With none open, a PR whose head is in HEAD's history and not in the branch's oldest reflog entry refuses with 'has merged or closed'; the oldest entry is the last line of git reflog's output, and origin/<base> stands in when the reflog is gone or empty. Then add -A, whose failure is Bare. A commit only when diff --cached --quiet fails: the title, a blank line and the trailers the caller gives, with -S when SignCommits, dying 'the commit failed in'. push -q -u origin, dying 'cannot push'. With no PR open, gh pr create -R --base --head --title --body-file, dying 'gh pr create failed for', its last stdout line the URL. With SplitDir set (Checks' result), <SplitDir>/split-pr gets the local date (internal/clock) and the URL, unless the file already holds the URL anywhere (a substring match, kept from grep -qsF). A failed step makes no later call: a failed push opens no PR. Each Refusal carries the failing git or gh call's stderr, which the entry writes before the die, as bash lets it through. gh and the push run under NetBound, the other git calls under LocalBound; the body file goes to gh unread. The trailers come from the caller (brief-trailers-go's BriefTrailers, which board-pr-switch passes). No caller yet.

**Done when:**
- (1) go test ./internal/boardpr/ passes with each want recorded from the bash over a local bare origin and a gh stub: a first open (commit, push, create, URL); a second open with more edits (pushes, no create); a second open with nothing new (no commit); an earlier use of the name that merged before this start (not refused); this branch's PR merged (refused) and closed (refused); the reflog gone; sign_commits true (-S on the commit); no trailers and two; gh pr create printing two lines; a split's first open (split-pr written) and its second (kept); a split-pr that holds the URL inside a longer one (kept); remote get-url failing and add -A failing (Bare); gh pr list, the commit, the push (no gh pr create call made) and gh pr create each failing, with bash's die text and git's or gh's stderr carried. (2) On a worktree copy without .git, FAIL lines with the reflog's oldest entry replaced by its newest, with -S dropped under sign_commits, with split-pr rewritten on a second open, and with the push error ignored; the PR quotes them. (3) gofmt -l . prints nothing; go vet ./... and go test ./... pass.
