---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [flowq-py-time-text, helpers-shared-base, helpers-shared-sections]
needs: flowq-py-time-text: Text and Strict for text-mode reads and git's text=True output. report.AgentName (internal/report/text.go:272), iface.Store and Repo.Run are on main.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/leadqueue/board.go, internal/leadqueue/board_test.go, internal/leadqueue/testdata/board.json, internal/report/text.go:AgentName]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: lead_queue's own board reads: config, fm with board-state, costs and story text

Needs Text and Strict from flowq-py-time-text. New rules package internal/leadqueue, as flow_lead_queue.py:36-117 and :223-249, each reader kept as Python has it. Its fm and config read differ from frontmatter.Reader and config.Parse on inputs a fixture can hold (a key only in the story's body, a config line with a comment), so reusing those would change output:
- the config's loose `key = value` lines and the board (board_dir, ~ expanded from the HOME that Getenv gives); NewBoard builds the Board from them, for lq-switch's short root;
- front, item and fm: front matter only, board-state's value while its key@base matches the file's own, CR cut from the file's value;
- StillWaiting, BlockedNow, AlertWaiting (the kinds come in), StoryEpic and Stories (the board's story slugs, through Store.Glob);
- git through Repo.Run with a bound, plain log and show, decoded as text=True does (a non-UTF-8 answer fails the section with Python's UnicodeDecodeError text); StoryText, IsEpic and CostsMoney (a block list joined; comments, quotes, brackets, commas, dashes and spaces gone; fails closed);
- agent_name (:223-226) is report.py's agent_name with its own limit, so report.AgentName gains the limit (AgentNameCut(n, limit), cut as Python's [:limit] cuts) and AgentName becomes AgentNameCut(n, AgentNameMax): one copy (P3), not a second in internal/leadqueue.
events arrives absolute from flow_sections, so the project comes from it as given. internal/leadqueue's three files are built at once: each declares only unexported names prefixed by its own file (board, waits, noAgent), and board.go alone has the package comment. A Go test pins each case to what the Python gave over the same board, recorded once into internal/leadqueue/testdata/board.json; the PR shows the run. Cases: a key only in the body, state with and without @base, CRLF, a costs block list with comments, an unreadable deleted story (money) and epic (not), a story in HEAD only, a limit of 20, a config line with a comment, board_dir with ~.

**Done when:**
- (1) The Go test passes, and internal/report's tests pass with none of their lines changed. (2) On a worktree copy without .git it goes red when fm takes a key from the story's body, when CostsMoney reads a deleted epic as money, and when AgentNameCut ignores the limit. The PR quotes the FAIL lines. (3) go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
