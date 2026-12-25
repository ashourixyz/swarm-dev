package unblockscan

// opener.go lends Scan's board rules to a reader outside unblock: next's front lines
// (internal/next) ask which of an epic's dependencies are open, by the same open_item rule.

// Opener answers open_deps over one read of the board's story and epic lists, as Scan reads them.
// It writes nothing, and keeps each value it reads for its own life.
type Opener struct {
	s *scan
}

// NewOpener lists the board's stories and epics once (`board stories`, `board epics`). Board.Planned
// is asked only for an epic whose after-only check needs the board's history; with it nil, that check
// fails with ErrNoPlanned.
func NewOpener(b Board) (*Opener, error) {
	s := &scan{b: b, fm: map[[2]string]string{}, get: map[[2]string]string{},
		afterOnly: map[string]bool{}, counted: map[string][]string{}, planned: map[string]bool{}}
	var err error
	if s.stories, err = s.items(storiesDir); err != nil {
		return nil, err
	}
	if s.epics, err = s.items(epicsDir); err != nil {
		return nil, err
	}
	return &Opener{s: s}, nil
}

// Stories is the board's story files, in the store's order.
func (o *Opener) Stories() []string { return o.s.stories }

// Epics is the board's epic files, in the store's order.
func (o *Opener) Epics() []string { return o.s.epics }

// OpenDeps is open_deps <slugs>: the slugs still open, space-separated. A slug is open while its story
// or epic file is open (open_item), and a word that is not a plain slug always is.
func (o *Opener) OpenDeps(slugs string) (string, error) { return o.s.openDeps(slugs) }

// OpenItem is open_item <file>: true while the board item is there and still open.
func (o *Opener) OpenItem(f string) (bool, error) { return o.s.openItem(f, "") }

// FM is "$(fm <file> <key>)": the value with its trailing newlines gone.
func (o *Opener) FM(f, key string) (string, error) { return o.s.fmValue(f, key) }

// GetFM is "$(get_fm <file> <key>)", as FM is fm's.
func (o *Opener) GetFM(f, key string) (string, error) { return o.s.getValue(f, key) }

// FMList is fm_list <file> <key>: get_fm's value as SlugList gives it.
func (o *Opener) FMList(f, key string) (string, error) { return o.s.fmList(f, key) }

// Decided is frontmatter.Reader's Decided for the file f: its decisions, when every **You:** step has one.
func (o *Opener) Decided(f string) (string, error) { return o.s.b.Reader.Decided(f) }
