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
// record that keeps the file. It refuses a line that is no reading, so it
// runs before anything is written, with or without a person to look.
func reviewReadings(w io.Writer, archive map[string]any, rd *bufio.Reader) (int, error) {
	n := 0
	types := map[string]int{} // of the readings past the list
	listed, past := newOtherFields(), newOtherFields()
	source := func(r map[string]any) string {
		s := object(r["source"])
		return string(core.Canonical([]any{s["system"], s["ref_input"]}))
	}
	for {
		line, err := rd.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			n++
			r, perr := partial(line)
			if perr != nil {
				return n, fmt.Errorf("reading %d of the importer is not a record: %w", n, perr)
			}
			if field := oddField(r); field != "" {
				return n, fmt.Errorf("reading %d of the importer has a %s of another form than a record's", n, field)
			}
			// Purging the record of the file must erase the file, and a
			// share of a reading must not carry it along.
			if _, has := r["blobs"]; has || object(r["value"])["blob"] != nil {
				return n, fmt.Errorf("reading %d of the importer names a file: only its first record keeps one", n)
			}
			if object(r["source"])["ref_input"] != nil && archive != nil && source(r) == source(archive) {
				return n, fmt.Errorf("reading %d of the importer has the source.ref_input of the file", n)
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

// oddField names a field that the review line reads and that has another
// form than a record's, or "". The line would leave such a field out.
func oddField(r map[string]any) string {
	if typ, ok := r["type"].(string); !ok || typ == "" {
		return "type"
	}
	if _, ok := r["value"].(map[string]any); !ok && r["value"] != nil {
		return "value"
	}
	times, ok := r["times"].(map[string]any)
	if !ok && r["times"] != nil {
		return "times"
	}
	observed, ok := times["observed"].(map[string]any)
	if !ok && times["observed"] != nil {
		return "times.observed"
	}
	for _, k := range []string{"start", "end", "precision"} {
		if v, has := observed[k]; has {
			if _, ok := v.(string); !ok {
				return "times.observed." + k
			}
		}
	}
	return ""
}

// looksLike matches a text that a reader of the line could take for a
// number, a truth value, the words of the line itself or its next field.
var looksLike = regexp.MustCompile(`^[-+.]?\d|^(true|false|no value|not performed)$|^[{"]|\s\s|\s#|^\s|\s$|^$`)

// inLineText is a text in the review line: as it is, or quoted where it
// could pass for something else.
func inLineText(s string) string {
	if looksLike.MatchString(s) {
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
		v = inLineText(value["s"].(string))
	case value["b"] != nil:
		v = fmt.Sprint(value["b"])
	default:
		c, _ := ctx["lab_comment"].(string)
		if c = strings.ToLower(c); strings.HasPrefix(c, "test not performed") || strings.HasPrefix(c, "not performed") {
			v = "not performed"
		}
	}
	if u, ok := value["unit"].(string); ok && u != "" {
		v += " " + unitText(u)
	}
	if f, ok := ctx["flag"].(string); ok && f != "" {
		v += "  " + inLineText(f)
	}
	if note, ok := ctx["note"].(string); ok && note != "" {
		v += "  # " + note
	}
	typ, _ := r["type"].(string)
	return reviewWhen(object(r["times"])["observed"]) + "  " + typ + "  " + v
}

// unitText is a unit in the review line. A unit holds no space, so one that
// does could pass for a flag or a note.
func unitText(u string) string {
	if strings.ContainsAny(u, " \t\"") {
		return quote(u)
	}
	return u
}

var sha256Text = regexp.MustCompile(`^[0-9a-f]{64}$`)

// wholeDay is a time that a day, a month or a year stands for in full:
// midnight, in an offset that some place has.
var wholeDay = regexp.MustCompile(`T00:00:00(\.0+)?(Z|[+-](0\d|1[0-3]):[0-5]\d|[+-]14:00)$`)

// reviewWhen is the time as ls shows it. A start that says more than its
// precision shows whole, and so does the end of an interval.
func reviewWhen(v any) string {
	observed := object(v)
	if observed == nil {
		return "-"
	}
	when := whenText(&core.Record{Observed: observed})
	start, _ := observed["start"].(string)
	first := map[any]string{"year": "-01-01T", "month": "-01T", "day": "T"}[observed["precision"]]
	if first != "" && (!wholeDay.MatchString(start) || !strings.HasPrefix(start[len(when):], first)) {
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

func newOtherFields() *otherFields { return &otherFields{fields: map[string]*otherField{}} }

// add takes the fields of one record. shown says that the record has a line
// of its own, which shows its value, time, flag and note.
func (o *otherFields) add(r map[string]any, shown bool) {
	ctx := object(r["context"])
	inLine := func(path string, v any) bool {
		_, text := v.(string)
		switch path {
		case "type", "source.ref_input", "source.ref":
			return true // counted by type; and the names that bean dedupes by
		case "times.observed":
			return v == nil // no time, which every record says
		case "value", "times.observed.start", "times.observed.end", "times.observed.precision":
			return shown
		case "context.flag", "context.note":
			return shown && text
		case "context.sha256", "context.file_sha256", "context.report_sha256":
			// The importer's name for the file. It can say nothing else.
			sum, _ := v.(string)
			return sha256Text.MatchString(sum)
		case "context.raw_value":
			n, number := object(r["value"])["n"].(float64)
			raw, _ := ctx["raw_value"].(string)
			return shown && number && core.SameDecimal(raw, n)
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
func reviewArchive(w io.Writer, r map[string]any) {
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
	o := newOtherFields()
	o.add(rest, false)
	o.print(w, "  Its record also holds:")
}
