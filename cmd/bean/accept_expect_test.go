package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Conscious-Repository/bean/internal/bundle"
)

// The lines of bean accept -signer and -reply.
const (
	replyMatch       = "-reply: this is the reply whose whole id you gave."
	replyDiffers     = "-reply: NOT the reply that you gave."
	replyAllItShows  = "That is all that these lines show. They do not show that a note is true. What you gave is only as good as the way it came to you."
	replyRefusedLine = "reply REFUSED: it is not the one that you named. Its notes are not shown, and nothing was taken."
)

// writeReplyWithID writes a reply and returns its file, its six words, and
// the full reply record id.
func writeReplyWithID(t *testing.T, ana, pkg, words string, pairs ...string) (string, string, string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "reply.bean")
	stdout, errs, code := run(t, ana, words+"\n", append([]string{"reply", "-to", pkg, "-out", out}, pairs...)...)
	if code != 0 {
		t.Fatalf("reply: %d\n%s\n%s", code, stdout, errs)
	}
	rid := lineAfter(stdout, "reply record ")
	if len(rid) != 71 {
		t.Fatalf("no reply record id in:\n%s", stdout)
	}
	return out, firstWords(stdout), rid
}

// TestAcceptExpect: with -signer and -reply, bean accept refuses a reply
// that is not from the signer or not the reply id that the person expects.
// On a refusal, no note is shown and nothing is taken.
func TestAcceptExpect(t *testing.T) {
	ben, ana, pkg, words, ids := replyLogs(t)
	rep, rwords, rid := writeReplyWithID(t, ana, pkg, words, ids[0], "Looks fine to me.")
	anaWords, anaID := idWords(t, ana), identityOf(t, ana)

	// Another peer's identity for mismatch tests.
	bob := t.TempDir()
	run(t, bob, "", "init")
	bobWords, bobID := idWords(t, bob), identityOf(t, bob)

	// Wrong signer (words and full id): refused, no note shown, nothing taken.
	for name, signerArg := range map[string]string{
		"other words": bobWords,
		"other id":    bobID,
	} {
		out, errs, code := run(t, ben, rwords+"\n", "accept", "-yes", "-label", "Ana", "-signer", signerArg, "-reply", rid, rep)
		if code != 1 || !strings.Contains(out, signerDiffers) || !strings.Contains(out, replyMatch) || !strings.Contains(out, replyRefusedLine) || strings.Contains(out, "Looks fine to me.") || strings.Contains(out, replyAllItShows) {
			t.Errorf("%s: exit %d\n%s\n%s", name, code, out, errs)
		}
		if notes(t, ben) != 0 {
			t.Errorf("%s: a note was taken on refusal", name)
		}
	}

	// Wrong reply id (including a near miss differing only in the last digit).
	flip := byte('0')
	if rid[70] == '0' {
		flip = '1'
	}
	near := rid[:70] + string(flip)
	for _, badID := range []string{"sha256:" + strings.Repeat("ab", 32), near} {
		out, errs, code := run(t, ben, rwords+"\n", "accept", "-yes", "-label", "Ana", "-signer", anaWords, "-reply", badID, rep)
		if code != 1 || !strings.Contains(out, wordsMatch) || !strings.Contains(out, replyDiffers) || !strings.Contains(out, replyRefusedLine) || strings.Contains(out, "Looks fine to me.") {
			t.Errorf("wrong reply %s: exit %d\n%s\n%s", badID, code, out, errs)
		}
		if notes(t, ben) != 0 {
			t.Errorf("wrong reply %s: a note was taken on refusal", badID)
		}
	}

	// Right signer (with uppercase and commas) and right reply id: accepted
	// with -yes (six-word seal) and confirmation lines printed.
	out, errs, code := run(t, ben, rwords+"\n", "accept", "-yes", "-label", "Ana", "-signer", " "+strings.ToUpper(strings.ReplaceAll(anaWords, " ", ", "))+" ", "-reply", " "+rid+"\n", rep)
	if code != 0 || !strings.Contains(out, wordsMatch+"\n"+replyMatch+"\n"+replyAllItShows+"\n") || !strings.Contains(out, `took 1 notes of "Ana"`) {
		t.Fatalf("right signer and reply: exit %d\n%s\n%s", code, out, errs)
	}

	// Right signer by full id on a second reply.
	rep2, rwords2, rid2 := writeReplyWithID(t, ana, pkg, words, ids[1], "Second note.")
	out, errs, code = run(t, ben, rwords2+"\n", "accept", "-yes", "-signer", anaID, "-reply", rid2, rep2)
	if code != 0 || !strings.Contains(out, idMatch+"\n"+replyMatch+"\n"+replyAllItShows+"\n") || !strings.Contains(out, `took 1 notes of "Ana"`) {
		t.Fatalf("right signer by id: exit %d\n%s\n%s", code, out, errs)
	}

	// Even when Ana is already paired as "Ana", a reply from Bob checked
	// against -signer Ana refuses for wrong signer, not for name collision.
	bobRep, bobRWords, bobRID := writeReplyWithID(t, bob, pkg, words, ids[0], "From Bob.")
	out, errs, code = run(t, ben, bobRWords+"\n", "accept", "-label", "Ana", "-signer", anaWords, "-reply", bobRID, bobRep)
	if code != 1 || !strings.Contains(out, signerDiffers) || !strings.Contains(out, replyRefusedLine) || strings.Contains(out, "From Bob.") || strings.Contains(errs, "name") {
		t.Errorf("wrong signer with taken label: exit %d\n%s\n%s", code, out, errs)
	}

	// Sealed to a protected key on a terminal: matches and takes on y;
	// refuses an older reply sealed again to the same address.
	const pass = "ben's reply passphrase"
	key, address, aw := cheapKey(t, pass)
	repFor := filepath.Join(t.TempDir(), "for-ben.bean")
	stdout, errs, code := run(t, ana, words+"\n", "reply", "-to", pkg, "-for", address, "-address-words", aw, "-yes", "-out", repFor, ids[2], "Sealed to key.")
	if code != 0 {
		t.Fatalf("reply -for: %d\n%s\n%s", code, stdout, errs)
	}
	ridFor := lineAfter(stdout, "reply record ")
	// Re-seal the older reply to the same address: -reply catches the replay.
	packed, err := bundle.PackFiles(unpacked(t, rep, rwords))
	if err != nil {
		t.Fatal(err)
	}
	to, _ := bundle.ParseAddress(address)
	reSealedBytes, _, err := bundle.SealTo("replay.bean", packed, to, false)
	if err != nil {
		t.Fatal(err)
	}
	replay := filepath.Join(t.TempDir(), "replay.bean")
	os.WriteFile(replay, reSealedBytes, 0o600)
	seen, code := onTerminal(t, ben, [][2]string{{typeKey, pass}}, "accept", "-key", key, "-signer", anaWords, "-reply", ridFor, replay)
	if code != 1 || !strings.Contains(seen, replyDiffers) || !strings.Contains(seen, replyRefusedLine) || !strings.Contains(seen, "does NOT say that this reply was sealed to a key") || strings.Contains(seen, "Looks fine to me.") {
		t.Errorf("re-sealed older reply with -reply: exit %d\n%s", code, seen)
	}
	// The genuine reply passes on terminal with passphrase and y.
	seen, code = onTerminal(t, ben, [][2]string{{typeKey, pass}, {"? [y/N] ", "y"}}, "accept", "-key", key, "-signer", anaWords, "-reply", ridFor, repFor)
	if code != 0 || !strings.Contains(seen, wordsMatch) || !strings.Contains(seen, replyMatch) || !strings.Contains(seen, `took 1 notes of "Ana"`) || strings.Contains(seen, pass) {
		t.Errorf("accept -key -signer -reply on terminal: exit %d\n%s", code, seen)
	}

	// A damaged reply (tampered record inside a valid seal) fails its check
	// and reports that -signer/-reply were not compared.
	tamperedFiles := unpacked(t, rep, rwords)
	for name, b := range tamperedFiles {
		tamperedFiles[name] = append(b, ' ')
		break
	}
	tamperedZip, err := bundle.PackFiles(tamperedFiles)
	if err != nil {
		t.Fatal(err)
	}
	tamperedSeal, _, err := bundle.SealTo("tampered.bean", tamperedZip, to, false)
	if err != nil {
		t.Fatal(err)
	}
	tamperedPath := filepath.Join(t.TempDir(), "tampered.bean")
	os.WriteFile(tamperedPath, tamperedSeal, 0o600)
	seen, code = onTerminal(t, ben, [][2]string{{typeKey, pass}}, "accept", "-key", key, "-signer", anaWords, "-reply", rid, tamperedPath)
	if code != 1 || !strings.Contains(seen, "-signer, -reply: nothing was compared, since the reply did not pass its check") || strings.Contains(seen, wordsMatch) {
		t.Errorf("damaged reply with -signer -reply: exit %d\n%s", code, seen)
	}
}

// TestAcceptExpectUsage: bad values of -signer and -reply are errors of
// use, exit 2, checked before any key file or passphrase is read, and never
// printed back.
func TestAcceptExpectUsage(t *testing.T) {
	ben, ana, pkg, words, ids := replyLogs(t)
	rep, _, rid := writeReplyWithID(t, ana, pkg, words, ids[0], "Note.")
	anaWords := idWords(t, ana)
	w := strings.Fields(anaWords)
	key, _, _ := cheapKey(t, "pass")

	for name, args := range map[string][]string{
		"duplicate -signer":       {"-signer", anaWords, "-signer", anaWords},
		"duplicate -reply":        {"-reply", rid, "-reply", rid},
		"duplicate -words":        {"-words", anaWords, "-words", anaWords},
		"empty -words":            {"-words", ""},
		"both -signer and -words": {"-signer", anaWords, "-words", anaWords},
		"short -signer words":     {"-signer", strings.Join(w[:7], " ")},
		"bad -signer word":        {"-signer", strings.Join(append(w[:7], "notaword"), " ")},
		"short -signer id":        {"-signer", "sha256:abcd"},
		"non-printable -signer":   {"-signer", w[0] + "\t" + strings.Join(w[1:], " ")},
		"bare hex -reply":         {"-reply", rid[7:]},
		"short -reply":            {"-reply", rid[:19]},
		"uppercase -reply":        {"-reply", strings.ToUpper(rid)},
		"non-printable -reply":    {"-reply", rid + "\x07"},
		"-yes with -key -signer":  {"-yes", "-key", key, "-signer", anaWords, "-reply", rid},
	} {
		full := append(append([]string{"accept"}, args...), rep)
		_, errs, code := run(t, ben, "", full...)
		if code != 2 {
			t.Errorf("%s: exit %d, want 2\n%s", name, code, errs)
		}
		if strings.Contains(errs, "notaword") || strings.Contains(errs, "\x07") || strings.Contains(errs, "Type the passphrase") {
			t.Errorf("%s: leaked input or prompted for passphrase:\n%s", name, errs)
		}
	}
}
