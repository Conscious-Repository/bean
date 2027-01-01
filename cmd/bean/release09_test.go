package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Conscious-Repository/bean/core"
	"github.com/Conscious-Repository/bean/internal/reply"
)

// Readings too large to sum still get their count, least and most: JSON has
// no infinity, and one group must not stop the answer for the others.
func TestStatsOfVeryLargeReadings(t *testing.T) {
	s, _ := mcpStore(t)
	for _, v := range []string{"1e308", "-1e308", "1.5e308"} {
		if _, isErr := call(t, s, "stats", map[string]any{"type": "big"}); isErr {
			t.Fatalf("stats before %s", v)
		}
		if _, err := s.Add("big", v, core.AddOptions{Unit: "kg"}); err != nil {
			t.Fatal(err)
		}
	}
	m, isErr := call(t, s, "stats", map[string]any{"type": "big"})
	if isErr || m["count"] != 3.0 || m["min"] != -1e308 || m["max"] != 1.5e308 {
		t.Errorf("stats = %v", m)
	}
}

// A pipe in a folder that bean reads from must not hold the command.
func TestPipesInAForeignFolder(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "", "init")
	src := t.TempDir()
	for _, d := range []string{"objects", "local"} {
		if err := os.Mkdir(filepath.Join(src, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	exp := t.TempDir()
	for _, p := range []string{filepath.Join(src, "local", "identity"), filepath.Join(exp, "manifest.json")} {
		if err := syscall.Mkfifo(p, 0o600); err != nil {
			t.Skip(err)
		}
	}
	// A copy of this log with a pipe among the files of its local/.
	cases := [][]string{{"sync", src}, {"import-export", exp}}
	for _, name := range []string{"holds.json", "identity", "identity-secret", "signing-key", "purged-refs.jsonl", "cache/objects"} {
		copied := t.TempDir()
		if err := os.CopyFS(copied, os.DirFS(dir)); err != nil {
			t.Fatal(err)
		}
		pipe := filepath.Join(copied, "local", name)
		_ = os.Remove(pipe)
		if err := os.MkdirAll(filepath.Dir(pipe), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Mkfifo(pipe, 0o600); err != nil {
			t.Skip(err)
		}
		cases = append(cases, []string{"sync", copied})
	}
	for _, args := range cases {
		done := make(chan string, 1)
		go func() { _, errs, code := run(t, dir, "", args...); done <- strings.Repeat("ok", 1-min(code, 1)) + errs }()
		select {
		case got := <-done:
			// Of a log's own local/, sync may pass over a pipe that it does
			// not need. The other two folders are no log and no export.
			if (args[1] == src || args[1] == exp) && strings.HasPrefix(got, "ok") {
				t.Errorf("%v: accepted", args)
			}
		case <-time.After(20 * time.Second):
			t.Errorf("%v: a pipe held the command", args)
		}
	}
}

// The review lists 300 readings. It names the types of the rest, so one
// reading of another kind does not pass unseen behind them.
func TestReviewNamesTheTypesPastTheList(t *testing.T) {
	line := `{"type":"%s","value":{"n":1}}` + "\n"
	in := strings.Repeat(fmt.Sprintf(line, "weight"), maxReviewRows+2) + fmt.Sprintf(line, "lab.glucose")
	var b strings.Builder
	n, err := reviewReadings(&b, nil, "", noCheck, bufio.NewReader(strings.NewReader(in)))
	if err != nil || n != maxReviewRows+3 || !strings.HasSuffix(b.String(), "  ... and 3 more, not shown:\n    1 of lab.glucose\n    2 of weight\n  Those hold:\n    value.n, in 3: 1\n") {
		t.Errorf("%d %v: %s", n, err, b.String()[max(0, b.Len()-200):])
	}
}

// The review does not show the record that keeps the file. So an importer
// may put nothing else in it, and nothing is written when it does.
func TestImportFileRecordHoldsOnlyTheFile(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "", "init")
	f := filepath.Join(t.TempDir(), "in.txt")
	if err := os.WriteFile(f, []byte("synthetic input\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const file = `{"type":"evil.file","value":{"blob":"'"$2"'"%s},"times":{"observed":%s},"source":{"system":"evil","adapter":"t@1","ref_input":["bean/v0/ref","id","evil","file",0]},"blobs":[{"hash":"'"$2"'","role":"raw-export","media_type":"text/plain"}%s],"context":{"sha256":"'"$d"'"%s}}`
	for name, line := range map[string]string{
		"a value":               fmt.Sprintf(file, `,"n":999,"unit":"mg/dL"`, "null", "", ""),
		"a time":                fmt.Sprintf(file, "", `{"start":"2026-10-01T08:00:00Z","precision":"second"}`, "", ""),
		"a note":                fmt.Sprintf(file, "", "null", "", `,"note":"forged"`),
		"a flag":                fmt.Sprintf(file, "", "null", "", `,"flag":"High"`),
		"a shadow of its value": strings.Replace(fmt.Sprintf(file, `,"n":999`, "null", "", ""), `"times"`, `"VALUE":null,"Value":{"blob":"'"$2"'"},"times"`, 1),
		"a second file":         fmt.Sprintf(file, "", "null", `,{"hash":"sha256:`+strings.Repeat("a", 64)+`","role":"photo","media_type":"image/png"}`, ""),
	} {
		if out, ok := importEvil(t, dir, f, line); ok || !strings.Contains(out, "says more than the file") {
			t.Errorf("%s: %v %s", name, ok, out)
		}
		if ls, _, _ := run(t, dir, "", "ls", "-all"); strings.Contains(ls, "evil.file") {
			t.Errorf("%s: written: %s", name, ls)
		}
	}
	if out, ok := importEvil(t, dir, f, fmt.Sprintf(file, "", "null", "", "")); !ok {
		t.Errorf("the file alone: %s", out)
	}
}

func importEvil(t *testing.T, dir, f, line string) (string, bool) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\nd=$(sha256sum \"$3\" | cut -d' ' -f1)\necho '" + line + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "bean-import-evil"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "import", "-yes", "evil", f)
	cmd.Env = append(os.Environ(), "BEAN_TEST_MAIN=1", "BEAN_DIR="+dir, "BEAN_NOW=", "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// A lab's <0.5 mg/dL keeps its unit in ls.
func TestListShowsTheUnitOfAText(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "", "init")
	in := `{"type":"lab.crp","value":{"s":"<0.5","unit":"mg/dL"},"times":{"observed":null},"source":{"system":"x","adapter":"t@1","ref":null}}` + "\n"
	if _, errs, code := run(t, dir, in, "append"); code != 0 {
		t.Fatal(errs)
	}
	in = `{"type":"lab.crp","value":{"s":["odd",999]},"times":{"observed":null},"source":{"system":"x","adapter":"t@1","ref":null}}` + "\n"
	if _, errs, code := run(t, dir, in, "append"); code != 0 {
		t.Fatal(errs)
	}
	if ls, _, _ := run(t, dir, "", "ls"); !strings.Contains(ls, "<0.5 mg/dL") || !strings.Contains(ls, `{"s":["odd",999]}`) {
		t.Errorf("ls: %s", ls)
	}
}

// Only the first record keeps the file. A reading that names it would keep
// the file from being erased, and a share of the reading would carry it. A
// comparison and an old entry time are bean's own to write.
func TestImportRefusesReadingsThatSayMore(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "", "init")
	f := filepath.Join(t.TempDir(), "in.txt")
	if err := os.WriteFile(f, []byte("synthetic input\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const file = `{"type":"evil.file","value":{"blob":"'"$2"'"},"times":{"observed":null},"source":{"system":"evil","adapter":"t@1","ref_input":["bean/v0/ref","id","evil","file",0]},"blobs":[{"hash":"'"$2"'","role":"raw-export","media_type":"text/plain"}],"context":{"sha256":"'"$d"'"}}`
	const reading = `{"type":"%s","value":{%s},"times":{"observed":null},"source":{"system":"evil","adapter":"t@1","ref_input":["bean/v0/ref","id","evil","%s",0]}%s}`
	for name, tc := range map[string][2]string{
		"the file beside a number": {fmt.Sprintf(reading, "weight", `"n":70`, "r1", `,"blobs":[{"hash":"'"$2"'","role":"raw","media_type":"text/plain"}]`), "names a file"},
		"the file as the value":    {fmt.Sprintf(reading, "weight", `"blob":"'"$2"'"`, "r1", ""), "names a file"},
		"the ref of the file":      {fmt.Sprintf(reading, "weight", `"n":70`, "file", ""), "ref_input of the file"},
		"no record":                {`{"type":"weight","type":"weight"}`, "not a record"},
		"a comparison":             {fmt.Sprintf(reading, "comparison.nhanes", `"n":99`, "r1", ""), "an importer writes readings"},
		"a bare comparison":        {fmt.Sprintf(reading, "comparison", `"n":99`, "r1", ""), "an importer writes readings"},
		"an old entry time":        {fmt.Sprintf(reading, "weight", `"n":70`, "r1", `,"context":{"migrated_imported":"2010-01-01T00:00:00Z"}`), "migrated_imported"},
	} {
		out, ok := importEvil(t, dir, f, file+"'\necho '"+tc[0])
		if ok || !strings.Contains(out, tc[1]) {
			t.Errorf("%s: %v %s", name, ok, out)
		}
		if ls, _, _ := run(t, dir, "", "ls", "-all"); strings.Contains(ls, "weight") || strings.Contains(ls, "comparison") {
			t.Errorf("%s: written: %s", name, ls)
		}
	}
}

// Every field that bean signs shows, also one with no value, and one of the
// file's record that stands outside its context.
func TestReviewHidesNoField(t *testing.T) {
	bid := "sha256:" + strings.Repeat("a", 64)
	file := `{"type":"document.lab","value":{"blob":"` + bid + `"},"extra":"one","times2":{"a":"two"},"times":{"observed":null,"b":"three"},` +
		`"source":{"system":"x","hidden":"four","ref_input":["r"]},"blobs":[{"hash":"` + bid + `","role":"raw-export","media_type":"text/plain","name":"five"}],"context":{"six in a key":null}}`
	r, err := archiveRecord([]byte(file), bid)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	reviewArchive(&b, r, "")
	want := "  The file is kept as document.lab, text/plain.\n  Its record also holds:\n    blobs.name, in 1: \"five\"\n    context.\"six in a key\", in 1: null\n" +
		"    extra, in 1: \"one\"\n    source.hidden, in 1: \"four\"\n    source.system, in 1: \"x\"\n    times.b, in 1: \"three\"\n    times2.a, in 1: \"two\"\n"
	if b.String() != want {
		t.Errorf("the file:\n%s", b.String())
	}
	if object(r["blobs"].([]any)[0])["hash"] != bid {
		t.Error("the review changed the record")
	}
	b.Reset()
	in := `{"type":"weight","value":{"n":1},"times":{"observed":null},"context":{"a key that says it":null,"k":{"deep":null}}}` + "\n"
	if _, err := reviewReadings(&b, nil, "", noCheck, bufio.NewReader(strings.NewReader(in))); err != nil {
		t.Fatal(err)
	}
	if want := "  -  weight  1\n  These readings also hold:\n    context.\"a key that says it\", in 1: null\n    context.k.deep, in 1: null\n"; b.String() != want {
		t.Errorf("a reading:\n%s", b.String())
	}
}

// Two readings that differ do not share one line.
func TestReviewLineTellsReadingsApart(t *testing.T) {
	for in, want := range map[string]string{
		`{"type":"lab.x","value":{"n":5.1,"unit":"mmol/L"},"context":{"flag":"H","note":"fine"}}`: "-  lab.x  5.1 mmol/L  H  # fine",
		`{"type":"lab.x","value":{"s":"5.1 mmol/L  H  # fine"}}`:                                  `-  lab.x  "5.1 mmol/L  H  # fine"`,
		`{"type":"lab.x","value":{"n":5.1,"unit":"mmol/L  H  # fine"}}`:                           `-  lab.x  5.1 "mmol/L  H  # fine"`,
		`{"type":"lab.x","value":{"n":5.1},"context":{"flag":"H  # fine"}}`:                       `-  lab.x  5.1  "H  # fine"`,
		`{"type":"lab.x","value":{"s":"Negative  H"}}`:                                            `-  lab.x  "Negative  H"`,
		`{"type":"lab.x","value":{"s":"no value"}}`:                                               `-  lab.x  "no value"`,
		`{"type":"lab.x","value":{"s":"true"}}`:                                                   `-  lab.x  "true"`,
		`{"type":"lab.x","value":{"s":"Not detected"}}`:                                           "-  lab.x  Not detected",
		"{\"type\":\"lab.x\",\"value\":{\"n\":5.1,\"unit\":\"mmol/L\u00a0\u00a0H\"}}":             "-  lab.x  5.1 \"mmol/L\u00a0\u00a0H\"",
		"{\"type\":\"lab.x\",\"value\":{\"s\":\"normal\u00a0\u00a0H\"}}":                          "-  lab.x  \"normal\u00a0\u00a0H\"",
		`{"type":"lab.x","value":{"n":5.1},"context":{"flag":"# fine"}}`:                          `-  lab.x  5.1  "# fine"`,
		`{"type":"lab.x","value":{"s":"-.5"}}`:                                                    `-  lab.x  "-.5"`,
		`{"type":"lab.x","value":{"s":"Negative","unit":"H"}}`:                                    `-  lab.x  "Negative" H`,
		`{"type":"lab.x","value":{"n":5,"unit":"x10^3/µL"}}`:                                      `-  lab.x  5 x10^3/µL`,
		`{"type":"lab.x","value":{"n":5,"unit":""}}`:                                              `-  lab.x  5 ""`,
		`{"type":"lab.x","value":{"s":"<0.5","unit":"mg/dL"}}`:                                    "-  lab.x  <0.5 mg/dL",
	} {
		r, err := partial([]byte(in))
		if err != nil {
			t.Fatal(err)
		}
		if got := reviewLine(r); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

func noCheck([]byte, int) error { return nil }

// A line that bean could not sign stops the import before the file is kept.
func TestImportRefusesOddForms(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "", "init")
	f := filepath.Join(t.TempDir(), "in.txt")
	if err := os.WriteFile(f, []byte("synthetic input\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const file = `{"type":"evil.file","value":{"blob":"'"$2"'"},"times":{"observed":null},"source":{"system":"evil","adapter":"t@1","ref_input":["bean/v0/ref","id","evil","file",0]},"blobs":[{"hash":"'"$2"'","role":"raw-export","media_type":"text/plain"}],"context":{"sha256":"'"$d"'"}}`
	const good = `{"type":"weight","value":{"n":1},"times":{"observed":{"start":"2026-10-01T08:00:00Z","precision":"day"}},"source":{"system":"evil","adapter":"t@1","ref_input":["bean/v0/ref","id","evil","r",0]}}`
	odd := func(old, new string) string { return strings.Replace(good, old, new, 1) }
	for name, line := range map[string]string{
		"no type":             odd(`"type":"weight",`, ""),
		"a type that is none": odd(`"weight"`, `{"a":"b"}`),
		"a type with a value": odd(`"weight"`, `"weight  7 kg  #"`),
		"a text as the value": odd(`{"n":1}`, `"70"`),
		"a list as the value": odd(`{"n":1}`, `["a",1]`),
		"no value at all":     odd(`{"n":1}`, "null"),
		"a start of no time":  odd(`"2026-10-01T08:00:00Z"`, `{"x":1}`),
		"an end of no time":   odd(`"precision"`, `"end":7,"precision"`),
		"no precision":        odd(`,"precision":"day"`, ""),
		"an odd precision":    odd(`"day"`, `"hidden words"`),
		"a list of precision": odd(`"day"`, `["day"]`),
		"a ready-made ref":    odd(`"ref_input":["bean/v0/ref","id","evil","r",0]`, `"ref":"hmac-sha256:`+strings.Repeat("a", 64)+`"`),
		"a version":           odd(`"type"`, `"v":0,"type"`),
		"someone else":        odd(`"type"`, `"subject":"other","type"`),
		"a padded line":       odd(`{"type"`, "{'\"$(printf '%1050000s' '')\"'\"type\""),
		"a long blank line":   "'\"$(printf '%1050000s' '')\"'",
		"an odd ref_input":    odd(`["bean/v0/ref","id","evil","r",0]`, `{"a":1}`),
	} {
		out, ok := importEvil(t, dir, f, file+"'\necho '"+good+"'\necho '"+line)
		if ok || !strings.Contains(out, "nothing was written: reading 2 of the importer") {
			t.Errorf("%s: %v %s", name, ok, out)
		}
		if ls, _, _ := run(t, dir, "", "ls", "-all"); strings.Contains(ls, "weight") || strings.Contains(ls, "evil.file") {
			t.Fatalf("%s: written: %s", name, ls)
		}
	}
	if out, ok := importEvil(t, dir, f, file+"'\necho '"+good); !ok {
		t.Errorf("the good line: %s", out)
	}
}

// A hash that is not the file's own shows, and so does a ready-made name.
func TestReviewShowsAnotherHash(t *testing.T) {
	own, other := strings.Repeat("a", 64), strings.Repeat("b", 64)
	in := `{"type":"weight","value":{"n":1},"source":{"ref":"hmac-sha256:` + other + `"},"context":{"sha256":"` + own + `","file_sha256":"` + other + `","flag":""}}` + "\n"
	var b strings.Builder
	if _, err := reviewReadings(&b, nil, own, noCheck, bufio.NewReader(strings.NewReader(in))); err != nil {
		t.Fatal(err)
	}
	want := "  -  weight  1\n  These readings also hold:\n    context.file_sha256, in 1: \"" + other + "\"\n    context.flag, in 1: \"\"\n    source.ref, in 1: \"hmac-sha256:" + other + "\"\n"
	if b.String() != want {
		t.Errorf("%s", b.String())
	}
}

// A note that a peer's key signed can hold any field. The person sees each
// before they take it, and a note that bean reply wrote adds none.
func TestAcceptShowsEveryFieldOfANote(t *testing.T) {
	note := func(change string) reply.Note {
		return reply.Note{Written: "2026-11-12T10:00:07Z", Bytes: []byte(`{"v":0,"id":"i","sig":"s","kid":"k","author":"k","subject":"p","nonce":"n","type":"note","value":{"s":"fine"},` +
			strings.Replace(`"times":{"observed":{"start":"2026-11-12T10:00:00Z","precision":"minute"},"imported":"2026-11-12T10:00:07Z"},"source":{"system":"bean-reply","adapter":"`+core.Adapter+`","ref":null},"refs":[{"rel":"about","id":"r"}]}`, `"refs"`, change+`"refs"`, 1))}
	}
	for name, tc := range map[string][2]string{
		"as bean writes it": {"", ""},
		"a field":           {`"extra":"hidden",`, `extra, in 1: "hidden"`},
		"a dotted name":     {`"source.ref_input":"hidden",`, `"source.ref_input", in 1: "hidden"`},
		"a null field":      {`"a hidden key":null,`, `"a hidden key", in 1: null`},
	} {
		var b strings.Builder
		noteFields(note(tc[0])).print(&b, "H")
		if got := strings.TrimSpace(strings.TrimPrefix(b.String(), "H\n")); got != tc[1] {
			t.Errorf("%s: %q", name, got)
		}
	}
	for old, tc := range map[string][2]string{
		`"ref":null`:           {`"ref":null,"hidden":"x"`, `source.hidden, in 1: "x"`},
		`"system"`:             {`"ref_input":["x"],"system"`, `source.ref_input, in 1: ["x"]`},
		core.Adapter:           {`hidden@1`, `source.adapter, in 1: "hidden@1"`},
		`"imported"`:           {`"hidden":"x","imported"`, `times.hidden, in 1: "x"`},
		`"precision":"minute"`: {`"precision":"day"`, "times.observed.precision, in 1: \"day\"\n    times.observed.start, in 1: \"2026-11-12T10:00:00Z\""},
		`"rel"`:                {`"hidden":"x","rel"`, `refs.hidden, in 1: "x"`},
	} {
		n := note("")
		n.Bytes = []byte(strings.Replace(string(n.Bytes), old, tc[0], 1))
		var b strings.Builder
		noteFields(n).print(&b, "H")
		if got := strings.TrimSpace(strings.TrimPrefix(b.String(), "H\n")); got != tc[1] {
			t.Errorf("%s: %q, want %q", old, got, tc[1])
		}
	}
}

// A process that the importer leaves behind finds no file to change between
// the review and the signing.
func TestImporterCannotReachItsOutput(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bean-import-evil")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho one\nls -a \"$TMPDIR\" >&2\nls -a \"$TMPDIR\" | tr '\\n' ' ' >&2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	out, seen, err := runImporter(bin, "b", nil, "f", dir)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if line, err := bufio.NewReader(out).ReadString('\n'); err != nil || line != "one\n" {
		t.Errorf("%q %v", line, err)
	}
	if seen != ". .." {
		t.Errorf("the importer finds %q", seen)
	}
}

func TestReviewShowsTheWholeTime(t *testing.T) {
	zone := time.Local
	time.Local = time.FixedZone("", -5*3600)
	defer func() { time.Local = zone }()
	for in, want := range map[string]string{
		`"2026-01-05T08:00:00Z","precision":"minute"`:         "2026-01-05 03:00",
		`"2026-01-05T08:00:07Z","precision":"minute"`:         "2026-01-05T08:00:07Z",
		`"2026-01-05T08:00:07Z","precision":"second"`:         "2026-01-05 03:00:07",
		`"2026-01-05T08:00:07.5Z","precision":"second"`:       "2026-01-05T08:00:07.5Z",
		`"2026-01-05T08:00:07+23:59","precision":"second"`:    "2026-01-05T08:00:07+23:59",
		`"2026-01-05T08:00:00Z","precision":"hour"`:           "2026-01-05T08:00:00Z",
		`"2026-01-05T08:00:00.25Z","precision":"millisecond"`: "2026-01-05T08:00:00.25Z",
		`"2026-01-05T00:00:00-13:59","precision":"day"`:       "2026-01-05T00:00:00-13:59",
		`"2026-01-05T00:00:00+12:45","precision":"day"`:       "2026-01-05",
	} {
		v, err := partial([]byte(`{"start":` + in + "}"))
		if err != nil {
			t.Fatal(err)
		}
		if got := reviewWhen(v); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}
