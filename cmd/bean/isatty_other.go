//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly

package main

import (
	"errors"
	"os"
)

// isTerminal reports whether f is a terminal: see isatty_linux.go. Where
// the kernel cannot be asked, nothing is taken for one: pass -yes.
func isTerminal(f *os.File) bool { return false }

// echoOff cannot ask the kernel here, so bean asks for no passphrase.
func echoOff(*os.File) (func(), error) { return nil, errors.New("no terminal modes on this system") }

func flushInput(uintptr) error { return errors.New("no terminal modes on this system") }
