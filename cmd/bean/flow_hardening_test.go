package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Conscious-Repository/bean/core"
)

// TestInteractiveSecretPromptsHideEcho: bean init -nostr - and bean rotate
// hide typed secrets via kernel ioctl (no stty from PATH) and restore echo
// on both success and failure.
func TestInteractiveSecretPromptsHideEcho(t *testing.T) {
	t.Setenv("BEAN_TEST_ECHO", "1")
	const nsecHex = "0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20"
	dir := t.TempDir()
	// Empty PATH proves init -nostr - does not shell out to stty.
	seen, code := onTerminal(t, dir, [][2]string{{"paste the nsec", nsecHex}}, "init", "-nostr", "-")
	if code != 0 || !strings.Contains(seen, "identity sha256:") || !strings.Contains(seen, "npub npub1") {
		t.Fatalf("init -nostr - on terminal: exit %d\n%s", code, seen)
	}
	if strings.Contains(seen, nsecHex) || !strings.HasSuffix(seen, "echo on\n") {
		t.Errorf("init -nostr - echoed secret or did not restore echo:\n%s", seen)
	}

	// Extract the 24 numbered words from PTY output (which interleaves stderr).
	var picked []string
	for _, line := range strings.Split(seen, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.HasSuffix(f[0], ".") && core.IsWord(f[1]) {
			picked = append(picked, f[1])
		}
	}
	if len(picked) != 24 {
		t.Fatalf("expected 24 recovery words in init output, got %d:\n%s", len(picked), seen)
	}
	words := strings.Join(picked, " ")
	first := "abandon"
	if picked[0] == "abandon" {
		first = "ability"
	}
	wrong := first + " " + strings.Join(picked[1:], " ")
	seen, code = onTerminal(t, dir, [][2]string{{"Nothing shows as you type:", "<RAW>" + wrong + "\n\x04"}}, "rotate", "-seal-all")
	if code != 1 || !strings.Contains(seen, "seed does not match") {
		t.Fatalf("rotate wrong words on terminal: exit %d\n%s", code, seen)
	}
	if strings.Contains(seen, wrong) || !strings.HasSuffix(seen, "echo on\n") {
		t.Errorf("rotate wrong words echoed words or left echo off:\n%s", seen)
	}

	// Right words on interactive rotate: succeeds without echoing words and restores echo.
	seen, code = onTerminal(t, dir, [][2]string{{"Nothing shows as you type:", "<RAW>" + words + "\n\x04"}}, "rotate", "-seal-all")
	if code != 0 || !strings.Contains(seen, "rotated to ") {
		t.Fatalf("rotate right words on terminal: exit %d\n%s", code, seen)
	}
	if strings.Contains(seen, words) || !strings.HasSuffix(seen, "echo on\n") {
		t.Errorf("rotate right words echoed words or left echo off:\n%s", seen)
	}

	// Standard input is a terminal, and standard error is not: the prompt
	// would go where the person does not see it. rotate and restore stop
	// before they write anything, also restore -export into a new folder,
	// and leave the echo on. The key does not change.
	export := t.TempDir()
	if _, errs, code := run(t, dir, "", "export", export); code != 0 {
		t.Fatalf("export: %s", errs)
	}
	key, _ := os.ReadFile(filepath.Join(dir, "local", "signing-key"))
	fresh := t.TempDir()
	for _, args := range [][]string{{"rotate", "-seal-all"}, {"restore", "-seal-all"}, {"-dir", fresh, "restore", "-export", export, "-seal-all"}} {
		errFile := filepath.Join(t.TempDir(), "stderr.txt")
		t.Setenv("BEAN_TEST_STDERR", errFile)
		seen, code = onTerminal(t, dir, nil, args...)
		t.Setenv("BEAN_TEST_STDERR", "")
		said, _ := os.ReadFile(errFile)
		if code != 1 || !strings.Contains(string(said), "nothing was done, and the 24 words were not read: standard input is a terminal, and standard error is not") || !strings.HasSuffix(seen, "echo on\n") {
			t.Errorf("%v with standard error redirected: exit %d\n%s\n%s", args, code, seen, said)
		}
	}
	if now, _ := os.ReadFile(filepath.Join(dir, "local", "signing-key")); len(key) == 0 || string(now) != string(key) {
		t.Errorf("the signing key changed after a refusal")
	}
	if left, _ := os.ReadDir(fresh); len(left) != 0 {
		t.Errorf("restore -export wrote into the new folder before it refused: %v", left)
	}
	// -list writes nothing and reads no words, so it still works there.
	t.Setenv("BEAN_TEST_STDERR", filepath.Join(t.TempDir(), "stderr.txt"))
	seen, code = onTerminal(t, dir, nil, "rotate", "-list")
	t.Setenv("BEAN_TEST_STDERR", "")
	if code != 0 || strings.Contains(seen, "nothing was done") {
		t.Errorf("rotate -list with standard error redirected: exit %d\n%s", code, seen)
	}
	// init -nostr - reads the nsec the same way, and makes no log.
	errFile := filepath.Join(t.TempDir(), "stderr.txt")
	t.Setenv("BEAN_TEST_STDERR", errFile)
	newLog := filepath.Join(t.TempDir(), "log")
	seen, code = onTerminal(t, newLog, nil, "init", "-nostr", "-")
	t.Setenv("BEAN_TEST_STDERR", "")
	said, _ := os.ReadFile(errFile)
	if _, err := os.Stat(newLog); code != 1 || err == nil || !strings.Contains(string(said), "the secret was not read: standard input is a terminal, and standard error is not") || !strings.HasSuffix(seen, "echo on\n") {
		t.Errorf("init -nostr - with standard error redirected: exit %d\n%s\n%s", code, seen, said)
	}
}

// TestEmptyFlagsRejected: explicitly passing an empty value to filter or
// target flags (e.g. an unset shell variable) exits 2 instead of silently
// widening a share, dropping a filter, or adding an unlinked record.
func TestEmptyFlagsRejected(t *testing.T) {
	dir := t.TempDir()
	if _, errs, code := run(t, dir, "", "init"); code != 0 {
		t.Fatalf("init: %s", errs)
	}
	rec, _, _ := run(t, dir, "", "add", "weight", "81.2", "-unit", "kg", "-at", "2026-11-01")
	rec = strings.TrimSpace(rec)
	outPkg := filepath.Join(t.TempDir(), "s.bean")

	for name, args := range map[string][]string{
		"init -nostr":          {"init", "-nostr", ""},
		"ls -type":             {"ls", "-type", ""},
		"ls -since":            {"ls", "-since", ""},
		"ls -until":            {"ls", "-until", ""},
		"ls -author":           {"ls", "-author", ""},
		"add -unit":            {"add", "weight", "81.2", "-unit", ""},
		"add -at":              {"add", "weight", "81.2", "-at", ""},
		"add -about":           {"add", "note", "hi", "-about", ""},
		"add -corrects":        {"add", "weight", "80", "-corrects", ""},
		"add -photo":           {"add", "weight", "80", "-photo", ""},
		"share -since":         {"share", "-out", outPkg, "-seal", "-yes", "-type", "weight", "-since", ""},
		"share -until":         {"share", "-out", outPkg, "-seal", "-yes", "-type", "weight", "-until", ""},
		"share -type":          {"share", "-out", outPkg, "-seal", "-yes", "-type", "", rec},
		"check-bundle -unpack": {"check-bundle", "-unpack", "", outPkg},
		"accept -label":        {"accept", "-label", "", outPkg},
		"rotate -nostr":        {"rotate", "-nostr", ""},
		"rotate -no-seal":      {"rotate", "-seal-all", "-no-seal", ""},
		"rotate -no-seal-file": {"rotate", "-seal-all", "-no-seal-file", ""},
		"restore -identity":    {"restore", "-identity", ""},
		"restore -export":      {"restore", "-export", ""},
		"migrate -nostr":       {"migrate", "-nostr", "", filepath.Join(t.TempDir(), "m")},
		"migrate -also":        {"migrate", "-also", "", filepath.Join(t.TempDir(), "m")},
		"migrate -also-file":   {"migrate", "-also-file", "", filepath.Join(t.TempDir(), "m")},
		"global -dir":          {"-dir", "", "ls"},
		"purge -reason":        {"purge", "-reason", "", rec},
		"agent init -label":    {"agent", "init", "-label", ""},
		"agent init -identity": {"agent", "init", "-identity", ""},
		"agent pair -label":    {"agent", "pair", "npub1x", "-label", ""},
		"agent pair -identity": {"agent", "pair", "npub1x", "-identity", "sha256:00"},
		"mcp -label no -write": {"mcp", "-label", "claude"},
		"mcp -write -label":    {"mcp", "-write", "-label", ""},
		"accept -words":        {"accept", "-words", "", outPkg},
		"compare -pack":        {"compare", "-pack", "", "-type", "weight"},
		"compare -cohort":      {"compare", "-pack", outPkg, "-cohort", "", "-type", "weight"},
		"coverage -assets":     {"coverage", "-sources", outPkg, "-assets", "", "-cohort", "x"},
		"coverage -cohort":     {"coverage", "-sources", outPkg, "-cohort", ""},
		"coverage -report":     {"coverage", "-sources", outPkg, "-cohort", "x", "-report", ""},
	} {
		// Use an empty dir for init/restore so needsLog/already-init don't mask exit 2.
		d := dir
		if args[0] == "init" || args[0] == "restore" {
			d = t.TempDir()
		}
		_, errs, code := run(t, d, "", args...)
		if code != 2 {
			t.Errorf("%s (%v): exit %d, want 2\n%s", name, args, code, errs)
		}
		// Each refusal of an empty value says so. The two others refuse a
		// flag that does not go with the command.
		if name != "mcp -label no -write" && name != "agent pair -identity" && !strings.Contains(errs, "It was given empty, as from a shell variable that is not set") {
			t.Errorf("%s (%v): the refusal does not say that the value was empty\n%s", name, args, errs)
		}
	}

	// The refusal says that the value was empty, as from a variable that is
	// not set, and -dir names the fallback that it no longer takes.
	for _, args := range [][]string{{"add", "weight", "81.2", "-unit", ""}, {"rotate", "-seal-all", "-no-seal", ""}, {"-dir", "", "ls"}} {
		_, errs, code := run(t, dir, "", args...)
		if code != 2 || !strings.Contains(errs, "It was given empty, as from a shell variable that is not set") || args[0] == "-dir" && !strings.Contains(errs, "leave it out to use $BEAN_DIR") {
			t.Errorf("%v: exit %d, the words do not say that the value was empty:\n%s", args, code, errs)
		}
	}

	// bean purge accepts -reason after the record id (interspersed flags).
	if out, errs, code := run(t, dir, "", "purge", rec, "-reason", "typo"); code != 0 || !strings.Contains(out, "purged, tombstone") {
		t.Errorf("purge with trailing -reason: exit %d\n%s\n%s", code, out, errs)
	}

	// agent init on an agent-only copy without -label prints a valid command
	// (no broken -label "").
	replica := t.TempDir()
	if _, errs, code := run(t, replica, "", "sync", dir); code != 0 {
		t.Fatalf("sync replica: %s", errs)
	}
	if _, errs, code := run(t, replica, "", "agent", "init"); code != 0 || !strings.Contains(errs, "bean agent pair npub1") || strings.Contains(errs, `-label ""`) {
		t.Errorf("agent init without label on replica: exit %d\n%s", code, errs)
	}

	// Even if a local vocabulary.md names person.sex, person.birth, reply, or
	// comparison, MCP log_entry refuses to write them.
	vocab := "| Type | Value | Useful details |\n|---|---|---|\n| `person.sex` | text | |\n| `person.birth` | text | |\n| `reply` | number | |\n| `comparison` | number | |\n"
	if err := os.WriteFile(filepath.Join(dir, "vocabulary.md"), []byte(vocab), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, typ := range []string{"person.sex", "person.birth", "reply", "comparison"} {
		req := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"log_entry","arguments":{"type":"` + typ + `","value":"x"}}}` + "\n"
		out, errs, code := run(t, dir, req, "mcp", "-write", "-label", "assistant")
		if code != 0 || !strings.Contains(out, `"isError":true`) || !strings.Contains(out, "an assistant cannot write them") {
			t.Errorf("mcp log_entry %s with custom vocabulary: exit %d\n%s\n%s", typ, code, out, errs)
		}
		// The person states sex and birth; no command computes them.
		person := strings.HasPrefix(typ, "person.")
		if strings.Contains(out, "the person's own statement") != person || strings.Contains(out, "come only from bean compare") == person {
			t.Errorf("mcp log_entry %s gives the words of another type:\n%s", typ, out)
		}
	}
}
