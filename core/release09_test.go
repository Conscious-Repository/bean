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
	setup := func(t *testing.T) (a *Store, rec string, data []byte) {
		a, _ = initStore(t)
		rec = appendLines(t, a, partial("hrv.rmssd", 1, nil)).IDs[0]
		data, err := os.ReadFile(a.path(PathOf(rec)))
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
	gone := func(p string) bool { _, err := os.Stat(p); return errors.Is(err, os.ErrNotExist) }
	gcLater := func(t *testing.T, a *Store, rec string) {
		later := a.Now().Add((HoldDays + 1) * 24 * time.Hour)
		a.Now = func() time.Time { return later }
		if n, _, err := a.GC(); err != nil || n != 1 {
			t.Errorf("gc erased %d: %v", n, err)
		}
		if !gone(a.path(PathOf(rec))) || !gone(hiddenPath(a.Dir, rec)) {
			t.Error("gc left a copy of the deleted record")
		}
	}
	t.Run("the same file", func(t *testing.T) {
		a, rec, data := setup(t)
		bring(t, a, rec, data)
		if l, err := a.Load(); err != nil || !l.Hidden[rec] {
			t.Fatalf("load: %v", err)
		}
		if !gone(a.path(PathOf(rec))) || gone(hiddenPath(a.Dir, rec)) {
			t.Error("the deleted record stayed in objects/, or its hidden copy is gone")
		}
		gcLater(t, a, rec)
	})
	t.Run("a damaged file never replaces the good copy", func(t *testing.T) {
		a, rec, data := setup(t)
		bring(t, a, rec, []byte("damaged"))
		if _, err := a.Load(); err != nil {
			t.Fatal(err)
		}
		if kept, err := os.ReadFile(hiddenPath(a.Dir, rec)); err != nil || string(kept) != string(data) {
			t.Errorf("the hidden copy changed: %v", err)
		}
		// verify names the damaged file. Once it is gone, gc goes on.
		if err := os.Remove(a.path(PathOf(rec))); err != nil {
			t.Fatal(err)
		}
		gcLater(t, a, rec)
	})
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
