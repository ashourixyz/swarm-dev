---
kind: code
status: blocked
epic: helpers-reports
risk: high
port: true
depends_on: [helpers-shared-base, helpers-shared-sections]
needs: Nothing unmerged.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/handover/names.go, internal/handover/names_test.go, internal/handover/testdata/names.json]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: handover.py's rules for what it leaves out (credential names, this machine's files, session ids)

Go that nothing runs yet (P10; handover-switch switches it). New rules package internal/handover, with its package comment, holding handover.py's leave-out rules, rule for rule, each name a constant as the Python has it:
- CREDENTIAL_WORD and CREDENTIAL_FILE (:38-39), both case-blind as re.I is on a str: Unicode case folding, so the Kelvin sign folds to k and the long s to s;
- SLUG_SUFFIXES, SESSION_LOG, SESSIONS_DIR, STATE_DIR; LOCAL with each reason, LOCK and PID_FILE (:40-57);
- LocalWhy (:60-69);
- CredentialNamed (:118-124): the file type first, whatever the stem; a credential word, unless the name equals a known slug or slug.md exactly. Never a prefix match: <slug>-token and <slug>.secret are credentials (rules.md: match on exact records);
- PANE_RECORD (:71) and Scrub (:78-89): every UUID to '-' over the bytes, and in agents.tsv every line's 7th column '-'. On a str, Python's \s and \S are Unicode (\xa0, \x85, \x1c-\x1f, \u2000-\u200a and the rest of str.isspace), and Go's are ASCII, so PANE_RECORD spells Python's set out.
Python's $ also matches before a final newline (:39, :56-57), so a name that ends in a newline matches as it does there.
These rules stay the first checks and the reasons for the paths they name. The allowlist the epic asks for (board/epics/helpers-reports.md:22) comes in handover-keep-list, on the Python, and handover-copy-go ports it; it adds a last check and changes none of these (contradictions). The Go test starts no python3, so it outlives the .py (internal/trust/trust_test.go's pattern): each case's answer sits in internal/handover/testdata/names.json, recorded once from handover.py's functions, imported with python3 -I, and the PR shows that python3 run. Cases: a slug holding key, key.md, a known slug's .pem, .env, .envrc, netrc, id_ed25519, a lock and a pid file at depth, state/ at depth (not LOCAL), lead/workspace, an upper-case UUID, agents.tsv lines of 6 and of 8 columns, CRLF lines; API_TOKEN, Secret.txt and PassWord with no known slug; <known-slug>-token and <known-slug>.secret; x.pem\n, a.lock\n and pid\n; 'Key' spelled with the Kelvin sign and 'ſecret'; pane record lines with ASCII and with \xa0 whitespace.

From handover-slugs-go's review: Readable moves here, using Store.Lstat and Store.IsFile (both on main), so handover-slugs-go needs CredentialNamed, Readable and PANE_RECORD from this story.

**Done when:**
- (1) The Go test passes over every case, each answer as the Python gave it. (2) On a worktree copy without .git it goes red when CredentialNamed lets a known slug's .pem through, when CREDENTIAL_WORD loses its case-blindness, when the slug exemption matches by prefix, when $ stops matching before a final newline, when Scrub leaves an upper-case UUID, when LocalWhy misses a pid file at depth, and when PANE_RECORD's \s is ASCII. The PR quotes the FAIL lines. (3) go test ./internal/layers/ passes. (4) go test ./... and scripts/select-tests.sh --run pass.
