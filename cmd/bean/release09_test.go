package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Conscious-Repository/bean/core"
)

// Readings too large to sum still get their count, least and most: JSON has
// no infinity, and one group must not stop the answer for the others.
func TestStatsOfVeryLargeReadings(t *testing.T) {
	s, _ := mcpStore(t)
	for _, v := range []string{"1e308", "-1e308", "1.5e308"} {
		if _, isErr := call(t, s, "stats", map[string]any{"type": "big"}); isErr {
			t.Fatalf("stats before %s", v)
		}
		if _, err := s.Add("big", v, core.AddOptions{Unit: "kg"}); err != nil {
			t.Fatal(err)
		}
	}
	m, isErr := call(t, s, "stats", map[string]any{"type": "big"})
	if isErr || m["count"] != 3.0 || m["min"] != -1e308 || m["max"] != 1.5e308 {
		t.Errorf("stats = %v", m)
	}
}

// A pipe in a folder that bean reads from must not hold the command.
func TestPipesInAForeignFolder(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "", "init")
	src := t.TempDir()
	for _, d := range []string{"objects", "local"} {
		if err := os.Mkdir(filepath.Join(src, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	exp := t.TempDir()
	for _, p := range []string{filepath.Join(src, "local", "identity"), filepath.Join(exp, "manifest.json")} {
		if err := syscall.Mkfifo(p, 0o600); err != nil {
			t.Skip(err)
		}
	}
	for _, args := range [][]string{{"sync", src}, {"import-export", exp}} {
		done := make(chan string, 1)
		go func() { _, errs, code := run(t, dir, "", args...); done <- strings.Repeat("ok", 1-min(code, 1)) + errs }()
		select {
		case got := <-done:
			if strings.HasPrefix(got, "ok") {
				t.Errorf("%v: accepted", args)
			}
		case <-time.After(20 * time.Second):
			t.Errorf("%v: a pipe held the command", args)
		}
	}
}
