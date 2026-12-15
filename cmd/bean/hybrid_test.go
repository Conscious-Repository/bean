package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/Conscious-Repository/bean/core"
	"github.com/Conscious-Repository/bean/internal/bundle"
)

const classicalPrompt = "Anything else cancels."

func classicalKey(t *testing.T) *age.X25519Identity {
	t.Helper()
	k, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestAddressOutMakesAHybridKey(t *testing.T) {
	path, addr, words := newAddress(t, "reader.key")
	key, err := bundle.ParseKey(mustRead(t, path))
	if err != nil || !bundle.IsHybrid(bundle.AddressOf(key)) || len(addr) != 1959 || !strings.HasPrefix(addr, "age1pq1") || words != bundle.AddressWords(addr) {
		t.Fatalf("new reader key: %v", err)
	}
	old := classicalKey(t)
	legacy := filepath.Join(t.TempDir(), "old.key")
	if err := os.WriteFile(legacy, []byte(old.String()+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out, _, code := run(t, t.TempDir(), "", "address", "-key", legacy)
	if code != 0 || lineAfter(out, "address ") != old.Recipient().String() || !strings.Contains(out, "Give this address to no new sender") || strings.Contains(out, old.String()) {
		t.Fatal("the old address needs its warning and must keep the key secret")
	}
}

func TestShareStopsAtAClassicalAddress(t *testing.T) {
	f := newShareFor(t)
	addr := classicalKey(t).Recipient().String()
	out := filepath.Join(f.where, "stop.bean")
	for _, answer := range []string{"y", "", "CLASSICAL ONCE", "classical once "} {
		seen, code := onTerminal(t, f.log, [][2]string{{permitGateLine, bundle.AddressWords(addr)}, {classicalPrompt, answer}},
			"share", "-for", addr, "-out", out, f.record)
		if code != 1 || !strings.Contains(seen, "the classical seal was cancelled") {
			t.Fatalf("answer %q: %d\n%s", answer, code, seen)
		}
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) || shares(t, f.log) != 1 {
		t.Fatal("a cancelled share left a file or a record")
	}
	if _, err, code := run(t, f.log, "", "share", "-for", addr, "-address-words", f.words, "-out", out, f.record); code != 1 || !strings.Contains(err, "not the address words") || strings.Contains(err, "classical") {
		t.Fatal("check the address words before asking for the exception")
	}
}

func TestReplyStopsAtAClassicalAddress(t *testing.T) {
	_, log, pkg, words, ids := replyLogs(t)
	addr := classicalKey(t).Recipient().String()
	out := filepath.Join(t.TempDir(), "reply.bean")
	args := []string{"reply", "-to", pkg, "-for", addr, "-address-words", bundle.AddressWords(addr), "-out", out, "-yes", ids[0], "note"}
	if _, errs, code := run(t, log, "classical once\n"+words+"\n", args...); code != 1 || !strings.Contains(errs, "no terminal") || strings.Contains(errs, "Type the six words") {
		t.Fatalf("a pipe must stop before reading the share: %s", errs)
	}
	seen, code := onTerminal(t, log, [][2]string{{classicalPrompt, "y"}}, args...)
	if n, _ := replies(t, log); code != 1 || !strings.Contains(seen, "cancelled") || n != 0 {
		t.Fatalf("a cancelled reply: %d\n%s", code, seen)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("a cancelled reply left a file")
	}
	seen, code = onTerminal(t, log, [][2]string{{classicalPrompt, "classical once"}, {"Type the six words", words}}, args...)
	if code != 0 || !strings.Contains(seen, "Classical seal") {
		t.Fatalf("one reply: %d\n%s", code, seen)
	}
}

func TestYesNeverGivesTheException(t *testing.T) {
	f := newShareFor(t)
	addr := classicalKey(t).Recipient().String()
	out := filepath.Join(f.where, "stop.bean")
	args := []string{"share", "-yes", "-for", addr, "-address-words", bundle.AddressWords(addr), "-out", out, f.record}
	if _, errs, code := run(t, f.log, "classical once\n", args...); code != 1 || !strings.Contains(errs, "no terminal") {
		t.Fatalf("-yes with piped input: %d %s", code, errs)
	}
	for _, stream := range []string{"BEAN_TEST_STDIN", "BEAN_TEST_STDERR"} {
		t.Run(stream, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "stream")
			if err := os.WriteFile(path, []byte("classical once\n"), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv(stream, path)
			seen, code := onTerminal(t, f.log, nil, args...)
			if code != 1 || !strings.Contains(seen+string(mustRead(t, path)), "no terminal") {
				t.Fatalf("one redirected stream: %d\n%s", code, seen)
			}
		})
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) || shares(t, f.log) != 1 {
		t.Fatal("-yes left a package or a share")
	}
}

func TestClassicalOnceAtATerminal(t *testing.T) {
	f := newShareFor(t)
	k := classicalKey(t)
	addr := k.Recipient().String()
	send := func(file, answer string) (string, int) {
		// Type both lines at once. A new stdin reader could lose the second.
		return onTerminal(t, f.log, [][2]string{{permitGateLine, bundle.AddressWords(addr) + "\n" + answer}},
			"share", "-for", addr, "-yes", "-out", file, f.record)
	}
	first, second := filepath.Join(f.where, "one.bean"), filepath.Join(f.where, "two.bean")
	if seen, code := send(first, "classical once"); code != 0 || !strings.Contains(seen, classicalPrompt) || !strings.Contains(seen, "Classical seal") {
		t.Fatalf("first package: %d\n%s", code, seen)
	}
	if in := bundle.FromPackageKey(first, mustRead(t, first), k); !bundle.Check(in).OK {
		t.Fatalf("old reader could not open the share: %v", in.Fatal)
	}
	if seen, code := send(second, "n"); code != 1 || !strings.Contains(seen, classicalPrompt) {
		t.Fatalf("second package did not ask again: %d\n%s", code, seen)
	}
	if _, err := os.Stat(second); !os.IsNotExist(err) || shares(t, f.log) != 2 {
		t.Fatal("the exception lasted longer than one package")
	}
}

func TestPermitMakeRefusesAClassicalAddress(t *testing.T) {
	p := newPermitSetup(t)
	p.address = classicalKey(t).Recipient().String()
	seen, code := onTerminal(t, p.log, [][2]string{{permitGateLine, ""}}, p.makeArgs()...)
	if code != 1 || !strings.Contains(seen, "needs a hybrid address") || len(permitFiles(t, p.log)) != 0 {
		t.Fatalf("classical permit: %d\n%s", code, seen)
	}
}

// Write the terms as a previous release did, under the key of a scratch log.
func oldPermit(t *testing.T) permitSetup {
	t.Helper()
	p := newPermitSetup(t)
	p.address = classicalKey(t).Recipient().String()
	p.add(t, "lab.ldl", "100", "-unit", "mg/dL", "-at", "2026-12-02")
	terms := core.PermitTerms{Label: "Ana", Address: p.address, Types: []string{"lab.*"}, Since: permitStart, Out: p.out}
	if _, err := core.Open(p.log).AddPermitTerms(strings.Repeat("a", 32), "", terms, false); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSharePermitRefusesAStoredClassicalAddress(t *testing.T) {
	p := oldPermit(t)
	seen, code := onTerminal(t, p.log, [][2]string{{permitAsk, "n"}}, "share", "-permit", "Ana")
	if code != 1 || !strings.Contains(seen, "standing permission never seals that way") || strings.Contains(seen, classicalPrompt) {
		t.Fatalf("old permission: %d\n%s", code, seen)
	}
	if files, err := os.ReadDir(p.out); err != nil || len(files) != 0 || shares(t, p.log) != 0 {
		t.Fatal("old permission wrote a package or a record")
	}
}

func TestAnOldPermissionStillShowsAndStops(t *testing.T) {
	p := oldPermit(t)
	v, code := p.show(t, "Ana")
	if code != 0 || v.State != "in-force" || v.Address != p.address || !strings.Contains(strings.Join(v.Warnings, " "), "new hybrid address") {
		t.Fatalf("old permission did not show: %d, %s", code, v.State)
	}
	if _, errs, code := run(t, p.log, "", "permit", "stop", "Ana"); code != 0 {
		t.Fatal(errs)
	}
	if v, _ := p.show(t, "Ana"); v.State != "stopped" {
		t.Fatalf("stop: %s", v.State)
	}
	if seen, code := p.share(t); code != 1 || !strings.Contains(seen, "it is stopped") || !strings.Contains(seen, "step 8 of UPGRADING.md") || strings.Contains(seen, "resume it") {
		t.Fatalf("a stopped classical permission needs replacement: %d %s", code, seen)
	}
}

// A share on record without its package still counts. The old series
// must say what needs review without offering a command that will refuse.
func TestLostClassicalPackagePointsToUpgrade(t *testing.T) {
	p := oldPermit(t)
	v, code := p.show(t, "Ana")
	if code != 0 || len(v.Waiting) != 1 {
		t.Fatal("missing the waiting record")
	}
	s := core.Open(p.log)
	ctx := map[string]any{"series": v.Series, "records": []any{v.Waiting[0].ID}, "proof": []any{}, "seal": bundle.SealRecipient}
	id, data, err := s.SignPartial(shareRecordLine(s, 1, ctx))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddSigned(id, data); err != nil {
		t.Fatal(err)
	}
	v, _ = p.show(t, "Ana")
	if len(v.Lost) != 1 || strings.Contains(v.Lost[0], "-again") || !strings.Contains(v.Lost[0], "bean show "+id) {
		t.Fatalf("lost classical package: %v", v.Lost)
	}
	if seen, code := p.share(t, "-again", id); code != 1 || !strings.Contains(seen, "standing permission never seals that way") {
		t.Fatalf("old permission with -again: %d %s", code, seen)
	}
}

func TestShareRecordSaysTheWrap(t *testing.T) {
	f := newShareFor(t)
	if !strings.Contains(f.stdout, "Hybrid seal") {
		t.Fatal("the sender did not see the seal")
	}
	rec, _, code := run(t, f.log, "", "ls", "-json", "-type", "share")
	if code != 0 || !strings.Contains(rec, `"wrap":"mlkem768x25519"`) || !strings.Contains(rec, `"seal":"recipient"`) {
		t.Fatal("missing the signed wrap")
	}
	// Words and folders never acquire a recipient claim.
	for _, extra := range [][]string{nil, {"-seal"}} {
		args := append([]string{"share", "-yes", "-out", filepath.Join(t.TempDir(), "out")}, extra...)
		if _, err, code := run(t, f.log, "", append(args, f.record)...); code != 0 {
			t.Fatal(err)
		}
	}
	rec, _, code = run(t, f.log, "", "ls", "-json", "-type", "share")
	if code != 0 || strings.Count(rec, `"wrap":`) != 1 || strings.Count(rec, `"type":"share"`) != 3 {
		t.Fatal("a plain or six-word share recorded a wrap")
	}
}

// Check the exact records as written, with the last release and the two
// Python readers. A classical test recipient lets all three open the files.
func TestOlderReadersPassOverTheWrap(t *testing.T) {
	if exec.Command("git", "rev-parse", "--verify", "v0.8.12").Run() != nil {
		t.Skip("this checkout has no v0.8.12 tag")
	}
	d := t.TempDir()
	build := exec.Command("sh", "-ec", `git -C ../.. archive v0.8.12 | tar -xf - -C "$1"
cd "$1"
go build -o old ./cmd/bean`, "sh", d)
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("v0.8.12: %v\n%s", err, output)
	}
	old := filepath.Join(d, "old")
	previous := func(dir string, args ...string) string {
		t.Helper()
		got, err := exec.Command(old, append([]string{"-dir", dir}, args...)...).Output()
		if err != nil {
			t.Fatalf("v0.8.12 %s: %v", args[0], err)
		}
		return strings.TrimSpace(string(got))
	}
	// Start with two old logs. The previous release writes the key,
	// share and reply, with no wrap member. Read all three after upgrading.
	sender, peer := t.TempDir(), t.TempDir()
	previous(sender, "init")
	previous(peer, "init")
	path := filepath.Join(d, "classic.key")
	addr := lineAfter(previous(peer, "address", "-out", path, "-plain"), "address ")
	words := bundle.AddressWords(addr)
	id := previous(sender, "add", "weight", "81.2", "-unit", "kg", "-at", "2026-11-02")
	oldShare, oldReply := filepath.Join(d, "old-share.bean"), filepath.Join(d, "old-reply.bean")
	previous(sender, "share", "-out", oldShare, "-yes", "-for", addr, "-address-words", words, id)
	previous(peer, "reply", "-to", oldShare, "-key", path, "-out", oldReply, "-yes", "-for", addr, "-address-words", words, id, "old note")
	for _, file := range []string{oldShare, oldReply} {
		got, errs, code := run(t, t.TempDir(), "", "check-bundle", "-key", path, file)
		want, verdict := 0, "bundle ok"
		if file == oldReply {
			want, verdict = 1, "bean accept -key"
		}
		if code != want || !strings.Contains(got, verdict) || !strings.Contains(got, "Classical seal (X25519).") {
			t.Fatalf("check-bundle: %d %s %s", code, got, errs)
		}
	}
	seen, code := onTerminal(t, sender, [][2]string{{"? [y/N] ", "y"}}, "accept", "-key", path, "-label", "Ana", oldReply)
	if code != 0 || notes(t, sender) != 1 || !strings.Contains(seen, "Classical seal (X25519).") {
		t.Fatalf("accept old reply: %d %s", code, seen)
	}
	_, next, aw := newAddress(t, "new.key")
	out := filepath.Join(d, "new-reply.bean")
	if _, errs, code := run(t, peer, "", "reply", "-to", oldShare, "-key", path, "-out", out, "-yes", "-for", next, "-address-words", aw, id, "new note"); code != 0 {
		t.Fatalf("reply to old share: %s", errs)
	}

	// Now check the other direction, with signed wrap members.
	if exec.Command("python3", "-I", "-c", "import cryptography").Run() != nil {
		t.Skip("Python checkers need cryptography")
	}
	f := newShareFor(t)
	share := filepath.Join(d, "share.bean")
	for _, kind := range []string{"share", "reply"} {
		log, file, checker, verdict := f.log, share, "checkbundle.py", "bundle ok"
		args := []string{"share", f.record}
		if kind == "reply" {
			log, file, checker, verdict = peer, filepath.Join(d, "reply.bean"), "checkreply.py", "This is a reply to a share"
			args = []string{"reply", "-to", share, "-key", path, f.record, "a note"}
		}
		args = append(args, "-out", file, "-for", addr, "-address-words", bundle.AddressWords(addr), "-yes")
		if got, code := onTerminal(t, log, [][2]string{{classicalPrompt, "classical once"}}, args...); code != 0 {
			t.Fatalf("%s: %s", kind, got)
		}
		rec, _, _ := run(t, log, "", "ls", "-all", "-json", "-type", kind)
		if !strings.Contains(rec, `"wrap":"x25519"`) {
			t.Fatalf("%s missing the signed classical wrap", kind)
		}
		got, err := exec.Command(old, "-dir", t.TempDir(), "check-bundle", "-key", path, file).CombinedOutput()
		if !bytes.Contains(got, []byte(verdict)) || (kind == "share") != (err == nil) {
			t.Fatalf("old reader: %v\n%s", err, got)
		}
		opened := filepath.Join(d, "opened-"+kind)
		for _, argv := range [][]string{{"unseal.py", "-key", path, file, opened}, {checker, opened}} {
			argv[0] = filepath.Join(d, "tools", "second", argv[0])
			if got, err := exec.Command("python3", append([]string{"-I"}, argv...)...).CombinedOutput(); err != nil {
				t.Fatalf("%s: %v\n%s", checker, err, got)
			}
		}
	}
}
