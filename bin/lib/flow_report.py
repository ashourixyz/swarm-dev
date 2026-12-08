# flow's sections: every flow_<name>.py beside this file and every Go section, in name order (or only the
# names given after the context), each under a `## <name>` line and after a blank line. A Go section is
# one with a marker, an empty file bin/sections/flow/<name>; a name that is both a .py file and a marker
# fails the run before any section runs. A .py section is a script run with
# the context as its globals: since and until (0000-00-00 and 9999-12-30 when not given), epic ("" when
# not given), the log paths agents, events and findings, features (docs/features.tsv), roles (the
# builder roles), projects (Claude's projects dir), archive (close's session copies), lead (the
# calling pane's session, or "") and own (the lead's own Claude Code directory); rows, outcomes' rows
# as dicts by column name, unfiltered; deps, each windowed slug's depends_on; stories, each windowed
# slug's (estimate_lines, touches), as its story says them ("" when it does not). A Go section runs as
# `$SWARM_SECTION_BIN _section flow <name> <the context arguments>` with this run's environment, which
# holds SWARM_ROWS, SWARM_DEPS and SWARM_STORIES (internal/sections/flow.go reads them as this file
# does). SWARM_SECTION_BIN is bin/lib/reports.sh's section_bin: the binary, or ! and why there is none,
# which each Go section then prints as its error. A section that needs gh
# calls it itself: a Go section through its Input's code host. So a new section is a new file, and this
# one never changes. A section that raises prints `error: <name>: <message>` under its heading, the
# others still run, and flow exits 1; so does one that calls sys.exit with a failing code (sys.exit() or
# sys.exit(0) only ends that section), printing `error: <name>: exit <code>`. A Go section that fails
# through its Input's Fail prints `error: <name>: <message>` itself and exits EXIT_REPORTED, and flow
# exits 1 with no line of its own; one that exits any other non-zero code prints `error: <name>: exit
# <code>`.
import glob, os, runpy, subprocess, sys, traceback
KEYS = "since until epic agents events findings features roles projects archive lead own".split()
ctx = dict(zip(KEYS, sys.argv[1:len(KEYS) + 1]))
table = [l.split("\t") for l in os.environ.get("SWARM_ROWS", "").splitlines()]
ctx["rows"] = [dict(zip(table[0], f)) for f in table[1:] if len(f) == len(table[0])] if table else []
ctx["deps"] = {s: d.split() for s, _, d in (l.partition("\t") for l in os.environ.get("SWARM_DEPS", "").splitlines())}
ctx["stories"] = {f[0]: (f[1], f[2]) for f in (l.split("\t") for l in os.environ.get("SWARM_STORIES", "").splitlines()) if len(f) == 3}
here = os.path.dirname(os.path.abspath(__file__))
pys = {os.path.basename(p)[len("flow_"):-len(".py")] for p in glob.glob(os.path.join(glob.escape(here), "flow_*.py"))}
markers = os.path.join(os.path.dirname(here), "sections", "flow")
gos = {os.path.basename(p) for p in glob.glob(os.path.join(glob.escape(markers), "*"))}
both = sorted(pys & gos)
if both:
    sys.exit(f"flow: {', '.join(both)}: both bin/lib/flow_<name>.py and a Go section's marker bin/sections/flow/<name>; a section is one or the other")
names = sys.argv[len(KEYS) + 1:] or sorted(pys | gos)
section_bin = os.environ.get("SWARM_SECTION_BIN", "")
# EXIT_REPORTED is internal/sections' ExitReported: the code of a Go section that printed its own error
# line through Input.Fail. The run fails, and flow prints no line for it.
EXIT_REPORTED = 100


def run_go(name):
    """Run Go section <name> through the binary; return its error line, "" when it printed its own
    (EXIT_REPORTED), or None when it passed."""
    if not section_bin:
        return "SWARM_SECTION_BIN names no swarm binary to run it"
    if section_bin.startswith("!"):
        return section_bin[1:]
    rc = subprocess.run([section_bin, "_section", "flow", name, *sys.argv[1:len(KEYS) + 1]], stdin=subprocess.DEVNULL).returncode
    if rc == EXIT_REPORTED:
        return ""
    return f"exit {rc}" if rc else None


failed = False
for i, name in enumerate(n for n in names if n != "report"):
    print(("\n" if i else "") + f"## {name}", flush=True)
    if name in gos:
        try:
            why = run_go(name)
        except OSError as e:
            why = str(e)
        if why is not None:
            if why:
                print(f"error: {name}: {why}")
            failed = True
        sys.stdout.flush()
        continue
    try:
        runpy.run_path(os.path.join(here, f"flow_{name}.py"), init_globals=dict(ctx), run_name="__main__")
    except SystemExit as e:
        if e.code not in (None, 0):
            print(f"error: {name}: exit {e.code}")
            failed = True
    except Exception as e:
        print(f"error: {name}: {e}")
        traceback.print_exc()
        failed = True
    sys.stdout.flush()
sys.exit(1 if failed else 0)
