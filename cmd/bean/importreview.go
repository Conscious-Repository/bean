package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Conscious-Repository/bean/core"
)

// maxReviewRows is how many readings the review lists; it counts the rest.
const maxReviewRows = 300

// partial reads one line of an importer with the parser that reads it when
// bean signs it. encoding/json would do for neither: it takes "Value" for
// "value", so a line could show one reading and sign another.
func partial(line []byte) (map[string]any, error) {
	v, err := core.Parse(line)
	if err != nil {
		return nil, err
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("not a record")
	}
	return obj, nil
}

func object(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// archiveRecord checks the first record of an importer, which keeps the
// file. It holds the file bid and says nothing of the person.
func archiveRecord(line []byte, bid string) (map[string]any, error) {
	r, err := partial(line)
	if err != nil {
		return nil, errors.New("the importer did not start with a record of the file")
	}
	typ, _ := r["type"].(string)
	value, ctx, source := object(r["value"]), object(r["context"]), object(r["source"])
	blobs, _ := r["blobs"].([]any)
	listed := false
	for _, b := range blobs {
		listed = listed || object(b)["hash"] == bid
	}
	if !listed || typ == "" || value["blob"] != bid {
		return nil, errors.New("the importer did not start with a record of the file")
	}
	_, hasNote := ctx["note"]
	_, hasFlag := ctx["flag"]
	if len(value) != 1 || len(blobs) != 1 || object(r["times"])["observed"] != nil || hasNote || hasFlag {
		return nil, errors.New("the importer's record of the file says more than the file: it may hold no value, time, note or flag")
	}
	// The purge check computes the ref from ref_input. A ready-made ref
	// cannot be checked under another system, so refuse it.
	if _, ok := source["ref_input"].([]any); !ok {
		return nil, errors.New("the record of the file has no source.ref_input")
	}
	if _, has := source["ref"]; has {
		return nil, errors.New("the record of the file carries a ready-made source.ref")
	}
	// Append skips a line whose supersedes_ref names nothing: the file would
	// be stored with no record naming it.
	if _, has := source["supersedes_ref"]; has {
		return nil, errors.New("the record of the file carries source.supersedes_ref")
	}
	return r, nil
}

// reviewReadings prints what the importer read and returns how many
// readings there are. Each has a line, and below the list is every other
// field that bean will sign. rd is the importer's output after archive, the
// record that keeps the file, and digest is the file's SHA-256. It refuses a
// line that is no reading or that check refuses, so it runs before anything
// is written, with or without a person to look.
func reviewReadings(w io.Writer, archive map[string]any, digest string, check func(line []byte, n int) error, rd *bufio.Reader) (int, error) {
	n := 0
	types := map[string]int{} // of the readings past the list
	listed, past := newOtherFields(digest), newOtherFields(digest)
	source := func(r map[string]any) string {
		s := object(r["source"])
		return string(core.Canonical([]any{s["system"], s["ref_input"]}))
	}
	for {
		line, err := rd.ReadBytes('\n')
		if len(line) > core.MaxRecordSize { // Append reads no longer line, a blank one too
			return n, fmt.Errorf("reading %d of the importer is longer than %d bytes", n+1, core.MaxRecordSize)
		}
		if len(bytes.TrimSpace(line)) > 0 {
			n++
			r, perr := partial(line)
			if perr != nil {
				return n, fmt.Errorf("reading %d of the importer is not a record: %w", n, perr)
			}
			// Purging the record of the file must erase the file, and a
			// share of a reading must not carry it along.
			if _, has := r["blobs"]; has || object(r["value"])["blob"] != nil {
				return n, fmt.Errorf("reading %d of the importer names a file: only its first record keeps one", n)
			}
			if object(r["source"])["ref_input"] != nil && archive != nil && source(r) == source(archive) {
				return n, fmt.Errorf("reading %d of the importer has the source.ref_input of the file", n)
			}
			if err := check(line, n); err != nil {
				return n, fmt.Errorf("reading %d of the importer is refused: %w", n, err)
			}
			if n <= maxReviewRows {
				fmt.Fprintln(w, "  "+safe(reviewLine(r)))
				listed.add(r, true)
			} else {
				typ, _ := r["type"].(string)
				types[typ]++
				past.add(r, false)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return n, err
		}
	}
	listed.print(w, "  These readings also hold:")
	if n > maxReviewRows {
		fmt.Fprintf(w, "  ... and %d more, not shown:\n", n-maxReviewRows)
		for _, typ := range slices.Sorted(maps.Keys(types)) {
			fmt.Fprintf(w, "    %d of %s\n", types[typ], safe(typ))
		}
		past.print(w, "  Those hold:")
	}
	return n, nil
}

// plainText is a text that nothing else in a review line looks like: words
// with one space between them, or a bound such as <0.5. A number, a truth
// value and a value shown whole start with another character.
var (
	plainText  = regexp.MustCompile(`^([\p{Latin}\p{Greek}][\p{Latin}\p{Greek}0-9.,:;/()%+<>='-]*( [\p{Latin}\p{Greek}0-9.,:;/()%+<>='-]+)*|[<>]=?[0-9.]+)$`)
	bound      = regexp.MustCompile(`^[<>]`)
	lineWords  = regexp.MustCompile(`^(true|false|no value|not performed)\b`)
	plainUnits = regexp.MustCompile(`^[\p{Latin}\p{Greek}!#-~µ°·×⁰¹²³⁴-⁹⁻]+$`)
)

// lineText is a text in the review line: as it is, or quoted where it could
// pass for something else. more says that a unit follows it.
func lineText(s string, more bool) string {
	if !plainText.MatchString(s) || lineWords.MatchString(s) || more && !bound.MatchString(s) {
		return quote(s)
	}
	return s
}

// reviewLine is one reading as the review shows it: time, type, value,
// unit, flag and note.
func reviewLine(r map[string]any) string {
	value, ctx := object(r["value"]), object(r["context"])
	v := "no value"
	switch {
	case !plainValue(value): // more than one value, or a field of another name
		v = string(core.Canonical(value))
		value = nil
	case value["n"] != nil:
		n := value["n"].(float64) // plainValue says so
		v = strconv.FormatFloat(n, 'g', -1, 64)
		// The printed digits, 1.190 for 1.19, but only when they are the
		// number that bean signs: a file can put any text there.
		if raw, ok := ctx["raw_value"].(string); ok && core.SameDecimal(raw, n) {
			v = raw
		}
	case value["s"] != nil:
		_, unit := value["unit"]
		v = lineText(value["s"].(string), unit)
	case value["b"] != nil:
		v = fmt.Sprint(value["b"])
	default:
		c, _ := ctx["lab_comment"].(string)
		if c = strings.ToLower(c); strings.HasPrefix(c, "test not performed") || strings.HasPrefix(c, "not performed") {
			v = "not performed"
		}
	}
	if u, ok := value["unit"].(string); ok {
		if !plainUnits.MatchString(u) {
			u = quote(u)
		}
		v += " " + u
	}
	if f, ok := ctx["flag"].(string); ok && f != "" {
		v += "  " + lineText(f, false)
	}
	if note, ok := ctx["note"].(string); ok && note != "" {
		v += "  # " + note
	}
	typ, _ := r["type"].(string)
	return reviewWhen(object(r["times"])["observed"]) + "  " + typ + "  " + v
}

// wholeDay is a time that a day, a month or a year stands for in full:
// midnight, in an offset that some place has. wholeMinute and wholeSecond
// are the same for a minute and a second.
const placeOffset = `(Z|[+-](0\d|1[01]):[0-5]\d|-12:00|\+1[23]:[0-5]\d|\+14:00)$`

var (
	wholeDay    = regexp.MustCompile(`T00:00:00(\.0+)?` + placeOffset)
	wholeMinute = regexp.MustCompile(`:00(\.0+)?` + placeOffset)
	wholeSecond = regexp.MustCompile(`:\d\d(\.0+)?` + placeOffset)
)

// reviewWhen is the time as ls shows it. A start that says more than its
// precision shows whole, and so does the end of an interval.
func reviewWhen(v any) string {
	observed := object(v)
	if observed == nil {
		return "-"
	}
	when := whenText(&core.Record{Observed: observed})
	start, _ := observed["start"].(string)
	precision, _ := observed["precision"].(string)
	first := map[string]string{"year": "-01-01T", "month": "-01T", "day": "T"}[precision]
	if first != "" && (!wholeDay.MatchString(start) || !strings.HasPrefix(start[len(when):], first)) {
		when = start
	}
	switch precision {
	case "year", "month", "day":
	case "minute":
		if !wholeMinute.MatchString(start) {
			when = start
		}
	case "second":
		if t, ok := core.ParseTime(start); ok && wholeSecond.MatchString(start) {
			when = t.Local().Format("2006-01-02 15:04:05")
		} else {
			when = start
		}
	default: // an hour, a millisecond: the precision shows below the list
		when = start
	}
	if end, ok := observed["end"].(string); ok {
		when += " to " + end
	}
	return when
}

// plainValue reports whether a value is one of n, s and b, each of its own
// kind, with a unit or without. Any other value is shown whole.
func plainValue(v map[string]any) bool {
	values := 0
	for k, x := range v {
		ok := false
		switch k {
		case "n":
			_, ok = x.(float64)
			ok = ok || x == nil
			values++
		case "s":
			_, ok = x.(string)
			values++
		case "b":
			_, ok = x.(bool)
			values++
		case "unit":
			_, ok = x.(string)
		}
		if !ok {
			return false
		}
	}
	return values < 2
}

// otherFields gathers the fields of many records that have no place in a
// reading's line. It keeps a few values of each, so that an export of a
// million readings needs no more memory than a report of ten.
type otherFields struct {
	digest string // the SHA-256 of the file, which the review need not name
	whole  bool   // the record is signed already, as it stands
	fields map[string]*otherField
	more   bool // there were more than maxFields
}

type otherField struct {
	records int
	values  []string
	more    bool
}

const (
	maxFields      = 100
	maxFieldValues = 3
	maxFieldText   = 200
)

func newOtherFields(digest string) *otherFields {
	return &otherFields{digest: digest, fields: map[string]*otherField{}}
}

// add takes the fields of one record. shown says that the record has a line
// of its own, which shows its value, time, flag and note.
func (o *otherFields) add(r map[string]any, shown bool) {
	ctx := object(r["context"])
	inLine := func(path string, v any) bool {
		_, text := v.(string)
		switch path {
		case "type", "source.ref_input":
			// Counted by type; and what bean signs only a keyed hash of.
			return !o.whole
		case "times.observed", "source.ref":
			return v == nil // no time and no name, which a record says so
		case "value", "times.observed.start", "times.observed.end":
			return shown
		case "times.observed.precision":
			return shown && v != "hour" && v != "millisecond" // the time shows the others
		case "context.flag", "context.note":
			return shown && text && v != ""
		case "context.sha256", "context.file_sha256", "context.report_sha256":
			return v == o.digest // the importer's name for the file
		case "context.raw_value":
			n, number := object(r["value"])["n"].(float64)
			raw, _ := ctx["raw_value"].(string)
			return shown && number && plainValue(object(r["value"])) && core.SameDecimal(raw, n)
		}
		return false
	}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		if inLine(path, v) {
			return
		}
		if obj, ok := v.(map[string]any); ok && len(obj) > 0 {
			for k, x := range obj {
				if path == "" {
					walk(segment(k), x)
				} else {
					walk(path+"."+segment(k), x)
				}
			}
			return
		}
		f := o.fields[path]
		if f == nil {
			if len(o.fields) == maxFields {
				o.more = true
				return
			}
			f = &otherField{}
			o.fields[path] = f
		}
		f.records++
		text := shownShort(v)
		switch {
		case slices.Contains(f.values, text):
		case len(f.values) == maxFieldValues:
			f.more = true
		default:
			f.values = append(f.values, text)
		}
	}
	walk("", r)
}

func shownShort(v any) string {
	if text := []rune(shown(v)); len(text) > maxFieldText {
		return string(text[:maxFieldText]) + "... (cut here)"
	} else {
		return string(text)
	}
}

func (o *otherFields) print(w io.Writer, head string) {
	if len(o.fields) == 0 {
		return
	}
	fmt.Fprintln(w, head)
	for _, name := range slices.Sorted(maps.Keys(o.fields)) {
		f := o.fields[name]
		line := fmt.Sprintf("    %s, in %d: %s", name, f.records, strings.Join(f.values, ", "))
		if f.more {
			line += ", and other values"
		}
		fmt.Fprintln(w, line)
	}
	if o.more {
		fmt.Fprintf(w, "    and more than %d other fields\n", maxFields)
	}
}

// reviewArchive prints what the record of the file says of it.
func reviewArchive(w io.Writer, r map[string]any, digest string) {
	typ, _ := r["type"].(string)
	blob := object(r["blobs"].([]any)[0]) // archiveRecord says so
	kind, _ := blob["media_type"].(string)
	fmt.Fprintf(w, "  The file is kept as %s, %s.\n", safe(typ), safe(kind))
	// Every other field, wherever it stands: archiveRecord says that the
	// value names the file alone.
	rest := maps.Clone(r)
	delete(rest, "value")
	blob = maps.Clone(blob)
	delete(blob, "hash")
	if _, text := blob["media_type"].(string); text {
		delete(blob, "media_type")
	}
	if blob["role"] == "raw-export" {
		delete(blob, "role")
	}
	if delete(rest, "blobs"); len(blob) > 0 {
		rest["blobs"] = blob
	}
	o := newOtherFields(digest)
	o.add(rest, false)
	o.print(w, "  Its record also holds:")
}
