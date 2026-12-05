package core

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testTerms(t *testing.T) PermitTerms {
	return PermitTerms{Label: "Ana", Address: "age1" + strings.Repeat("q", 58), Types: []string{"lab.*"}, Since: "2026-12-01T00:00:00Z", Out: t.TempDir()}
}

// TestPermitTagIsNoRecordSignature: a tag never verifies as the signature
// of a record, and no record's signature verifies as a tag. Each signs the
// SHA-256 of other bytes: a tag's begin with a fixed word, and a record's
// with "{".
func TestPermitTagIsNoRecordSignature(t *testing.T) {
	ed := NewEd25519Signer(bytes.Repeat([]byte{7}, 32))
	k1, err := NewSecp256k1Signer(bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatal(err)
	}
	for _, sg := range []Signer{ed, k1} {
		obj := map[string]any{"v": 0.0, "type": "note", "author": sg.Public(), "kid": sg.Public(), "value": "x"}
		body := Canonical(obj)
		id, _, err := SignRecord(obj, sg)
		if err != nil {
			t.Fatal(err)
		}
		sig, _ := obj["sig"].(string)
		if Verify(sg.Public(), id, sig) != nil {
			t.Fatal("the record's signature does not verify")
		}
		// The record's signature is no tag over its own bytes, or over its id.
		if verifyPermitTag(sg.Public(), body, sig) == nil || verifyPermitTag(sg.Public(), []byte(id), sig) == nil {
			t.Errorf("%s: a record's signature verifies as a tag", sg.Public())
		}
		// A tag over the record's bytes is no signature of the record.
		tag, err := signPermitTag(sg, body)
		if err != nil {
			t.Fatal(err)
		}
		if Verify(sg.Public(), id, tag) == nil {
			t.Errorf("%s: a tag verifies as a record's signature", sg.Public())
		}
		if verifyPermitTag(sg.Public(), body, tag) != nil {
			t.Errorf("%s: a tag does not verify as a tag", sg.Public())
		}
	}
}

// TestParsePermitStrict: a file reads only in its one form.
func TestParsePermitStrict(t *testing.T) {
	s, _ := initStore(t)
	terms := testTerms(t)
	series := NewSeries()
	if _, err := s.AddPermitTerms(series, "", terms, false); err != nil {
		t.Fatal(err)
	}
	path := s.permitPath(series)
	good, _ := os.ReadFile(path)
	if p := s.ReadPermit(series); !p.InForce() || p.Terms.Label != "Ana" {
		t.Fatalf("the permission: %+v", p)
	}
	line := strings.TrimSuffix(string(good), "\n")
	// retag gives a changed line of terms a tag that holds: so each case
	// below fails by its form, and not by its tag.
	local, err := s.ReadLocal()
	if err != nil {
		t.Fatal(err)
	}
	retag := func(text string) string {
		var out []byte
		for _, l := range strings.SplitAfter(text, "\n") {
			if f := strings.Split(strings.TrimSuffix(l, "\n"), "\t"); f[0] == "terms" && len(f) == 4 {
				body := strings.Join(f[:3], "\t")
				tag, err := signPermitTag(local.Signer, tagged(series, out, body))
				if err != nil {
					t.Fatal(err)
				}
				l = body + "\t" + tag + l[len(strings.TrimSuffix(l, "\n")):]
			}
			out = append(out, l...)
		}
		return string(out)
	}
	if retag(string(good)) != string(good) {
		t.Fatal("retag changes a good file")
	}
	for name, data := range map[string]string{
		"empty":                   "",
		"no line end":             line,
		"a line end of CRLF":      line + "\r\n",
		"a stop first":            "stop\t2026-12-03T00:00:00Z\n" + string(good),
		"a member more":           strings.Replace(string(good), `"label"`, `"extra":1,"label"`, 1),
		"not canonical":           strings.Replace(string(good), `{"address"`, `{ "address"`, 1),
		"a type of * alone":       strings.Replace(string(good), `"lab.*"`, `"*"`, 1),
		"a relative folder":       strings.Replace(string(good), `"out":"/`, `"out":"`, 1),
		"a folder not clean":      strings.Replace(string(good), `"out":"/`, `"out":"/x/../`, 1),
		"a label of peer":         strings.Replace(string(good), `"label":"Ana"`, `"label":"peer Ana"`, 1),
		"an address in caps":      strings.Replace(string(good), `"address":"age1`, `"address":"AGE1`, 1),
		"no type":                 strings.Replace(string(good), `["lab.*"]`, `[]`, 1),
		"a type twice":            strings.Replace(string(good), `["lab.*"]`, `["lab.*","lab.*"]`, 1),
		"a start that is no time": strings.Replace(string(good), `"since":"2026-12-01T00:00:00Z"`, `"since":"2026-12-01"`, 1),
		"a time with zone":        strings.Replace(string(good), "Z\t{", "+00:00\t{", 1),
		"an empty tag":            line[:strings.LastIndexByte(line, '\t')+1] + "\n",
		"no tag":                  line[:strings.LastIndexByte(line, '\t')] + "\n",
		"a stop with a tag":       string(good) + "stop\t2026-12-03T00:00:00Z\tx\n",
	} {
		// A case of the tag's own form keeps the tag as it is.
		if !strings.Contains(name, "tag") && !strings.Contains(name, "CRLF") {
			data = retag(data)
		}
		os.WriteFile(path, []byte(data), 0o600)
		if p := s.ReadPermit(series); p.InForce() {
			t.Errorf("%s: in force", name)
		}
	}
	// A link in the place of the file is not read.
	other := filepath.Join(t.TempDir(), "f")
	os.WriteFile(other, good, 0o600)
	os.Remove(path)
	os.Symlink(other, path)
	if p := s.ReadPermit(series); p.InForce() {
		t.Error("a link is read")
	}
	os.Remove(path)
	os.WriteFile(path, good, 0o600)
	// Terms that changed since the person saw them: nothing is written.
	if _, err := s.AddPermitTerms(series, "not the last line", terms, false); !errors.Is(err, ErrPermitChanged) {
		t.Errorf("a stale last line: %v", err)
	}
	if _, err := s.AddPermitTerms(series, "", terms, false); !errors.Is(err, ErrPermitChanged) {
		t.Errorf("a new series that is there: %v", err)
	}
	if data, _ := os.ReadFile(path); !bytes.Equal(data, good) {
		t.Error("a refused write changed the file")
	}
	if _, err := s.AddPermitTerms(series, line, terms, false); err != nil {
		t.Errorf("the last line as it is: %v", err)
	}
	// An older line of terms, copied again to the end, does not pass its
	// tag: each tag covers the bytes before its line.
	two, _ := os.ReadFile(path)
	os.WriteFile(path, append(append([]byte{}, two...), good...), 0o600)
	if p := s.ReadPermit(series); p.InForce() {
		t.Error("an older line of terms, copied again, is in force")
	}
	os.WriteFile(path, two, 0o600)
	// An earlier line that an editor changed while the person decided: the
	// last line is the same, and bean does not sign over the change.
	cur, _ := os.ReadFile(path)
	two2 := strings.SplitAfter(string(cur), "\n")
	edited := strings.Replace(two2[0], `"label":"Ana"`, `"label":"Ann"`, 1) + strings.Join(two2[1:], "")
	os.WriteFile(path, []byte(edited), 0o600)
	lastNow := s.ReadPermit(series).Last
	if _, err := s.AddPermitTerms(series, lastNow, terms, false); !errors.Is(err, ErrPermitChanged) {
		t.Errorf("an earlier line changed: %v", err)
	}
	// Under the lock, the same file whose tag fails now is no permission in
	// force, and bean says so.
	f0, _ := os.CreateTemp(t.TempDir(), "p")
	if err := s.FinishPermitShare(series, lastNow, func(*Loaded) error { return nil }, func() {}, "sha256:"+strings.Repeat("0", 64), nil, f0, nil, filepath.Join(t.TempDir(), "x.bean")); err == nil || !strings.Contains(err.Error(), "not in force now") {
		t.Errorf("a share over a file whose tag fails: %v", err)
	}
	os.WriteFile(path, cur, 0o600)
	// One folder is one reader's: a new series in the folder of another is
	// refused under the lock.
	bob := terms
	bob.Label = "Bob"
	if _, err := s.AddPermitTerms(NewSeries(), "", bob, false); err == nil || !strings.Contains(err.Error(), "a folder of the permission of series") {
		t.Errorf("a second permission in one folder: %v", err)
	}
	// One label is one reader: a new series with a label that is there is
	// refused under the lock.
	if _, err := s.AddPermitTerms(NewSeries(), "", terms, false); err == nil || !strings.Contains(err.Error(), "has the label") {
		t.Errorf("a second file for one label: %v", err)
	}
}

// TestFinishPermitShare: the record goes into the log before the first
// byte goes into the file, and a file named .bean is always whole.
func TestFinishPermitShare(t *testing.T) {
	s, _ := initStore(t)
	terms := testTerms(t)
	series := NewSeries()
	if _, err := s.AddPermitTerms(series, "", terms, false); err != nil {
		t.Fatal(err)
	}
	last := s.ReadPermit(series).Last
	sign := func() (string, []byte) {
		id, data, err := s.SignPartial([]byte(`{"type":"share","value":{"n":0,"unit":"{record}"},"times":{"observed":null},"source":{"system":"bean-share","adapter":"t@1","ref":null},"context":{"records":[],"proof":[],"seal":"recipient","series":"` + series + `"}}`))
		if err != nil {
			t.Fatal(err)
		}
		return id, data
	}
	open := func(name string) *os.File {
		f, err := os.OpenFile(filepath.Join(terms.Out, name+".part"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	has := func(id string) bool {
		_, err := os.Stat(s.path(PathOf(id)))
		return err == nil
	}
	ok := func(*Loaded) error { return nil }
	// A check that refuses: no record, no file under its last name.
	id, data := sign()
	final := filepath.Join(terms.Out, "a.bean")
	f := open("a.bean")
	if err := s.FinishPermitShare(series, last, func(*Loaded) error { return errors.New("changed") }, func() {}, id, data, f, []byte("sealed"), final); err == nil || has(id) {
		t.Errorf("a refused check wrote: %v", err)
	}
	f.Close()
	os.Remove(f.Name())
	// A stale last line: no record.
	f = open("a.bean")
	if err := s.FinishPermitShare(series, "terms\told", ok, func() {}, id, data, f, []byte("sealed"), final); !errors.Is(err, ErrPermitChanged) || has(id) {
		t.Errorf("stale terms: %v", err)
	}
	f.Close()
	os.Remove(f.Name())
	// The bytes cannot be written: the record is in the log, and no file
	// has the last name.
	f = open("a.bean")
	f.Close()
	var after *PermitWriteError
	if err := s.FinishPermitShare(series, last, ok, func() {}, id, data, f, []byte("sealed"), final); !errors.As(err, &after) || !has(id) {
		t.Errorf("a write that fails: %v", err)
	}
	if _, err := os.Stat(final); err == nil {
		t.Error("a file that is not whole has the name .bean")
	}
	os.Remove(f.Name())
	// The way it goes: the record, the bytes, the name.
	id2, data2 := sign()
	final2 := filepath.Join(terms.Out, "b.bean")
	f = open("b.bean")
	if err := s.FinishPermitShare(series, last, ok, func() {}, id2, data2, f, []byte("sealed"), final2); err != nil || !has(id2) {
		t.Fatalf("a share: %v", err)
	}
	if got, _ := os.ReadFile(final2); string(got) != "sealed" {
		t.Errorf("the package holds %q", got)
	}
	if _, err := os.Stat(final2 + ".part"); err == nil {
		t.Error("the part is left")
	}
	// A file that someone put at the package's name is never taken for the
	// package: bean says that it did not write it, and replaces nothing.
	id3, data3 := sign()
	final3 := filepath.Join(terms.Out, "e3.bean")
	os.WriteFile(final3, []byte("planted"), 0o600)
	f = open("e3.bean")
	err := s.FinishPermitShare(series, last, ok, func() {}, id3, data3, f, []byte("sealed"), final3)
	if !errors.As(err, &after) || after.InPlace || !strings.Contains(err.Error(), "which bean did not write") {
		t.Errorf("a planted file at the package's name: %v", err)
	}
	if got, _ := os.ReadFile(final3); string(got) != "planted" {
		t.Errorf("the planted file was replaced: %q", got)
	}
	os.Remove(final3)
	os.Remove(final3 + ".part")
	// A stop: the series' package moves into stopped, and nothing else.
	os.WriteFile(filepath.Join(terms.Out, "c.bean"), []byte("x"), 0o600)
	res, err := s.StopPermit(series, func(*Loaded, []string) []string { return []string{"sha256:b"} })
	if err != nil || !res.Added || res.Moved != 1 {
		t.Fatalf("stop: %+v %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(terms.Out, "stopped", "b.bean")); err != nil {
		t.Error("the package is not in stopped")
	}
	if _, err := os.Stat(filepath.Join(terms.Out, "c.bean")); err != nil {
		t.Error("stop moved another file")
	}
	// A folder or a link of a package's name is no package: it stays.
	os.Mkdir(filepath.Join(terms.Out, "h.bean"), 0o700)
	os.Symlink(filepath.Join(terms.Out, "c.bean"), filepath.Join(terms.Out, "i.bean"))
	if res, err := s.StopPermit(series, func(*Loaded, []string) []string { return []string{"sha256:h", "sha256:i"} }); err != nil || res.Moved != 0 {
		t.Errorf("a folder or a link was moved: %+v %v", res, err)
	}
	// A file of the same name in stopped does not stop the move.
	os.MkdirAll(filepath.Join(terms.Out, "stopped"), 0o700)
	os.WriteFile(filepath.Join(terms.Out, "stopped", "e.bean"), []byte("y"), 0o600)
	os.WriteFile(filepath.Join(terms.Out, "e.bean"), []byte("z"), 0o600)
	os.WriteFile(filepath.Join(terms.Out, "g.bean"), []byte("w"), 0o600)
	res, err = s.StopPermit(series, func(*Loaded, []string) []string { return []string{"sha256:e", "sha256:g"} })
	if err != nil || res.Moved != 2 || res.Added {
		t.Errorf("a stop past a name that is there: %+v %v", res, err)
	}
	if got, _ := os.ReadFile(filepath.Join(terms.Out, "stopped", "e.bean.2")); string(got) != "z" {
		t.Errorf("the package is not under the next free name: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(terms.Out, "stopped", "e.bean")); string(got) != "y" {
		t.Error("a file in stopped was replaced")
	}
	// Terms that do not pass their tag, under a stop, are not shown as the
	// person's: the permission is unreadable.
	ppath := s.permitPath(series)
	pdata, _ := os.ReadFile(ppath)
	lines := strings.Split(strings.TrimSuffix(string(pdata), "\n"), "\n")
	forged := strings.Replace(lines[0], `"label":"Ana"`, `"label":"Eve"`, 1)
	os.WriteFile(ppath, []byte(strings.Join(append(lines, forged, lines[len(lines)-1]), "\n")+"\n"), 0o600)
	if p := s.ReadPermit(series); p.State() != "stopped" || !p.Unverified {
		t.Errorf("forged terms under a stop: %s %v", p.State(), p.Unverified)
	}
	os.WriteFile(ppath, pdata, 0o600)
	f = open("d.bean")
	if err := s.FinishPermitShare(series, s.ReadPermit(series).Last, ok, func() {}, id2, data2, f, []byte("sealed"), filepath.Join(terms.Out, "d.bean")); err == nil || !strings.Contains(err.Error(), "not in force now: it is stopped") {
		t.Errorf("a share under a stopped permission: %v", err)
	}
	f.Close()
}

func TestIsTypePattern(t *testing.T) {
	for p, want := range map[string]bool{strings.Repeat("a", 128) + "*": false, strings.Repeat("a", 127) + "*": true, "lab.*": true, "lab.ldl": true, "lab*": true, "*": false, "": false, "Lab.*": false, "lab.**": false, "lab..*": false, "*.x": false} {
		if IsTypePattern(p) != want {
			t.Errorf("%q: %v", p, !want)
		}
	}
}

// TestCheckPartialRefusesShare: the check of a line, as append judges it,
// refuses a share record. Only bean share signs one.
func TestCheckPartialRefusesShare(t *testing.T) {
	s, _ := initStore(t)
	line := []byte(`{"type":"share","value":{"n":0,"unit":"{record}"},"times":{"observed":null},"source":{"system":"bean-share","adapter":"t@1","ref":null},"context":{"records":[],"proof":[]}}`)
	if err := s.CheckPartial(line); err == nil || !strings.Contains(err.Error(), "only bean share writes a share record") {
		t.Errorf("CheckPartial of a share line: %v", err)
	}
	if _, _, err := s.SignPartial(line); err != nil {
		t.Errorf("SignPartial of a share line: %v", err)
	}
}

// TestPermitTypesCapped: terms with more patterns than bean reads back are
// refused before a line is written, so no make leaves a file that no longer
// reads.
func TestPermitTypesCapped(t *testing.T) {
	s, _ := initStore(t)
	terms := testTerms(t)
	terms.Types = nil
	for i := range MaxPermitTypes {
		terms.Types = append(terms.Types, "lab.t"+strings.Repeat("x", 100)+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	series := NewSeries()
	if _, err := s.AddPermitTerms(series, "", terms, false); err != nil {
		t.Fatalf("%d patterns: %v", MaxPermitTypes, err)
	}
	if p := s.ReadPermit(series); !p.InForce() {
		t.Fatalf("%d patterns do not read back: %+v", MaxPermitTypes, p)
	}
	terms.Types = append(terms.Types, "lab.one.more")
	if err := CheckTerms(terms); err == nil {
		t.Errorf("%d patterns pass CheckTerms", len(terms.Types))
	}
	if _, err := s.AddPermitTerms(NewSeries(), "", terms, false); err == nil {
		t.Errorf("%d patterns were written", len(terms.Types))
	}
}
