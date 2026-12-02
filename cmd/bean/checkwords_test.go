package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Conscious-Repository/bean/core"
)

const checkWordsPrompt = "Type your 24 recovery words on one line, separated by spaces, then Enter."

// TestCheckWords: bean check-words verifies the 24 paper words on a
// terminal with echo off, without writing anything or rotating the key.
// With no terminal it refuses and checks nothing.
func TestCheckWords(t *testing.T) {
	t.Setenv("BEAN_TEST_ECHO", "1")
	dir := t.TempDir()
	out, errs, code := run(t, dir, "", "init")
	if code != 0 {
		t.Fatalf("init: %d\n%s", code, errs)
	}
	words := strings.Join(core.ParseWords(wordsFrom(out)), " ")
	id := identityOf(t, dir)
	idW := idWords(t, dir)
	before, _, _ := run(t, dir, "", "whoami")

	// With no terminal, check-words refuses even if the right words are on stdin.
	stdout, errs, code := run(t, dir, words+"\n", "check-words")
	if code != 1 || !strings.Contains(errs, "there is no terminal to ask on") || strings.Contains(stdout+errs, strings.Fields(words)[0]) {
		t.Errorf("check-words without terminal: exit %d\n%s\n%s", code, stdout, errs)
	}

	// Extra arguments are refused with usage error (exit 2); words never go on argv.
	if _, errs, code := run(t, dir, "", "check-words", "extra"); code != 2 || !strings.Contains(errs, "usage:") {
		t.Errorf("check-words with arg: exit %d\n%s", code, errs)
	}

	// In an empty folder, even on a terminal, check-words fails before prompting.
	empty := t.TempDir()
	if seen, code := onTerminal(t, empty, nil, "check-words"); code != 1 || !strings.Contains(seen, "no log in") || strings.Contains(seen, checkWordsPrompt) {
		t.Errorf("check-words in empty dir: exit %d\n%s", code, seen)
	}

	// On a terminal: matching 24 words pass, echo stays off, words never
	// appear in output, and the key does not change.
	seen, code := onTerminal(t, dir, [][2]string{{checkWordsPrompt, words}}, "check-words")
	if code != 0 || !strings.Contains(seen, "words ok: these 24 words match identity "+id) || !strings.Contains(seen, "identity words "+idW) {
		t.Fatalf("check-words right words: exit %d\n%s", code, seen)
	}
	if !strings.HasSuffix(seen, "echo on\n") {
		t.Errorf("echo was not restored:\n%s", seen)
	}
	_, afterPrompt, ok := strings.Cut(seen, "never in a chat:")
	if !ok {
		t.Fatalf("prompt missing in output:\n%s", seen)
	}
	beforeOK, _, ok := strings.Cut(afterPrompt, "words ok:")
	if !ok || strings.TrimSpace(beforeOK) != "" {
		t.Errorf("typed words were echoed between prompt and verdict: %q", beforeOK)
	}
	if after, _, _ := run(t, dir, "", "whoami"); after != before {
		t.Errorf("check-words changed the log:\nbefore:\n%s\nafter:\n%s", before, after)
	}

	// Uppercase and numbered words also pass.
	var numbered []string
	for i, w := range strings.Fields(words) {
		numbered = append(numbered, strings.ToUpper(w))
		if i == 0 {
			numbered[0] = "1. " + numbered[0]
		}
	}
	if seen, code := onTerminal(t, dir, [][2]string{{checkWordsPrompt, strings.Join(numbered, " ")}}, "check-words"); code != 0 || !strings.Contains(seen, "words ok:") {
		t.Errorf("check-words numbered/upper: exit %d\n%s", code, seen)
	}

	// Still passes after rotating the signing key.
	if _, errs, code := run(t, dir, words+"\n", "rotate", "-seal-all"); code != 0 {
		t.Fatalf("rotate: %d\n%s", code, errs)
	}
	if seen, code := onTerminal(t, dir, [][2]string{{checkWordsPrompt, words}}, "check-words"); code != 0 || !strings.Contains(seen, "words ok:") {
		t.Errorf("check-words after rotate: exit %d\n%s", code, seen)
	}

	// Wrong word fails cleanly without echoing.
	wrong := strings.Fields(words)
	if wrong[0] == "abandon" {
		wrong[0] = "ability"
	} else {
		wrong[0] = "abandon"
	}
	if seen, code := onTerminal(t, dir, [][2]string{{checkWordsPrompt, strings.Join(wrong, " ")}}, "check-words"); code != 1 || !strings.Contains(seen, "seed does not match: these are not the 24 words of this identity, or a word is mistyped") || strings.Contains(seen, "words ok") {
		t.Errorf("check-words wrong word: exit %d\n%s", code, seen)
	}

	// Empty line (accidental Enter) reports no words were typed.
	if seen, code := onTerminal(t, dir, [][2]string{{checkWordsPrompt, ""}}, "check-words"); code != 1 || !strings.Contains(seen, "no words were typed") {
		t.Errorf("check-words empty line: exit %d\n%s", code, seen)
	}

	// Ctrl-D before Enter fails cleanly.
	if seen, code := onTerminal(t, dir, [][2]string{{checkWordsPrompt, "<RAW>abandon\x04\x04"}}, "check-words"); code != 1 || !strings.Contains(seen, "the line ended before Enter") {
		t.Errorf("check-words EOF without Enter: exit %d\n%s", code, seen)
	}

	// Typeahead before the prompt is flushed and ignored.
	t.Setenv("BEAN_TEST_TYPEAHEAD", "typed too early\n")
	seen, code = onTerminal(t, dir, [][2]string{{checkWordsPrompt, words}}, "check-words")
	t.Setenv("BEAN_TEST_TYPEAHEAD", "")
	if code != 0 || !strings.Contains(seen, "words ok:") {
		t.Errorf("check-words with typeahead: exit %d\n%s", code, seen)
	}

	// Missing genesis fails BEFORE prompting for the 24 words.
	broken := t.TempDir()
	if out, errs, code := run(t, broken, "", "init"); code != 0 {
		t.Fatalf("init broken: %d\n%s\n%s", code, out, errs)
	}
	if err := os.RemoveAll(filepath.Join(broken, "objects")); err != nil {
		t.Fatal(err)
	}
	if seen, code := onTerminal(t, broken, nil, "check-words"); code != 1 || !strings.Contains(seen, "input missing") || strings.Contains(seen, checkWordsPrompt) {
		t.Errorf("check-words missing genesis prompted or wrong error: exit %d\n%s", code, seen)
	}
}
