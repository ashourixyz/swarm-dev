package guard

import (
	"strings"
	"unicode"
)

// maxShellDepth is how many substitutions may nest before Parse stops with ErrTooDeep. The Python's
// 1000 frames run out first at about 200 levels (a heredoc's $( ) in a heredoc, 5 frames a level) and
// at about 330 for a bare $( ), so the Go stops below both, well past any real call.
const maxShellDepth = 100

// shellQuiet holds the targets a redirect writes no file to (the Python's QUIET).
var shellQuiet = map[string]bool{"/dev/null": true, "/dev/stdout": true, "/dev/stderr": true}

// shellRedirects are the Python's REDIRECT alternatives, tried in its order.
var shellRedirects = []string{"<<<", "<<-", "<<", "&>>", "&>", ">>", ">|", ">&", ">", "<&", "<>", "<"}

// shellDecimals and shellDigits are Python's tables at Unicode 13.0.0, the python3 the corpus ran
// (testdata/shell.json records both): shellDecimals is str.isdecimal and re's \d (Nd), shellDigits
// the runes the rest of str.isdigit takes (Numeric_Type Digit: superscripts, circled digits). They
// are pinned, not unicode.IsDigit, whose newer tables take digits added since, such as Tangsa's
// (Unicode 14), which the Python reads as no digit: >& to one writes a file.
var shellDecimals = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x30, Hi: 0x39, Stride: 1}, {Lo: 0x660, Hi: 0x669, Stride: 1}, {Lo: 0x6f0, Hi: 0x6f9, Stride: 1},
		{Lo: 0x7c0, Hi: 0x7c9, Stride: 1}, {Lo: 0x966, Hi: 0x96f, Stride: 1}, {Lo: 0x9e6, Hi: 0x9ef, Stride: 1},
		{Lo: 0xa66, Hi: 0xa6f, Stride: 1}, {Lo: 0xae6, Hi: 0xaef, Stride: 1}, {Lo: 0xb66, Hi: 0xb6f, Stride: 1},
		{Lo: 0xbe6, Hi: 0xbef, Stride: 1}, {Lo: 0xc66, Hi: 0xc6f, Stride: 1}, {Lo: 0xce6, Hi: 0xcef, Stride: 1},
		{Lo: 0xd66, Hi: 0xd6f, Stride: 1}, {Lo: 0xde6, Hi: 0xdef, Stride: 1}, {Lo: 0xe50, Hi: 0xe59, Stride: 1},
		{Lo: 0xed0, Hi: 0xed9, Stride: 1}, {Lo: 0xf20, Hi: 0xf29, Stride: 1}, {Lo: 0x1040, Hi: 0x1049, Stride: 1},
		{Lo: 0x1090, Hi: 0x1099, Stride: 1}, {Lo: 0x17e0, Hi: 0x17e9, Stride: 1}, {Lo: 0x1810, Hi: 0x1819, Stride: 1},
		{Lo: 0x1946, Hi: 0x194f, Stride: 1}, {Lo: 0x19d0, Hi: 0x19d9, Stride: 1}, {Lo: 0x1a80, Hi: 0x1a89, Stride: 1},
		{Lo: 0x1a90, Hi: 0x1a99, Stride: 1}, {Lo: 0x1b50, Hi: 0x1b59, Stride: 1}, {Lo: 0x1bb0, Hi: 0x1bb9, Stride: 1},
		{Lo: 0x1c40, Hi: 0x1c49, Stride: 1}, {Lo: 0x1c50, Hi: 0x1c59, Stride: 1}, {Lo: 0xa620, Hi: 0xa629, Stride: 1},
		{Lo: 0xa8d0, Hi: 0xa8d9, Stride: 1}, {Lo: 0xa900, Hi: 0xa909, Stride: 1}, {Lo: 0xa9d0, Hi: 0xa9d9, Stride: 1},
		{Lo: 0xa9f0, Hi: 0xa9f9, Stride: 1}, {Lo: 0xaa50, Hi: 0xaa59, Stride: 1}, {Lo: 0xabf0, Hi: 0xabf9, Stride: 1},
		{Lo: 0xff10, Hi: 0xff19, Stride: 1},
	},
	R32: []unicode.Range32{
		{Lo: 0x104a0, Hi: 0x104a9, Stride: 1}, {Lo: 0x10d30, Hi: 0x10d39, Stride: 1}, {Lo: 0x11066, Hi: 0x1106f, Stride: 1},
		{Lo: 0x110f0, Hi: 0x110f9, Stride: 1}, {Lo: 0x11136, Hi: 0x1113f, Stride: 1}, {Lo: 0x111d0, Hi: 0x111d9, Stride: 1},
		{Lo: 0x112f0, Hi: 0x112f9, Stride: 1}, {Lo: 0x11450, Hi: 0x11459, Stride: 1}, {Lo: 0x114d0, Hi: 0x114d9, Stride: 1},
		{Lo: 0x11650, Hi: 0x11659, Stride: 1}, {Lo: 0x116c0, Hi: 0x116c9, Stride: 1}, {Lo: 0x11730, Hi: 0x11739, Stride: 1},
		{Lo: 0x118e0, Hi: 0x118e9, Stride: 1}, {Lo: 0x11950, Hi: 0x11959, Stride: 1}, {Lo: 0x11c50, Hi: 0x11c59, Stride: 1},
		{Lo: 0x11d50, Hi: 0x11d59, Stride: 1}, {Lo: 0x11da0, Hi: 0x11da9, Stride: 1}, {Lo: 0x16a60, Hi: 0x16a69, Stride: 1},
		{Lo: 0x16b50, Hi: 0x16b59, Stride: 1}, {Lo: 0x1d7ce, Hi: 0x1d7ff, Stride: 1}, {Lo: 0x1e140, Hi: 0x1e149, Stride: 1},
		{Lo: 0x1e2f0, Hi: 0x1e2f9, Stride: 1}, {Lo: 0x1e950, Hi: 0x1e959, Stride: 1}, {Lo: 0x1fbf0, Hi: 0x1fbf9, Stride: 1},
	},
	LatinOffset: 1,
}

var shellDigits = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0xb2, Hi: 0xb3, Stride: 1}, {Lo: 0xb9, Hi: 0xb9, Stride: 1}, {Lo: 0x1369, Hi: 0x1371, Stride: 1},
		{Lo: 0x19da, Hi: 0x19da, Stride: 1}, {Lo: 0x2070, Hi: 0x2070, Stride: 1}, {Lo: 0x2074, Hi: 0x2079, Stride: 1},
		{Lo: 0x2080, Hi: 0x2089, Stride: 1}, {Lo: 0x2460, Hi: 0x2468, Stride: 1}, {Lo: 0x2474, Hi: 0x247c, Stride: 1},
		{Lo: 0x2488, Hi: 0x2490, Stride: 1}, {Lo: 0x24ea, Hi: 0x24ea, Stride: 1}, {Lo: 0x24f5, Hi: 0x24fd, Stride: 1},
		{Lo: 0x24ff, Hi: 0x24ff, Stride: 1}, {Lo: 0x2776, Hi: 0x277e, Stride: 1}, {Lo: 0x2780, Hi: 0x2788, Stride: 1},
		{Lo: 0x278a, Hi: 0x2792, Stride: 1},
	},
	R32: []unicode.Range32{
		{Lo: 0x10a40, Hi: 0x10a43, Stride: 1}, {Lo: 0x10e60, Hi: 0x10e68, Stride: 1}, {Lo: 0x11052, Hi: 0x1105a, Stride: 1},
		{Lo: 0x1f100, Hi: 0x1f10a, Stride: 1},
	},
	LatinOffset: 2,
}

// ShellCommand is one simple command as the hook's Shell reads it, the Python's dict.
type ShellCommand struct {
	Words  []string // its words, quotes removed; a substitution stays as its source text
	Bodies []string // its heredocs and here-strings
	File   bool     // it writes a file
	Pipe   int      // its pipeline: compare Pipes only for equality, within one Parse
	Nested bool     // it is inside a substitution
	End    string   // the operator after it, empty at the end
}

// shellTooDeep is ErrTooDeep's type.
type shellTooDeep struct{}

func (shellTooDeep) Error() string { return "guard: nested too deep" }

// PyClass is the class the Python raises here.
func (shellTooDeep) PyClass() string { return "RecursionError" }

// ErrTooDeep is code nested past a named depth, where the Python's recursion limit raises
// RecursionError.
var ErrTooDeep error = shellTooDeep{}

// shellRun is what every parser of one Parse shares: the commands in order (the inner parsers'
// commands land where the Python appends them), the pipe counter (the Python's global PIPES) and the
// substitutions open.
type shellRun struct {
	cmds  []*ShellCommand
	pipes int
	depth int
}

// shellParser is one Shell: the text it reads, where it is and its heredocs waiting for a newline.
// It steps through bytes where the Python steps through code points: every byte it decides on is
// ASCII, which no byte of a UTF-8 sequence for another rune is, so the two read alike.
type shellParser struct {
	s        string
	i        int
	heredocs []shellHeredoc
	run      *shellRun
}

type shellHeredoc struct {
	delim         string
	strip, quoted bool
	cmd           *ShellCommand
}

// Parse reads code as the hook's Shell(code).parse() does, stripping nothing, and gives each simple
// command in the Python's order, the empty ones each operator makes included. $( ), backticks, <( ),
// >( ) and an unquoted heredoc's substitutions are read as nested commands. Code nested past
// maxShellDepth gives ErrTooDeep.
func Parse(code string) (cmds []ShellCommand, err error) {
	run := &shellRun{}
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(shellTooDeep); !ok {
				panic(r)
			}
			cmds, err = nil, ErrTooDeep
		}
	}()
	(&shellParser{s: code, run: run}).parse(false, false)
	cmds = make([]ShellCommand, len(run.cmds))
	for k, c := range run.cmds {
		cmds[k] = *c
	}
	return cmds, nil
}

// shellAt is s[i:j] as Python slices it: past the end reads as empty, where Go's slice panics.
func shellAt(s string, i, j int) string {
	j = min(j, len(s))
	if i >= j {
		return ""
	}
	return s[i:j]
}

// shellFind is the Python's s.find(b, from), with len(s) for none.
func shellFind(s string, b byte, from int) int {
	if j := strings.IndexByte(shellAt(s, from, len(s)), b); j >= 0 {
		return from + j
	}
	return len(s)
}

// shellIsDigit is Python's str.isdigit.
func shellIsDigit(w string) bool {
	for _, r := range w {
		if !unicode.Is(shellDecimals, r) && !unicode.Is(shellDigits, r) {
			return false
		}
	}
	return w != ""
}

// shellFd is re.fullmatch(r"\d*-?", t): a >& target that names an fd, or closes one.
func shellFd(t string) bool {
	for _, r := range strings.TrimSuffix(t, "-") {
		if !unicode.Is(shellDecimals, r) {
			return false
		}
	}
	return true
}

func (p *shellParser) add(nested bool, pipe int) *ShellCommand {
	cmd := &ShellCommand{Nested: nested, Pipe: pipe}
	p.run.cmds = append(p.run.cmds, cmd)
	return cmd
}

func (p *shellParser) newPipe() int {
	p.run.pipes++
	return p.run.pipes
}

// parse reads commands to the end, or past the ) that closes the $( ) being read (closes). A ( ) or
// { } group is one pipeline.
func (p *shellParser) parse(nested, closes bool) {
	cmd, depth := p.add(nested, p.newPipe()), 0
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == ' ' || c == '\t':
			p.i++
		case c == '#':
			p.i = shellFind(p.s, '\n', p.i)
		case c == '<' || c == '>' || strings.HasPrefix(p.s[p.i:], "&>"):
			p.redirect(cmd)
		case c == ')' && closes && depth == 0:
			p.i++
			return
		case strings.IndexByte("\n;&|()", c) >= 0:
			if c == '(' {
				depth++
			} else if c == ')' && depth > 0 {
				depth--
			}
			cmd = p.op(cmd, nested, depth > 0)
		default:
			p.wordInto(cmd, &depth)
		}
	}
}

// wordInto reads a word into cmd: a { or } that starts it opens or closes a group, and a digit
// word before < or > is the redirect's fd.
func (p *shellParser) wordInto(cmd *ShellCommand, depth *int) {
	w := p.word()
	next := shellAt(p.s, p.i, p.i+1)
	switch {
	case w == "{" && len(cmd.Words) == 0:
		*depth++
	case w == "}" && len(cmd.Words) == 0:
		if *depth > 0 {
			*depth--
		}
	case shellIsDigit(w) && (next == "<" || next == ">"): // the redirect's fd, no word
	default:
		cmd.Words = append(cmd.Words, w)
	}
}

func (p *shellParser) op(cmd *ShellCommand, nested, grouped bool) *ShellCommand {
	two := shellAt(p.s, p.i, p.i+2)
	cmd.End = two[:1]
	if two == "&&" || two == "||" || two == ";;" || two == "|&" {
		cmd.End = two
	}
	p.i += len(cmd.End)
	if cmd.End == "\n" {
		p.readHeredocs()
	}
	if grouped || cmd.End == "|" || cmd.End == "|&" || cmd.End == "(" || cmd.End == ")" {
		return p.add(nested, cmd.Pipe)
	}
	return p.add(nested, p.newPipe())
}

// word reads one word, quotes removed; a substitution in it stays as its source text.
func (p *shellParser) word() string {
	var out strings.Builder
	for p.i < len(p.s) && strings.IndexByte(" \t\n;&|()<>", p.s[p.i]) < 0 {
		c := p.s[p.i]
		p.i++
		switch {
		case c == '\\':
			if next := shellAt(p.s, p.i, p.i+1); next != "\n" {
				out.WriteString(next)
			}
			p.i++
		case c == '\'':
			j := shellFind(p.s, '\'', p.i)
			out.WriteString(shellAt(p.s, p.i, j))
			p.i = j + 1
		case c == '"':
			out.WriteString(p.dquote(true))
		case c == '`' || (c == '$' && shellAt(p.s, p.i, p.i+1) == "("):
			out.WriteString(p.sub(c))
		default:
			out.WriteByte(c)
		}
	}
	return out.String()
}

// dquote reads text up to a " (to the end when !closed), parsing each substitution in it.
func (p *shellParser) dquote(closed bool) string {
	var out strings.Builder
	for p.i < len(p.s) {
		c := p.s[p.i]
		p.i++
		if closed && c == '"' {
			break
		}
		next := shellAt(p.s, p.i, p.i+1)
		switch {
		case c == '\\' && next != "" && strings.Contains("\"\\$`\n", next):
			if next != "\n" {
				out.WriteString(next)
			}
			p.i++
		case c == '`' || (c == '$' && next == "("):
			out.WriteString(p.sub(c))
		default:
			out.WriteByte(c)
		}
	}
	return out.String()
}

// sub parses a $( ), <( ), >( ) or backtick substitution's code as nested commands, and gives its
// source text. A backtick's code is a parser of its own, on the same run.
func (p *shellParser) sub(c byte) string {
	start := p.i - 1
	p.run.depth++
	if p.run.depth > maxShellDepth {
		panic(shellTooDeep{})
	}
	if c == '`' {
		j := shellFind(p.s, '`', p.i)
		(&shellParser{s: shellAt(p.s, p.i, j), run: p.run}).parse(true, false)
		p.i = j + 1
	} else {
		p.i++
		p.parse(true, true)
	}
	p.run.depth--
	return shellAt(p.s, start, p.i)
}

func (p *shellParser) redirect(cmd *ShellCommand) {
	op := ""
	for _, o := range shellRedirects {
		if strings.HasPrefix(p.s[p.i:], o) {
			op = o
			break
		}
	}
	p.i += len(op)
	if (op == "<" || op == ">") && shellAt(p.s, p.i, p.i+1) == "(" {
		cmd.Words = append(cmd.Words, p.sub(op[0]))
		return
	}
	for next := shellAt(p.s, p.i, p.i+1); next == " " || next == "\t"; next = shellAt(p.s, p.i, p.i+1) {
		p.i++
	}
	start := p.i
	target := p.word()
	switch {
	case op == "<<<":
		cmd.Bodies = append(cmd.Bodies, target)
	case strings.HasPrefix(op, "<<"):
		quoted := strings.ContainsAny(shellAt(p.s, start, p.i), "'\"\\")
		p.heredocs = append(p.heredocs, shellHeredoc{delim: target, strip: op == "<<-", quoted: quoted, cmd: cmd})
	case strings.Contains(op, ">") && !shellQuiet[target] && !(strings.HasSuffix(op, "&") && shellFd(target)):
		cmd.File = true
	}
}

// readHeredocs reads the body of each heredoc waiting for this newline; bash runs the $( ) and
// backticks of an unquoted one, so they are parsed as nested commands.
func (p *shellParser) readHeredocs() {
	for _, h := range p.heredocs {
		var body []string
		for p.i < len(p.s) {
			j := shellFind(p.s, '\n', p.i)
			line := shellAt(p.s, p.i, j)
			p.i = j + 1
			end := line // the line as the delimiter is matched against it
			if h.strip {
				end = strings.TrimLeft(line, "\t")
			}
			if end == h.delim {
				break
			}
			body = append(body, line)
		}
		text := strings.Join(body, "\n")
		h.cmd.Bodies = append(h.cmd.Bodies, text)
		if !h.quoted {
			(&shellParser{s: text, run: p.run}).dquote(false)
		}
	}
	p.heredocs = nil
}
