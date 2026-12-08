"""handover.py <out> <swarm dir> <memory dir or ""> <board checkout> <commit> <branch> <project checkout>
— the copy half of swarm.sh handover (handover_report in bin/lib/handover.sh), which has already
written <out>/board.patch, against <commit> on <branch> of <board checkout>.

It writes into <out>:
  swarm/       <swarm dir> (the project's .swarm/) without its session logs (no *.jsonl or *.jsonl.gz
               file and nothing under a folder named sessions) and without what belongs to this machine
               (LOCAL): state/ (herdr pane records, which on another machine would claim its panes of the
               same id), launch/ (agent launch wrappers, which hold the environment values an agent
               started with, credentials among them), locks/, the lead's herdr workspace records,
               auto-mode-done, and every lock and pid file. No agent
               session id comes with it: agents.tsv's session column (its 7th) is "-" on every line, the
               value the readers take as no session, and every UUID in every file copied is "-" too, as
               events.tsv names sessions in free text ("resumed session <id>"). Of what is left, it
               copies only the records swarm.sh writes, each named in KEEP.
  memory/      <memory dir>, only when it is named, under the same rules; of its files, only the notes
               (KEEP_MEMORY).
  snapshot.md  the open PRs (HANDOVER_PRS, gh pr list's JSON, else HANDOVER_PRS_ERR says why not) and
               this project's agents (HANDOVER_AGENTS, herdr agent list's JSON, kept to the panes the
               pane records in state/ name, else HANDOVER_AGENTS_ERR); each with only the fields it names.
  RESTORE.md   how to restore each part into a fresh clone, as commands run from the clone's root that
               name the handover by HANDOVER_DIR, not by <out>, so it can move; and every path it skipped.
A file or folder whose name looks like a credential (token, key, secret, password ...) is never opened,
not even to read a pane record: it is listed in RESTORE.md as skipped. In .swarm/, a name that is a slug
swarm.sh knows (known_slugs), alone or with .md, is its own record, whatever words the slug holds; a
credential file's type (.pem, .key, .env ...) is skipped whatever its name. So is anything that is not a
regular file or folder (a symlink could lead out of the folder to anything). A regular file that passes
those checks is copied only when a KEEP entry names it (an allowlist): any other file is never opened,
and RESTORE.md lists it as skipped, so the user can copy it by hand.
"""
import json
import os
import re
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))   # bin/lib, which python3 -I leaves off
import clock  # noqa: E402

# A credential's name: a word one holds (which a slug can hold too), or a credential file's type, which
# no slug exemption overrides.
CREDENTIAL_WORD = re.compile(r"token|secret|key|credential|passw", re.I)
CREDENTIAL_FILE = re.compile(r"\.(pem|p12|pfx|key|keystore|jks|env)$|^\.env|netrc|^id_(rsa|dsa|ecdsa|ed25519)", re.I)
SLUG_SUFFIXES = ("", ".md")   # the names swarm.sh gives a record by slug: <slug> and <slug>.md
SESSION_LOG = re.compile(r"\.jsonl(\.gz)?$")
SESSIONS_DIR = "sessions"
STATE_DIR = "state"   # STATE_DIR in bin/swarm.sh
# What in .swarm/ belongs to this machine, each with why it is left out: the paths in LOCAL,
# and at any depth a lock (a merge lock holds a pid, which on another machine may name a live process)
# or a pid file.
LOCAL = {
    STATE_DIR: "this machine's herdr pane records, which would claim panes of the same id on another",
    "launch": "agent launch wrappers, which hold the environment values an agent started with, credentials among them",
    "locks": "this machine's locks",
    "lead/workspace": "this machine's herdr workspace id for the lead",
    "lead/agents-workspace": "this machine's herdr workspace id for the lead's agents",
    "auto-mode-done": "this machine's word that auto mode's setup ran: run /auto-mode-setup on the new one, "
                      "then swarm.sh init --auto-mode-done",
}
LOCK = re.compile(r"\.lock$")
PID_FILE = re.compile(r"(^|\.)pid$")


def local_why(rel, name):
    """Why <name>, in folder <rel> of .swarm/, belongs to this machine, or None."""
    path = os.path.normpath(os.path.join(rel, name))
    if path in LOCAL:
        return LOCAL[path]
    if LOCK.search(name):
        return "this machine's lock"
    if PID_FILE.search(name):
        return "a process id on this machine"
    return None


# What copy_tree copies, an allowlist: a file passes the checks above, then must match an entry here.
# Each entry is (its folder's parts under the copied root, its file name's pattern), matched part by
# part: a folder name equal to the part, and the file name by the pattern's fullmatch. Two parts are
# not names: SLUG takes a slug in folder_slugs' set in its place (hld-<slug> is "hld-" and a slug), and
# GH_REPO a gh-cache repo folder. ANY_DEPTH matches a file in any folder. Left out, with no entry: what
# a write leaves for a moment (*.tmp, *.new, *.drop, mktemp's .XXXXXX, a .$$ suffix); the work of a
# process on this machine (tells/<agent>.<kind>.{sending,claimed,direct}.*, .tries, .listfail and
# <agent>.later; inbox/<conductor>.later; main-waits/, whose records name a merge wait's pid;
# test-runs.d/, a test run's pid; lead/reads/, this poll's reads of this machine's panes); zdotdir/, each
# agent's shell files, made again at its start; first-green/, whose markers are empty folders.
SLUG = "<slug>"
GH_REPO = "<owner>--<repo>"
GH_REPO_NAME = re.compile(r"[a-z0-9._-]+--[a-z0-9._-]+")   # gh_cache.path's folder: owner/repo, lower case
ANY_DEPTH = None
NAME = r"[a-z0-9][a-z0-9_-]*"   # a story, epic or agent slug: board slugs are a-z, 0-9 and -, agent_name (swarm.sh) adds _
# gh-cache's records, by kind, as gh_cache.py and internal/ghcache name them: a PR's number, as_of's
# <n>-<updated_at> (or <n>), a run's <id>-<attempt>, and NonFix.Key's rule<rule>-<board>-<from>-<to>.
GH_AS_OF = r"\d+(-(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z)?)?\.json"
GH_KINDS = (("pulls", r"\d+\.json"), ("created", r"\d+\.json"), ("head", r"\d+\.json"), ("commits", GH_AS_OF),
            ("runs", GH_AS_OF), ("attempts", r"\d+-\d+\.json"), ("jobs", r"\d+-\d+\.json"), ("logs", r"\d+-\d+\.json"),
            ("non-fix", r"rule\d+-[a-z0-9._%A-F-]*-[0-9a-f]+-[0-9a-f]+\.json"))
# The planners' agents: each has its brief, briefs/<plan>/<name>.md, and writes <plan>/<name>.json
# (commands/plan-epic.md, plan-hld.md).
PLANNERS = r"survey(-(lands|constraints|overlaps|code))?|lead|hld-lead|skeptic-%s|codex|critic|split-critic" % NAME
KEEP = tuple((tuple(folder), re.compile(pattern)) for folder, pattern in [
    # The logs and records at the top: agent_log (agents.sh), append_event (agents.sh, hooks/), log-finding,
    # bin/gh-shim/gh, RUN_TIMES_LOG (swarm.sh), scripts/test.sh, OUTCOMES_PRS_CACHE (reports.sh), RED_HEADS
    # (merge.sh), RETIRED_LOG (agents.sh), GH_RATE (merge.sh, gh-shim), USAGE_READING and PULL_STOP
    # (lifecycle.sh), release_memo and origin_repo (board.sh).
    ([], r"(agents|events|findings|gh-calls|run-times|test-runs|outcomes-prs|red-heads|retired)\.tsv"),
    ([], r"gh-rate|usage-reading|release-memo|origin-repo|pull-failed"),
    ([], r"conduct-%s\.report\.md" % NAME),                       # conduct (build.sh)
    ([], r"handover-%s-\d{4}-\d{2}-\d{2}(-\d+)?\.md" % NAME),     # a conductor's handover for upgrade (lifecycle.sh)
    ([], r"upgrade-\d[0-9A-Za-z.+-]*\.log"),                      # upgrade's detached run (lifecycle.sh)
    (["board-state", "stories"], NAME),                          # set_state (board.sh)
    (["board-state", "epics"], NAME),
    (["briefs"], r"%s(\.md|\.goal\.md|\.findings\.md|\.held-findings\.md|\.step-up|\.unsent)" % NAME),   # build.sh, lifecycle.sh
    (["briefs", "fallback"], r"%s\.md" % NAME),                  # codex_fallback (swarm.sh)
    (["briefs", SLUG], r"(%s)\.md" % PLANNERS),                  # the planners' briefs (commands/plan-epic.md, plan-hld.md)
    (["reviews"], r"%s(\.md|\.md\.prev|\.head|\.round\.md|\.stop\.md|\.stop\.md\.prev|\.stop\.told|\.nudge\.md)" % NAME),   # build.sh, agents.sh
    (["reviews", "fallback"], r"%s\.md" % NAME),                 # codex_fallback (swarm.sh)
    (["lead"], r"seen|next-seen|green|heads|events-at|merges|held|prs|bases|fixes|pr-heads|stuck|resend|"
               r"usage-pending|usage-warned|stop-step|fix-main-[0-9a-f]+\.log|review-%s\.restart" % NAME),   # lifecycle.sh, hooks/lead-stop.sh
    (["lead", "manual"], NAME),                                  # LEAD_MANUAL (lifecycle.sh)
    (["lead", "resume"], r"%s\.(md|out)" % NAME),                # wait_lead_resume (lifecycle.sh)
    (["panes"], NAME),                                           # PANE_DIR (agents.sh)
    (["tells"], r"%s\.(findings|nudge|resume)(\.sent|\.undelivered|\.undelivered\.md)?" % NAME),   # TELL_QUEUE (agents.sh, build.sh)
    (["inbox"], r"conduct-%s(\.md|\.reading\.md|\.woke|\.upgrade)" % NAME),   # conductor_inbox (build.sh, agents.sh)
    (["closing"], r"(review|conduct)-%s\.log" % NAME),           # close_when_idle (lifecycle.sh): a review pane or a conductor
    (["codex"], r"[A-Za-z0-9.-]+\.tail"),                         # codex_keep_tail (swarm.sh): a slug, or the base it names
    (["escalated"], NAME),                                       # escalated_file (lifecycle.sh)
    (["restack"], r"%s(\.nudge\.md|\.tell\.out)?" % NAME),       # RESTACK_DIR (lifecycle.sh)
    (["versions"], NAME),                                        # VERSIONS_DIR (agents.sh, lifecycle.sh)
    (["optimise"], r"%s\.md" % NAME),                            # optimise --file (cmd/swarm/optimise.go)
    (["gh-cache", GH_REPO], r"(merged|runs)\.json"),             # a listing's state (gh_cache.py, internal/ghcache)
] + [(["gh-cache", GH_REPO, kind], record) for kind, record in GH_KINDS] + [
    (["poll-cache"], r"[0-9a-f]+\.json"),                        # the poll cache (_poll-cache)
    (["gh-etag"], r"\d+-\d+\.etag"),                             # bin/gh-shim/gh
    # A plan's folder, by its epic's or HLD's slug: the planners' answers and their .partial
    # (commands/plan-epic.md, plan-hld.md), board-pr's split-pr (lifecycle.sh), base-rev
    # (commands/plan-hld.md), HLD_MARKER (board.sh), and plan_mark's start marks (agents.sh).
    ([SLUG], r"(%s)\.json(\.partial)?|base-rev|split-pr|writing-epics" % PLANNERS),
    ([SLUG, "started"], NAME),
    # An HLD's or epic's co-author folder (commands/hld.md, commands/epic.md).
    (["hld-" + SLUG], r"ready|agreed|review\.md|review-stale\.md"),
    (["epic-" + SLUG], r"ready|agreed|review\.md|review-stale\.md"),
])
# What the memory folder holds that copy_tree copies: Claude Code's notes, at any depth.
KEEP_MEMORY = ((ANY_DEPTH, re.compile(r".+\.md")),)
NOT_KEPT = "not a record handover copies, so it was not read; copy it by hand if the new machine needs it"
HLD_DATE = re.compile(r"\A\d{4}-\d{2}-\d{2}-")   # the date /hld puts before an HLD's slug in its file name


def folder_slugs(known, board, checkout):
    """The names a SLUG part takes: <known> (known_slugs); the name, without .md, of every HLD file the
    board has held, from its history in <checkout> (a finished HLD is deleted) and its folder now (a
    plan's folder); and each of those less its date (the slug /hld names its co-author folder by)."""
    names, hlds = set(known), set()
    folder = os.path.normpath(os.path.join(os.path.relpath(board, checkout), "hld"))
    try:
        log = subprocess.run(["git", "-C", checkout, "log", "--format=", "--name-only", "--", folder],
                             capture_output=True, text=True, check=True).stdout
        hlds.update(os.path.basename(p)[:-3] for p in log.split("\n") if p.endswith(".md"))
    except (OSError, subprocess.CalledProcessError):
        pass
    try:
        hlds.update(n[:-3] for n in os.listdir(os.path.join(board, "hld")) if n.endswith(".md"))
    except OSError:
        pass
    for n in hlds:
        names.update((n, HLD_DATE.sub("", n, count=1)))
    names.discard("README")
    return names


def part_is(want, got, slugs):
    """True when folder name <got> is KEEP's part <want>: equal to it, or with SLUG in it, a slug in
    <slugs> in that place; GH_REPO, a gh-cache repo folder."""
    if want == GH_REPO:
        return bool(GH_REPO_NAME.fullmatch(got))
    if SLUG in want:
        head = want[:want.index(SLUG)]
        return got.startswith(head) and got[len(head):] in slugs
    return want == got


def kept(keep, parts, name):
    """True when an entry of <keep> (entries, slugs) names file <name> in folder <parts> (its names under
    the copied root, () at the root)."""
    entries, slugs = keep
    for folder, pattern in entries:
        if folder is ANY_DEPTH or (len(folder) == len(parts) and all(part_is(w, g, slugs) for w, g in zip(folder, parts))):
            if pattern.fullmatch(name):
                return True
    return False
# A pane record's line, as own_panes (bin/lib/agents.sh) reads it: "<pane> [name]".
PANE_RECORD = re.compile(r"^([A-Za-z0-9]+:[A-Za-z0-9]+)(?:\s+\S+)?\s*$")
UUID = re.compile(rb"[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}")
AGENTS_TSV = "agents.tsv"
SESSION_COLUMN = 6   # agents.tsv's 7th field
NO_SESSION = b"-"


def scrub(data, is_agents_log):
    """<data> with every UUID "-", and, in agents.tsv, every line's session column "-" whatever its form."""
    data = UUID.sub(NO_SESSION, data)
    if is_agents_log:
        lines = []
        for line in data.split(b"\n"):
            cols = line.split(b"\t")
            if len(cols) > SESSION_COLUMN:
                cols[SESSION_COLUMN] = NO_SESSION
            lines.append(b"\t".join(cols))
        data = b"\n".join(lines)
    return data


def known_slugs(swarm, board, checkout):
    """The slugs swarm.sh names its records by (board-state/stories/<slug>, a pane record named for its
    agent): every story and epic file the board has held, from its history in <checkout> and its folder
    now (untracked ones too), and every agent name in agents.tsv. A slug can hold any word, key among them."""
    names, rel = set(), os.path.relpath(board, checkout)
    folders = [os.path.normpath(os.path.join(rel, k)) for k in ("stories", "epics")]
    try:
        log = subprocess.run(["git", "-C", checkout, "log", "--format=", "--name-only", "--"] + folders,
                             capture_output=True, text=True, check=True).stdout
        names.update(os.path.basename(p)[:-3] for p in log.split("\n") if p.endswith(".md"))
    except (OSError, subprocess.CalledProcessError):
        pass
    for k in ("stories", "epics"):
        try:
            names.update(n[:-3] for n in os.listdir(os.path.join(board, k)) if n.endswith(".md"))
        except OSError:
            pass
    try:
        with open(os.path.join(swarm, AGENTS_TSV), encoding="utf-8", errors="replace") as f:
            names.update(c[2] for c in (l.rstrip("\n").split("\t") for l in f) if len(c) > 2 and c[2])
    except OSError:
        pass
    names.discard("README")
    return names


def credential_named(name, known):
    """<name> looks like a credential's: a credential file's type, whatever its stem, or a credential word,
    unless <name> is a slug in <known> as swarm.sh names a record by it (SLUG_SUFFIXES). No such name has a
    credential file's type today; the type is checked first so that one never would, were SLUG_SUFFIXES to grow."""
    if CREDENTIAL_FILE.search(name):
        return True
    return bool(CREDENTIAL_WORD.search(name)) and not any(name == k + x for x in SLUG_SUFFIXES for k in known if name.startswith(k))


def readable(path, name, known):
    """Why <path> (named <name>) must not be opened, or None when it may be."""
    if credential_named(name, known):
        return "its name looks like a credential, so it was not read"
    if os.path.islink(path) or not os.path.isfile(path):
        return "not a regular file"
    return None


def copy_tree(src, dest, label, skipped, keep, machine=False, known=frozenset()):
    """Copy <src> into <dest> under the rules above; return how many session logs it left out. Each
    skipped path goes in <skipped> as (label/path, why). With <machine> (.swarm/), what local_why
    names is left out too. A name in <known> is a slug, never taken for a credential's. A file that
    passes those checks is copied only when <keep> (kept's) names it, and is otherwise never opened."""
    logs = 0
    os.makedirs(dest, exist_ok=True)
    def unread(err):   # a folder os.walk cannot list: said in RESTORE.md, never dropped quietly
        shown = os.path.normpath(os.path.join(label, os.path.relpath(err.filename, src)))
        skipped.append((shown + "/", "could not be read (%s), so nothing in it was copied" % err.strerror))

    for root, dirs, files in os.walk(src, onerror=unread):
        rel = os.path.relpath(root, src)
        parts = () if rel == "." else tuple(rel.split(os.sep))
        keep_dirs = []
        for d in sorted(dirs):
            path = os.path.join(root, d)
            shown = os.path.normpath(os.path.join(label, rel, d)) + "/"
            if d == SESSIONS_DIR:
                logs += sum(len(fs) for _, _, fs in os.walk(path))
            elif machine and local_why(rel, d):
                skipped.append((shown, local_why(rel, d)))
            elif credential_named(d, known):
                skipped.append((shown, "its name looks like a credential, so nothing in it was read"))
            elif os.path.islink(path):
                skipped.append((shown, "a symlink, not a folder of its own"))
            else:
                keep_dirs.append(d)
        dirs[:] = keep_dirs
        for name in sorted(files):
            path = os.path.join(root, name)
            why = None if not SESSION_LOG.search(name) else "session log"
            if why:
                logs += 1
                continue
            why = readable(path, name, known) or (machine and local_why(rel, name)) \
                or (not kept(keep, parts, name) and NOT_KEPT)
            if why:
                skipped.append((os.path.normpath(os.path.join(label, rel, name)), why))
                continue
            target = os.path.join(dest, rel, name)
            os.makedirs(os.path.dirname(target), exist_ok=True)
            with open(path, "rb") as f:
                data = scrub(f.read(), label == "swarm" and rel == "." and name == AGENTS_TSV)
            with open(target, "wb") as f:
                f.write(data)
            st = os.stat(path)
            os.chmod(target, st.st_mode & 0o777)
            # Its own times, which readers compare (epic_report_stale: a conductor report against the epic's
            # last merge); RESTORE.md's cp -Rp keeps them.
            os.utime(target, ns=(st.st_atime_ns, st.st_mtime_ns))
    return logs


def own_panes(swarm, known):
    """The pane ids this project's pane records in <swarm>/state name, opening only files readable()
    allows (own_panes in bin/lib/agents.sh reads every regular file there)."""
    panes, state = set(), os.path.join(swarm, STATE_DIR)
    if os.path.islink(state) or not os.path.isdir(state):   # a symlink could name another project's
        return panes
    for name in os.listdir(state):
        path = os.path.join(state, name)
        if readable(path, name, known):
            continue
        with open(path, encoding="utf-8", errors="replace") as f:
            panes.update(m.group(1) for m in map(PANE_RECORD.match, f) if m)
    return panes


def pr_lines():
    raw = os.environ.get("HANDOVER_PRS", "")
    if not raw:
        return ["not read: " + os.environ.get("HANDOVER_PRS_ERR", "no reason given")]
    try:
        prs = json.loads(raw)
    except ValueError:
        return ["not read: gh pr list gave no JSON"]
    out = []
    for p in prs:
        kind = "draft" if p.get("isDraft") else "open"
        out.append("#%s %s (%s, %s) %s" % (p.get("number"), p.get("title"), p.get("headRefName"), kind, p.get("url")))
    return out or ["none open"]


def agent_lines(own):
    raw = os.environ.get("HANDOVER_AGENTS", "")
    if not raw:
        return ["not read: " + os.environ.get("HANDOVER_AGENTS_ERR", "no reason given")]
    try:
        agents = json.loads(raw)["result"]["agents"]
    except (ValueError, KeyError, TypeError):
        return ["not read: herdr agent list gave no agent list"]
    # Its name and pane only: an agent's state comes from its session (tests/agent_state_test.sh), and
    # on another machine it is gone anyway.
    out = ["%s, pane %s" % (a.get("name"), a.get("pane_id")) for a in agents if str(a.get("pane_id")) in own]
    return out or ["none running in this project's panes"]


def write_snapshot(out, checkout, commit, branch, when, own):
    with open(os.path.join(out, "snapshot.md"), "w") as f:
        f.write("# Snapshot\n\nTaken %s from %s, at commit %s on %s.\n" % (when, checkout, commit, branch))
        f.write("\n## Open PRs\n\n" + "".join("- %s\n" % l for l in pr_lines()))
        f.write("\n## Agents\n\n" + "".join("- %s\n" % l for l in agent_lines(own)))


def write_restore(out, commit, branch, when, memory, logs, skipped, board_repo):
    here = '"${HANDOVER_DIR:?set HANDOVER_DIR to this folder}"'
    at = "check out %s at commit %s (the board patch is against that commit)" % (branch, commit)
    lines = [
        "# Restoring this handover", "",
        "Written by swarm.sh handover at %s. It holds what another machine needs that git does not carry." % when,
        "Keep it private: never commit it or push it anywhere%s." % (", as memory/ holds the lead's own notes" if memory else ""),
        "", "## Restore", "",
        ("Clone the project. Its board is in a repo of its own (%s): clone that too and %s." % (board_repo, at)) if board_repo
        else ("Clone the project and %s." % at),
        "Set HANDOVER_DIR to this folder's path on the new machine, then run each block from the project clone's root.", "",
    ]
    if board_repo:
        lines += ["The project's board_dir in .claude/swarm/config names %s on the old machine. If the board's clone"
                  % os.environ.get("HANDOVER_BOARD", "the board's folder"),
                  "sits anywhere else, set board_dir to the same folder in it, or swarm.sh reads no board.", ""]
    lines += [
        "The project's .swarm/, which git ignores:", "", "```sh",
        "mkdir -p .swarm", "cp -Rp %s/swarm/. .swarm/" % here, "```", "",
    ]
    if os.path.getsize(os.path.join(out, "board.patch")):
        where = "the board repo's clone's root, not the project's" if board_repo else "the clone's root"
        lines += ["The main checkout's uncommitted board edits, run from %s:" % where, "", "```sh",
                  "git apply --binary %s/board.patch" % here, "```", ""]
    else:
        lines += ["The main checkout had no uncommitted board edits, so board.patch is empty.", ""]
    if memory:
        lines += ["The lead's memory folder, into the one Claude Code reads for this clone:", "", "```sh",
                  'dest="${CLAUDE_PROJECTS_DIR:-${CLAUDE_CONFIG_DIR:-$HOME/.claude}/projects}/$(pwd -P | sed \'s/[^A-Za-z0-9]/-/g\')/memory"',
                  'mkdir -p "$dest"', 'cp -Rp %s/memory/. "$dest/"' % here, "```", ""]
    lines += ["snapshot.md lists the PRs that were open and the agents that ran. The PRs are on GitHub",
              "already; the agents do not move, so start each one's work again on this machine.", "",
              "## Skipped", ""]
    lines.append("- %d session log%s: no *.jsonl or *.jsonl.gz file, and nothing under a sessions folder. "
                 "agents.tsv's session column, and every UUID in the files copied, is -." % (logs, "" if logs == 1 else "s"))
    lines += ["- %s: %s" % s for s in skipped]
    with open(os.path.join(out, "RESTORE.md"), "w") as f:
        f.write("\n".join(lines) + "\n")


def main():
    out, swarm, memory, checkout, commit, branch, project = sys.argv[1:8]
    when = clock.utc_now().strftime("%Y-%m-%d %H:%M UTC")
    skipped, logs, own = [], 0, set()
    if os.path.isdir(swarm):
        board = os.environ.get("HANDOVER_BOARD", checkout)
        known = known_slugs(swarm, board, checkout)
        logs = copy_tree(swarm, os.path.join(out, "swarm"), "swarm", skipped, (KEEP, folder_slugs(known, board, checkout)),
                         machine=True, known=known)
        own = own_panes(swarm, known)
    else:
        os.makedirs(os.path.join(out, "swarm"))   # a project with no .swarm/ yet: RESTORE.md's copy still runs
    if memory:
        copy_tree(memory, os.path.join(out, "memory"), "memory", skipped, (KEEP_MEMORY, frozenset()))
    write_snapshot(out, checkout, commit, branch, when, own)
    write_restore(out, commit, branch, when, memory, logs, skipped, checkout if checkout != project else "")
    print("handover: wrote %s (swarm/, board.patch, snapshot.md, RESTORE.md%s); %d session logs left out, %d paths skipped"
          % (out, ", memory/" if memory else "", logs, len(skipped)))


if __name__ == "__main__":
    main()
