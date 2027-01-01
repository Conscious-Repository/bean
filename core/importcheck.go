package core

import (
	"errors"
	"fmt"
	"strings"
)

// CheckPartial reports whether Append would refuse a partial record line
// (SPEC.md 9.2) on its checks of the record itself, and writes nothing. It
// completes a copy as Append does, signs it in memory with the person's key,
// and runs the file checks (SPEC.md 3.8) and the write checks on it. It does
// not dedupe, and it ignores source.supersedes_ref. bean import calls it on
// the record that keeps a file before it stores the file: a record Append
// would refuse must not leave the file stored with no record naming it.
func (s *Store) CheckPartial(line []byte) error {
	_, _, err := s.signPartial(line, byPerson, false)
	return err
}

// ImportCheck returns a check of the lines of an importer that bean ran: it
// completes and signs a line as Append would, checks the record, and writes
// nothing. It reads the log once, so it can check every line of a long
// export. n is the line's number, for the error.
func (s *Store) ImportCheck() (func(line []byte, n int) error, error) {
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	l, w, err := s.signer(byImporter, false)
	if err != nil {
		return nil, err
	}
	return func(line []byte, n int) error {
		_, _, err := s.signLine(l, w, line, n)
		return err
	}, nil
}

// importable reports why a partial record is not one that an importer may
// write, or nil. An importer reads a provider's file and writes readings
// about the person (docs/IMPORTERS.md). bean signs its output with the
// person's key. So its record is of no type that only the person or bean
// writes, is about nobody else, and names no other record: it deletes
// nothing, corrects nothing by id or by ref, and pairs no key.
func importable(obj map[string]any, identity string) error {
	typ, _ := obj["type"].(string)
	if IsCoreType(typ) || typ == "agent.pair" || typ == "share" || typ == "reply" ||
		typ == "comparison" || strings.HasPrefix(typ, "comparison.") {
		return fmt.Errorf("an importer writes readings, not a record of type %q", typ)
	}
	// bean migrate alone says when a record came in before.
	if ctx, _ := obj["context"].(map[string]any); ctx != nil {
		if _, has := ctx["migrated_imported"]; has {
			return errors.New("an importer's record carries no context.migrated_imported: bean writes it")
		}
	}
	if subject, has := obj["subject"]; has && subject != identity {
		return errors.New("an importer writes about the person of this log, and about nobody else")
	}
	if refs, has := obj["refs"]; has {
		if list, ok := refs.([]any); !ok || len(list) > 0 {
			return errors.New("an importer's record names no other record: it deletes and corrects nothing by id")
		}
	}
	// Nor by ref. A changed value of the same reading is a correction that
	// the person passes with -corrections, after they saw it. A line that
	// names the reading it replaces would pass without that.
	if src, _ := obj["source"].(map[string]any); src != nil {
		// A share leaves source.ref out of its review, since it is a keyed
		// hash that bean made. A ready-made one could be any 32 bytes.
		if src["ref"] != nil {
			return errors.New("an importer's record carries no ready-made source.ref: bean makes it from source.ref_input")
		}
		if _, has := src["supersedes_ref"]; has {
			return errors.New("an importer's record carries no source.supersedes_ref: a changed reading is a correction that you pass with -corrections")
		}
	}
	return nil
}

// SignPartial completes and signs one partial record line with the person's
// key, as Append would, checks it as CheckPartial does, and writes nothing.
// It returns the record's id and its bytes. AddSigned stores those bytes
// later. bean share uses the pair: the share record goes into the bundle
// first, and into the log only once the bundle is written and checked, so a
// failure leaves no record of a disclosure that did not happen.
func (s *Store) SignPartial(line []byte) (string, []byte, error) {
	return s.signPartial(line, byPerson, true)
}

// signPartial signs a partial line. share says that the line may be a share
// record: only bean share signs one (DECISIONS 370).
func (s *Store) signPartial(line []byte, from origin, share bool) (string, []byte, error) {
	unlock, err := s.lock()
	if err != nil {
		return "", nil, err
	}
	defer unlock()
	l, w, err := s.signer(from, share)
	if err != nil {
		return "", nil, err
	}
	return s.signLine(l, w, line, 1)
}

// signer reads the log and the key that signs for it. The caller holds the
// lock.
func (s *Store) signer(from origin, share bool) (*Loaded, writer, error) {
	l, err := s.load(false)
	if err != nil {
		return nil, writer{}, err
	}
	w, err := s.writerFor(l, false)
	if err != nil {
		return nil, writer{}, err
	}
	w.importer = from == byImporter
	w.share = share
	return l, w, l.canWrite(w)
}

func (s *Store) signLine(l *Loaded, w writer, line []byte, n int) (string, []byte, error) {
	var key []byte
	if w.secret != nil {
		key = DedupeKey(w.secret)
	}
	obj, src, err := s.completePartial(w, line, key, n)
	if err != nil {
		return "", nil, err
	}
	if _, _, err := inputRef(src, "supersedes_ref", key, n); err != nil {
		return "", nil, err
	}
	id, data, err := SignRecord(obj, w.signer)
	if err != nil {
		return "", nil, err
	}
	fr := CheckFile(PathOf(id), data)
	if fr.Err != nil {
		return "", nil, fr.Err
	}
	return id, data, l.canWriteRecord(fr.Record)
}

// AddSigned stores a record that SignPartial signed: the same bytes, under
// the same id. It takes only a record that the person's current key signed
// as the person, and runs the write checks again, since the log may have
// changed in between.
func (s *Store) AddSigned(id string, data []byte) error {
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	l, err := s.load(false)
	if err != nil {
		return err
	}
	return s.addSigned(l, id, data)
}

// addSigned is AddSigned for a caller that holds the lock and loaded l.
func (s *Store) addSigned(l *Loaded, id string, data []byte) error {
	w, err := s.writerFor(l, false)
	if err != nil {
		return err
	}
	if err := l.canWrite(w); err != nil {
		return err
	}
	fr := CheckFile(PathOf(id), data)
	if fr.Err != nil {
		return fr.Err
	}
	if fr.Record.Author != w.author || fr.Record.Kid != w.signer.Public() {
		return errors.New("not a record that this log's key signed")
	}
	if err := l.canWriteRecord(fr.Record); err != nil {
		return err
	}
	_, err = writeIfAbsent(s.path(PathOf(id)), data, 0o600)
	return err
}

// AddFromKey stores a record that another person's key signed about the
// local person: a note of a peer (docs/SHARE.md, "A signed reply"). The
// caller has checked what the record says. This checks what such a record
// may be at all: signed by a bare key, about the local person, and with no
// power over any other record. It is not a correction, not a deletion, not
// an identity record or one of bean's own, and it keeps no file.
func (s *Store) AddFromKey(id string, data []byte) error {
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	l, err := s.load(false)
	if err != nil {
		return err
	}
	if l.ID == "" || l.Local == nil {
		return ErrNotInitialized
	}
	if l.IsTooNew() || l.IsFrozen() {
		return errors.New("this log takes no record now: it is frozen, or has records from a newer bean")
	}
	fr := CheckFile(PathOf(id), data)
	if fr.Err != nil {
		return fr.Err
	}
	r := fr.Record
	switch {
	case !IsTaggedKey(r.Author) || r.Kid != r.Author:
		return errors.New("not a record that a key signed by itself")
	case r.Subject != l.ID:
		return errors.New("not a record about this log's person")
	case r.Author == l.Local.Signer.Public():
		return errors.New("a record that this log's own key signed is not another person's")
	case r.IsIdentity() || IsCoreType(r.Type) || r.Type == "agent.pair":
		return errors.New("bad type: another person's key adds no record of that type")
	case len(r.Targets("supersedes")) > 0 || len(r.Targets("purges")) > 0 || len(r.Targets("succeeds")) > 0 || len(r.Targets("seals")) > 0:
		return errors.New("another person's key corrects and deletes nothing")
	case len(r.Blobs) > 0:
		return errors.New("another person's record keeps no file")
	case l.DeletedByPerson(id):
		return errors.New("the person deleted this record: it is not taken again")
	}
	if err := l.canWriteRecord(r); err != nil {
		return err
	}
	_, err = writeIfAbsent(s.path(PathOf(id)), data, 0o600)
	return err
}

// BlobIDOf returns the id that PutBlob would give plaintext, and writes
// nothing. Blob encryption is deterministic (SIV), so the id is known before
// the file is stored. bean import uses it to check an importer's records
// before anything is written.
func (s *Store) BlobIDOf(plaintext []byte) (string, error) {
	secret, err := s.identitySecret()
	if err != nil {
		return "", err
	}
	out, err := EncryptBlob(BlobKey(secret), plaintext)
	if err != nil {
		return "", err
	}
	return HashID(out), nil
}

// InputPurged reports whether the person deleted the record that a partial
// record line (SPEC.md 9.2) stands for: its ref is in local/purged-refs.jsonl.
// It computes the ref as Append does, from source.ref_input, else it takes a
// ready-made source.ref, with the person's identity as the default subject.
// A line with neither has no ref and is never purged.
//
// The system does not count. A file deleted under one -system is deleted
// under every one: the line's ref_input is computed again with each system
// that the purged refs name, and a ready-made ref matches under any system.
// Only bean import calls this, for the record that keeps a file.
func (s *Store) InputPurged(line []byte) (bool, error) {
	v, err := Parse(line)
	obj, ok := v.(map[string]any)
	if err != nil || !ok {
		return false, errors.New("bad json")
	}
	src, _ := obj["source"].(map[string]any)
	if src == nil {
		return false, errors.New("bad field: source")
	}
	var arr []any
	ref := ""
	if raw, has := src["ref_input"]; has {
		if arr, ok = raw.([]any); !ok {
			return false, errors.New("bad field: source.ref_input")
		}
	} else if raw, has := src["ref"]; has && raw != nil {
		if ref, ok = raw.(string); !ok || !IsRef(ref) {
			return false, errors.New("bad field: source.ref")
		}
	} else {
		return false, nil
	}
	secret, err := s.identitySecret()
	if err != nil {
		return false, err
	}
	subject, has := obj["subject"].(string)
	if _, set := obj["subject"]; set && !has {
		return false, errors.New("bad field: subject")
	}
	if !has {
		if subject, err = s.Identity(); err != nil {
			return false, err
		}
	}
	system, _ := src["system"].(string)
	purged, err := s.readPurgedRefs()
	if err != nil {
		return false, err
	}
	// The systems the purged refs name, and the refs under each.
	systems := map[string]bool{system: true}
	refs := map[string]bool{}
	for l := range purged {
		x, err := Parse([]byte(l))
		t, _ := x.([]any)
		if err != nil || len(t) != 3 {
			continue
		}
		if who, _ := t[0].(string); who != subject {
			continue
		}
		sys, _ := t[1].(string)
		r, _ := t[2].(string)
		systems[sys] = true
		refs[r] = true
	}
	if arr == nil {
		return refs[ref], nil
	}
	key := DedupeKey(secret)
	for sys := range systems {
		in := arr
		// RefInputNative and RefInputTuple put the system third.
		if len(arr) > 2 && arr[0] == "bean/v0/ref" && arr[2] == system {
			in = append(append([]any{}, arr[:2]...), sys)
			in = append(in, arr[3:]...)
		}
		if purged[refLine(subject, sys, DedupeRef(key, in))] {
			return true, nil
		}
	}
	return false, nil
}
