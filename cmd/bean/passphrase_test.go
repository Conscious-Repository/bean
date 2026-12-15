package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"filippo.io/age"
	"filippo.io/age/armor"

	"github.com/Conscious-Repository/bean/internal/bundle"
)

// The prompts of a passphrase, as onTerminal waits for them.
const (
	choose   = "Choose a passphrase for the new key file"
	again    = "Type the passphrase again, then Enter:"
	typeKey  = "Type the passphrase of the key file"
	notChat  = "Type it only at a terminal that no assistant reads, never in a chat"
	noTermLn = "it has a passphrase, and there is no terminal to ask on: bean asks only when standard input and standard error are both a terminal. Run this command yourself, at a terminal, and redirect neither. No flag takes a passphrase"
)

// cheapKey writes a key file that the age library protected with
// passphrase, at work factor 10, as another writer may: bean reads any
// factor up to its ceiling. Few runs of scrypt at 18 keep the tests quick
// under the race detector. It returns the path, the address and its words.
func cheapKey(t *testing.T, passphrase string) (string, string, string) {
	t.Helper()
	key, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "reader.key")
	os.WriteFile(path, protectAt(t, 10, passphrase, []byte("# public key: "+key.Recipient().String()+"\n"+key.String()+"\n")), 0o600)
	address := key.Recipient().String()
	return path, address, bundle.AddressWords(address)
}

// protectAt protects plain with the age library, at work factor n.
func protectAt(t *testing.T, n int, passphrase string, plain []byte) []byte {
	t.Helper()
	to, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		to.SetWorkFactor(n)
	}
	var out bytes.Buffer
	w, _ := age.Encrypt(&out, to)
	w.Write(plain)
	w.Close()
	return out.Bytes()
}

// TestAddressWithAPassphrase: on a terminal, bean address -out asks twice
// for a passphrase and writes what age -p writes. The passphrase is the
// bytes as typed: a space at its end and letters outside ASCII are kept.
// It is not echoed, and the echo is back when bean ends. bean address -key
// asks for it, and shows the same address. unseal.py recognizes the hybrid
// package without asking for the passphrase of a key it cannot use.
func TestAddressWithAPassphrase(t *testing.T) {
	t.Setenv("BEAN_TEST_ECHO", "1")
	const pass = "grüße 鍵 ключ "
	path := filepath.Join(t.TempDir(), "reader.key")
	seen, code := onTerminal(t, t.TempDir(), [][2]string{{choose, pass}, {again, pass}}, "address", "-out", path)
	address := lineAfter(seen, "address ")
	if code != 0 || !strings.Contains(seen, "wrote the key file "+path+", with a passphrase") || !strings.HasPrefix(address, "age1") {
		t.Fatalf("address -out on a terminal: %d\n%s", code, seen)
	}
	if strings.Contains(seen, "ключ") || strings.Contains(seen, "AGE-SECRET-KEY") || !strings.HasSuffix(seen, "echo on\n") {
		t.Errorf("the passphrase or the key is shown, or the echo is not back:\n%s", seen)
	}
	if !strings.Contains(seen, notChat) || strings.Contains(seen, "-plain") {
		t.Errorf("the prompt does not say where to type, or names -plain:\n%s", seen)
	}
	for _, line := range protectedLines {
		if !strings.Contains(seen, line) {
			t.Errorf("address -out does not say: %s", line)
		}
	}
	if strings.Contains(seen, addressLines[5]) || !strings.Contains(seen, "Write the address and its words down now") {
		t.Errorf("a protected key file gets the lines of a plain one:\n%s", seen)
	}
	// What age -p writes: one scrypt stanza of factor 18, no armor, and the
	// plain key file inside. The age library opens it with the same bytes,
	// and not with the passphrase trimmed.
	data := mustRead(t, path)
	head, _, _ := bytes.Cut(data[len("age-encryption.org/v1\n"):], []byte("\n"))
	if !bundle.IsSealed(data) || !bytes.HasPrefix(head, []byte("-> scrypt ")) || !bytes.HasSuffix(head, []byte(" 18")) {
		t.Fatalf("not an age file of one scrypt stanza of factor 18: %q", head)
	}
	if asks, _ := bundle.Asks(data); asks != bundle.AsksWords {
		t.Errorf("more than one stanza: %s", asks)
	}
	id, _ := age.NewScryptIdentity(pass)
	r, err := age.Decrypt(bytes.NewReader(data), id)
	if err != nil {
		t.Fatal(err)
	}
	var plain bytes.Buffer
	plain.ReadFrom(r)
	if key, err := bundle.ParseKey(plain.Bytes()); err != nil || bundle.AddressOf(key).String() != address || !strings.HasPrefix(plain.String(), "# public key: "+address+"\n") {
		t.Errorf("what is inside is not the plain key file: %v", err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %04o", info.Mode().Perm())
	}
	// -key asks, and shows the same address and the lines of a protected
	// file.
	seen, code = onTerminal(t, t.TempDir(), [][2]string{{typeKey, pass}}, "address", "-key", path)
	if code != 0 || lineAfter(seen, "address ") != address || strings.Contains(seen, "ключ") || !strings.Contains(seen, protectedLines[1]) || strings.Contains(seen, "Write the address") {
		t.Errorf("address -key with the passphrase: %d\n%s", code, seen)
	}
	// With no passphrase, the unsupported package must be named first.
	py, err := exec.LookPath("python3")
	if err != nil || exec.Command(py, "-I", "-c", "import cryptography").Run() != nil {
		t.Skip("python3 with cryptography is needed for unseal.py")
	}
	log := t.TempDir()
	run(t, log, "", "init")
	rec, _, _ := run(t, log, "", "add", "weight", "81.2", "-unit", "kg")
	pkg := filepath.Join(t.TempDir(), "p.bean")
	if out, errs, code := run(t, log, "", "share", "-yes", "-for", address, "-address-words", lineAfter(seen, "address words "), "-out", pkg, strings.TrimSpace(rec)); code != 0 {
		t.Fatalf("share -for: %d\n%s%s", code, out, errs)
	}
	cmd := exec.Command(py, "-I", "../../tools/second/unseal.py", "-key", path, pkg, filepath.Join(t.TempDir(), "opened"))
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "does not open a hybrid package") {
		t.Errorf("unseal.py without a passphrase: %s", out)
	}
}

// TestPassphraseBytes: bean reads the bytes of the line as typed. Nothing
// is trimmed or folded, and a passphrase longer than a terminal keeps is
// refused. The files are made by the age library.
func TestPassphraseBytes(t *testing.T) {
	for _, pass := range []string{"trailing space ", " lead", "grüße", "Case", strings.Repeat("x", maxPassphrase)} {
		path, address, _ := cheapKey(t, pass)
		seen, code := onTerminal(t, t.TempDir(), [][2]string{{typeKey, pass}}, "address", "-key", path)
		if code != 0 || lineAfter(seen, "address ") != address {
			t.Errorf("%.20q does not open its file: %d\n%s", pass, code, seen)
		}
		for _, other := range []string{strings.TrimSpace(pass), strings.ToLower(pass), pass + " "} {
			if other == pass || len(other) > maxPassphrase {
				continue
			}
			if seen, code := onTerminal(t, t.TempDir(), [][2]string{{typeKey, other}}, "address", "-key", path); code != 1 || !strings.Contains(seen, "the key file "+path+" "+bundle.ErrKeyPassphrase.Error()) {
				t.Errorf("%.20q opens with %.20q: %d\n%s", pass, other, code, seen)
			}
		}
	}
	path, _, _ := cheapKey(t, "a passphrase")
	long := strings.Repeat("x", maxPassphrase+1)
	if seen, code := onTerminal(t, t.TempDir(), [][2]string{{typeKey, long}}, "address", "-key", path); code != 1 || !strings.Contains(seen, "was not used: the passphrase is longer than 1000 bytes") {
		t.Errorf("a passphrase that a terminal can cut, read: %d\n%s", code, seen)
	}
	where := filepath.Join(t.TempDir(), "long.key")
	seen, code := onTerminal(t, t.TempDir(), [][2]string{{choose, long}}, "address", "-out", where)
	if _, err := os.Stat(where); code != 1 || err == nil || !strings.Contains(seen, "no key was made: the passphrase is longer than 1000 bytes") {
		t.Errorf("a passphrase that a terminal can cut, made: %d\n%s", code, seen)
	}
	// What was typed before the prompt was shown, and is dropped: the line
	// typed at the prompt is the passphrase.
	t.Setenv("BEAN_TEST_TYPEAHEAD", "typed too early\n")
	seen, code = onTerminal(t, t.TempDir(), [][2]string{{typeKey, "a passphrase"}}, "address", "-key", path)
	t.Setenv("BEAN_TEST_TYPEAHEAD", "")
	if code != 0 || !strings.Contains(seen, "address age1") {
		t.Errorf("typed ahead of the prompt: %d\n%s", code, seen)
	}
	// A line that ends at Ctrl-D, not at Enter, is no passphrase: also
	// when it is the start of the right one.
	if seen, code := onTerminal(t, t.TempDir(), [][2]string{{typeKey, "<RAW>a passphrase\x04\x04"}}, "address", "-key", path); code != 1 || !strings.Contains(seen, "was not used: the line ended before Enter, so bean took no passphrase") {
		t.Errorf("a line with no Enter: %d\n%s", code, seen)
	}
	cut := filepath.Join(t.TempDir(), "cut.key")
	if seen, code := onTerminal(t, t.TempDir(), [][2]string{{choose, "<RAW>zz\x04\x04"}}, "address", "-out", cut); code != 1 || !strings.Contains(seen, "no key was made: the line ended before Enter") {
		t.Errorf("a new passphrase with no Enter: %d\n%s", code, seen)
	}
	if _, err := os.Stat(cut); err == nil {
		t.Error("a key file was made from a line with no Enter")
	}
	// An empty line is no passphrase, and costs no work.
	if seen, code := onTerminal(t, t.TempDir(), [][2]string{{typeKey, ""}}, "address", "-key", path); code != 1 || !strings.Contains(seen, bundle.ErrKeyPassphrase.Error()) {
		t.Errorf("an empty passphrase: %d\n%s", code, seen)
	}
	// The mode warning says what is true of a protected file.
	os.Chmod(path, 0o644)
	seen, _ = onTerminal(t, t.TempDir(), [][2]string{{typeKey, "a passphrase"}}, "address", "-key", path)
	if !strings.Contains(seen, "lets other users of this machine read it. Whoever has a copy of the file can guess its passphrase with no limit.") {
		t.Errorf("the mode warning of a protected file:\n%s", seen)
	}
	os.Chmod(path, 0o600)
	// With no terminal bean reads nothing, also what waits on its input.
	out, errs, code := run(t, t.TempDir(), "a passphrase\n", "address", "-key", path)
	if code != 1 || out != "" || !strings.Contains(errs, "bean: the key file "+path+" was not used: "+noTermLn) || strings.Contains(errs, "Type the passphrase") {
		t.Errorf("address -key with no terminal: %d\n%s%s", code, out, errs)
	}
	// Standard input is a terminal, and standard error is not: the prompt
	// would go where the person does not see it.
	errFile := filepath.Join(t.TempDir(), "stderr.txt")
	t.Setenv("BEAN_TEST_STDERR", errFile)
	seen, code = onTerminal(t, t.TempDir(), [][2]string{{typeKey, "a passphrase"}}, "address", "-key", path)
	t.Setenv("BEAN_TEST_STDERR", "")
	said, _ := os.ReadFile(errFile)
	if code != 1 || !strings.Contains(string(said), noTermLn) || strings.Contains(string(said), typeKey) {
		t.Errorf("a terminal for standard input only: %d\n%s\n%s", code, seen, said)
	}
	// Standard error is a terminal, and standard input is a file: bean
	// would read the file, and not what the person types.
	inFile := filepath.Join(t.TempDir(), "stdin.txt")
	os.WriteFile(inFile, []byte("a passphrase\n"), 0o600)
	t.Setenv("BEAN_TEST_STDIN", inFile)
	seen, code = onTerminal(t, t.TempDir(), nil, "address", "-key", path)
	t.Setenv("BEAN_TEST_STDIN", "")
	if code != 1 || !strings.Contains(seen, noTermLn) || strings.Contains(seen, typeKey) {
		t.Errorf("a terminal for standard error only: %d\n%s", code, seen)
	}
}

// TestAddressOutRefusals: bean address -out makes no key when it cannot
// ask, or when the passphrase is empty or typed two ways. No refusal names
// -plain: an assistant that reads it must not be told the way around.
func TestAddressOutRefusals(t *testing.T) {
	where := t.TempDir()
	path := filepath.Join(where, "reader.key")
	cases := []struct {
		name    string
		answers [][2]string
		want    string
	}{
		{"empty", [][2]string{{choose, ""}}, "no key was made: the passphrase is empty. Run bean address -out again, and type one"},
		{"two that differ", [][2]string{{choose, "one passphrase"}, {again, "one passphrase "}}, "no key was made: the two passphrases are not the same. Run bean address -out again"},
	}
	for _, c := range cases {
		seen, code := onTerminal(t, t.TempDir(), c.answers, "address", "-out", path)
		if _, err := os.Stat(path); code != 1 || err == nil || !strings.Contains(seen, c.want) || strings.Contains(seen, "-plain") || strings.Contains(seen, "address age1") {
			t.Errorf("%s: %d\n%s", c.name, code, seen)
		}
	}
	// No terminal, and no -plain: no key, and no word read.
	out, errs, code := run(t, t.TempDir(), "a passphrase\na passphrase\n", "address", "-out", path)
	if _, err := os.Stat(path); code != 1 || err == nil || out != "" || !strings.Contains(errs, "no key was made: bean address asks for a passphrase for the new key file, and there is no terminal to ask on: standard input and standard error must both be a terminal. Run it yourself, at a terminal, and redirect neither") || strings.Contains(errs, "-plain") {
		t.Errorf("address -out with no terminal: %d\n%s%s", code, out, errs)
	}
	// A folder that is not there is named before a passphrase is asked.
	nowhere := filepath.Join(where, "no-such-folder", "reader.key")
	if seen, code := onTerminal(t, t.TempDir(), nil, "address", "-out", nowhere); code != 1 || !strings.Contains(seen, "is not there. Make it first") || strings.Contains(seen, choose) {
		t.Errorf("address -out into a folder that is not there, on a terminal: %d\n%s", code, seen)
	}
	// A file that is there is named before a passphrase is asked.
	os.WriteFile(path, []byte("x"), 0o600)
	if seen, code := onTerminal(t, t.TempDir(), nil, "address", "-out", path); code != 1 || !strings.Contains(seen, "is there already") || strings.Contains(seen, choose) {
		t.Errorf("address -out onto a file, on a terminal: %d\n%s", code, seen)
	}
	// -plain goes with -out only, and writes the plain file of today. The
	// usage line of an error does not name it.
	for _, args := range [][]string{{"address", "-plain", "-key", path}, {"address", "-plain"}, {"address", "-plain=false", "-key", path}, {"address", "-out"}} {
		if _, errs, code := run(t, t.TempDir(), "", args...); code != 2 || strings.Contains(errs, "-plain") {
			t.Errorf("%v: exit %d, want 2\n%s", args, code, errs)
		}
	}
	plain := filepath.Join(where, "plain.key")
	seen, code := onTerminal(t, t.TempDir(), nil, "address", "-plain", "-out", plain)
	if code != 0 || bundle.IsSealed(mustRead(t, plain)) || strings.Contains(seen, "passphrase") || !strings.Contains(seen, addressLines[5]) {
		t.Errorf("address -plain -out on a terminal: %d\n%s", code, seen)
	}
}

// TestPassphraseSignals: Ctrl-C, Ctrl-\, SIGTERM and SIGHUP at the prompt
// end bean, and the terminal echoes again.
func TestPassphraseSignals(t *testing.T) {
	t.Setenv("BEAN_TEST_ECHO", "1")
	path, _, _ := cheapKey(t, "a passphrase")
	for answer, want := range map[string]int{"<CTRL-C>": 130, "<SIGTERM>": 143, "<CTRL-BACKSLASH>": 131, "<SIGHUP>": 129} {
		seen, code := onTerminal(t, t.TempDir(), [][2]string{{typeKey, answer}}, "address", "-key", path)
		if code != want || !strings.HasSuffix(seen, "echo on\n") {
			t.Errorf("%s at the prompt: exit %d, want %d\n%s", answer, code, want, seen)
		}
		out := filepath.Join(t.TempDir(), "new.key")
		seen, code = onTerminal(t, t.TempDir(), [][2]string{{choose, answer}}, "address", "-out", out)
		if _, err := os.Stat(out); code != want || err == nil || !strings.HasSuffix(seen, "echo on\n") {
			t.Errorf("%s at the prompt of -out: exit %d, want %d\n%s", answer, code, want, seen)
		}
	}
}

// TestHideInput: when the echo does not go off, bean asks nothing, and
// puts the modes back.
func TestHideInput(t *testing.T) {
	var state syscall.Termios
	state.Lflag = syscall.ECHO | syscall.ICANON
	get := func(t *syscall.Termios) error { *t = state; return nil }
	sets := 0
	deaf := func(t *syscall.Termios) error { sets++; return nil } // takes the call, changes nothing
	if _, err := hideInput(get, deaf); err == nil || sets != 2 {
		t.Errorf("echo that stays on: %v, %d calls to set", err, sets)
	}
	set := func(t *syscall.Termios) error { state = *t; return nil }
	restore, err := hideInput(get, set)
	if err != nil || state.Lflag&syscall.ECHO != 0 || state.Lflag&syscall.ICANON == 0 {
		t.Fatalf("echo off: %v, %x", err, state.Lflag)
	}
	restore()
	if state.Lflag != syscall.ECHO|syscall.ICANON {
		t.Errorf("not put back: %x", state.Lflag)
	}
	if _, err := hideInput(func(*syscall.Termios) error { return syscall.ENOTTY }, set); err == nil {
		t.Error("a file that is no terminal")
	}
}

// TestKeyFileKinds: what bean says of an age file that is given as a key
// file. Each line is whole and fixed, and holds nothing of the file.
func TestKeyFileKinds(t *testing.T) {
	const pass = "a passphrase"
	path, _, _ := cheapKey(t, pass)
	data := mustRead(t, path)
	where := t.TempDir()
	write := func(name string, b []byte) string {
		p := filepath.Join(where, name)
		os.WriteFile(p, b, 0o600)
		return p
	}
	// A key file that the age library protected, with its own default work
	// factor of 18, opens in bean.
	key, _ := age.GenerateX25519Identity()
	to, _ := age.NewScryptRecipient(pass)
	var lib bytes.Buffer
	w, _ := age.Encrypt(&lib, to)
	w.Write([]byte(key.String() + "\n"))
	w.Close()
	if seen, code := onTerminal(t, t.TempDir(), [][2]string{{typeKey, pass}}, "address", "-key", write("lib.key", lib.Bytes())); code != 0 || lineAfter(seen, "address ") != key.Recipient().String() {
		t.Errorf("a key file that the age library protected: %d\n%s", code, seen)
	}
	// A work factor over the ceiling is refused before any passphrase is
	// asked, so before any work.
	head, rest, _ := bytes.Cut(bytes.Clone(data[len("age-encryption.org/v1\n"):]), []byte("\n"))
	costly := func(n string) []byte {
		h := append(bytes.Clone(head[:bytes.LastIndexByte(head, ' ')+1]), n...)
		return append(append(append([]byte("age-encryption.org/v1\n"), h...), '\n'), rest...)
	}
	for n, want := range map[string]string{
		"21":                   "was not opened: it asks for scrypt work factor 21, and this bean does at most 20.",
		"99999999999999999999": "was not opened: it asks for scrypt work factor 99999999999999999999, and this bean does at most 20.",
		"018":                  "was not used: its header is damaged.",
		"0":                    "was not used: its header is damaged.",
	} {
		seen, code := onTerminal(t, t.TempDir(), nil, "address", "-key", write("costly.key", costly(n)))
		if code != 1 || !strings.Contains(seen, want) || strings.Contains(seen, typeKey) {
			t.Errorf("work factor %s: %d\n%s", n, code, seen)
		}
	}
	// Age files that no passphrase opens, and armor, are refused by their
	// header, with no prompt.
	var armored bytes.Buffer
	a := armor.NewWriter(&armored)
	cheap, _ := age.NewScryptRecipient(pass)
	cheap.SetWorkFactor(10)
	w, _ = age.Encrypt(a, cheap)
	w.Write([]byte(key.String() + "\n"))
	w.Close()
	a.Close()
	k2, _ := age.GenerateX25519Identity()
	var toKey, toTwo bytes.Buffer
	w, _ = age.Encrypt(&toKey, key.Recipient())
	w.Write(data)
	w.Close()
	w, _ = age.Encrypt(&toTwo, key.Recipient(), k2.Recipient())
	w.Write(data)
	w.Close()
	two := append(append([]byte("age-encryption.org/v1\n"), bytes.Clone(head)...), '\n')
	two = append(append(two, "-> X25519 AAAA\nAAAA\n"...), rest...)
	for name, c := range map[string]struct {
		data []byte
		want string
	}{
		"armor":                {armored.Bytes(), "was not used: it is an age file in armor, which bean does not open. The age tool opens such a file. bean reads a plain key file, or one that age -p protected with no -a"},
		"sealed to a key":      {toKey.Bytes(), "was not used: it is an age file that is sealed to a key, and no passphrase opens it."},
		"sealed to two keys":   {toTwo.Bytes(), "was not used: its header has 2 stanzas."},
		"scrypt and one more":  {two, "was not used: its header has 2 stanzas."},
		"a carriage return":    {bytes.Replace(data, append(bytes.Clone(head), '\n'), append(bytes.Clone(head), '\r', '\n'), 1), "was not used: its header holds a carriage return"},
		"a header with no end": {data[:60], "was not used: its header is damaged"},
	} {
		p := write("age.key", c.data)
		seen, code := onTerminal(t, t.TempDir(), nil, "address", "-key", p)
		if code != 1 || !strings.Contains(seen, "the key file "+p+" "+c.want) || strings.Contains(seen, typeKey) {
			t.Errorf("%s: %d\n%s", name, code, seen)
		}
	}
	// A package that is sealed with words is an age file of one scrypt
	// stanza too. Wrong words do not open it. Its words open it, and it
	// holds no key file.
	words, _ := bundle.NewWords()
	sealed, _ := bundle.Seal([]byte("PK\x03\x04 not a key"), words)
	p := write("package.bean", sealed)
	if seen, code := onTerminal(t, t.TempDir(), [][2]string{{typeKey, pass}}, "address", "-key", p); code != 1 || !strings.Contains(seen, bundle.ErrKeyPassphrase.Error()) {
		t.Errorf("a package given as a key file: %d\n%s", code, seen)
	}
	if seen, code := onTerminal(t, t.TempDir(), [][2]string{{typeKey, words}}, "address", "-key", p); code != 1 || !strings.Contains(seen, "the key file "+p+" "+bundle.ErrKeyInside.Error()) || strings.Contains(seen, "PK") {
		t.Errorf("a package opened as a key file: %d\n%s", code, seen)
	}
	// One changed byte at the end: the passphrase is right, and the file
	// does not read whole.
	broken := bytes.Clone(data)
	broken[len(broken)-1] ^= 1
	if seen, code := onTerminal(t, t.TempDir(), [][2]string{{typeKey, pass}}, "address", "-key", write("broken.key", broken)); code != 1 || !strings.Contains(seen, bundle.ErrKeyDamaged.Error()) {
		t.Errorf("a changed last byte: %d\n%s", code, seen)
	}
}

// TestOpenWithAProtectedKey: check-bundle, reply -to and accept open with
// a protected key file, on a terminal, and ask for the passphrase only for
// a package that is sealed to a key. With no terminal they read nothing.
// -yes never stands in for the passphrase. unseal.py still opens a
// classical package with a protected key.
func TestOpenWithAProtectedKey(t *testing.T) {
	const pass = "ben's passphrase"
	key, address, words := cheapKey(t, pass)
	f := shareFor{log: t.TempDir(), where: t.TempDir()}
	run(t, f.log, "", "init")
	id, _, _ := run(t, f.log, "", "add", "weight", "81.2", "-unit", "kg", "-at", "2026-11-02")
	f.pkg = filepath.Join(f.where, "p.bean")
	if out, errs, code := run(t, f.log, "", "share", "-yes", "-for", address, "-address-words", words, "-out", f.pkg, strings.TrimSpace(id)); code != 0 {
		t.Fatalf("share -for: %d\n%s%s", code, out, errs)
	}
	reader := t.TempDir()
	seen, code := onTerminal(t, reader, [][2]string{{typeKey, pass}}, "check-bundle", "-key", key, f.pkg)
	if code != 0 || !strings.Contains(seen, "bundle ok") || strings.Contains(seen, pass) {
		t.Errorf("check-bundle -key with the passphrase: %d\n%s", code, seen)
	}
	seen, code = onTerminal(t, reader, [][2]string{{typeKey, "not it"}}, "check-bundle", "-key", key, f.pkg)
	if code != 1 || !strings.Contains(seen, "problem: the key file "+key+" "+bundle.ErrKeyPassphrase.Error()) || !strings.Contains(seen, "the package did not open: nothing was checked") {
		t.Errorf("check-bundle -key with a wrong passphrase: %d\n%s", code, seen)
	}
	stdout, _, code := run(t, reader, pass+"\n", "check-bundle", "-key", key, f.pkg)
	if code != 1 || !strings.Contains(stdout, noTermLn) || strings.Contains(stdout, "bundle ok") {
		t.Errorf("check-bundle -key with no terminal: %d\n%s", code, stdout)
	}
	// What can be refused with no key is refused before the passphrase is
	// asked: -unpack into a folder that is there, and an id that is none.
	there := t.TempDir()
	if seen, code := onTerminal(t, reader, nil, "check-bundle", "-key", key, "-unpack", there, f.pkg); code != 1 || !strings.Contains(seen, "nothing was unpacked: "+there+" is there already") || strings.Contains(seen, typeKey) {
		t.Errorf("-unpack into a folder that is there: %d\n%s", code, seen)
	}
	if seen, code := onTerminal(t, f.log, nil, "reply", "-to", f.pkg, "-key", key, "-out", filepath.Join(t.TempDir(), "r.bean"), "sha256:00", "A note."); code != 2 || !strings.Contains(seen, "is not an id") || strings.Contains(seen, typeKey) {
		t.Errorf("reply -to with an id that is none: %d\n%s", code, seen)
	}
	// A package that asks for no key: the passphrase is not asked.
	plain := filepath.Join(f.where, "plain")
	run(t, f.log, "", "share", "-yes", "-out", plain, strings.TrimSpace(id))
	if seen, code := onTerminal(t, reader, nil, "check-bundle", "-key", key, plain); code != 0 || strings.Contains(seen, typeKey) {
		t.Errorf("a folder with -key: %d\n%s", code, seen)
	}
	// For the Python opener use a classical key with the same passphrase.
	if py, err := exec.LookPath("python3"); err == nil && exec.Command(py, "-I", "-c", "import cryptography").Run() == nil {
		old := classicalKey(t)
		key := filepath.Join(f.where, "old.key")
		if err := os.WriteFile(key, protectAt(t, 10, pass, []byte(old.String()+"\n")), 0o600); err != nil {
			t.Fatal(err)
		}
		pkg := filepath.Join(f.where, "classical.bean")
		a := old.Recipient().String()
		seen, code := onTerminal(t, f.log, [][2]string{{classicalPrompt, "classical once"}}, "share", "-yes", "-for", a, "-address-words", bundle.AddressWords(a), "-out", pkg, strings.TrimSpace(id))
		if code != 0 {
			t.Fatalf("classical package: %s", seen)
		}
		if got, code := onTerminal(t, reader, [][2]string{{typeKey, pass}}, "check-bundle", "-key", key, pkg); code != 0 || !strings.Contains(got, "bundle ok") {
			t.Fatalf("old protected key: %s", got)
		}
		opened := filepath.Join(t.TempDir(), "opened")
		cmd := exec.Command(py, "-I", "../../tools/second/unseal.py", "-key", key, pkg, opened)
		cmd.Stdin = strings.NewReader(pass + "\n")
		if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "opened into") {
			t.Errorf("unseal.py with a protected key file: %v\n%s", err, out)
		}
		cmd = exec.Command(py, "-I", "../../tools/second/unseal.py", "-key", key, pkg, opened+"2")
		cmd.Stdin = strings.NewReader("not it\n")
		if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "the key file did not open") {
			t.Errorf("unseal.py with a wrong passphrase: %v\n%s", err, out)
		}
		// The ceiling of unseal.py is read before any work, as bean's is.
		head, rest, _ := bytes.Cut(bytes.Clone(mustRead(t, key)[len("age-encryption.org/v1\n"):]), []byte("\n"))
		costly := append(append([]byte("age-encryption.org/v1\n"), head[:bytes.LastIndexByte(head, ' ')+1]...), "21\n"...)
		os.WriteFile(filepath.Join(f.where, "costly.key"), append(costly, rest...), 0o600)
		cmd = exec.Command(py, "-I", "../../tools/second/unseal.py", "-key", filepath.Join(f.where, "costly.key"), pkg, opened+"3")
		cmd.Stdin = strings.NewReader(pass + "\n")
		if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "it asks for scrypt work factor 21, and this tool does at most 20") {
			t.Errorf("unseal.py with a work factor over its ceiling: %v\n%s", err, out)
		}
	} else {
		t.Log("python3 with cryptography is needed for unseal.py")
	}
	// A reply to a protected address, and its acceptance. -yes skips the
	// question of reply -for, and never the passphrase.
	ben, ana, wpkg, six, ids := replyLogs(t)
	const gate, sixPrompt, ask = "Type the eight address words that the person you reply to gave you, then Enter:", "Type the six words of this package, then Enter:", "? [y/N] "
	out := filepath.Join(t.TempDir(), "r.bean")
	if seen, code := onTerminal(t, ana, [][2]string{{gate, words}, {sixPrompt, six}}, "reply", "-yes", "-to", wpkg, "-for", address, "-out", out, ids[0], "A note."); code != 0 {
		t.Fatalf("reply -for a protected address: %d\n%s", code, seen)
	}
	accept := []string{"accept", "-key", key, "-label", "Ana", out}
	if _, errs, code := run(t, ben, pass+"\ny\n", accept...); code != 1 || !strings.Contains(errs, noTermLn) || notes(t, ben) != 0 {
		t.Errorf("accept -key with no terminal: %d\n%s", code, errs)
	}
	if _, _, code := run(t, ben, "", "accept", "-yes", "-key", key, "-words", "x", "-label", "Ana", out); code != 2 {
		t.Errorf("accept -yes -key: exit %d, want 2", code)
	}
	seen, code = onTerminal(t, ben, [][2]string{{typeKey, pass}, {ask, "y"}}, accept...)
	if code != 0 || notes(t, ben) != 1 || strings.Contains(seen, pass) {
		t.Errorf("accept -key with the passphrase: %d\n%s", code, seen)
	}
	// reply -to a package sealed to the protected address, with -yes: the
	// passphrase is still asked, and with no terminal bean refuses.
	r2 := filepath.Join(t.TempDir(), "r2.bean")
	_, fAddress, fWords := newAddress(t, "f.key")
	if _, errs, code := run(t, f.log, pass+"\n", "reply", "-yes", "-to", f.pkg, "-key", key, "-for", fAddress, "-address-words", fWords, "-out", r2, strings.TrimSpace(id), "A note."); code != 1 || !strings.Contains(errs, noTermLn) {
		t.Errorf("reply -yes -key with no terminal: %d\n%s", code, errs)
	}
}
