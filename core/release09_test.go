package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func blobCount(t *testing.T, s *Store) int {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(s.path(dirBlobs), "*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return len(files)
}

// A record that bean refuses leaves no photo behind: no record would name it,
// gc would keep it, and export would write it out.
func TestAddRefusedStoresNoPhoto(t *testing.T) {
	s, id := initStore(t)
	photo := AddOptions{Photo: []byte("a picture"), PhotoType: "image/png"}
	wrong := photo
	wrong.Corrects = id // the genesis: a correction of it is refused
	for name, add := range map[string]func() (string, error){
		"a detail that JSON cannot carry": func() (string, error) {
			return s.Add("meal", "soup", AddOptions{Photo: []byte("p"), PhotoType: "image/png", Details: map[string]any{"n": 9007199254740992.0}})
		},
		"a correction of the genesis": func() (string, error) { return s.Add("meal", "soup", wrong) },
		"a media type that is not text": func() (string, error) {
			return s.Add("meal", "soup", AddOptions{Photo: []byte("p"), PhotoType: "\x80"})
		},
	} {
		if _, err := add(); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if n := blobCount(t, s); n != 0 {
			t.Errorf("%s: %d photos stored", name, n)
		}
	}
	if _, err := s.Add("meal", "soup", photo); err != nil || blobCount(t, s) != 1 {
		t.Errorf("a good record: %v, %d photos", err, blobCount(t, s))
	}
}

// Text that is not UTF-8 is refused, never signed as other text.
func TestAddRefusesTextThatIsNotUTF8(t *testing.T) {
	s, _ := initStore(t)
	for name, add := range map[string]func() (string, error){
		"value":  func() (string, error) { return s.Add("note", "hello\x80world", AddOptions{}) },
		"unit":   func() (string, error) { return s.Add("weight", "80", AddOptions{Unit: "k\xffg"}) },
		"note":   func() (string, error) { return s.Add("weight", "80", AddOptions{Note: "\xc3"}) },
		"detail": func() (string, error) { return s.Add("meal", "soup", AddOptions{Details: map[string]any{"a": "\x80"}}) },
	} {
		if _, err := add(); !errors.Is(err, ErrBadString) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A folder sync brings a deleted record back while its hidden copy waits.
// The next load takes it out of objects/ again, and gc erases it.
func TestDeletedRecordThatReturnsIsHiddenAgain(t *testing.T) {
	setup := func(t *testing.T) (*Store, string, []byte) {
		var data []byte
		a, _ := initStore(t)
		rec, err := a.Add("photo", "private", AddOptions{Photo: []byte("a deleted picture"), PhotoType: "image/png"})
		if err != nil {
			t.Fatal(err)
		}
		data, err = os.ReadFile(a.path(PathOf(rec)))
		if err != nil {
			t.Fatal(err)
		}
		b := cloneLocal(t, a)
		if _, err := b.Purge(rec, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := a.Sync(b); err != nil {
			t.Fatal(err)
		}
		if l, err := a.Load(); err != nil || !l.Hidden[rec] {
			t.Fatalf("not hidden: %v", err)
		}
		return a, rec, data
	}
	bring := func(t *testing.T, a *Store, rec string, data []byte) {
		p := a.path(PathOf(rec))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	there := func(p string) bool { _, err := os.Lstat(p); return err == nil }
	exported := func(t *testing.T, a *Store) int {
		_, n, err := a.Export(filepath.Join(t.TempDir(), "exp"))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	gcLater := func(t *testing.T, a *Store, rec string) {
		later := a.Now().Add((HoldDays + 1) * 24 * time.Hour)
		a.Now = func() time.Time { return later }
		if n, b, err := a.GC(); err != nil || n != 1 || b != 1 {
			t.Errorf("gc erased %d records, %d blobs: %v", n, b, err)
		}
		if there(a.path(PathOf(rec))) || there(hiddenPath(a.Dir, rec)) {
			t.Error("gc left a copy of the deleted record")
		}
	}
	t.Run("the same file", func(t *testing.T) {
		a, rec, data := setup(t)
		bring(t, a, rec, data)
		if l, err := a.Load(); err != nil || !l.Hidden[rec] {
			t.Fatalf("load: %v", err)
		}
		if there(a.path(PathOf(rec))) || !there(hiddenPath(a.Dir, rec)) {
			t.Error("the deleted record stayed in objects/, or its hidden copy is gone")
		}
		gcLater(t, a, rec)
	})
	// What a hostile or broken sync can put at the record's path. The hidden
	// copy stays whole and is the one that is read, the photo stays out of an
	// export, nothing hangs, and gc erases both.
	for name, plant := range map[string]func(p, hidden string) error{
		"a damaged file":            func(p, _ string) error { return os.WriteFile(p, []byte("damaged"), 0o600) },
		"a link to the hidden copy": func(p, hidden string) error { return os.Symlink(hidden, p) },
		"a pipe":                    func(p, _ string) error { return mkfifo(p) },
	} {
		t.Run(name, func(t *testing.T) {
			a, rec, data := setup(t)
			p := a.path(PathOf(rec))
			if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := plant(p, hiddenPath(a.Dir, rec)); err != nil {
				t.Skip(err)
			}
			for range 2 { // the second load reads the cache of the first
				if l, err := a.Load(); err != nil || !l.Hidden[rec] || l.Report.Records[rec] == nil {
					t.Fatalf("load: %v", err)
				}
			}
			if info, err := os.Lstat(hiddenPath(a.Dir, rec)); err != nil || !info.Mode().IsRegular() {
				t.Fatalf("the hidden copy is gone: %v", err)
			}
			if kept, err := os.ReadFile(hiddenPath(a.Dir, rec)); err != nil || string(kept) != string(data) {
				t.Errorf("the hidden copy changed: %v", err)
			}
			if n := exported(t, a); n != 0 {
				t.Errorf("the export holds %d files of a deleted record", n)
			}
			gcLater(t, a, rec)
			if n := exported(t, a); n != 0 {
				t.Errorf("after gc the export holds %d files", n)
			}
		})
	}
	// cp -al and rsync --link-dest make hard links. A rename of one onto the
	// other does nothing.
	t.Run("a hard link to the hidden copy", func(t *testing.T) {
		a, rec, _ := setup(t)
		if err := os.MkdirAll(filepath.Dir(a.path(PathOf(rec))), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(hiddenPath(a.Dir, rec), a.path(PathOf(rec))); err != nil {
			t.Skip(err)
		}
		if _, err := a.Load(); err != nil {
			t.Fatal(err)
		}
		if there(a.path(PathOf(rec))) || !there(hiddenPath(a.Dir, rec)) {
			t.Error("the link stayed in objects/, or the hidden copy is gone")
		}
		gcLater(t, a, rec)
	})
	// The other way round: a damaged hidden copy gives way to a good file.
	t.Run("a good file mends a damaged hidden copy", func(t *testing.T) {
		a, rec, data := setup(t)
		if err := os.WriteFile(hiddenPath(a.Dir, rec), []byte("damaged"), 0o600); err != nil {
			t.Fatal(err)
		}
		bring(t, a, rec, data)
		if l, err := a.Load(); err != nil || !l.Hidden[rec] || l.Report.Records[rec] == nil {
			t.Fatalf("load: %v", err)
		}
		gcLater(t, a, rec)
	})
}

// Only a plain decimal is the number that a source printed.
func TestSameDecimalTakesPlainDecimalsOnly(t *testing.T) {
	for raw, n := range map[string]float64{"141/2": 70.5, "0x1.1ap+6": 70.5, "7_0.5": 70.5, "0b1000110": 70, "0o100": 64, "0x46": 70} {
		if SameDecimal(raw, n) {
			t.Errorf("%s is taken for %v", raw, n)
		}
	}
	for raw, n := range map[string]float64{"70.50": 70.5, "+7.05e1": 70.5, "-3": -3, ".5": 0.5, "1E3": 1000} {
		if !SameDecimal(raw, n) {
			t.Errorf("%s is not taken for %v", raw, n)
		}
	}
}

// An agent that names a deleted record by a short id learns no more of it.
func TestAgentCannotNameADeletedRecord(t *testing.T) {
	a, id := initStore(t)
	rec := appendLines(t, a, partial("hrv.rmssd", 1, nil)).IDs[0]
	b := cloneLocal(t, a)
	if _, err := b.Purge(rec, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Sync(b); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.AgentInit(id, "helper"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Add("note", "x", AddOptions{About: rec[7:15], Agent: true}); err == nil || strings.Contains(err.Error(), rec[7:]) {
		t.Errorf("about a deleted record: %v", err)
	}
}

// Some zones put the clock forward at midnight. That day still exists, and
// it starts at 01:00.
func TestParseWhenOnADayWithNoMidnight(t *testing.T) {
	if apia, err := time.LoadLocation("Pacific/Apia"); err == nil {
		if start, _, err := ParseWhen("2011-12-30", apia); err == nil {
			t.Errorf("Samoa skipped 2011-12-30: %s", start)
		}
	}
	for zone, tc := range map[string][2]string{
		"America/Havana":   {"2026-03-08", "2026-03-08T00:00:00-05:00"},
		"America/Santiago": {"2026-09-06", "2026-09-06T00:00:00-04:00"},
		"America/Chicago":  {"2026-03-08", "2026-03-08T00:00:00-06:00"},
	} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Skip("no zone data")
		}
		start, precision, err := ParseWhen(tc[0], loc)
		if err != nil || start != tc[1] || precision != "day" {
			t.Errorf("%s: %s %s %v", zone, start, precision, err)
			continue
		}
		if at, _ := time.Parse(time.RFC3339, start); at.In(loc).Format("2006-01-02") != tc[0] {
			t.Errorf("%s: shows as %s", zone, at.In(loc))
		}
	}
}

// A frozen log that is restored from an export has no signing key. Its files
// still come back, so that migrate takes them along.
func TestImportExportIntoARestoredFrozenLog(t *testing.T) {
	s, _, words := initWithWords(t)
	loose, err := s.PutBlob([]byte("a file that no record names"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add("meal", "soup", AddOptions{Photo: []byte("a picture"), PhotoType: "image/png"}); err != nil {
		t.Fatal(err)
	}
	stale := Open(t.TempDir())
	reCopy(t, s.path("objects"), stale.path("objects"))
	s.Rotate(words, Seals{All: true}, NewKey{})
	stale.Restore(words, Seals{All: true}, NewKey{}, "")
	if _, err := s.Sync(stale); err != nil {
		t.Fatal(err)
	}
	exp := filepath.Join(t.TempDir(), "exp")
	if _, n, err := s.Export(exp); err != nil || n != 2 {
		t.Fatalf("export: %d files, %v", n, err)
	}
	lost := newStore(t)
	who, _, err := lost.SeedFromExport(exp)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := lost.Restore(words, Seals{}, NewKey{}, who); err == nil || !strings.HasPrefix(err.Error(), "compromised: ") {
		t.Fatalf("restore: %v", err)
	}
	if res, err := lost.ImportExportAll(exp); err != nil || res.Blobs != 2 {
		t.Fatalf("import-export: %+v %v", res, err)
	}
	if pt, err := lost.GetBlob(loose); err != nil || len(pt) == 0 {
		t.Errorf("the loose file: %v", err)
	}
	if res, err := lost.Migrate(Open(t.TempDir()), NewKey{}); err != nil || res.Blobs != 1 || res.Records != 1 {
		t.Errorf("migrate: %+v %v", res, err)
	}
}
