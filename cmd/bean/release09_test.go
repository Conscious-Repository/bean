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
	n, err := reviewReadings(&b, nil, bufio.NewReader(strings.NewReader(in)))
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
