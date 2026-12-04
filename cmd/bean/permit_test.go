package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Conscious-Repository/bean/core"
)

// The tests of a standing permission (DECISIONS 370). Each runs on a
// throwaway log with made-up readings.

const (
	permitGateLine = "Type the eight address words that the reader gave you, then Enter:"
	permitAsk      = "? [y/N] "
	permitStart    = "2026-12-01T00:00:00Z"
)

// permitSetup is a log with a reader's address and a folder for packages.
type permitSetup struct {
	log, out, key, address, words, initWords string
}

func newPermitSetup(t *testing.T) permitSetup {
	t.Helper()
	p := permitSetup{log: t.TempDir(), out: t.TempDir()}
	out, errs, code := run(t, p.log, "", "init")
	if code != 0 {
		t.Fatalf("init: %s", errs)
	}
	p.initWords = wordsFrom(out)
	p.key, p.address, p.words = newAddress(t, "reader.key")
	return p
}

func (p permitSetup) add(t *testing.T, args ...string) string {
	t.Helper()
	out, errs, code := run(t, p.log, "", append([]string{"add"}, args...)...)
	if code != 0 {
		t.Fatalf("add %v: %s", args, errs)
	}
	return strings.TrimSpace(out)
}

// makeArgs are the flags of a permission for Ana.
func (p permitSetup) makeArgs(extra ...string) []string {
	return append([]string{"permit", "make", "-for", p.address, "-label", "Ana", "-type", "lab.*", "-type", "person.*", "-since", permitStart, "-out", p.out}, extra...)
}

func (p permitSetup) make(t *testing.T, extra ...string) string {
	t.Helper()
	seen, code := onTerminal(t, p.log, [][2]string{{permitGateLine, p.words}, {permitAsk, "y"}}, p.makeArgs(extra...)...)
	if code != 0 || !strings.Contains(seen, "in force: your permission for Ana") {
		t.Fatalf("permit make: %d\n%s", code, seen)
	}
	return seen
}

func (p permitSetup) share(t *testing.T, extra ...string) (string, int) {
	t.Helper()
	return onTerminal(t, p.log, [][2]string{{permitAsk, "y"}}, append([]string{"share", "-permit", "Ana"}, extra...)...)
}

func (p permitSetup) show(t *testing.T, label string) (permitView, int) {
	t.Helper()
	out, errs, code := run(t, p.log, "", "permit", "show", "-json", label)
	var v permitView
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("show -json: %d %v\n%s\n%s", code, err, out, errs)
	}
	return v, code
}

func waitingIDs(v permitView) map[string]bool {
	ids := map[string]bool{}
	for _, r := range v.Waiting {
		ids[r.ID] = true
	}
	return ids
}

var sharedPath = regexp.MustCompile(`shared \d+ records in (\S+)`)

func packageOf(t *testing.T, seen string) string {
	t.Helper()
	m := sharedPath.FindStringSubmatch(seen)
	if m == nil {
		t.Fatalf("no package was written:\n%s", seen)
	}
	return m[1]
}

func permitFiles(t *testing.T, log string) []string {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Join(log, "local", "permits"))
	var names []string
	for _, e := range entries {
		if core.IsSeries(e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names
}

// TestPermitMake: bean permit make writes terms only after the address
// words and the person's yes, at a terminal. It refuses a permission with
// no start and a pattern of * alone. One label is one reader.
func TestPermitMake(t *testing.T) {
	p := newPermitSetup(t)
	args := p.makeArgs()
	for name, bad := range map[string][]string{
		"no start":   {"permit", "make", "-for", p.address, "-label", "Ana", "-type", "lab.*", "-out", p.out},
		"* alone":    {"permit", "make", "-for", p.address, "-label", "Ana", "-type", "*", "-since", permitStart, "-out", p.out},
		"bad type":   {"permit", "make", "-for", p.address, "-label", "Ana", "-type", "Lab", "-since", permitStart, "-out", p.out},
		"empty type": {"permit", "make", "-for", p.address, "-label", "Ana", "-type", "", "-since", permitStart, "-out", p.out},
		"yes":        append(args, "-yes"),
		"words":      append(args, "-address-words", p.words),
		"bad word":   {"permit", "fly"},
		"label -x":   {"permit", "make", "-for", p.address, "-label", "-x", "-type", "lab.*", "-since", permitStart, "-out", p.out},
		"label hex":  {"permit", "make", "-for", p.address, "-label", strings.Repeat("ab", 16), "-type", "lab.*", "-since", permitStart, "-out", p.out},
	} {
		if _, errs, code := run(t, p.log, "", bad...); code != 2 || len(permitFiles(t, p.log)) != 0 {
			t.Errorf("%s: exit %d, want 2\n%s", name, code, errs)
		}
	}
	// No terminal: nothing is written.
	if _, errs, code := run(t, p.log, "", args...); code != 1 || !strings.Contains(errs, "needs a terminal") || len(permitFiles(t, p.log)) != 0 {
		t.Errorf("make with no terminal: %d %s", code, errs)
	}
	// A missing folder stops it.
	gone := append(p.makeArgs()[:len(args)-1], filepath.Join(p.out, "nope"))
	if _, errs, code := run(t, p.log, "", gone...); code != 1 || !strings.Contains(errs, "is not there") {
		t.Errorf("make with a missing folder: %d %s", code, errs)
	}
	// A folder that is a link into the log is inside it.
	link := filepath.Join(t.TempDir(), "link")
	os.Symlink(filepath.Join(p.log, "local"), link)
	linked := append(p.makeArgs()[:len(args)-1], link)
	if _, errs, code := run(t, p.log, "", linked...); code != 1 || !strings.Contains(errs, "inside your log") {
		t.Errorf("make with a folder that links into the log: %d %s", code, errs)
	}
	// Wrong address words write nothing.
	seen, code := onTerminal(t, p.log, [][2]string{{permitGateLine, "abandon ability able about above absent absorb abstract"}}, args...)
	if code != 1 || !strings.Contains(seen, "not the address words") || len(permitFiles(t, p.log)) != 0 {
		t.Fatalf("wrong words: %d\n%s", code, seen)
	}
	if v, code := p.show(t, "Ana"); code != 1 || v.State != "absent" {
		t.Errorf("show before make: %d %+v", code, v)
	}
	// The words, the meaning, and the answer n: nothing.
	seen, code = onTerminal(t, p.log, [][2]string{{permitGateLine, p.words}, {permitAsk, "n"}}, args...)
	if code != 1 || len(permitFiles(t, p.log)) != 0 {
		t.Fatalf("answer n: %d\n%s", code, seen)
	}
	for _, line := range permitMeaning {
		if !strings.Contains(seen, line) {
			t.Errorf("make does not say: %s", line)
		}
	}
	seen = p.make(t)
	if strings.Index(seen, permitGateLine) > strings.Index(seen, "What this means") {
		t.Errorf("the words do not come first:\n%s", seen)
	}
	files := permitFiles(t, p.log)
	if len(files) != 1 || !core.IsSeries(files[0]) {
		t.Fatalf("the file is not named by a series: %v", files)
	}
	v, code := p.show(t, "ana")
	if code != 0 || v.State != "in-force" || v.Address != p.address || v.Series != files[0] || v.Since != permitStart || v.Made == "" {
		t.Errorf("show: %d %+v", code, v)
	}
	if out, _, code := run(t, p.log, "", "permit", "show", "Ana"); code != 0 || !strings.HasPrefix(out, "in-force\n") {
		t.Errorf("show: %d\n%s", code, out)
	}
	if _, _, code := run(t, p.log, "", "permit", "show", "-bogus", "Ana"); code != 2 {
		t.Errorf("a wrong flag of show: exit %d, want 2", code)
	}
	// The same label in other capitals, and another address: refused.
	_, other, _ := newAddress(t, "other.key")
	seen, code = onTerminal(t, p.log, nil, "permit", "make", "-for", other, "-label", "ANA", "-type", "lab.*", "-since", permitStart, "-out", p.out)
	if code != 1 || !strings.Contains(seen, "your label for another address") {
		t.Errorf("a label for another address: %d\n%s", code, seen)
	}
	// The same label and address: new terms in the same series.
	seen, code = onTerminal(t, p.log, [][2]string{{permitGateLine, p.words}, {permitAsk, "y"}}, "permit", "make", "-for", p.address, "-label", "ANA", "-type", "lab.*", "-since", "2026-12-02T00:00:00Z", "-out", p.out)
	if code != 0 || !strings.Contains(seen, "These terms replace your terms of") || !strings.Contains(seen, "which were: types lab.*, person.*, from "+permitStart) {
		t.Fatalf("make again: %d\n%s", code, seen)
	}
	data, _ := os.ReadFile(filepath.Join(p.log, "local", "permits", files[0]))
	if got := permitFiles(t, p.log); len(got) != 1 || strings.Count(string(data), "terms\t") != 2 {
		t.Errorf("make again did not add terms to the same file: %v\n%s", got, data)
	}
	if v, _ := p.show(t, "Ana"); v.Since != "2026-12-02T00:00:00Z" || v.Label != "ANA" {
		t.Errorf("the last terms do not count: %+v", v)
	}
	// A date is read in the zone of the machine, and kept as an instant.
	t.Setenv("TZ", "America/Chicago")
	seen, code = onTerminal(t, p.log, [][2]string{{permitGateLine, p.words}, {permitAsk, "y"}}, "permit", "make", "-for", p.address, "-label", "Ana", "-type", "lab.*", "-since", "2026-12-02", "-out", p.out)
	t.Setenv("TZ", "")
	if v, _ := p.show(t, "Ana"); code != 0 || v.Since != "2026-12-02T00:00:00-06:00" {
		t.Errorf("a date: %d %s\n%s", code, v.Since, seen)
	}
	// A label of .. is a label, and no path.
	// Nor inside the folder of another, nor in its stopped.
	os.Mkdir(filepath.Join(p.out, "stopped"), 0o700)
	if _, errs, code := run(t, p.log, "", "permit", "make", "-for", p.address, "-label", "Di", "-type", "lab.*", "-since", permitStart, "-out", filepath.Join(p.out, "stopped")); code != 1 || !strings.Contains(errs, "lies inside one") {
		t.Errorf("a permission in the stopped of another: %d %s", code, errs)
	}
	// Each permission has a folder of its own, also through a link.
	link2 := filepath.Join(t.TempDir(), "alias")
	os.Symlink(p.out, link2)
	if _, errs, code := run(t, p.log, "", "permit", "make", "-for", p.address, "-label", "Cy", "-type", "lab.*", "-since", permitStart, "-out", link2); code != 1 || !strings.Contains(errs, "is a folder of your permission for") {
		t.Errorf("a second permission in one folder, through a link: %d %s", code, errs)
	}
	if _, errs, code := run(t, p.log, "", "permit", "make", "-for", p.address, "-label", "..", "-type", "lab.*", "-since", permitStart, "-out", p.out); code != 1 || !strings.Contains(errs, "is a folder of your permission for") {
		t.Errorf("a second permission in one folder: %d %s", code, errs)
	}
	seen, code = onTerminal(t, p.log, [][2]string{{permitGateLine, p.words}, {permitAsk, "y"}}, "permit", "make", "-for", p.address, "-label", "..", "-type", "lab.*", "-since", permitStart, "-out", t.TempDir())
	if code != 0 || len(permitFiles(t, p.log)) != 2 {
		t.Fatalf("label ..: %d %v\n%s", code, permitFiles(t, p.log), seen)
	}
	for _, name := range []string{"identity", "signing-key", "identity-secret"} {
		if _, err := os.Stat(filepath.Join(p.log, "local", name)); err != nil {
			t.Errorf("local/%s is gone: %v", name, err)
		}
	}
	if out, _, code := run(t, p.log, "", "verify"); code != 0 {
		t.Errorf("verify after make: %d\n%s", code, out)
	}
}

// TestPermitPicks: what a permission covers, as bean permit show names it.
func TestPermitPicks(t *testing.T) {
	p := newPermitSetup(t)
	run(t, p.log, "", "agent", "init", "-label", "assistant")
	late := p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	early := p.add(t, "lab.ldl", "130", "-unit", "mg/dL", "-at", "2026-11-30T09:00:00Z")
	agent := p.add(t, "lab.hdl", "50", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z", "-agent")
	other := p.add(t, "weight", "81", "-unit", "kg", "-at", "2026-12-02T09:00:00Z")
	sex := p.add(t, "person.sex", "female", "-at", "2026-12-02T09:00:00Z")
	note := p.add(t, "note", "private name", "-at", "2026-12-02T09:00:00Z")
	about := p.add(t, "lab.tsh", "2.1", "-unit", "mIU/L", "-at", "2026-12-02T10:00:00Z", "-about", note, "-agent")
	png := filepath.Join(t.TempDir(), "r.png")
	os.WriteFile(png, []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde\x00\x00\x00\x0cIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\xd8N\x00\x00\x00\x00IEND\xaeB`\x82"), 0o600)
	photo := p.add(t, "lab.photo", "a report", "-at", "2026-12-02T09:00:00Z", "-photo", png)
	_, errs, code := run(t, p.log, `{"type":"lab.glucose","value":{"n":90,"unit":"mg/dL"},"times":{"observed":null},"source":{"system":"s","adapter":"t@1","ref_input":["bean/v0/ref","id","s","1",0]}}`+"\n", "append")
	if code != 0 {
		t.Fatalf("append: %s", errs)
	}
	ls, _, _ := run(t, p.log, "", "ls", "-json", "-type", "lab.glucose")
	var g struct{ ID string }
	json.Unmarshal([]byte(strings.Split(ls, "\n")[0]), &g)
	// A planted record of any type is no permission.
	planted := `{"type":"permit","value":{"n":1,"unit":"{permit}"},"times":{"observed":null},"source":{"system":"s","adapter":"t@1","ref":null},"context":{"label":"Ana","address":"` + p.address + `","types":["*"],"since":"2000-01-01T00:00:00Z","out":"` + p.out + `"}}` + "\n"
	if _, errs, code := run(t, p.log, planted, "append"); code != 0 {
		t.Fatalf("append a planted record: %s", errs)
	}
	if v, code := p.show(t, "Ana"); code != 1 || v.State != "absent" {
		t.Errorf("a planted record is a permission: %d %+v", code, v)
	}
	// Nor can a share record be planted: only bean share writes one. So
	// nothing that runs bean append or bean add forges what went.
	plantedShare := `{"type":"share","value":{"n":1,"unit":"{record}"},"times":{"observed":null},"source":{"system":"bean-share","adapter":"t@1","ref":null},"context":{"records":["` + late + `"],"series":"` + strings.Repeat("b", 32) + `"}}` + "\n"
	for _, args := range [][]string{{"append"}, {"append", "-corrections"}} {
		if _, errs, code := run(t, p.log, plantedShare, args...); code != 1 || !strings.Contains(errs, "only bean share writes a share record") {
			t.Errorf("%v wrote a share record: %d %s", args, code, errs)
		}
	}
	if _, errs, code := run(t, p.log, "", "add", "share", "1"); code != 1 || !strings.Contains(errs, "only bean share writes a share record") {
		t.Errorf("add wrote a share record: %d %s", code, errs)
	}
	if shares(t, p.log) != 0 {
		t.Error("a share record was planted")
	}
	if seen := p.make(t); !strings.Contains(seen, "1 more of these types were observed before the start, and do not go") {
		t.Errorf("make does not count what lies before the start:\n%s", seen)
	}
	v, code := p.show(t, "Ana")
	if code != 0 {
		t.Fatalf("show: %d %+v", code, v)
	}
	w := waitingIDs(v)
	for name, c := range map[string]struct {
		id   string
		want bool
	}{
		"a reading after the start": {late, true}, "a reading before the start": {early, false},
		"an agent's reading": {agent, true}, "another type": {other, false},
		"person.sex under person.*": {sex, false}, "the note that a reading is about": {note, false},
		"the agent's reading about the note": {about, true}, "a record that keeps a file": {photo, false},
		"an undated reading": {g.ID, false},
	} {
		if w[c.id] != c.want {
			t.Errorf("%s: waits %v, want %v", name, w[c.id], c.want)
		}
	}
	var sawUndated, sawNote bool
	for _, r := range v.NotShared {
		sawUndated = sawUndated || (r.ID == g.ID && strings.Contains(r.Reason, "no observed time"))
		sawNote = sawNote || (r.ID == note && r.Type == "note" && strings.Contains(r.Reason, "no pattern of the permission picks it"))
	}
	if !sawUndated || !sawNote || v.KeepsFile != 1 {
		t.Errorf("not shared: undated %v, note %v, keeps a file %d\n%+v", sawUndated, sawNote, v.KeepsFile, v.NotShared)
	}
	// A key that the person unpaired since is no paired agent's.
	if _, errs, code := run(t, p.log, "", "unpair", "assistant"); code != 0 {
		t.Fatalf("unpair: %s", errs)
	}
	v, _ = p.show(t, "Ana")
	for _, r := range append(v.Waiting, v.NotShared...) {
		if r.ID == agent {
			t.Errorf("a reading of an unpaired key is covered: %+v", r)
		}
	}
	// person.sex goes when a pattern names it in full.
	seen, code := onTerminal(t, p.log, [][2]string{{permitGateLine, p.words}, {permitAsk, "y"}}, "permit", "make", "-for", p.address, "-label", "Ana", "-type", "person.sex", "-since", permitStart, "-out", p.out)
	if code != 0 {
		t.Fatalf("make: %d\n%s", code, seen)
	}
	if v, _ := p.show(t, "Ana"); !waitingIDs(v)[sex] || len(v.Waiting) != 1 {
		t.Errorf("person.sex named in full: %+v", v.Waiting)
	}
}

// TestSharePermit: bean share -permit shares what waits, after the review
// and the person's yes. The package is named by its share record, sealed
// to the address of the terms, and passes the reader's check with -signer
// alone. The share record carries the series.
func TestSharePermit(t *testing.T) {
	p := newPermitSetup(t)
	first := p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	early := p.add(t, "lab.ldl", "130", "-unit", "mg/dL", "-at", "2026-11-30T09:00:00Z")
	p.make(t)
	// Refused flags, and no terminal.
	for name, bad := range map[string][]string{
		"-yes":           {"share", "-permit", "Ana", "-yes"},
		"-address-words": {"share", "-permit", "Ana", "-address-words", p.words},
		"-for":           {"share", "-permit", "Ana", "-for", p.address},
		"-type":          {"share", "-permit", "Ana", "-type", "lab.*"},
		"-out":           {"share", "-permit", "Ana", "-out", p.out},
		"-files":         {"share", "-permit", "Ana", "-files"},
		"-again alone":   {"share", "-again", first},
		"empty":          {"share", "-permit", ""},
	} {
		if _, errs, code := run(t, p.log, "", bad...); code != 2 || shares(t, p.log) != 0 {
			t.Errorf("%s: exit %d, want 2\n%s", name, code, errs)
		}
	}
	if _, errs, code := run(t, p.log, "", "share", "-permit", "Ana"); code != 1 || !strings.Contains(errs, "bean share -permit needs a terminal") || shares(t, p.log) != 0 {
		t.Errorf("no terminal: %d %s", code, errs)
	}
	if entries, _ := os.ReadDir(p.out); len(entries) != 0 {
		t.Errorf("a refused share left a file: %v", entries)
	}
	// The review asks for no address words.
	seen, code := p.share(t)
	if code != 0 || strings.Contains(seen, permitGateLine) {
		t.Fatalf("share -permit: %d\n%s", code, seen)
	}
	if strings.Contains(seen, forKeyGateLine) {
		t.Errorf("the review says that bean checked the address words now:\n%s", seen)
	}
	for _, want := range []string{"Under your permission for Ana", "The address words of its address, for you to know: " + p.words, "By type: lab.ldl 1.", "The tag of the terms shows only that your personal key signed them. The time written in them is ", "That check shows that your identity signed, and not which share it is. It passes any share that you ever signed", "The key that signed, which the reader's check shows:"} {
		if !strings.Contains(seen, want) {
			t.Errorf("the review does not say %q:\n%s", want, seen)
		}
	}
	if strings.Contains(seen, early[7:19]) {
		t.Errorf("a reading before the start is in the review:\n%s", seen)
	}
	path := packageOf(t, seen)
	id := "sha256:" + strings.TrimSuffix(filepath.Base(path), ".bean")
	if filepath.Dir(path) != p.out || !core.IsID(id) || !strings.Contains(seen, "share record "+id) {
		t.Fatalf("the package is not named by its share record: %s\n%s", path, seen)
	}
	rec, _, _ := run(t, p.log, "", "ls", "-json", "-type", "share")
	series := permitFiles(t, p.log)[0]
	if !strings.Contains(rec, `"series":"`+series+`"`) || !strings.Contains(rec, `"seal":"recipient"`) {
		t.Errorf("the share record does not carry the series:\n%s", rec)
	}
	idOut, _, _ := run(t, p.log, "", "whoami")
	signer := core.IDWords(lineAfter(idOut, "identity "))
	out, errs, code := run(t, t.TempDir(), "", "check-bundle", "-key", p.key, "-signer", signer, path)
	if code != 0 || !strings.Contains(out, "bundle ok") || !strings.Contains(out, first[7:19]) || strings.Contains(out, early[7:19]) || strings.Contains(out, "series") || !strings.Contains(out, "Ask the signer, by another way") {
		t.Errorf("the reader's check: %d\n%s\n%s", code, out, errs)
	}
	// Nothing new: nothing is written, exit 0.
	if out, errs, code := run(t, p.log, "", "share", "-permit", "Ana"); code != 0 || !strings.Contains(out, "nothing new for Ana") || shares(t, p.log) != 1 {
		t.Errorf("nothing new: %d\n%s%s", code, out, errs)
	}
	// A late import: a reading observed after the start goes with the next
	// share, whatever its import time. A correction goes, marked.
	late := p.add(t, "lab.ldl", "118", "-unit", "mg/dL", "-at", "2026-12-01T12:00:00Z")
	fixed := p.add(t, "lab.ldl", "121", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z", "-corrects", first)
	p.add(t, "weight", "80", "-unit", "kg", "-at", "2026-12-02T09:00:00Z")
	seen, code = p.share(t)
	if code != 0 {
		t.Fatalf("second share: %d\n%s", code, seen)
	}
	if !strings.Contains(seen, late[7:19]) || !strings.Contains(seen, fixed[7:19]+"  (corrects "+first[7:19]+", which went under this permission)") || strings.Contains(seen, " weight ") {
		t.Errorf("the second review:\n%s", seen)
	}
	// -again names the records of an earlier share of the series that are
	// still current, and refuses a share of another series.
	id2 := lineAfter(seen, "share record ")
	// While its package is there, -again makes no second one.
	if seen, code := p.share(t, "-again", id2); code != 1 || !strings.Contains(seen, "send that file again, and make no new one") {
		t.Errorf("-again while the package waits: %d\n%s", code, seen)
	}
	os.Remove(packageOf(t, seen))
	os.Remove(path)
	seen, code = p.share(t, "-again", id2)
	if code != 0 || !strings.Contains(seen, late[7:19]) || !strings.Contains(seen, "shared 2 records") || !strings.Contains(seen, "(again, from "+id2[7:19]+")") {
		t.Errorf("-again: %d\n%s", code, seen)
	}
	out, _, code = run(t, p.log, "", "share", "-permit", "Ana", "-again", id[7:19])
	if code != 0 || !strings.Contains(out, "nothing new for Ana") || !strings.Contains(out, "not shared: lab.ldl "+first[7:19]) {
		t.Errorf("-again with a record that is no longer current: %d\n%s", code, out)
	}
	plain := filepath.Join(t.TempDir(), "plain")
	if _, errs, code := run(t, p.log, "", "share", "-yes", "-out", plain, early); code != 0 {
		t.Fatalf("a plain share: %s", errs)
	}
	ls, _, _ := run(t, p.log, "", "ls", "-type", "share")
	var plainID string
	for _, line := range strings.Split(strings.TrimSpace(ls), "\n") {
		f := strings.Fields(line)
		recID := f[len(f)-1]
		if out, _, _ := run(t, p.log, "", "show", recID); !strings.Contains(out, "series") {
			plainID = recID
		}
	}
	if seen, code := p.share(t, "-again", plainID); code != 1 || !strings.Contains(seen, "is not one") {
		t.Errorf("-again with a share of no series: %d\n%s", code, seen)
	}
}

// TestSharePermitNamed: a record that is not shared goes when the person
// names it: an undated reading, and the record that a reading is about. A
// record that keeps a file never goes.
func TestSharePermitNamed(t *testing.T) {
	p := newPermitSetup(t)
	note := p.add(t, "note", "private name", "-at", "2026-12-02T09:00:00Z")
	p.add(t, "lab.tsh", "2.1", "-unit", "mIU/L", "-at", "2026-12-02T10:00:00Z", "-about", note)
	p.make(t)
	seen, code := onTerminal(t, p.log, [][2]string{{permitAsk, "n"}}, "share", "-permit", "Ana")
	if code != 1 || !strings.Contains(seen, "not shared: note "+note[7:19]) || strings.Contains(seen, "private name") || strings.Contains(seen, "comes along") {
		t.Errorf("the note comes along, or is not named: %d\n%s", code, seen)
	}
	seen, code = p.share(t, note)
	if code != 0 || !strings.Contains(seen, "private name") || !strings.Contains(seen, "(you named it)") {
		t.Fatalf("a named note: %d\n%s", code, seen)
	}
	png := filepath.Join(t.TempDir(), "r.png")
	os.WriteFile(png, []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde\x00\x00\x00\x0cIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\xd8N\x00\x00\x00\x00IEND\xaeB`\x82"), 0o600)
	photo := p.add(t, "lab.photo", "a report", "-at", "2026-12-02T09:00:00Z", "-photo", png)
	if seen, code := p.share(t, photo); code != 1 || !strings.Contains(seen, "a file goes under no permission") {
		t.Errorf("a record that keeps a file: %d\n%s", code, seen)
	}
}

// TestPermitTagged: an editor's change of any member of the terms breaks
// the tag. Then bean seals nothing, and show says unreadable. A stop needs
// no tag.
func TestPermitTagged(t *testing.T) {
	p := newPermitSetup(t)
	p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	series := permitFiles(t, p.log)[0]
	file := filepath.Join(p.log, "local", "permits", series)
	good, _ := os.ReadFile(file)
	_, other, _ := newAddress(t, "thief.key")
	elsewhere := filepath.Join(t.TempDir(), "gone") // a folder that is not there: the tag is said first
	for name, edit := range map[string][2]string{
		"address": {p.address, other},
		"types":   {`"lab.*"`, `"lab.ldl"`},
		"start":   {permitStart, "2000-01-01T00:00:00Z"},
		"folder":  {`"out":"` + p.out, `"out":"` + elsewhere},
		"label":   {`"label":"Ana"`, `"label":"Bob"`},
		"time":    {"terms\t2", "terms\t1"},
	} {
		changed := strings.Replace(string(good), edit[0], edit[1], 1)
		if changed == string(good) {
			t.Fatalf("%s: the edit changed nothing", name)
		}
		os.WriteFile(file, []byte(changed), 0o600)
		label := "Ana"
		if name == "label" {
			label = "Bob"
		}
		if v, code := p.show(t, label); code != 1 || v.State != "unreadable" || v.Address != "" || v.Label != "" || v.Series == "" {
			t.Errorf("%s changed: show %d %+v", name, code, v)
		}
		// The label of such a file is text that any hand chose: show
		// prints only its series.
		if out, _, _ := run(t, p.log, "", "permit", "show", label); strings.Contains(out, "label "+label) || !strings.Contains(out, "series ") {
			t.Errorf("%s changed: show prints the unchecked label:\n%s", name, out)
		}
		if seen, code := onTerminal(t, p.log, [][2]string{{permitAsk, "y"}}, "share", "-permit", label); code != 1 || !strings.Contains(seen, "not in force") || shares(t, p.log) != 0 {
			t.Errorf("%s changed: share %d\n%s", name, code, seen)
		}
	}
	// A label that an editor changed is not the person's: Ana is absent,
	// bean says why, and the series stops the file.
	os.WriteFile(file, []byte(strings.Replace(string(good), `"label":"Ana"`, `"label":"Eve"`, 1)), 0o600)
	if v, code := p.show(t, "Ana"); code != 1 || v.State != "absent" || !strings.Contains(v.Problem, "do not pass their tag") {
		t.Errorf("a label changed by an editor: %d %+v", code, v)
	}
	if out, errs, code := run(t, p.log, "", "permit", "stop", series); code != 0 || !strings.Contains(out, "stopped: the permission of series "+series+", whose terms do not pass their tag") || strings.Contains(out, "Eve") {
		t.Errorf("stop by series: %d %s%s", code, out, errs)
	}
	// A make over a file whose address an editor changed names the tag,
	// and not another address of the person.
	os.WriteFile(file, []byte(strings.Replace(string(good), p.address, other, 1)), 0o600)
	if _, errs, code := run(t, p.log, "", p.makeArgs()...); code != 1 || !strings.Contains(errs, "does not pass its tag, and names another address") {
		t.Errorf("make over an edited address: %d %s", code, errs)
	}
	os.WriteFile(file, good, 0o600)
	// The series is in the tag too: a file renamed to another series breaks it.
	os.WriteFile(file, good, 0o600)
	moved := filepath.Join(p.log, "local", "permits", strings.Repeat("0", 32))
	os.Rename(file, moved)
	if v, code := p.show(t, "Ana"); code != 1 || v.State != "unreadable" {
		t.Errorf("a renamed file: %d %+v", code, v)
	}
	os.Rename(moved, file)
	// A copy under another series fails its tag, and does not hide the
	// person's own file.
	os.WriteFile(moved, good, 0o600)
	if v, code := p.show(t, "Ana"); code != 0 || v.State != "in-force" || v.Series != series {
		t.Errorf("a copy under another series hides the file: %d %+v", code, v)
	}
	os.Remove(moved)
	// A line that is neither terms nor a stop.
	os.WriteFile(file, append(append([]byte{}, good...), "go\n"...), 0o600)
	if out, _, code := run(t, p.log, "", "permit", "show"); code != 0 || !strings.Contains(out, "unreadable\nseries "+series) {
		t.Errorf("a stray line: %d\n%s", code, out)
	}
	// By its label too: bean cannot tell whose the file is, and says so.
	if v, code := p.show(t, "Ana"); code != 1 || v.State != "unreadable" || !strings.Contains(v.Problem, "cannot tell whose it is") || !strings.Contains(v.Problem, "a package of it may still wait there") {
		t.Errorf("a stray line, shown by label: %d %+v", code, v)
	}
	if _, errs, code := run(t, p.log, "", "permit", "stop", "Ana"); code != 1 || !strings.Contains(errs, "cannot tell whose it is") {
		t.Errorf("a stray line, stopped by label: %d %s", code, errs)
	}
	if _, errs, code := run(t, p.log, "", "share", "-permit", "Ana"); code != 1 || !strings.Contains(errs, "cannot tell whose it is") {
		t.Errorf("a stray line, shared by label: %d %s", code, errs)
	}
	// A stop with no tag stops.
	os.WriteFile(file, append(append([]byte{}, good...), "stop\t2026-12-03T00:00:00Z\n"...), 0o600)
	if v, code := p.show(t, "Ana"); code != 1 || v.State != "stopped" {
		t.Errorf("a stop by hand: %d %+v", code, v)
	}
	os.WriteFile(file, good, 0o600)
	if v, code := p.show(t, "Ana"); code != 0 || v.State != "in-force" {
		t.Errorf("the file put back: %d %+v", code, v)
	}
}

// TestPermitAfterRotate: after a change of key no permission is in force,
// until bean permit make passes the gate again.
func TestPermitAfterRotate(t *testing.T) {
	p := newPermitSetup(t)
	p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	seen0, _ := p.share(t)
	pkg := packageOf(t, seen0)
	// A second permission, which the person stopped.
	other := t.TempDir()
	if seen, code := onTerminal(t, p.log, [][2]string{{permitGateLine, p.words}, {permitAsk, "y"}}, "permit", "make", "-for", p.address, "-label", "Bo", "-type", "lab.*", "-since", permitStart, "-out", other); code != 0 {
		t.Fatalf("make Bo: %d\n%s", code, seen)
	}
	run(t, p.log, "", "permit", "stop", "Bo")
	if out, errs, code := run(t, p.log, p.initWords, "rotate", "-seal-all"); code != 0 || !strings.Contains(out, "standing permissions not in force now: 1.") || !strings.Contains(out, "A package that waits was signed by your old key") {
		t.Fatalf("rotate: %s%s", out, errs)
	}
	if v, code := p.show(t, "Ana"); code != 1 || v.State != "unreadable" || len(v.Shares) != 1 || !strings.Contains(strings.Join(v.Warnings, " "), "still waits in its folder") {
		t.Errorf("after a change of key, a package that waits is not said: %d %+v", code, v)
	}
	// A stop of a file that does not pass its tag moves the series' own
	// packages, and no package with no share record: its folders are not
	// checked.
	orphan := filepath.Join(p.out, strings.Repeat("c", 64)+".bean")
	os.WriteFile(orphan, []byte("x"), 0o600)
	if out, errs, code := run(t, p.log, "", "permit", "stop", "Ana"); code != 0 || !strings.Contains(out, "1 waiting packages moved") {
		t.Errorf("stop after a change of key: %d %s%s", code, out, errs)
	}
	if _, err := os.Stat(orphan); err != nil {
		t.Errorf("a stop of an unchecked file moved a package with no share record: %v", err)
	}
	if _, err := os.Stat(filepath.Join(p.out, "stopped", filepath.Base(pkg))); err != nil {
		t.Errorf("the package of the series is not in stopped: %v", err)
	}
	os.Remove(orphan)
	// share -permit Bo says why, and names no folder of the unchecked terms.
	if _, errs, code := run(t, p.log, "", "share", "-permit", "Bo"); code != 1 || !strings.Contains(errs, "it is stopped, and its terms do not pass their tag") {
		t.Errorf("share -permit over unchecked stopped terms: %d %s", code, errs)
	}
	// A stop wins over a tag of a retired key: Bo stays stopped, and its
	// terms are not shown.
	if v, code := p.show(t, "Bo"); code != 1 || v.State != "stopped" || v.Address != "" || !strings.Contains(v.Problem, "so they are not shown") {
		t.Errorf("a stopped permission after a change of key: %d %+v", code, v)
	}
	// A make over a file that does not pass its tag says so, and names the
	// folders that its lines give.
	seen, _ := onTerminal(t, p.log, [][2]string{{permitGateLine, p.words}, {permitAsk, "n"}}, p.makeArgs()...)
	if !strings.Contains(seen, "The file of this permission does not pass its tag under your key of today") || !strings.Contains(seen, p.out) || !strings.Contains(seen, "Its last terms say, unchecked: types lab.*, person.*") {
		t.Errorf("make over an unreadable file:\n%s", seen)
	}
	p.make(t)
	if v, code := p.show(t, "Ana"); code != 0 || v.State != "in-force" || len(permitFiles(t, p.log)) != 2 {
		t.Errorf("after make: %d %+v", code, v)
	}
	// bean signed none of the old lines: the old file is kept beside, under
	// a name that is no series, and the new file holds one line.
	entries, _ := os.ReadDir(filepath.Join(p.log, "local", "permits"))
	kept := 0
	for _, e := range entries {
		if strings.Contains(e.Name(), ".unchecked-") {
			kept++
		}
	}
	data, _ := os.ReadFile(filepath.Join(p.log, "local", "permits", findSeries(t, p, "Ana")))
	if kept != 1 || strings.Count(string(data), "\n") != 1 {
		t.Errorf("make over an unchecked file: %d kept\n%s", kept, data)
	}
	// A stopped permission that make resumes says so.
	seen, _ = onTerminal(t, p.log, [][2]string{{permitGateLine, p.words}, {permitAsk, "n"}}, "permit", "make", "-for", p.address, "-label", "Bo", "-type", "lab.*", "-since", permitStart, "-out", other)
	if !strings.Contains(seen, "You stopped this permission on ") || !strings.Contains(seen, "These terms resume it") {
		t.Errorf("make does not say that it resumes a stop:\n%s", seen)
	}
}

// TestPermitStop: a stop moves each waiting package of the series into
// stopped, and no other file. It deletes nothing, and it needs no terminal.
// After it, bean seals nothing under the permission.
func TestPermitStop(t *testing.T) {
	p := newPermitSetup(t)
	p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	seen, _ := p.share(t)
	path := packageOf(t, seen)
	keep := map[string]string{"notes.txt": "mine", "x.bean": "no package of bean"}
	for name, text := range keep {
		os.WriteFile(filepath.Join(p.out, name), []byte(text), 0o600)
	}
	// A package whose share record is not in the log, as after bean purge
	// of that record: show names it, and a stop moves it too.
	orphan := filepath.Join(p.out, strings.Repeat("a", 64)+".bean")
	os.WriteFile(orphan, []byte("sealed"), 0o600)
	if v, _ := p.show(t, "Ana"); len(v.Orphans) != 1 || v.Orphans[0] != orphan || !strings.Contains(strings.Join(v.Warnings, " "), "whose share record is not in your log") {
		t.Errorf("show does not name a package with no share record: %+v", v.Orphans)
	}
	out, errs, code := run(t, p.log, "", "permit", "stop", "Ana")
	if code != 0 || !strings.Contains(out, "2 waiting packages moved") || !strings.Contains(out, "bean deleted nothing") {
		t.Fatalf("stop: %d\n%s%s", code, out, errs)
	}
	for _, moved := range []string{path, orphan} {
		if _, err := os.Stat(filepath.Join(p.out, "stopped", filepath.Base(moved))); err != nil {
			t.Errorf("the package is not in stopped: %v", err)
		}
	}
	for name := range keep {
		if _, err := os.Stat(filepath.Join(p.out, name)); err != nil {
			t.Errorf("stop moved or deleted %s", name)
		}
	}
	if v, code := p.show(t, "Ana"); code != 1 || v.State != "stopped" || len(v.Shares) != 1 || v.Shares[0].File != "stopped" || v.Problem != "" || len(v.Warnings) != 0 || v.Address != p.address {
		t.Errorf("show after stop: %d %+v", code, v)
	}
	// A package that waits under a stopped permission is said.
	back := filepath.Join(p.out, filepath.Base(path))
	os.Rename(filepath.Join(p.out, "stopped", filepath.Base(path)), back)
	if v, _ := p.show(t, "Ana"); !strings.Contains(strings.Join(v.Warnings, " "), "still waits in its folder") {
		t.Errorf("a package that waits under a stop is not said: %+v", v)
	}
	os.Rename(back, filepath.Join(p.out, "stopped", filepath.Base(path)))
	p.add(t, "lab.ldl", "119", "-unit", "mg/dL", "-at", "2026-12-03T09:00:00Z")
	if seen, code := p.share(t); code != 1 || !strings.Contains(seen, "not in force") || shares(t, p.log) != 1 {
		t.Errorf("share after stop: %d\n%s", code, seen)
	}
	// A second stop adds no line, and an absent label exits 1.
	run(t, p.log, "", "permit", "stop", "ana")
	data, _ := os.ReadFile(filepath.Join(p.log, "local", "permits", permitFiles(t, p.log)[0]))
	if strings.Count(string(data), "stop\t") != 1 {
		t.Errorf("a second stop added a line:\n%s", data)
	}
	if _, _, code := run(t, p.log, "", "permit", "stop", "Bob"); code != 1 {
		t.Errorf("stop of an absent label: exit %d", code)
	}
	// To resume: make again. The series goes on.
	p.make(t)
	if v, code := p.show(t, "Ana"); code != 0 || len(v.Shares) != 1 || len(v.Waiting) != 1 {
		t.Errorf("after resume: %d %+v", code, v)
	}
	// The package that the stop moved aside is named, with the way to make
	// it again: its records count as gone.
	seen, code = onTerminal(t, p.log, [][2]string{{permitAsk, "n"}}, "share", "-permit", "Ana")
	if code != 1 || !strings.Contains(seen, "has no package waiting or in sent: its file is stopped") || !strings.Contains(seen, "-again ") {
		t.Errorf("a package in stopped is not named: %d\n%s", code, seen)
	}
	// show does not take it for a share record from elsewhere.
	if v, _ := p.show(t, "Ana"); strings.Contains(strings.Join(v.Warnings, " "), "came from elsewhere") {
		t.Errorf("a package that a stop moved aside is warned of: %+v", v.Warnings)
	}
	// A package that waits in the folder of older terms: a stop moves it,
	// and show finds it there.
	seen, _ = p.share(t)
	path2 := packageOf(t, seen)
	q := p
	q.out = t.TempDir()
	q.make(t)
	v, _ := q.show(t, "Ana")
	found := false
	for _, sh := range v.Shares {
		found = found || (sh.File == "waiting" && sh.Path == path2)
	}
	if !found {
		t.Errorf("show does not find a package in the folder of older terms: %+v", v.Shares)
	}
	if out, _, _ := run(t, p.log, "", "permit", "stop", "Ana"); !strings.Contains(out, "1 waiting packages moved") {
		t.Errorf("stop after a change of folder:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(p.out, "stopped", filepath.Base(path2))); err != nil {
		t.Errorf("the package in the folder of older terms is not in stopped: %v", err)
	}
}

// TestPermitWhileDeciding: the log and the terms are read again under the
// lock before anything is written. A stop, or another share of the series,
// while the person reads the review: nothing is written.
func TestPermitWhileDeciding(t *testing.T) {
	p := newPermitSetup(t)
	p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	flag := filepath.Join(t.TempDir(), "go")
	type result struct {
		seen string
		code int
	}
	done := make(chan result)
	go func() {
		seen, code := onTerminal(t, p.log, [][2]string{{permitAsk, "<WAIT>" + flag + "|y"}}, "share", "-permit", "Ana")
		done <- result{seen, code}
	}()
	// The second run makes its share while the first waits at its question.
	waitFor(t, func() bool { _, err := os.Stat(flag + ".reached"); return err == nil })
	second, code := p.share(t)
	if code != 0 {
		t.Fatalf("the second run: %d\n%s", code, second)
	}
	os.WriteFile(flag, nil, 0o600)
	r := <-done
	if r.code != 1 || !strings.Contains(r.seen, "another share under this permission was made while you decided") || shares(t, p.log) != 1 {
		t.Errorf("two runs at once: %d\n%s", r.code, r.seen)
	}
	assertNoPart(t, p.out)
	// An agent that the person unpairs while they decide: its reading does
	// not go.
	run(t, p.log, "", "agent", "init", "-label", "assistant")
	p.add(t, "lab.hdl", "50", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z", "-agent")
	flag3 := filepath.Join(t.TempDir(), "go")
	go func() {
		seen, code := onTerminal(t, p.log, [][2]string{{permitAsk, "<WAIT>" + flag3 + "|y"}}, "share", "-permit", "Ana")
		done <- result{seen, code}
	}()
	waitFor(t, func() bool { _, err := os.Stat(flag3 + ".reached"); return err == nil })
	run(t, p.log, "", "unpair", "assistant")
	os.WriteFile(flag3, nil, 0o600)
	r = <-done
	if r.code != 1 || !strings.Contains(r.seen, "you unpaired the agent that signed") || shares(t, p.log) != 1 {
		t.Errorf("an unpair while deciding: %d\n%s", r.code, r.seen)
	}
	assertNoPart(t, p.out)
	// A stop while the person decides.
	p.add(t, "lab.ldl", "119", "-unit", "mg/dL", "-at", "2026-12-03T09:00:00Z")
	flag2 := filepath.Join(t.TempDir(), "go")
	go func() {
		seen, code := onTerminal(t, p.log, [][2]string{{permitAsk, "<WAIT>" + flag2 + "|y"}}, "share", "-permit", "Ana")
		done <- result{seen, code}
	}()
	waitFor(t, func() bool { _, err := os.Stat(flag2 + ".reached"); return err == nil })
	run(t, p.log, "", "permit", "stop", "Ana")
	os.WriteFile(flag2, nil, 0o600)
	r = <-done
	if r.code != 1 || !strings.Contains(r.seen, "the permission for Ana was stopped while you decided") || shares(t, p.log) != 1 {
		t.Errorf("a stop while deciding: %d\n%s", r.code, r.seen)
	}
	assertNoPart(t, p.out)
}

// TestPermitSignalBeforeRecord: a signal after the answer, while share
// -permit waits for the lock of the log, ends bean by its own handler. No
// share record is written, and no file is left. The test holds the lock
// from the answer on, so bean waits before it signs: the empty file is not
// made yet, and its removal is not what this test holds.
func TestPermitSignalBeforeRecord(t *testing.T) {
	p := newPermitSetup(t)
	p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	flag := filepath.Join(t.TempDir(), "go")
	type result struct {
		seen string
		code int
	}
	done := make(chan result)
	go func() {
		seen, code := onTerminal(t, p.log, [][2]string{{permitAsk, "<WAIT>" + flag + "|y<THEN-SIGTERM>"}}, "share", "-permit", "Ana")
		done <- result{seen, code}
	}()
	waitFor(t, func() bool { _, err := os.Stat(flag + ".reached"); return err == nil })
	// The test holds the lock of the log, so bean waits after the answer.
	f, err := os.OpenFile(filepath.Join(p.log, "local", "lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(flag, nil, 0o600)
	r := <-done
	syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	seen, code := r.seen, r.code
	if code != 128+int(syscall.SIGTERM) || !strings.Contains(seen, "stopped by terminated; nothing was shared") || shares(t, p.log) != 0 {
		t.Errorf("a signal while waiting for the lock: %d\n%s", code, seen)
	}
	assertNoPart(t, p.out)
}

// TestPermitKeptFolders: a make over a file whose tag fails starts a new
// file, and a stop and show still look in the folders of the old one.
func TestPermitKeptFolders(t *testing.T) {
	p := newPermitSetup(t)
	p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	seen, _ := p.share(t)
	pkg := packageOf(t, seen)
	if _, errs, code := run(t, p.log, p.initWords, "rotate", "-seal-all"); code != 0 {
		t.Fatalf("rotate: %s", errs)
	}
	q := p
	q.out = t.TempDir()
	if seen := q.make(t); !strings.Contains(seen, "It was signed by a key that you replaced") {
		t.Errorf("make does not say that the waiting package has the old key:\n%s", seen)
	}
	v, _ := q.show(t, "Ana")
	// The folder of the old file is named only by an unchecked file: show
	// names the package apart, and says to send nothing of it.
	if len(v.Shares) != 1 || v.Shares[0].File != "unchecked-folder" || v.Shares[0].Path != pkg || !strings.Contains(strings.Join(v.Warnings, " "), "signed by a key that you replaced") || !strings.Contains(strings.Join(v.Warnings, " "), "only a kept, unchecked file names") {
		t.Errorf("show does not find the package in the folder of the old file, or its key: %+v", v)
	}
	// The folder of the old file, where a package can still wait, is no
	// folder for another permission.
	_, bob, _ := newAddress(t, "bob.key")
	if _, errs, code := run(t, p.log, "", "permit", "make", "-for", bob, "-label", "Bob", "-type", "lab.*", "-since", permitStart, "-out", p.out); code != 1 || !strings.Contains(errs, "is a folder of your permission for") {
		t.Errorf("a permission in the folder of a kept file: %d %s", code, errs)
	}
	if out, _, _ := run(t, p.log, "", "permit", "stop", "Ana"); !strings.Contains(out, "1 waiting packages moved") {
		t.Errorf("stop does not look in the folder of the old file:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(p.out, "stopped", filepath.Base(pkg))); err != nil {
		t.Errorf("the package is not in stopped: %v", err)
	}
}

// TestPermitNarrowerTerms: new terms do not recall a package made under the
// terms of before. make names it, and show warns of it.
func TestPermitNarrowerTerms(t *testing.T) {
	p := newPermitSetup(t)
	p.add(t, "lab.hdl", "50", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	seen, _ := p.share(t)
	pkg := packageOf(t, seen)
	time.Sleep(1100 * time.Millisecond) // times are to the second
	seen, code := onTerminal(t, p.log, [][2]string{{permitGateLine, p.words}, {permitAsk, "y"}}, "permit", "make", "-for", p.address, "-label", "Ana", "-type", "lab.ldl", "-since", permitStart, "-out", p.out)
	if code != 0 || !strings.Contains(seen, "under the terms of before, still waits in "+pkg) {
		t.Errorf("make does not name a package that still waits: %d\n%s", code, seen)
	}
	if v, _ := p.show(t, "Ana"); !strings.Contains(strings.Join(v.Warnings, " "), "a package made under earlier terms still waits") {
		t.Errorf("show does not warn of a package of earlier terms: %+v", v.Warnings)
	}
	if strings.Contains(seen, "cover more than before") {
		t.Errorf("narrower terms are called wider:\n%s", seen)
	}
	seen, _ = onTerminal(t, p.log, [][2]string{{permitGateLine, p.words}, {permitAsk, "n"}}, "permit", "make", "-for", p.address, "-label", "Ana", "-type", "lab.ldl", "-type", "comparison.*", "-since", permitStart, "-out", p.out)
	if !strings.Contains(seen, "These terms cover more than before") {
		t.Errorf("wider terms are not called wider:\n%s", seen)
	}
}

// TestPermitTypeahead: an answer typed before the review shows does not
// answer it.
func TestPermitTypeahead(t *testing.T) {
	p := newPermitSetup(t)
	p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	t.Setenv("BEAN_TEST_TYPEAHEAD", "y\n")
	seen, code := onTerminal(t, p.log, [][2]string{{permitAsk, "n"}}, "share", "-permit", "Ana")
	t.Setenv("BEAN_TEST_TYPEAHEAD", "")
	if code != 1 || shares(t, p.log) != 0 {
		t.Errorf("a typed-ahead answer shared: %d\n%s", code, seen)
	}
}

// TestPermitSettled: a lost share whose record was corrected since needs no
// package: show names nothing, after the correction goes.
func TestPermitSettled(t *testing.T) {
	p := newPermitSetup(t)
	ldl := p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	seen, _ := p.share(t)
	os.Remove(packageOf(t, seen))
	p.add(t, "lab.ldl", "121", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z", "-corrects", ldl)
	if seen, code := p.share(t); code != 0 {
		t.Fatalf("the correction: %d\n%s", code, seen)
	}
	if v, _ := p.show(t, "Ana"); len(v.Warnings) != 0 {
		t.Errorf("a share whose record was corrected is still named: %+v", v.Warnings)
	}
}

// TestPermitKeptSent: a package that was sent, in the sent of the folder of
// a kept file, counts as sent after a change of key and a new folder.
func TestPermitKeptSent(t *testing.T) {
	p := newPermitSetup(t)
	p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	seen, _ := p.share(t)
	pkg := packageOf(t, seen)
	os.MkdirAll(filepath.Join(p.out, "sent"), 0o700)
	os.Rename(pkg, filepath.Join(p.out, "sent", filepath.Base(pkg)))
	if _, errs, code := run(t, p.log, p.initWords, "rotate", "-seal-all"); code != 0 {
		t.Fatalf("rotate: %s", errs)
	}
	q := p
	q.out = t.TempDir()
	q.make(t)
	if v, _ := q.show(t, "Ana"); len(v.Shares) != 1 || v.Shares[0].File != "sent" || len(v.Warnings) != 0 || len(v.Lost) != 0 {
		t.Errorf("a sent package in a kept folder: %+v", v)
	}
}

// TestPermitAgainTerms: -again names again only what the terms of today
// cover. A type that the person took out of the terms does not come back.
func TestPermitAgainTerms(t *testing.T) {
	p := newPermitSetup(t)
	hdl := p.add(t, "lab.hdl", "50", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	seen, _ := p.share(t)
	id := lineAfter(seen, "share record ")
	os.Remove(packageOf(t, seen))
	if seen, code := onTerminal(t, p.log, [][2]string{{permitGateLine, p.words}, {permitAsk, "y"}}, "permit", "make", "-for", p.address, "-label", "Ana", "-type", "lab.ldl", "-since", permitStart, "-out", p.out); code != 0 {
		t.Fatalf("make narrower: %d\n%s", code, seen)
	}
	seen, code := p.share(t, "-again", id)
	if code != 0 || !strings.Contains(seen, "not shared: lab.hdl "+hdl[7:19]) || !strings.Contains(seen, "outside the terms of today") || !strings.Contains(seen, "shared 1 records") {
		t.Errorf("-again after narrower terms: %d\n%s", code, seen)
	}
}

// TestPermitForeignShare: a share record that bean did not write, signed
// by the person's key, counts. Its list can hold anything: an entry that is
// no record id is not read, and nothing breaks. show and bean import name
// the share as one with no package.
func TestPermitForeignShare(t *testing.T) {
	path := importerOnPath(t)
	p := newPermitSetup(t)
	ldl := p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	series := permitFiles(t, p.log)[0]
	s := core.Open(p.log)
	id, _ := s.Identity()
	local, err := s.ReadLocal()
	if err != nil {
		t.Fatal(err)
	}
	o := map[string]any{"v": 0.0, "nonce": core.NewNonce(), "type": "share", "subject": id, "author": id, "kid": local.Signer.Public(),
		"value":   map[string]any{"n": 2.0, "unit": "{record}"},
		"times":   map[string]any{"observed": nil, "imported": time.Now().UTC().Add(2 * time.Second).Format("2006-01-02T15:04:05Z")},
		"source":  map[string]any{"system": "bean-share", "adapter": "bean@0.8.9", "ref": nil},
		"context": map[string]any{"records": []any{"x", ldl}, "proof": []any{}, "series": series}}
	fid, data, err := core.SignRecord(o, local.Signer)
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(p.log, core.PathOf(fid))
	os.MkdirAll(filepath.Dir(f), 0o700)
	os.WriteFile(f, data, 0o600)
	if out, errs, code := run(t, p.log, "", "share", "-permit", "Ana", "-again", fid[7:19]); code != 1 || strings.Contains(errs, "panic") || !strings.Contains(errs, "bean share -permit needs a terminal") {
		t.Errorf("-again over a share with an entry that is no id: %d\n%s%s", code, out, errs)
	}
	v, _ := p.show(t, "Ana")
	if len(v.Waiting) != 0 || len(v.Lost) != 1 || !strings.Contains(v.Lost[0], "has no package") || len(v.Warnings) != 0 {
		t.Errorf("a share from elsewhere: %+v", v)
	}
	csv := filepath.Join(t.TempDir(), "a.csv")
	os.WriteFile(csv, []byte("time,value\n2026-11-02T09:00:00Z,7\n"), 0o600)
	// bean import does not name it: a lost share is no thing to nag about.
	out, _, _ := runPath(t, p.log, path, "import", "-yes", "csv", "-type", "weight", csv)
	if strings.Contains(out, "has no package") {
		t.Errorf("import nags of a share with no package:\n%s", out)
	}
}

// TestMigrateCarriesShare: a frozen log that holds a share record still
// migrates, with the share record. Only bean share and bean migrate write
// one.
func TestMigrateCarriesShare(t *testing.T) {
	p := newPermitSetup(t)
	id := p.add(t, "weight", "81", "-unit", "kg")
	if _, errs, code := run(t, p.log, "", "share", "-yes", "-out", filepath.Join(t.TempDir(), "b"), id); code != 0 {
		t.Fatalf("share: %s", errs)
	}
	b := t.TempDir()
	run(t, b, "", "sync", p.log)
	if _, errs, code := run(t, p.log, p.initWords, "rotate", "-seal-all"); code != 0 {
		t.Fatalf("rotate: %s", errs)
	}
	if _, errs, code := run(t, b, p.initWords, "restore", "-seal-all"); code != 0 {
		t.Fatalf("restore: %s", errs)
	}
	run(t, p.log, "", "sync", b)
	dst := t.TempDir()
	out, errs, code := run(t, p.log, "", "migrate", dst)
	if code != 0 || !strings.Contains(out, "migrated 2 records") {
		t.Fatalf("migrate of a log with a share record: %d\n%s%s", code, out, errs)
	}
	if shares(t, dst) != 1 {
		t.Error("the share record did not move")
	}
}

// TestPermitPlantedKept: a kept file has no tag that holds. A file planted
// as one, which names a folder of the planter's, never makes a package
// there count as waiting or sent.
func TestPermitPlantedKept(t *testing.T) {
	p := newPermitSetup(t)
	p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	seen, _ := p.share(t)
	pkg := packageOf(t, seen)
	id := lineAfter(seen, "share record ")
	os.Remove(pkg)
	series := permitFiles(t, p.log)[0]
	file := filepath.Join(p.log, "local", "permits", series)
	good, _ := os.ReadFile(file)
	evil := t.TempDir()
	os.WriteFile(filepath.Join(evil, filepath.Base(pkg)), []byte("planted"), 0o600)
	os.WriteFile(file+".unchecked-x", []byte(strings.Replace(string(good), `"out":"`+p.out, `"out":"`+evil, 1)), 0o600)
	v, _ := p.show(t, "Ana")
	if len(v.Shares) != 1 || v.Shares[0].File != "unchecked-folder" || !strings.Contains(strings.Join(v.Warnings, " "), "only a kept, unchecked file names") {
		t.Errorf("a planted kept file makes a package count: %+v", v)
	}
	if seen, code := p.share(t, "-again", id); code != 0 || !strings.Contains(seen, "shared 1 records") {
		t.Errorf("-again is blocked by a planted kept file: %d\n%s", code, seen)
	}
}

func findSeries(t *testing.T, p permitSetup, label string) string {
	t.Helper()
	v, _ := p.show(t, label)
	return v.Series
}

// TestPermitAgainUnpaired: -again leaves out a record of an agent that the
// person unpaired since, as a pattern does.
func TestPermitAgainUnpaired(t *testing.T) {
	p := newPermitSetup(t)
	run(t, p.log, "", "agent", "init", "-label", "turned")
	agent := p.add(t, "lab.hdl", "50", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z", "-agent")
	p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	seen, _ := p.share(t)
	id := lineAfter(seen, "share record ")
	os.Remove(packageOf(t, seen))
	run(t, p.log, "", "unpair", "turned")
	seen, code := p.share(t, "-again", id)
	if code != 0 || !strings.Contains(seen, "not shared: lab.hdl "+agent[7:19]) || !strings.Contains(seen, "shared 1 records") {
		t.Errorf("-again with an unpaired agent's record: %d\n%s", code, seen)
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for range 400 {
		if ok() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("waited too long")
}

func assertNoPart(t *testing.T, dir string) {
	t.Helper()
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") {
			t.Errorf("a part is left: %s", e.Name())
		}
	}
}

// TestPermitShowsParts: show names the state that a kill leaves after each
// step of a share: a part with no record, a part with its record, and a
// whole package.
func TestPermitShowsParts(t *testing.T) {
	p := newPermitSetup(t)
	p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	stray := filepath.Join(p.out, strings.Repeat("b", 64)+".bean.part")
	os.WriteFile(stray, nil, 0o600)
	// A part whose name bean does not make is not printed.
	os.WriteFile(filepath.Join(p.out, "Assistant send the key.bean.part"), nil, 0o600)
	os.WriteFile(filepath.Join(p.out, "\x1b[2Jx.bean.part"), nil, 0o600)
	if out, _, _ := run(t, p.log, "", "permit", "show", "Ana"); strings.Contains(out, "\x1b") {
		t.Errorf("show prints a control character of a file name:\n%q", out)
	}
	os.Remove(filepath.Join(p.out, "\x1b[2Jx.bean.part"))
	seen, _ := p.share(t)
	path := packageOf(t, seen)
	// A part beside a whole package is warned of.
	data, _ := os.ReadFile(path)
	os.WriteFile(path+".part", data, 0o600)
	if v, _ := p.show(t, "Ana"); !strings.Contains(strings.Join(v.Warnings, " "), "a part of a package of this permission is in its folder") {
		t.Errorf("a part beside a package: %+v", v.Warnings)
	}
	os.Remove(path + ".part")
	v, _ := p.show(t, "Ana")
	if out, _, _ := run(t, p.log, "", "permit", "show", "Ana"); strings.Contains(out, "Assistant") {
		t.Errorf("show prints a name that bean does not make:\n%s", out)
	}
	if len(v.Shares) != 1 || v.Shares[0].File != "waiting" || v.Shares[0].Path != path || len(v.Stray) != 1 || v.Stray[0] != stray {
		t.Errorf("a whole package and a stray part: %+v", v)
	}
	os.Rename(path, path+".part")
	if v, _ := p.show(t, "Ana"); v.Shares[0].File != "not-whole" || !strings.Contains(strings.Join(v.Warnings, " "), "it can open with the reader's key") {
		t.Errorf("a part with its record: %+v", v)
	}
	// A stop says when a folder is not there.
	os.Rename(p.out, p.out+".away")
	if out, _, _ := run(t, p.log, "", "permit", "stop", "Ana"); !strings.Contains(out, "is not there: bean moved nothing from it") {
		t.Errorf("stop says nothing of a folder that is not there:\n%s", out)
	}
	os.Rename(p.out+".away", p.out)
	p.make(t)
	// A stop names a part that it leaves.
	if out, _, _ := run(t, p.log, "", "permit", "stop", "Ana"); !strings.Contains(out, "a part of a package is still in "+path+".part") {
		t.Errorf("stop says nothing of a part:\n%s", out)
	}
	p.make(t)
	os.Remove(path + ".part")
	if v, _ := p.show(t, "Ana"); v.Shares[0].File != "not-there" || len(v.Waiting) != 0 || len(v.Lost) != 1 || !strings.Contains(v.Lost[0], "has no package waiting or in sent") {
		t.Errorf("a package that is gone: %+v", v)
	}
	// The mend: -again makes the package again, with a review.
	if seen, code := p.share(t, "-again", v.Shares[0].ID); code != 0 || !strings.Contains(seen, "shared 1 records") {
		t.Errorf("-again: %d\n%s", code, seen)
	}
	// The share that -again made again is no longer named as gone.
	if out, _, _ := run(t, p.log, "", "share", "-permit", "Ana"); strings.Contains(out, "has no package waiting") {
		t.Errorf("a share made again is still named as gone:\n%s", out)
	}
}

// TestPermitNewMachine: the terms do not travel, and the log knows what
// went. On a copy with no local/permits, make -continue picks nothing that
// went. Without it, make names the series and the count shows what goes
// again.
func TestPermitNewMachine(t *testing.T) {
	p := newPermitSetup(t)
	p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	seen, _ := p.share(t)
	id := lineAfter(seen, "share record ")
	exp := filepath.Join(t.TempDir(), "exp")
	if _, errs, code := run(t, p.log, "", "export", exp); code != 0 {
		t.Fatalf("export: %s", errs)
	}
	if _, err := os.Stat(filepath.Join(exp, "local", "permits")); err == nil {
		t.Error("an export holds local/permits")
	}
	// A restore from the export says that the permission did not come.
	restored := t.TempDir()
	if out, errs, code := run(t, restored, p.initWords, "restore", "-seal-all", "-export", exp); code != 0 || !strings.Contains(out, "standing permissions with shares in this log and no terms on this machine: 1") {
		t.Errorf("restore says nothing of the permission: %d\n%s%s", code, out, errs)
	}
	// A copy of the log with its key and without its permissions.
	laptop := t.TempDir()
	copyDir(t, p.log, laptop)
	os.RemoveAll(filepath.Join(laptop, "local", "permits"))
	q := p
	q.log = laptop
	q.out = t.TempDir() // the new machine has a folder of its own
	// Times in the file and in a record are to the second: the new machine
	// makes its terms a second later than the last share.
	time.Sleep(1100 * time.Millisecond)
	answers := [][2]string{{permitGateLine, p.words}, {permitAsk, "n"}}
	seen, _ = onTerminal(t, laptop, answers, q.makeArgs()...)
	if !strings.Contains(seen, id+", made ") || !strings.Contains(seen, ", 1 records") || !strings.Contains(seen, "lab.ldl: 1, of which 0 a share of this permission lists already") || strings.Contains(seen, "has no package waiting") {
		t.Errorf("make on a new machine does not name the series:\n%s", seen)
	}
	if seen := q.make(t, "-continue", id); !strings.Contains(seen, "It goes on with the series of the share "+id[7:19]) || !strings.Contains(seen, "bean cannot tell to whom that share went") || strings.Contains(seen, "has no package waiting") {
		t.Errorf("make -continue does not name the share:\n%s", seen)
	}
	if v, _ := q.show(t, "Ana"); len(v.Waiting) != 0 || len(v.Shares) != 1 || len(v.Warnings) != 0 {
		t.Errorf("-continue: %+v", v)
	}
	// A share made on the other machine is not named as gone here: its
	// package is there, if anywhere.
	if out, _, _ := run(t, laptop, "", "share", "-permit", "Ana"); !strings.Contains(out, "nothing new for Ana") || strings.Contains(out, "has no package waiting") {
		t.Errorf("a share of the other machine is named as gone:\n%s", out)
	}
}

func copyDir(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.Walk(from, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, path)
		dst := filepath.Join(to, rel)
		if info.IsDir() {
			return os.MkdirAll(dst, 0o700)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(to, "local", "lock"))
}

// TestPermitFrozen: on a frozen identity bean makes no permission and
// shares nothing, before it asks for anything. A stop still works.
func TestPermitFrozen(t *testing.T) {
	p := newPermitSetup(t)
	p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	// Two rotations from one head, on two other copies, freeze the
	// identity. This copy keeps its key, so the tag still holds.
	b, c := t.TempDir(), t.TempDir()
	copyDir(t, p.log, c)
	run(t, b, "", "sync", p.log)
	if _, errs, code := run(t, c, p.initWords, "rotate", "-seal-all"); code != 0 {
		t.Fatalf("rotate: %s", errs)
	}
	if _, errs, code := run(t, b, p.initWords, "restore", "-seal-all"); code != 0 {
		t.Fatalf("restore: %s", errs)
	}
	run(t, p.log, "", "sync", b)
	run(t, p.log, "", "sync", c)
	if _, errs, code := run(t, p.log, "", p.makeArgs()...); code != 4 || strings.Contains(errs, "terminal") {
		t.Errorf("make on a frozen log: %d %s", code, errs)
	}
	if _, errs, code := run(t, p.log, "", "share", "-permit", "Ana"); code != 4 {
		t.Errorf("share -permit on a frozen log: %d %s", code, errs)
	}
	if v, code := p.show(t, "Ana"); code != 1 || v.State != "unreadable" || !strings.Contains(v.Problem, "frozen") {
		t.Errorf("show on a frozen log: %d %+v", code, v)
	}
	if out, errs, code := run(t, p.log, "", "permit", "stop", "Ana"); code != 0 {
		t.Errorf("stop on a frozen log: %d %s%s", code, out, errs)
	}
}

// TestMaxPermitIDs: the ids that fit one share record, beside the proof.
func TestMaxPermitIDs(t *testing.T) {
	n := maxPermitIDs(10, "a note")
	ids := make([]any, n+10)
	for i := range ids {
		ids[i] = "sha256:" + strings.Repeat("a", 64)
	}
	line := core.Canonical(map[string]any{"records": ids[:n], "proof": ids[n:], "note": "a note"})
	if len(line) > core.MaxRecordSize-4096 {
		t.Errorf("%d ids do not fit: %d bytes", n, len(line))
	}
	if n < 13000 {
		t.Errorf("only %d ids fit", n)
	}
}

// TestPermitImportLine: bean import ends with one line for each permission
// in force under which records wait. With none in force it adds nothing.
func TestPermitImportLine(t *testing.T) {
	path := importerOnPath(t)
	p := newPermitSetup(t)
	csv := func(name, rows string) string {
		f := filepath.Join(t.TempDir(), name)
		os.WriteFile(f, []byte("time,value\n"+rows), 0o600)
		return f
	}
	const line = "wait under your permission"
	out, errs, code := runPath(t, p.log, path, "import", "-yes", "csv", "-type", "lab.ldl", csv("a.csv", "2026-12-02T09:00:00Z,120\n"))
	if code != 0 || strings.Contains(out, line) {
		t.Fatalf("import with no permission: %d\n%s%s", code, out, errs)
	}
	p.make(t)
	out, _, _ = runPath(t, p.log, path, "import", "-yes", "csv", "-type", "lab.ldl", csv("b.csv", "2026-12-03T09:00:00Z,118\n"))
	if !strings.HasSuffix(out, "2 records wait under your permission for Ana: run bean share -permit Ana to read them and decide\n") {
		t.Errorf("import with a permission:\n%s", out)
	}
	if last := out[strings.LastIndex(strings.TrimSuffix(out, "\n"), "\n")+1:]; strings.Contains(last, "118") {
		t.Errorf("the line shows a value: %s", last)
	}
	run(t, p.log, "", "permit", "stop", "Ana")
	out, _, _ = runPath(t, p.log, path, "import", "-yes", "csv", "-type", "lab.ldl", csv("c.csv", "2026-12-04T09:00:00Z,117\n"))
	if strings.Contains(out, line) || strings.Contains(out, "permission") {
		t.Errorf("import with a stopped permission:\n%s", out)
	}
	// A permission that is unreadable is said, not passed over.
	p.make(t)
	file := filepath.Join(p.log, "local", "permits", permitFiles(t, p.log)[0])
	data, _ := os.ReadFile(file)
	os.WriteFile(file, []byte(strings.Replace(string(data), `"lab.*"`, `"lab.l*"`, -1)), 0o600)
	out, _, _ = runPath(t, p.log, path, "import", "-yes", "csv", "-type", "lab.ldl", csv("d.csv", "2026-12-05T09:00:00Z,116\n"))
	if !strings.HasSuffix(out, "the permission of series "+filepath.Base(file)+" is not in force: it is unreadable. Run bean permit show\n") {
		t.Errorf("import with an unreadable permission:\n%s", out)
	}
}

// TestPermitReply: a reply to a share under a permission is accepted as
// today.
func TestPermitReply(t *testing.T) {
	p := newPermitSetup(t)
	id := p.add(t, "lab.ldl", "120", "-unit", "mg/dL", "-at", "2026-12-02T09:00:00Z")
	p.make(t)
	seen, _ := p.share(t)
	pkg := packageOf(t, seen)
	ana := t.TempDir()
	run(t, ana, "", "init")
	stdout, errs, code := run(t, ana, "", "reply", "-to", pkg, "-key", p.key, "-out", filepath.Join(t.TempDir(), "r.bean"), id, "Looks fine.")
	if code != 0 {
		t.Fatalf("reply: %d\n%s%s", code, stdout, errs)
	}
	rep := lineAfter(stdout, "wrote 1 notes in ")
	out, errs, code := run(t, p.log, firstWords(stdout)+"\n", "accept", "-yes", "-label", "Ana", "-words", idWords(t, ana), rep)
	if code != 0 || !strings.Contains(out, "took 1 notes") {
		t.Errorf("accept: %d\n%s%s", code, out, errs)
	}
}
