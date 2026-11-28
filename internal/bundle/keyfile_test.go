package bundle

import (
	"bytes"
	"strings"
	"testing"

	"filippo.io/age"
)

// withFactor is a protected key file whose stanza names another work
// factor. The header's MAC no longer holds, and the scan reads only the
// header.
func withFactor(t *testing.T, data []byte, n string) []byte {
	t.Helper()
	head, rest, _ := bytes.Cut(bytes.Clone(data[len(sealHeader):]), []byte("\n"))
	i := bytes.LastIndexByte(head, ' ')
	out := append([]byte(sealHeader), head[:i+1]...)
	return append(append(append(out, n...), '\n'), rest...)
}

// cheap protects plain with the age library at work factor 10, as another
// writer may. Few runs of scrypt at 18 keep the test quick under the race
// detector.
func cheap(t *testing.T, plain []byte, passphrase string) []byte {
	t.Helper()
	to, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		t.Fatal(err)
	}
	to.SetWorkFactor(10)
	var out bytes.Buffer
	w, _ := age.Encrypt(&out, to)
	w.Write(plain)
	w.Close()
	return out.Bytes()
}

// TestProtectKey: a key file that bean protects opens with the passphrase
// and no other. The scan reads the work factor before any work, and the
// ceiling is a limit of this reader: 20 passes the scan, and 21 does not.
func TestProtectKey(t *testing.T) {
	key := newKey(t)
	plain := []byte("# public key: " + key.Recipient().String() + "\n" + key.String() + "\n")
	data, err := ProtectKey(plain, "pass phrase ")
	if err != nil {
		t.Fatal(err)
	}
	if p, err := ScanKey(data); !p || err != nil {
		t.Fatalf("scan: %v %v", p, err)
	}
	if p, err := ScanKey(plain); p || err != nil {
		t.Errorf("a plain key file: %v %v", p, err)
	}
	got, err := OpenKey(data, "pass phrase ")
	if err != nil || got.String() != key.String() {
		t.Fatalf("open: %v", err)
	}
	if !bytes.Contains(data, []byte("-> scrypt ")) || !bytes.Contains(data[:100], []byte(" 18\n")) {
		t.Errorf("not factor 18: %q", data[:60])
	}
	// The rest is of a file of factor 10.
	data = cheap(t, plain, "pass phrase ")
	for _, wrong := range []string{"pass phrase", "Pass phrase ", ""} {
		if _, err := OpenKey(data, wrong); err != ErrKeyPassphrase {
			t.Errorf("%q: %v", wrong, err)
		}
	}
	if _, err := OpenKey(plain, "x"); err == nil {
		t.Error("OpenKey opens a plain file")
	}
	for n, ok := range map[string]bool{"1": true, "18": true, "20": true, "21": false, "30": false, "99999999999999999999": false} {
		_, err := ScanKey(withFactor(t, data, n))
		if (err == nil) != ok || !ok && !strings.Contains(err.Error(), "work factor "+n+", and this bean does at most 20") {
			t.Errorf("work factor %s: %v", n, err)
		}
	}
	for _, n := range []string{"018", "0", "-1", "18 x", "1e3", ""} {
		if _, err := ScanKey(withFactor(t, data, n)); err == nil || !strings.Contains(err.Error(), "its header is damaged") {
			t.Errorf("work factor %q: %v", n, err)
		}
	}
	// A salt that is not 16 bytes in canonical base64.
	head, _, _ := bytes.Cut(data[len(sealHeader):], []byte("\n"))
	salt := bytes.Fields(head)[2]
	for _, bad := range [][]byte{salt[:len(salt)-1], append(bytes.Clone(salt), '='), append(bytes.Clone(salt), 'A', 'A')} {
		if _, err := ScanKey(bytes.Replace(data, salt, bad, 1)); err == nil || !strings.Contains(err.Error(), "its header is damaged") {
			t.Errorf("salt %q: %v", bad, err)
		}
	}
	// The header changed after the scan's fields: the salt is another, so
	// the passphrase does not open it. The last byte changed: it opens,
	// and does not read whole.
	other := bytes.Clone(data)
	at := bytes.Index(other, salt)
	other[at] = map[bool]byte{true: 'B', false: 'A'}[other[at] == 'A']
	if _, err := OpenKey(other, "pass phrase "); err != ErrKeyPassphrase {
		t.Errorf("a changed salt: %v", err)
	}
	last := bytes.Clone(data)
	last[len(last)-1] ^= 1
	if _, err := OpenKey(last, "pass phrase "); err != ErrKeyDamaged {
		t.Errorf("a changed last byte: %v", err)
	}
	// A header that does not read: the stanza's body is short, or the MAC
	// is not base64. The passphrase is not tried, and bean does not say
	// that it is right.
	lines := bytes.SplitN(data, []byte("\n"), 4)
	short := bytes.Join([][]byte{lines[0], lines[1], []byte("AAAA"), lines[3]}, []byte("\n"))
	mac := bytes.Join([][]byte{lines[0], lines[1], lines[2], append([]byte("--- !!!!\n"), lines[3][bytes.IndexByte(lines[3], '\n')+1:]...)}, []byte("\n"))
	for name, bad := range map[string][]byte{"a short stanza body": short, "a MAC that is not base64": mac} {
		for _, pass := range []string{"pass phrase ", "wrong"} {
			if _, err := OpenKey(bad, pass); err != ErrKeyHeader {
				t.Errorf("%s, with %q: %v", name, pass, err)
			}
		}
	}
	// What opens must be a plain key file: not two keys, not an age file,
	// and not more than a key file holds.
	for name, inside := range map[string][]byte{
		"two keys":         append(bytes.Clone(plain), newKey(t).String()+"\n"...),
		"an age file":      data,
		"no key":           []byte("my notes\n"),
		"more than 64 KiB": append(bytes.Repeat([]byte("# x\n"), 17<<10), plain...),
	} {
		wrapped := cheap(t, inside, "p")
		if _, err := OpenKey(wrapped, "p"); err != ErrKeyInside {
			t.Errorf("%s inside: %v", name, err)
		}
	}
	for _, e := range []error{ErrKeyPassphrase, ErrKeyDamaged, ErrKeyInside, ErrKeyHeader} {
		if strings.Contains(e.Error(), "%") || strings.Contains(e.Error(), "-plain") {
			t.Errorf("a line about a key file is not fixed: %s", e)
		}
	}
}
