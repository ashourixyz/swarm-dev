#!/usr/bin/env python3
"""diff_allow.py — tests/diff_run.sh's allow lists: parse the entry files under scripts/allow/, apply
their hunks to the old tree's streams and compare the result with the new tree's.

  python3 tests/diff_allow.py check <allow-dir> [--stage N] [--only <slug>]
  python3 tests/diff_allow.py compare <allow-dir> <work> [--stage N] [--only <slug>] [--draft]
          [--red <fixture>]... -- <fixture>...
  python3 tests/diff_allow.py compare <allow-dir> <work> --stage N --tree-a <dir> [--draft]
          [--red <fixture>]... -- <fixture>...
  python3 tests/diff_allow.py compare <allow-dir> <work> --stage N [--tree-a <dir>] --moved [--draft]
          [--red <fixture>]... -- <fixture>...
  python3 tests/diff_allow.py compare <allow-dir> <work> --base [--story <slug>]... [--draft]
          [--red <fixture>]... -- <fixture>...

check parses the entries a run would read (with neither option, every entry on disk) and checks the
directory's layout: README.md and stage-<n>/ directories only, each holding <slug>.md files only.
compare reads <work>/<fixture>.a/out/ and <work>/<fixture>.b/out/, diff_run.sh's streams for each
fixture that ran, applies the entries' hunks to a's, and prints DIFF <fixture> <stream> and a diff
for each stream that still differs (with --draft, the hunks that would cover it), ALLOW-FAIL for a
hunk that does not apply, and same <fixture> for a fixture that is not red (--red names those diff_run
already found red). The files stream is split: files is its list of written and deleted paths, and
file:<path> the content of one written file. scripts/allow/README.md gives the entry format.
--base applies the entries of the --story slugs alone, from every stage, and a slug with no entry is
no error: a story that changes no output has none.
--tree-a, with --stage, names the old tree's checkout: an entry whose path under the allow dir's
checkout (scripts/allow/stage-<n>/<slug>.md) is a file in that tree too, or whose PR that tree's git
history has a commit for (a subject ending (#<pr>)), is a change the old tree already has, so it is
skipped, neither applied nor counted, and the summary's skipped (in tree a):
line names it. check parses every entry with it, so a malformed
one is an error whichever applies. An out/ directory compare cannot find is an error, never an empty
run. A background step's calls, which diff_run.sh leaves in step.<k> with the step's label on line
<k> of steps, are the stream calls:<label>, as diff_run.sh names it. A hunk that starts ^ and only adds
lines may name a step neither tree has: unless a later entry empties that step again, and none fills it
after, the hunk is refused as one naming no stream of the run.

--moved, with --stage alone (--base, --only and no --stage refuse it), passes a step's read calls that
moved onto the foreground. Once a fixture's hunks have all applied, each step a has and b lacks by
label (one with a " #<n>" label too) is tried on its own, in label order. It passes when every call
in it is a read on the list below, and its calls are one unbroken run, in order, on b's calls:fg.
Then b's calls:fg, with each passed run taken out, must equal a's calls:fg, or none passes; none
passes either when the search for where the runs go tries FIT_STATES places with no answer. Each pass
prints moved: <fixture> calls:[<argv>] <first call> -> calls:fg (<n> calls) in the summary, and
--draft prints no hunk for it. A step b still has under its label, a split or reordered run, a call
off the list, an extra or a dropped call stays red, and each step not passed prints a not moved:
line saying why. A call moved from a's foreground into a step on b stays red too: it would lose its
order against the foreground. stdout, stderr, exit and files compare as before.
The run records no time for a step's call, so where a's step ran among a's foreground calls is not
known. So a moved run also passes only when every call before it on b's calls:fg is on the read list:
a call off the list may write, and a read moved behind one (a merge, then its CI read) stays red,
with a line naming it. A call on a step that stays is in no order against the foreground in either
tree, so it bounds no move.
The read list, by a call's first words: gh pr list, gh pr view, gh pr checks, gh repo view; herdr
agent list, agent read, pane list, pane process-info, workspace list and tab list; and gh api with no
-f, -F, --field, --raw-field or --input and no -X or --method but GET. A short gh api flag counts
only alone (-H, -i, -p, -q or -t, or -X GET): a cluster such as -iXPOST or -fk=v counts as a write.
A call line that does not split as printf %q wrote it is off the list.

Exit 0 when nothing differs and every hunk on a fixture that ran applied, 1 when something differs or
a hunk did not apply, 2 on a malformed entry, a bad layout or a bad argument.
"""
import argparse
import collections
import difflib
import os
import re
import shlex
import subprocess
import sys

ORDER = ("stdout", "stderr", "exit", "files")
STREAM_RE = re.compile(rb"^(stdout|stderr|exit|files|file:\S.*|calls:[a-z0-9_-]+)$")
# A background step's stream, calls:[<argv>] <first call>, and the file diff_run.sh leaves its calls in.
STEP_STREAM_RE = re.compile(rb"^calls:\[.*\] \S.*$")
STEP_FILE_RE = re.compile(r"^step\.[1-9][0-9]*$")
FIXTURE_RE = re.compile(rb"^[A-Za-z0-9_]+$")
SLUG_RE = re.compile(r"^[a-z0-9][a-z0-9-]*$")
STAGE_RE = re.compile(r"^stage-([1-9][0-9]*)$")
PR_RE = re.compile(r"^[1-9][0-9]*$")
KINDS = ("fix", "stage")
KEYS = ("story", "pr", "kind")
# The keys an entry must give: pr: is optional, since a PR's branch story/<slug> already names its story.
NEEDED = ("story", "kind")
NO_NL = b"\\ No newline at end of file"
FILE_HDR = re.compile(rb"^==> (.*) \((\d+) bytes\) <==\n$")
LINK_HDR = re.compile(rb"^==> (.*) -> (.*) <==\n$")
FG = "calls:fg"
STEP_PREFIX = "calls:["
NO_STREAM = "the run has no such stream"
# --moved's read list, by a call's first words; a gh api call is a read only as api_read says.
READS = (("gh", "pr", "list"), ("gh", "pr", "view"), ("gh", "pr", "checks"), ("gh", "repo", "view"),
         ("herdr", "agent", "list"), ("herdr", "agent", "read"), ("herdr", "pane", "list"),
         ("herdr", "pane", "process-info"), ("herdr", "workspace", "list"), ("herdr", "tab", "list"))
# gh api's short flags that send nothing, each a read only as a word of its own.
API_SHORT = ("-H", "-i", "-p", "-q", "-t")
API_SENDS = ("--field", "--raw-field", "--input")
API_METHOD = ("-X", "--method")
# How many places fits may try for the passed runs before it gives up, and then no move passes: many
# steps of one call each could otherwise make it try every subset of them.
FIT_STATES = 20000


class Bad(Exception):
    """A malformed entry, a bad layout or a bad argument: exit 2."""


class Hunk:
    def __init__(self, fixture, stream, where):
        self.fixture, self.stream, self.where = fixture, stream, where
        self.old, self.new, self.at_start = [], [], False


class Entry:
    def __init__(self, path, stage, meta, hunks):
        self.path, self.stage, self.hunks = path, stage, hunks
        self.slug, self.kind = meta["story"], meta["kind"]
        self.pr = int(meta["pr"]) if "pr" in meta else None
        self.applied = self.skipped = self.failed = 0

    def pr_label(self):
        """The entry's PR as a line shows it: #<n>, or the branch's PR when the entry gives no pr:."""
        return f"#{self.pr}" if self.pr is not None else f"the PR of story/{self.slug}"


def own_git(path):
    """git -C <path>'s argv when path is the top of its own git checkout, else None."""
    repo = os.path.realpath(path)
    git = ["git", "-C", repo]
    try:
        top = subprocess.run(git + ["rev-parse", "--show-toplevel"], capture_output=True, check=True).stdout
    except (OSError, subprocess.CalledProcessError):
        return None
    return git if os.path.realpath(top.decode().strip()) == repo else None


def in_tree(tree_a, entry):
    """True when tree_a holds entry's file at the path it has in the allow dir's checkout, or, as a git
    checkout, has a commit whose subject ends (#<pr>): the entry's PR merged, its file added later."""
    if os.path.isfile(os.path.join(tree_a, os.path.relpath(entry.path, REL_ROOT[0]))):
        return True
    git = own_git(tree_a) if entry.pr is not None else None
    if git is None:
        return False
    try:
        out = subprocess.run(git + ["log", "-E", "--format=%s", rf"--grep=\(#{entry.pr}\)$"],
                             capture_output=True, check=True).stdout
    except (OSError, subprocess.CalledProcessError):
        return False
    # --grep matches any line of a message, so a body line naming the PR is dropped here.
    return any(s.endswith(b"(#%d)" % entry.pr) for s in out.splitlines())


def split(data):
    """data's lines, each with its newline; a last line with none keeps none."""
    parts = data.split(b"\n")
    lines = [p + b"\n" for p in parts[:-1]]
    if parts[-1]:
        lines.append(parts[-1])
    return lines


def parse_front(path, lines):
    """The front matter's story, kind and optional pr, and the index of the line after its closing ---."""
    if not lines or lines[0] != b"---":
        raise Bad(f"{path}:1: an entry starts with a --- line, then story:, kind: and an optional pr:")
    meta, i = {}, 1
    while i < len(lines) and lines[i] != b"---":
        m = re.match(rb"^([a-z]+): *(.*?) *$", lines[i])
        key = m.group(1).decode() if m else ""
        if key not in KEYS:
            raise Bad(f"{path}:{i + 1}: a front matter line is story:, pr: or kind:, not {lines[i]!r}")
        if key in meta:
            raise Bad(f"{path}:{i + 1}: {key}: is given twice")
        meta[key] = m.group(2).decode("utf-8", "replace")
        i += 1
    if i >= len(lines):
        raise Bad(f"{path}: the front matter has no closing --- line")
    for key in NEEDED:
        if key not in meta:
            raise Bad(f"{path}: the front matter has no {key}:")
    slug = os.path.basename(path)[:-len(".md")]
    if meta["story"] != slug:
        raise Bad(f"{path}: story: {meta['story']} is not the file's name, {slug}")
    if "pr" in meta and not PR_RE.match(meta["pr"]):
        raise Bad(f"{path}: pr: {meta['pr']} is not a PR number")
    if meta["kind"] not in KINDS:
        raise Bad(f"{path}: kind: {meta['kind']} is neither fix (a fix: true story) nor stage (a change the stage makes on purpose)")
    return meta, i + 1


def parse_heading(path, n, line):
    """The fixture and stream a ## line names."""
    words = line[3:].strip().split(b" ", 1)
    if not words[0] or not FIXTURE_RE.match(words[0]):
        raise Bad(f"{path}:{n}: a ## heading is ## <fixture> <stream>, not {line!r}")
    if len(words) < 2 or not words[1].strip():
        raise Bad(f"{path}:{n}: ## {words[0].decode()} names a whole fixture: name a stream and its lines")
    stream = words[1].strip()
    if STEP_STREAM_RE.match(stream):
        return words[0].decode(), stream.decode("utf-8", "surrogateescape")
    if not STREAM_RE.match(stream):
        raise Bad(f"{path}:{n}: {stream!r} is no stream: stdout, stderr, exit, files, file:<path> or calls:<step>")
    return words[0].decode(), stream.decode("utf-8", "surrogateescape")


def parse_fence(path, lines, i, hunk):
    """Fill hunk from the fence that opens at lines[i]; the index past its closing ```."""
    n0, i, prev, change = i + 1, i + 1, None, False
    body = []
    while i < len(lines) and lines[i] != b"```":
        body.append((i + 1, lines[i]))
        i += 1
    if i >= len(lines):
        raise Bad(f"{path}:{n0}: the fence opened here never closes")
    if not body:
        raise Bad(f"{path}:{n0}: the hunk for {hunk.fixture} {hunk.stream} has no lines")
    for n, line in body:
        if line == b"^":
            if prev is not None or hunk.at_start:
                raise Bad(f"{path}:{n}: ^ (the stream's start) comes first in a hunk, once")
            hunk.at_start = True
            continue
        if line == NO_NL:
            if prev is None or not prev[0][-1].endswith(b"\n"):
                raise Bad(f"{path}:{n}: '\\ No newline at end of file' follows a line, once")
            for lst in prev:
                lst[-1] = lst[-1][:-1]
            continue
        tag, text = (line[:1], line[1:]) if line else (b" ", b"")
        sides = {b" ": (hunk.old, hunk.new), b"-": (hunk.old,), b"+": (hunk.new,)}.get(tag, ())
        if any(lst and not lst[-1].endswith(b"\n") for lst in sides):
            raise Bad(f"{path}:{n}: a line with no newline is the last of its side")
        if tag == b" ":
            hunk.old.append(text + b"\n")
            hunk.new.append(text + b"\n")
            prev = (hunk.old, hunk.new)
        elif tag in (b"-", b"+"):
            lst = hunk.old if tag == b"-" else hunk.new
            lst.append(text + b"\n")
            prev, change = (lst,), True
        else:
            raise Bad(f"{path}:{n}: a hunk line starts with ' ', - or +, or is ^ or '\\ No newline at end of file', not {line!r}")
    if not change:
        raise Bad(f"{path}:{n0}: the hunk for {hunk.fixture} {hunk.stream} has no - or + line, so it changes nothing")
    if not hunk.old and not hunk.at_start:
        raise Bad(f"{path}:{n0}: an insertion names the line it follows (a ' ' line before its + lines), or ^ for the stream's start")
    return i + 1


def parse_entry(path, stage):
    with open(path, "rb") as f:
        lines = f.read().split(b"\n")
    if lines and lines[-1] == b"":
        lines.pop()
    meta, i = parse_front(path, lines)
    hunks, heading = [], None

    def close(heading):
        if heading and not heading[2]:
            raise Bad(f"{path}:{heading[0]}: ## {heading[1]} names a stream with no lines: give its exact lines in a ``` fence")

    while i < len(lines):
        line = lines[i]
        if line.startswith(b"```"):
            if heading is None:
                raise Bad(f"{path}:{i + 1}: a fence of lines comes under a ## <fixture> <stream> heading")
            if line not in (b"```", b"```diff"):
                raise Bad(f"{path}:{i + 1}: a hunk's fence opens with ``` or ```diff")
            fixture, stream = heading[3]
            hunk = Hunk(fixture, stream, i + 1)
            i = parse_fence(path, lines, i, hunk)
            hunks.append(hunk)
            heading[2] = True
            continue
        if line == b"##" or line.startswith(b"## "):
            close(heading)
            names = parse_heading(path, i + 1, line)
            heading = [i + 1, " ".join(names), False, names]
        i += 1
    close(heading)
    if not hunks:
        raise Bad(f"{path}: the entry has no hunks: name each difference by its fixture, stream and exact lines")
    return Entry(path, stage, meta, hunks)


def check_layout(allow_dir):
    """Every stage directory, by number, after checking that the layout holds nothing else."""
    if not os.path.isdir(allow_dir):
        return []
    stages = []
    for name in sorted(os.listdir(allow_dir)):
        p = os.path.join(allow_dir, name)
        m = STAGE_RE.match(name)
        if m and os.path.isdir(p):
            stages.append((int(m.group(1)), p))
        elif name != "README.md":
            raise Bad(f"{p}: {allow_dir} holds README.md and stage-<n>/ directories only")
    for _, d in stages:
        for name in sorted(os.listdir(d)):
            p = os.path.join(d, name)
            if not (name.endswith(".md") and SLUG_RE.match(name[:-3]) and os.path.isfile(p)):
                raise Bad(f"{p}: a stage directory holds <slug>.md entry files only")
    return sorted(stages)


def merge_order(allow_dir):
    """{entry path: n}, n the index of the commit on HEAD's first-parent history that added it, oldest
    first; {} when allow_dir's repo is no git checkout of its own. On main that is the order the PRs
    merged; an entry one commit brought with others (a merge of main into a branch) ties with them."""
    repo = os.path.realpath(os.path.dirname(os.path.dirname(allow_dir)))
    git = own_git(repo)
    if git is None:
        return {}
    try:
        out = subprocess.run(git + ["log", "-m", "--first-parent", "--reverse", "--diff-filter=A", "--name-only",
                                    "--format=%x01", "HEAD", "--", "scripts/allow/"], capture_output=True, check=True).stdout
    except (OSError, subprocess.CalledProcessError):
        return {}
    order, n = {}, 0
    for line in out.decode("utf-8", "surrogateescape").split("\n"):
        if line == "\x01":
            n += 1
        elif line:
            order[os.path.join(repo, line)] = n
    return order


def load(allow_dir, stage, only):
    """The entries of stage-1 through stage-<stage> (every stage when stage is None), in the order
    their PRs merged (merge_order), then by stage and PR number: one no commit added yet comes after
    those, and with no git every entry goes by stage and PR number. An entry with no pr: comes after
    those of its stage that give one, by its story's name. With only, that slug's entry alone."""
    entries, slugs, prs = [], {}, {}
    for n, d in check_layout(allow_dir):
        if stage is not None and n > stage:
            continue
        for name in sorted(os.listdir(d)):
            e = parse_entry(os.path.join(d, name), n)
            for seen, key in ((slugs, e.slug), (prs, e.pr)):
                if key is None:
                    continue
                if key in seen:
                    raise Bad(f"{e.path}: {key} is also {seen[key]}'s; one story has one entry, from one PR")
                seen[key] = e.path
            entries.append(e)
    order = merge_order(allow_dir)
    pos = {e.path: order.get(os.path.realpath(e.path)) for e in entries}
    entries.sort(key=lambda e: (pos[e.path] is None, pos[e.path] or 0, e.stage, e.pr is None, e.pr or 0, e.slug))
    if only is not None:
        entries = [e for e in entries if e.slug == only]
        if not entries:
            raise Bad(f"--only {only}: no {only}.md in {allow_dir}/stage-*/" + ("" if stage is None else f" up to stage-{stage}"))
    return entries


def base_line(allow_dir, stories, entries):
    """--base's first line: which stories' entries apply, so an empty list reads as what it means."""
    if not stories:
        return f"allow: --base names no story, so no entry in {rel(allow_dir)} applies and every difference is red"
    have = {e.slug for e in entries}
    parts = [s + ("" if s in have else " (no entry)") for s in stories]
    return f"allow: --base applies the entries of {', '.join(parts)} alone; every other entry is left to --stage"


def parse_files(data):
    """diff_run.sh's files stream as its list of paths and a {path: [(kind, payload)]} of records,
    kind file (payload its content) or link (payload its target)."""
    pos, inv, records = 0, [], {}
    while pos < len(data) and not data.startswith(b"==> ", pos):
        end = data.find(b"\n", pos)
        end = len(data) if end < 0 else end + 1
        inv.append(data[pos:end])
        pos = end
    while pos < len(data):
        end = data.find(b"\n", pos) + 1
        header = data[pos:end] if end else data[pos:]
        m = FILE_HDR.match(header)
        if m:
            n = int(m.group(2))
            if data[end + n:end + n + 1] != b"\n":
                raise Bad(f"the files stream's record for {m.group(1)!r} does not end where its header says")
            records.setdefault(m.group(1), []).append((b"file", data[end:end + n]))
            pos = end + n + 1
            continue
        m = LINK_HDR.match(header)
        if not m:
            raise Bad(f"the files stream has a line that is no record header: {header!r}")
        records.setdefault(m.group(1), []).append((b"link", m.group(2)))
        pos = end
    return inv, records


def read_side(out):
    """The plain streams ({name: lines}), the files list and records of one side's out/ directory."""
    plain, inv, records = {}, [], {}
    # A background step's file, step.<k>, is the stream calls:<label>, its label line <k> of steps.
    steps, labels = {}, []
    # diff_run.sh makes out/ before it runs a fixture, so a missing one is a path wrong here or there:
    # read as an empty run, two of them would compare the same.
    if not os.path.isdir(out):
        raise Bad(f"{out}: no such directory, so the run's streams cannot be read")
    for name in sorted(os.listdir(out)) if os.path.isdir(out) else []:
        with open(os.path.join(out, name), "rb") as f:
            data = f.read()
        if name == "files":
            inv, records = parse_files(data)
        elif name == "steps":
            labels = [line.rstrip(b"\n").decode("utf-8", "surrogateescape") for line in split(data)]
        elif STEP_FILE_RE.match(name):
            steps[int(name[len("step."):])] = split(data)
        else:
            plain[name] = split(data)
    # One file per label, and no two labels alike: a step no label names would be compared with nothing.
    if sorted(steps) != list(range(1, len(labels) + 1)) or len(set(labels)) != len(labels):
        raise Bad(f"{out}: its step.<k> files are not, one for one, the labels its steps file lists")
    for k, lines in steps.items():
        plain["calls:" + labels[k - 1]] = lines
    return plain, inv, records


def apply(lines, hunk):
    """lines with hunk applied, or None and why it does not apply."""
    k = len(hunk.old)
    if hunk.at_start:
        spots = [0] if lines[:k] == hunk.old else []
    else:
        spots = [i for i in range(len(lines) - k + 1) if lines[i:i + k] == hunk.old]
    if len(spots) == 1:
        return lines[:spots[0]] + hunk.new + lines[spots[0] + k:], None
    if not spots:
        return None, "its - and ' ' lines are not in the stream as the entries before it leave it; --draft prints the difference"
    return None, f"its - and ' ' lines are in the stream {len(spots)} times; add a ' ' line before them, or ^"


def written_paths(inv):
    return {line[len(b"written "):].rstrip(b"\n") for line in inv if line.startswith(b"written ")}


class Side:
    """One fixture's a side, as the entries change it. The files list decides which paths are
    written, as each hunk applies: a path a files hunk adds is an empty file, one it removes goes with
    its content, and a file:<path> hunk changes the content of a path the list writes then."""

    def __init__(self, out):
        self.plain, inv, self.records = read_side(out)
        self.plain["files"] = inv

    def apply(self, hunk, b_streams):
        s = hunk.stream
        if s.startswith("file:"):
            path = s[len("file:"):].encode("utf-8", "surrogateescape")
            recs = self.records.get(path, [])
            if not recs:
                return "the files list does not write it here; its files hunk goes before it"
            if len(recs) > 1:
                return f"{len(recs)} files a mask made alike have this name, so no hunk can name one"
            if recs[0][0] == b"link":
                return "it is a symbolic link, which no hunk can change"
            got, why = apply(split(recs[0][1]), hunk)
            if got is not None:
                self.records[path] = [(b"file", b"".join(got))]
            return why
        # A ^ hunk with only + lines may make a step that neither tree has: an entry moved a call into it
        # and a later one moves the call on. compare_fixture refuses a step no later entry leaves empty.
        makes_step = s.startswith(STEP_PREFIX) and hunk.at_start and not hunk.old
        if s not in self.plain and s not in b_streams and not makes_step:
            return NO_STREAM
        got, why = apply(self.plain.get(s, []), hunk)
        if got is not None:
            self.plain[s] = got
            if s == "files":
                written = written_paths(got)
                self.records = {p: r for p, r in self.records.items() if p in written}
                for p in written - set(self.records):
                    self.records[p] = [(b"file", b"")]
        return why


def emit(line=b""):
    sys.stdout.buffer.write(line + b"\n")


def show(lines):
    """lines as a diff or a hunk prints them: a line with no newline gets the marker after it."""
    for line in lines:
        if line.endswith(b"\n"):
            emit(line[:-1])
        else:
            emit(line)
            emit(NO_NL)


def unified(fx, stream, a, b):
    name = f"{fx}/{stream}".encode("utf-8", "surrogateescape")
    out = difflib.diff_bytes(difflib.unified_diff, a, b, b"a/" + name, b"b/" + name, lineterm=b"")
    for line in out:
        if line.startswith((b"---", b"+++", b"@@")):
            emit(line)
        else:
            show([line])


def draft(fx, stream, a, b):
    """Print the hunks that turn a into b, each applying, in order, to what the ones before it left:
    a block of - and ' ' lines found once in the text, widened by ' ' lines before it, or ^."""
    emit(b"## " + f"{fx} {stream}".encode("utf-8", "surrogateescape"))
    cur, off = list(a), 0
    for tag, i1, i2, j1, j2 in difflib.SequenceMatcher(None, a, b, autojunk=False).get_opcodes():
        if tag == "equal":
            continue
        p = i1 + off
        removed, added = cur[p:p + i2 - i1], b[j1:j2]
        ctx = 0 if removed else 1
        while ctx <= p:
            block = cur[p - ctx:p + len(removed)]
            if sum(1 for i in range(len(cur) - len(block) + 1) if cur[i:i + len(block)] == block) == 1:
                break
            ctx += 1
        at_start, ctx = (True, p) if ctx > p else (False, ctx)
        emit()
        emit(b"```diff")
        if at_start:
            emit(b"^")
        show([b" " + x for x in cur[p - ctx:p]] + [b"-" + x for x in removed] + [b"+" + x for x in added])
        emit(b"```")
        cur[p:p + len(removed)] = added
        off += len(added) - len(removed)
    emit()


def report(fx, stream, a, b, as_draft, note=None):
    emit(b"DIFF " + f"{fx} {stream}".encode("utf-8", "surrogateescape"))
    if note:
        emit(b"  " + note)
    elif a is None or b is None:
        emit(b"  a symbolic link, or files a mask made alike, on one side: no hunk can name it")
    elif as_draft:
        draft(fx, stream, a, b)
    else:
        unified(fx, stream, a, b)


def record_lines(recs):
    """A path's records as lines to diff, or None when no hunk could name them."""
    if len(recs) == 1 and recs[0][0] == b"file":
        return split(recs[0][1])
    return None


def api_read(args):
    """True when gh api's arguments, past gh api, send no field and no input and name no method but
    GET. A short flag other than those in API_SHORT, or joined to more letters, counts as a write."""
    i = 0
    while i < len(args):
        a = args[i]
        if a in API_METHOD:
            if args[i + 1:i + 2] != ["GET"]:
                return False
            i += 2
            continue
        if a.startswith("--"):
            name = a.split("=", 1)[0]
            if name in API_SENDS or (name == "--method" and a != "--method=GET"):
                return False
        elif a.startswith("-") and a != "-" and a not in API_SHORT:
            return False
        i += 1
    return True


def is_read(line):
    """True when a calls stream's line is a call on --moved's read list; one that does not split is not."""
    text = line.rstrip(b"\n").decode("utf-8", "surrogateescape")
    # printf %q writes $'...' for an argument with a control character, which shlex reads as other words.
    if "$'" in text:
        return False
    try:
        argv = shlex.split(text)
    except ValueError:
        return False
    if tuple(argv[:3]) in READS:
        return True
    return argv[:2] == ["gh", "api"] and api_read(argv[2:])


def runs_at(block, calls, end):
    """Each index where block starts in calls as one unbroken run, in order, ending by calls[end]."""
    k = len(block)
    return [j for j in range(end - k + 1) if calls[j:j + k] == block]


def fits(a, b, blocks, end):
    """True when b is a with each of blocks put in whole, at a place in b before b[end], and none put
    inside another: so taking each block out of b, as one unbroken run, leaves a exactly. False when
    not, and None when the search tried FIT_STATES places first."""
    if collections.Counter(b) != collections.Counter(a) + collections.Counter(c for x in blocks for c in x):
        return False
    kinds = sorted({tuple(x) for x in blocks})
    want = tuple(sum(1 for x in blocks if tuple(x) == kind) for kind in kinds)
    todo, seen = [(0, want)], set()
    while todo:
        j, left = todo.pop()
        if (j, left) in seen:
            continue
        if len(seen) >= FIT_STATES:
            return None
        seen.add((j, left))
        # b[:j] is a[:i] with the blocks placed so far put in, so a's next call is a[i].
        i = j - sum((w - n) * len(kind) for kind, w, n in zip(kinds, want, left))
        if j == len(b):
            if i == len(a) and not any(left):
                return True
            continue
        if i < len(a) and a[i] == b[j]:
            todo.append((j + 1, left))
        for n, kind in enumerate(kinds):
            if left[n] and j < end and tuple(b[j:j + len(kind)]) == kind:
                todo.append((j + len(kind), left[:n] + (left[n] - 1,) + left[n + 1:]))
    return False


def not_moved(fx, stream, why):
    emit(f"not moved: {fx} {stream}: {why}".encode("utf-8", "surrogateescape"))


def call_text(line):
    return line.rstrip(b"\n").decode("utf-8", "surrogateescape")


def try_moves(fx, a_plain, b_plain):
    """--moved on one fixture: the streams of a's steps that moved onto b's calls:fg, each tried on its
    own in label order, after a not moved: line for each step a has and b lacks that did not. None
    moved when b's calls:fg with the passed runs taken out is not a's calls:fg."""
    a_fg, b_fg = a_plain.get(FG, []), b_plain.get(FG, [])
    # The run records no time for a step's call, so a moved run must come before every call on b's
    # calls:fg that may write: one off the read list.
    end = next((j for j, c in enumerate(b_fg) if not is_read(c)), len(b_fg))
    passed = []
    for s in sorted(x for x in a_plain if x.startswith(STEP_PREFIX) and x not in b_plain and a_plain[x]):
        calls = a_plain[s]
        off = next((c for c in calls if not is_read(c)), None)
        if off is not None:
            why = f"{call_text(off)} is not on the read list"
        elif not runs_at(calls, b_fg, len(b_fg)):
            why = f"its {len(calls)} calls are not one unbroken run, in order, on b's calls:fg"
        elif not runs_at(calls, b_fg, end):
            why = f"on b's calls:fg its run comes after {call_text(b_fg[end])}, which is not on the read list and may write"
        else:
            passed.append(s)
            continue
        not_moved(fx, s, why)
    fit = fits(a_fg, b_fg, [a_plain[s] for s in passed], end) if passed else True
    if not fit:
        why = ("b's calls:fg with the passed runs taken out is not a's calls:fg" if fit is False
               else f"no place for the passed runs on b's calls:fg was found in {FIT_STATES} tries")
        for s in passed:
            not_moved(fx, s, why)
        return []
    return passed


def compare_fixture(fx, work, entries, opts):
    """Apply every entry's hunks for fx to its a side, then report what differs from b; with
    opts.moved, once every hunk applied, a step's read calls that moved onto b's calls:fg do not
    differ (try_moves). opts.draft prints hunks in place of diffs. Whether something differs or a hunk
    did not apply, and the streams of the steps that moved."""
    a = Side(os.path.join(work, f"{fx}.a", "out"))
    b_plain, b_inv, b_recs = read_side(os.path.join(work, f"{fx}.b", "out"))
    b_plain["files"] = b_inv
    red, as_draft = False, opts.draft

    def refuse(e, h, why):
        nonlocal red
        e.failed += 1
        red = True
        emit(f"ALLOW-FAIL {fx} {h.stream}: {rel(e.path)}:{h.where} ({e.slug}) does not apply: {why}".encode("utf-8", "surrogateescape"))

    # The steps neither tree has that a hunk made, and the last entry to change each stream: such a step
    # must end empty, and by a later entry than the one that made it.
    made, last = {}, {}
    for e in entries:
        for h in e.hunks:
            if h.fixture != fx:
                continue
            new = h.stream.startswith(STEP_PREFIX) and h.stream not in a.plain and h.stream not in b_plain
            why = a.apply(h, b_plain)
            if why is not None:
                refuse(e, h, why)
                continue
            e.applied += 1
            last[h.stream] = e
            if new:
                made[h.stream] = (e, h)
    for s, (e, h) in made.items():
        if not a.plain[s] and last[s] is not e:
            continue
        e.applied -= 1
        del a.plain[s]
        refuse(e, h, NO_STREAM)
    # A hunk that did not apply leaves a's streams half changed, so no move is read from them.
    moved = try_moves(fx, a.plain, b_plain) if opts.moved and not red else []
    a_recs = a.records
    names = sorted(set(a.plain) | set(b_plain), key=lambda s: (s not in ORDER, ORDER.index(s) if s in ORDER else 0, s))
    for s in names:
        # try_moves passes a move only when b's calls:fg with its runs taken out is a's.
        if s in moved or (moved and s == FG):
            continue
        al, bl = a.plain.get(s, []), b_plain.get(s, [])
        if b"".join(al) != b"".join(bl):
            red = True
            report(fx, s, al, bl, as_draft)
        if s != "files":
            continue
        for p in sorted(set(a_recs) | set(b_recs)):
            ar, br = sorted(a_recs.get(p, [])), sorted(b_recs.get(p, []))
            if ar == br:
                continue
            red = True
            stream = "file:" + p.decode("utf-8", "surrogateescape")
            if not br:
                report(fx, stream, None, None, as_draft, b"b writes no such file: a files hunk that drops its written line drops its content too")
            elif not ar and record_lines(br) == []:
                report(fx, stream, None, None, as_draft, b"a writes no such file: a files hunk that adds its written line makes it, empty")
            else:
                report(fx, stream, record_lines(ar) if ar else [], record_lines(br), as_draft)
    return red, [(s, len(a.plain[s])) for s in moved]


REL_ROOT = [None]


def rel(path):
    return os.path.relpath(path, REL_ROOT[0]) if REL_ROOT[0] else path


def summary(entries, held, moves):
    """One line per entry that applied, then one per step --moved passed ((fixture, stream, calls)
    in moves), then, with --tree-a (held not None), the entries it skipped."""
    for e in entries:
        line = f"allow {e.slug} ({e.pr_label()}, {e.kind}, stage-{e.stage}): {e.applied} of {len(e.hunks)} hunks applied"
        if e.skipped:
            line += f", {e.skipped} skipped as their fixture did not run"
        if e.failed:
            line += f", {e.failed} did not apply"
        emit(line.encode())
    for fx, stream, n in moves:
        emit(f"moved: {fx} {stream} -> {FG} ({n} call{'' if n == 1 else 's'})".encode("utf-8", "surrogateescape"))
    if held is not None:
        names = " ".join(e.slug for e in held) if held else "none, as tree a holds no entry these stages have"
        emit(f"skipped (in tree a): {names}".encode())


def main(argv):
    # Python 3.9's argparse refuses a "--" after the optional work, so the fixtures are split off here.
    cut = argv.index("--") if "--" in argv else len(argv)
    argv, fixtures = argv[:cut], argv[cut + 1:]
    ap = argparse.ArgumentParser(prog="diff_allow.py")
    ap.add_argument("mode", choices=("check", "compare"))
    ap.add_argument("allow_dir")
    ap.add_argument("work", nargs="?")
    ap.add_argument("--stage", type=int)
    ap.add_argument("--only")
    ap.add_argument("--draft", action="store_true")
    ap.add_argument("--base", action="store_true")
    ap.add_argument("--story", action="append", default=[])
    ap.add_argument("--red", action="append", default=[])
    ap.add_argument("--tree-a")
    ap.add_argument("--moved", action="store_true")
    args = ap.parse_args(argv)
    allow_dir = os.path.abspath(args.allow_dir)
    REL_ROOT[0] = os.path.dirname(os.path.dirname(allow_dir))
    try:
        if args.stage is not None and args.stage < 1:
            raise Bad("--stage takes a stage number above 0")
        if args.moved and (args.stage is None or args.only is not None or args.base):
            raise Bad("--moved goes with --stage alone, never --base or --only: a moved call passes a stage run, not a PR's")
        if args.base and (args.stage is not None or args.only is not None):
            raise Bad("--base takes neither --stage nor --only: it applies the --story entries alone")
        if args.story and not args.base:
            raise Bad("--story goes with --base")
        if args.tree_a is not None and (args.stage is None or args.only is not None):
            raise Bad("--tree-a goes with --stage alone: it skips the entries the old tree already holds")
        if args.tree_a is not None and not os.path.isdir(args.tree_a):
            raise Bad(f"--tree-a {args.tree_a}: no such directory")
        for slug in args.story:
            if not SLUG_RE.match(slug):
                raise Bad(f"--story takes a story slug, not {slug!r}")
        stories = list(dict.fromkeys(args.story)) if args.base else None
        read = args.mode == "check" or args.stage is not None or args.only is not None
        entries = load(allow_dir, args.stage, args.only) if read else []
        if args.mode == "check":
            for e in entries:
                emit(f"parsed {rel(e.path)} ({e.slug}, {e.pr_label()}, {e.kind}): {len(e.hunks)} hunks".encode())
            if not entries:
                emit(f"no entry file in {rel(allow_dir)}/stage-*/".encode())
            return 0
        if args.base:
            # Every entry is parsed, so a malformed one is an error; the --story slugs' alone apply.
            entries = [e for e in load(allow_dir, None, None) if e.slug in stories]
            emit(base_line(allow_dir, stories, entries).encode())
        held = None
        if args.tree_a is not None:
            held = [e for e in entries if in_tree(args.tree_a, e)]
            entries = [e for e in entries if e not in held]
        # A step's read calls that --moved passes are no difference, so the line says so.
        red_all = "every difference is red" + (", but for a move --moved passes" if args.moved else "")
        if held and not entries:
            upto = "stage-1" if args.stage == 1 else f"stage-1 through stage-{args.stage}"
            emit(f"allow: tree a holds every entry in {rel(allow_dir)}, {upto}, so none applies and {red_all}".encode())
        elif read and not entries:
            upto = "every stage" if args.stage is None else ("stage-1" if args.stage == 1 else f"stage-1 through stage-{args.stage}")
            emit(f"allow: no entry file in {rel(allow_dir)}, {upto}, so {red_all}".encode())
        ran = set(fixtures)
        for e in entries:
            e.skipped = sum(1 for h in e.hunks if h.fixture not in ran)
        status, moves = 0, []
        for fx in fixtures:
            red, moved = compare_fixture(fx, args.work, entries, args)
            moves += [(fx, s, n) for s, n in moved]
            if red:
                status = 1
            elif fx not in args.red:
                emit(f"same {fx}".encode())
        summary(entries, held, moves)
        return status
    except Bad as e:
        print(f"diff_allow: {e}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
