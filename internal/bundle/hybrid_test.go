package bundle

import (
	"bytes"
	"strings"
	"testing"

	"filippo.io/age"
)

func oldKey(t *testing.T) *age.X25519Identity {
	t.Helper()
	k, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestParseKeyTakesBothKinds(t *testing.T) {
	old, next := oldKey(t), newKey(t)
	for _, k := range []Key{old, next} {
		got, err := ParseKey([]byte("# a comment\n" + k.String() + "\n"))
		if err != nil || AddressOf(got).String() != AddressOf(k).String() {
			t.Fatalf("key did not read back: %v", err)
		}
	}
	if _, err := ParseKey([]byte(old.String() + "\n" + next.String() + "\n")); err != ErrKeyFile {
		t.Fatalf("two kinds in one key file: %v", err)
	}
}

func TestParseAddressTakesBothForms(t *testing.T) {
	for _, a := range []Address{oldKey(t).Recipient(), newKey(t).Recipient()} {
		got, err := ParseAddress(a.String())
		if err != nil || IsHybrid(got) != (len(a.String()) == 1959) || got.String() != a.String() {
			t.Fatalf("address of %d characters: %v", len(a.String()), err)
		}
	}
}

func TestParseAddressRefusalNamesBothForms(t *testing.T) {
	a := newKey(t).Recipient().String()
	for _, s := range []string{a[:1958], a + " ", a[:50] + "\n" + a[50:], strings.ToUpper(a), "age1pq1" + strings.Repeat("a", 1952)} {
		_, err := ParseAddress(s)
		if err == nil || strings.Contains(err.Error(), s) {
			t.Fatal("invalid address accepted or printed")
		}
		for _, want := range []string{"age1pq1", "1959", "age1 ", "62", "from bean 0.8.13"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("missing %q in %v", want, err)
			}
		}
		if strings.ContainsAny(s, " \n") && !strings.Contains(err.Error(), "space or a line break") {
			t.Errorf("no whitespace hint: %v", err)
		}
	}
}

func TestAsksKnowsTheHybridStanza(t *testing.T) {
	b := sealFor(t, []byte("one"), newKey(t).Recipient())
	if asks, why := Asks(b); asks != AsksKey || why != "" {
		t.Fatal(asks, why)
	}
	// A hybrid recipient and a classical one must never travel together.
	two := bytes.Replace(b, []byte("\n--- "), []byte("\n-> X25519 A\nAAAA\n--- "), 1)
	if asks, wrap, _ := scanHeader(two); asks != AsksOther || wrap != "" {
		t.Fatalf("two recipients: %q %q", asks, wrap)
	}
}

func TestSealToRefusesAClassicalAddressWithNoLeave(t *testing.T) {
	data, back, err := SealTo("p", []byte("example"), oldKey(t).Recipient(), false)
	if err == nil || !strings.Contains(err.Error(), "classical") || data != nil || back.Opened {
		t.Fatalf("no permission: %d bytes, opened %v, error %v", len(data), back.Opened, err)
	}
}

// A recipient returning the wrong kind of stanza exercises the check
// after wrapping. The file key alone would still open the package.
type wrongStanza struct{ Address }

func TestSealToWritesOneStanza(t *testing.T) {
	packed, err := PackFiles(map[string][]byte{"objects/aa/bb.json": []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []Key{newKey(t), oldKey(t)} {
		a := AddressOf(k)
		b, back, err := SealTo("p", packed, a, !IsHybrid(a))
		if err != nil || !back.Opened {
			t.Fatalf("seal: %v", err)
		}
		head, _, ok := bytes.Cut(b, []byte("\n--- "))
		if !ok || bytes.Count(head, []byte("\n-> ")) != 1 || !FromPackageKey("p", b, k).Opened {
			t.Fatal("expected one stanza that opens with the reader's key")
		}
		want := "X25519"
		if IsHybrid(a) {
			want = "mlkem768x25519"
		}
		if !bytes.HasPrefix(head, []byte(sealHeader+"-> "+want+" ")) {
			t.Fatalf("expected %s", want)
		}
	}
	if b, _, err := SealTo("p", packed, wrongStanza{newKey(t).Recipient()}, true); err == nil || b != nil {
		t.Fatal("the file had the wrong stanza")
	}
}

func TestAnOldKeyOpensAnOldPackage(t *testing.T) {
	old := oldKey(t)
	packed, err := PackFiles(map[string][]byte{"objects/aa/bb.json": []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	b := sealFor(t, packed, old.Recipient())
	if in := FromPackageKey("old", b, old); !in.Opened || in.Wrap != "x25519" || len(in.Records) != 1 {
		t.Fatalf("old package: %v", in.Fatal)
	}
}

func TestTheWrongKeyFileNamesBothKinds(t *testing.T) {
	old, next := oldKey(t), newKey(t)
	for _, c := range []struct {
		to   Address
		key  Key
		want string
	}{{old.Recipient(), next, "older"}, {next.Recipient(), old, "newer"}} {
		b := sealFor(t, []byte("one"), c.to)
		in := FromPackageKey("example.bean", b, c.key)
		if !in.Locked || in.Opened || len(in.Fatal) != 1 || !strings.Contains(in.Fatal[0], "the header says") || !strings.Contains(in.Fatal[0], "classical") || !strings.Contains(in.Fatal[0], "hybrid") || !strings.Contains(in.Fatal[0], "Try your "+c.want+" key file") {
			t.Fatalf("wrong key: %v", in.Fatal)
		}
	}
}
