package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
)

// A passphrase comes from the terminal only (DECISIONS 362): never from an
// argument, a variable, a file or a descriptor. Each of those is a place
// where a program that runs as the person reads it.

// maxPassphrase is the longest passphrase that bean reads. A terminal
// keeps a line of limited length: on macOS a line of 1024 bytes or more
// does not end at Enter, and bean waits until Ctrl-C or Ctrl-U. A line
// near that limit is refused, so that no cut line becomes a passphrase.
const maxPassphrase = 1000

var (
	errNoTerminal = errors.New("no terminal")
	errNoEcho     = errors.New("no echo")
	errLong       = errors.New("too long")
	errNoLine     = errors.New("no line end")
)

// askPassphrase asks on standard error, and reads one line through in, the
// one buffered reader of standard input, with the echo off. The passphrase
// is the bytes of the line without its line end: nothing is trimmed or
// folded, as the age tool reads it. With no terminal, or when the echo
// cannot be turned off, it asks nothing and reads nothing.
func askPassphrase(in *bufio.Reader, prompt string) (string, error) {
	if !isTerminal(os.Stdin) || !isTerminal(os.Stderr) {
		return "", errNoTerminal
	}
	restore, err := echoOff(os.Stdin)
	if err != nil {
		return "", errNoEcho
	}
	// What was typed before the echo went off was shown, and is no answer
	// to this prompt: the terminal drops it, and in drops any bytes buffered
	// before this prompt too.
	if flushInput(os.Stdin.Fd()) != nil {
		restore()
		return "", errNoEcho
	}
	in.Reset(os.Stdin)
	fmt.Fprint(os.Stderr, prompt)
	line, _ := in.ReadString('\n')
	restore()
	fmt.Fprintln(os.Stderr)
	// A line that ends at Ctrl-D, or where the input closed, was not
	// finished with Enter: it is no passphrase.
	if !strings.HasSuffix(line, "\n") {
		return "", errNoLine
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if len(line) > maxPassphrase {
		return "", errLong
	}
	return line, nil
}

// readPrompt is what bean says before it reads the passphrase of a key
// file. An assistant can write such a line in a chat: only the rule tells
// the person where to type.
func readPrompt(path string) string {
	return fmt.Sprintf("Type the passphrase of the key file %s, then Enter. Type it only at a terminal that no assistant reads, never in a chat:\n", safe(path))
}

// keyAskErr is the end of the line for a passphrase that was not read, after
// "the key file <path> ".
func keyAskErr(err error) string {
	switch err {
	case errNoTerminal:
		return "was not used: it has a passphrase, and there is no terminal to ask on: bean asks only when standard input and standard error are both a terminal. Run this command yourself, at a terminal, and redirect neither. No flag takes a passphrase"
	case errNoEcho:
		return "was not used: bean could not hide what you type on this terminal, so it did not ask for the passphrase. Run the command at another terminal"
	case errNoLine:
		return "was not used: the line ended before Enter, so bean took no passphrase. Run the command again"
	}
	return fmt.Sprintf("was not used: the passphrase is longer than %d bytes, and a terminal can cut such a line. Open the file with the age tool", maxPassphrase)
}

// newPassphrase asks twice for the passphrase of a new key file, and
// compares the two before any file is written.
func newPassphrase(in *bufio.Reader, path string) (string, error) {
	first, err := askPassphrase(in, fmt.Sprintf("Choose a passphrase for the new key file %s. Type it only at a terminal that no assistant reads, never in a chat. Nothing brings a lost passphrase back. Type it, then Enter:\n", safe(path)))
	if err == nil && first == "" {
		return "", errors.New("no key was made: the passphrase is empty. Run bean address -out again, and type one")
	}
	if err == nil {
		var again string
		if again, err = askPassphrase(in, "Type the passphrase again, then Enter:\n"); err == nil && again != first {
			return "", errors.New("no key was made: the two passphrases are not the same. Run bean address -out again")
		}
	}
	switch err {
	case nil:
		return first, nil
	case errNoTerminal:
		return "", errors.New("no key was made: bean address asks for a passphrase for the new key file, and there is no terminal to ask on: standard input and standard error must both be a terminal. Run it yourself, at a terminal, and redirect neither")
	case errNoLine:
		return "", errors.New("no key was made: the line ended before Enter, so bean took no passphrase. Run bean address -out again")
	case errNoEcho:
		return "", errors.New("no key was made: bean could not hide what you type on this terminal, so it did not ask for a passphrase. Run it at another terminal")
	}
	return "", fmt.Errorf("no key was made: the passphrase is longer than %d bytes, and a terminal can cut such a line. Choose a shorter one", maxPassphrase)
}
