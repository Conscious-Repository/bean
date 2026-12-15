package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// A standing permission (DECISIONS 370, docs/SHARE.md "A standing
// permission"). Its terms are a file in local/permits/, named by its
// series: 32 hex digits that bean drew at random. bean adds a line to the
// file and never changes one. A line is the terms or a stop, each with its
// time, and the last line counts. Each line of terms ends in a tag: a
// signature of the personal key over the series and that line. The file is
// no record: it never syncs and is never exported, so no importer, agent
// key or sync can plant one, and the reader's address is in no record.
//
// The tag tells bean one thing: the personal key of today signed these terms. A program that runs as the person
// can read the key and make a tag. It is no proof to anyone else.

const dirPermits = "local/permits"

// permitTagWord begins the bytes whose SHA-256 a tag signs. A record's
// signature is over the SHA-256 of its canonical JSON, which begins with
// "{". So a tag never verifies as the signature of a record, nor a record's
// signature as a tag.
const permitTagWord = "bean-permit-tag\n"

// maxPermitFile is the largest permission file that bean reads.
const maxPermitFile = 1 << 20

var (
	seriesPattern  = regexp.MustCompile(`^[0-9a-f]{32}$`)
	addressPattern = regexp.MustCompile(`^age1[0-9a-z]+$`)
	utcPattern     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$`)
)

// ErrNameTaken says that a file had the name of a package before bean gave
// the package that name.
var ErrNameTaken = errors.New("the name of the package was taken")

// ErrPermitChanged says that a permission changed between what the person
// saw and the write.
var ErrPermitChanged = errors.New("the permission changed while you decided: nothing was written. Run the command again")

// PermitTerms are what the person permits: whom a share is sealed to, which
// records it covers, and where bean writes each package.
type PermitTerms struct {
	Label   string   // the person's name for the reader
	Address string   // the reader's address, as it passed the gate of the address words
	Types   []string // each a type, or a prefix that ends in *
	Since   string   // a time with its offset: a record is covered when its observed start is at or after it
	Out     string   // the folder, an absolute path
}

func (t PermitTerms) canonical() []byte {
	types := make([]any, len(t.Types))
	for i, p := range t.Types {
		types[i] = p
	}
	return Canonical(map[string]any{"label": t.Label, "address": t.Address, "types": types, "since": t.Since, "out": t.Out})
}

// Permit is one file of local/permits, as bean read it.
type Permit struct {
	Series  string
	Terms   *PermitTerms // the last terms; nil when the file does not read
	Made    string       // the time of the last terms
	Last    string       // the last line, as it is in the file
	Stopped bool         // the last line is a stop
	Problem string       // why the permission is unreadable, or ""
	// Unverified: the last terms do not pass their tag, under a stop. The
	// stop counts, and the terms are not shown as the person's.
	Unverified bool
	Outs       []string // each folder that a line of terms names, first to last
	First      string   // the time of the first line of terms, also of a kept file
	// KeptOuts are the folders that the kept files of the series name: the
	// files that a make set aside, unchecked. A package of the series can
	// wait there, so a stop and show look there too.
	KeptOuts []string
}

// State is one word: in-force, stopped or unreadable.
func (p *Permit) State() string {
	switch {
	case p.Problem != "":
		return "unreadable"
	case p.Stopped:
		return "stopped"
	}
	return "in-force"
}

// InForce reports a permission under which bean seals.
func (p *Permit) InForce() bool { return p.State() == "in-force" }

// IsSeries reports a name that bean draws for a series.
func IsSeries(s string) bool { return seriesPattern.MatchString(s) }

// NewSeries draws a new series.
func NewSeries() string { return NewNonce() }

// IsTypePattern reports a type, or a prefix that ends in *. A * alone is
// not one: it would pick every type, also one that an importer made up.
func IsTypePattern(p string) bool {
	if len(p) > 128 {
		return false
	}
	if prefix, ok := strings.CutSuffix(p, "*"); ok {
		return prefix != "" && typePattern.MatchString(prefix+"x")
	}
	return typePattern.MatchString(p)
}

// MatchesType reports whether a type matches a pattern of IsTypePattern.
func MatchesType(pattern, typ string) bool {
	if prefix, ok := strings.CutSuffix(pattern, "*"); ok {
		return strings.HasPrefix(typ, prefix)
	}
	return typ == pattern
}

// permitTagID is the id-form SHA-256 that a tag signs.
func permitTagID(msg []byte) string {
	h := sha256.Sum256(append([]byte(permitTagWord), msg...))
	return "sha256:" + hex.EncodeToString(h[:])
}

func signPermitTag(sg Signer, msg []byte) (string, error) { return sg.Sign(permitTagID(msg)) }

func verifyPermitTag(key string, msg []byte, tag string) error {
	return Verify(key, permitTagID(msg), tag)
}

// tagged is what the tag of a line of terms signs: the series, every byte
// of the file before the line, and the line up to its tag. So a line that
// is copied again to the end of the file, or into another file, fails.
func tagged(series string, before []byte, line string) []byte {
	return append(append([]byte(series+"\n"), before...), line...)
}

func (s *Store) permitPath(series string) string {
	return s.path(dirPermits + "/" + series)
}

// ReadPermits reads each file of local/permits whose name is a series. A
// name that is no series is not read.
func (s *Store) ReadPermits() ([]*Permit, error) {
	entries, err := os.ReadDir(s.path(dirPermits))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	key := ""
	if local, err := s.ReadLocal(); err == nil {
		key = local.Signer.Public()
	}
	var out []*Permit
	for _, e := range entries {
		if IsSeries(e.Name()) {
			out = append(out, s.readPermit(e.Name(), key))
		}
	}
	return out, nil
}

// ReadPermit reads the permission of one series.
func (s *Store) ReadPermit(series string) *Permit {
	key := ""
	if local, err := s.ReadLocal(); err == nil {
		key = local.Signer.Public()
	}
	return s.readPermit(series, key)
}

// readPermit reads one file strictly. key is the personal key of today,
// under which the tag of the last terms must hold.
func (s *Store) readPermit(series, key string) *Permit {
	p := &Permit{Series: series}
	data, err := readPlain(s.permitPath(series))
	if err != nil {
		p.Problem = err.Error()
		return p
	}
	parsePermit(p, data, key)
	s.readKept(p)
	return p
}

// readKept adds what the kept files of the series name: their folders, and
// their first time. They are not checked: bean signed none of their lines
// again. Only packages named by a share of the series move from there.
func (s *Store) readKept(p *Permit) {
	entries, _ := os.ReadDir(s.path(dirPermits))
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), p.Series+".unchecked-") {
			continue
		}
		data, err := readPlain(s.path(dirPermits + "/" + e.Name()))
		if err != nil {
			continue
		}
		k := &Permit{Series: p.Series}
		parsePermit(k, data, "")
		for _, o := range k.Outs {
			if !slices.Contains(p.Outs, o) && !slices.Contains(p.KeptOuts, o) {
				p.KeptOuts = append(p.KeptOuts, o)
			}
		}
		if k.First != "" && (p.First == "" || k.First < p.First) {
			p.First = k.First
		}
	}
}

// readPlain reads a plain file of at most maxPermitFile bytes. A link, a
// folder or a device is not read.
func readPlain(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("it is not a plain file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxPermitFile+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxPermitFile {
		return nil, errors.New("it is larger than 1 MiB")
	}
	return data, nil
}

// parsePermit reads the lines of a permission. Only the tag of the last
// terms is checked: an older line can carry the tag of a key that the
// person retired since.
func parsePermit(p *Permit, data []byte, key string) {
	bad := func(format string, a ...any) {
		p.Terms, p.Problem = nil, fmt.Sprintf(format, a...)
	}
	switch {
	case len(data) == 0:
		bad("the file is empty")
		return
	case !utf8.Valid(data):
		bad("the file is not text")
		return
	case data[len(data)-1] != '\n':
		bad("its last line has no end")
		return
	}
	lines := strings.Split(string(data[:len(data)-1]), "\n")
	tag, terms, before, at := "", "", 0, 0
	for i, line := range lines {
		if i > 0 {
			at += len(lines[i-1]) + 1
		}
		f := strings.Split(line, "\t")
		switch {
		case f[0] == "terms" && len(f) == 4:
			t, err := parseTerms(f[2])
			if err != nil || !utcPattern.MatchString(f[1]) {
				bad("line %d does not read as terms", i+1)
				return
			}
			if _, err := time.Parse(time.RFC3339, f[1]); err != nil {
				bad("line %d does not read as terms", i+1)
				return
			}
			p.Terms, p.Made, tag, terms, before = t, f[1], f[3], line, at
			if p.First == "" {
				p.First = f[1]
			}
			if !slices.Contains(p.Outs, t.Out) {
				p.Outs = append(p.Outs, t.Out)
			}
		case f[0] == "stop" && len(f) == 2 && i > 0:
			if _, err := time.Parse(time.RFC3339, f[1]); err != nil || !utcPattern.MatchString(f[1]) {
				bad("line %d does not read as a stop", i+1)
				return
			}
		default:
			bad("line %d is neither terms nor a stop", i+1)
			return
		}
	}
	p.Last = lines[len(lines)-1]
	p.Stopped = strings.HasPrefix(p.Last, "stop\t")
	// The last terms are checked under a stop too: terms that do not pass
	// their tag are never shown as the person's. The stop still counts: it
	// is the person's word, also after a change of key.
	body := terms[:strings.LastIndexByte(terms, '\t')]
	if key == "" || verifyPermitTag(key, tagged(p.Series, data[:before], body), tag) != nil {
		if p.Stopped {
			p.Unverified = true
			return
		}
		// The terms are kept: bean names them, and seals nothing.
		p.Problem = "the tag of its terms does not hold under your personal key of today: the file was changed, or your key changed since the permission was made. After a change of key, run bean permit make again"
	}
}

// parseTerms reads the terms of one line: canonical JSON with exactly the
// five members, each in its form.
func parseTerms(js string) (*PermitTerms, error) {
	v, err := Parse([]byte(js))
	if err != nil {
		return nil, err
	}
	m, ok := v.(map[string]any)
	if !ok || len(m) != 5 || !bytes.Equal(Canonical(m), []byte(js)) {
		return nil, errors.New("not the terms")
	}
	t := &PermitTerms{}
	var types []any
	t.Label, _ = m["label"].(string)
	t.Address, _ = m["address"].(string)
	t.Since, _ = m["since"].(string)
	t.Out, _ = m["out"].(string)
	types, _ = m["types"].([]any)
	if len(types) > MaxPermitTypes {
		return nil, errors.New("too many patterns")
	}
	for _, x := range types {
		p, _ := x.(string)
		if !IsTypePattern(p) || slices.Contains(t.Types, p) {
			return nil, errors.New("not a pattern")
		}
		t.Types = append(t.Types, p)
	}
	if _, ok := ParseTime(t.Since); !ok || len(t.Types) == 0 || CheckLabel(t.Label) != nil || !permitAddress(t.Address) || !filepath.IsAbs(t.Out) || filepath.Clean(t.Out) != t.Out {
		return nil, errors.New("not the terms")
	}
	return t, nil
}

// Check the shape here. The command parses the address with age before
// making a permission or sealing a package. Old terms still show and stop.
func permitAddress(s string) bool {
	return (len(s) == 62 || len(s) == 1959 && strings.HasPrefix(s, "age1pq1")) && addressPattern.MatchString(s)
}

// MaxPermitTypes is how many patterns terms hold. With it, and patterns of
// at most 128 bytes, a line of terms stays far below what bean reads of the
// file (DECISIONS 370).
const MaxPermitTypes = 32

// CheckTerms refuses terms that bean would not read back.
func CheckTerms(t PermitTerms) error {
	_, err := parseTerms(string(t.canonical()))
	return err
}

// AddPermitTerms adds terms, with their tag, to the permission of series.
// last is the last line of the file that the person saw, or "" for a new
// series: when the file is not so now, nothing is written. It runs under
// the lock, and only for a log that takes the person's records now.
//
// fresh starts the file anew: the lines that are there do not pass their
// tag, and bean signs no line that it did not check. The old file is kept
// beside it, under a name that is no series, and that name is returned.
func (s *Store) AddPermitTerms(series, last string, t PermitTerms, fresh bool) (string, error) {
	if !IsSeries(series) {
		return "", errors.New("not a series")
	}
	if err := CheckTerms(t); err != nil {
		return "", err
	}
	unlock, err := s.lock()
	if err != nil {
		return "", err
	}
	defer unlock()
	l, err := s.load(false)
	if err != nil {
		return "", err
	}
	w, err := s.writerFor(l, false)
	if err != nil {
		return "", err
	}
	if err := l.canWrite(w); err != nil {
		return "", err
	}
	path := s.permitPath(series)
	old, err := readPlain(path)
	switch {
	case last == "" && !errors.Is(err, os.ErrNotExist):
		return "", ErrPermitChanged
	case last != "" && err != nil:
		return "", ErrPermitChanged
	case last != "" && !bytes.HasSuffix(old, []byte("\n"+last+"\n")) && string(old) != last+"\n":
		return "", ErrPermitChanged
	}
	// The file that the person saw is the file that bean signs over: its
	// lines must still pass their tag, read again under the lock.
	if last != "" && !fresh {
		if p := s.readPermit(series, w.signer.Public()); p.Problem != "" || p.Unverified {
			return "", ErrPermitChanged
		}
	}
	line := "terms\t" + s.nowString() + "\t" + string(t.canonical())
	if other := s.labelElsewhere(series, t.Label); other != "" {
		return "", fmt.Errorf("another permission, series %s, has the label %s", other, t.Label)
	}
	if other := s.folderElsewhere(series, t.Out); other != "" {
		return "", fmt.Errorf("%s is a folder of the permission of series %s: each permission has a folder of its own", t.Out, other)
	}
	seen := old // the bytes of the file as they are, for a kept copy
	if fresh {
		old = nil
	}
	tag, err := signPermitTag(w.signer, tagged(series, old, line))
	if err != nil {
		return "", err
	}
	kept := ""
	if fresh {
		// The old file is kept beside, under a free name that is no series.
		kept = path + ".unchecked-" + s.Now().UTC().Format("20060102T150405Z")
		for n := 2; ; n++ {
			if _, err := os.Lstat(kept); errors.Is(err, os.ErrNotExist) {
				break
			}
			kept = fmt.Sprintf("%s.unchecked-%s-%d", path, s.Now().UTC().Format("20060102T150405Z"), n)
		}
		// A copy first, then the new file in one rename: a crash leaves the
		// old file in its place, or both.
		if err := writeFileAtomic(kept, seen, 0o600); err != nil {
			return "", err
		}
	}
	if err := writeFileAtomic(path, append(old, line+"\t"+tag+"\n"...), 0o600); err != nil {
		return "", err
	}
	return kept, nil
}

// folderElsewhere names a permission of another series whose terms name
// out, as the same folder on the disk. It runs under the lock.
func (s *Store) folderElsewhere(series, out string) string {
	entries, _ := os.ReadDir(s.path(dirPermits))
	for _, e := range entries {
		if !IsSeries(e.Name()) || e.Name() == series {
			continue
		}
		p := s.readPermit(e.Name(), "")
		for _, o := range append(slices.Clone(p.Outs), p.KeptOuts...) {
			if FoldersOverlap(o, out) {
				return e.Name()
			}
		}
	}
	return ""
}

// FoldersOverlap reports two folders that are one, or one inside the other,
// as text or on the disk: through a link, or in other capitals. A stop
// writes into a folder's stopped, and an assistant into its sent, so a
// folder inside another permission's folder is no queue of its own.
func FoldersOverlap(a, b string) bool {
	return within(a, b) || within(b, a)
}

// within reports a path that is dir, or lies inside it.
func within(path, dir string) bool {
	if rel, err := filepath.Rel(dir, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return true
	}
	d, err := os.Stat(dir)
	if err != nil {
		return false
	}
	p := path
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	for {
		if info, err := os.Stat(p); err == nil && os.SameFile(info, d) {
			return true
		}
		parent := filepath.Dir(p)
		if parent == p {
			return false
		}
		p = parent
	}
}

// labelElsewhere names a permission of another series that holds label, or
// a file that does not read, whose label bean cannot tell. It runs under
// the lock, so two runs of make cannot each add a file for one label.
func (s *Store) labelElsewhere(series, label string) string {
	entries, _ := os.ReadDir(s.path(dirPermits))
	for _, e := range entries {
		if !IsSeries(e.Name()) || e.Name() == series {
			continue
		}
		p := s.readPermit(e.Name(), "")
		if p.Terms == nil || strings.EqualFold(p.Terms.Label, label) {
			return e.Name()
		}
	}
	return ""
}

// StopResult says what a stop did.
type StopResult struct {
	Added bool // a stop line was added; false when the last line was one
	Moved int  // whole packages moved into stopped
}

// StopPermit adds a stop to the permission of series, under the lock, and
// moves each whole package of the series that waits in a folder of the
// permission into the folder stopped beside it. Each folder that a line of
// terms ever named is one: a package can wait in the folder of older terms. shares names the ids of the series' shares in
// the log. It deletes nothing. It needs no key and works on a frozen
// identity: a stop only takes a word back.
//
// shares gets the log and the folders of the file as it reads under the
// lock, and gives the ids of the packages to move.
func (s *Store) StopPermit(series string, shares func(*Loaded, []string) []string) (StopResult, error) {
	var res StopResult
	if !IsSeries(series) {
		return res, errors.New("not a series")
	}
	unlock, err := s.lock()
	if err != nil {
		return res, err
	}
	defer unlock()
	path := s.permitPath(series)
	old, err := readPlain(path)
	if err != nil {
		return res, err
	}
	p := &Permit{Series: series}
	parsePermit(p, old, "")
	if p.Terms == nil {
		return res, fmt.Errorf("local/permits/%s cannot be read: %s", series, p.Problem)
	}
	s.readKept(p)
	if !p.Stopped {
		if err := writeFileAtomic(path, append(old, "stop\t"+s.nowString()+"\n"...), 0o600); err != nil {
			return res, err
		}
		res.Added = true
	}
	l, err := s.load(false)
	if err != nil {
		return res, fmt.Errorf("the permission is stopped, and the waiting packages were not moved: %w", err)
	}
	for _, id := range shares(l, p.Outs) {
		for _, out := range append(slices.Clone(p.Outs), p.KeptOuts...) {
			if err := moveStopped(out, strings.TrimPrefix(id, "sha256:")+".bean", &res); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}

// moveStopped moves the package name from out into out/stopped, when it is
// there as a plain file.
func moveStopped(out, name string, res *StopResult) error {
	from := filepath.Join(out, name)
	if info, err := os.Lstat(from); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	dir := filepath.Join(out, "stopped")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("the permission is stopped, and %s was not moved: %w", from, err)
	}
	// A file of that name in stopped is not replaced, and does not stop
	// the move: the package goes in under the next free name.
	to := filepath.Join(dir, name)
	for n := 2; ; n++ {
		if _, err := os.Lstat(to); errors.Is(err, os.ErrNotExist) {
			break
		}
		to = filepath.Join(dir, fmt.Sprintf("%s.%d", name, n))
	}
	if err := os.Rename(from, to); err != nil {
		return fmt.Errorf("the permission is stopped, and %s was not moved: %w", from, err)
	}
	res.Moved++
	return nil
}

// PermitWriteError is a failure after the share record went into the log.
// InPlace says that the whole package that bean wrote has its name.
type PermitWriteError struct {
	Err     error
	InPlace bool
}

func (e *PermitWriteError) Error() string { return e.Err.Error() }
func (e *PermitWriteError) Unwrap() error { return e.Err }

// FinishPermitShare writes a share under a permission, under one hold of
// the lock: it reads the permission and the log again, adds the share
// record, writes the sealed bytes into part, and renames part to final.
// last is the last line of the permission that the person saw. check
// refuses a log that changed since the review: a new share of the series,
// or a record that is no longer as it was. begin runs just before the
// record is added: the caller stops taking a signal as the end of bean. Before the record is added an
// error leaves the log as it was. After it, the error is a
// *PermitWriteError, and the log knows of the share.
func (s *Store) FinishPermitShare(series, last string, check func(*Loaded) error, begin func(), id string, record []byte, part *os.File, data []byte, final string) error {
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	key := ""
	if local, err := s.ReadLocal(); err == nil {
		key = local.Signer.Public()
	}
	p := s.readPermit(series, key)
	if p.Last != last {
		return ErrPermitChanged
	}
	if !p.InForce() {
		// The same file, and it fails its tag now: the key changed.
		why := p.Problem
		if p.Stopped {
			why = "it is stopped"
		}
		return fmt.Errorf("the permission is not in force now: %s", why)
	}
	l, err := s.load(false)
	if err != nil {
		return err
	}
	if err := check(l); err != nil {
		return err
	}
	begin() // from here the share runs to its end
	if err := s.addSigned(l, id, record); err != nil {
		return err
	}
	_, err = part.Write(data)
	if err == nil {
		err = syncFile(part)
	}
	if cerr := part.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return &PermitWriteError{Err: err}
	}
	// A hard link gives the package its name, and fails when a file of that
	// name is there: a file that someone else put there is never taken for
	// the package. A file system with no links gets a rename after a check.
	if err := os.Link(part.Name(), final); err != nil {
		if errors.Is(err, os.ErrExist) {
			return &PermitWriteError{Err: fmt.Errorf("%w: a file named %s was there already, which bean did not write", ErrNameTaken, final)}
		}
		if _, lerr := os.Lstat(final); lerr == nil {
			return &PermitWriteError{Err: fmt.Errorf("%w: a file named %s was there already, which bean did not write", ErrNameTaken, final)}
		}
		if err := os.Rename(part.Name(), final); err != nil {
			return &PermitWriteError{Err: err}
		}
	} else {
		os.Remove(part.Name())
	}
	if err := syncDir(filepath.Dir(final)); err != nil {
		return &PermitWriteError{Err: err, InPlace: true}
	}
	return nil
}
