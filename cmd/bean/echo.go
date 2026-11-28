//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package main

import (
	"errors"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"unsafe"
)

// echoOff turns off the echo of the terminal f, by a call to the kernel,
// and never by the stty program from the PATH. The returned function puts
// the echo back. SIGINT and SIGTERM put it back too, before bean exits. A
// kill cannot.
func echoOff(f *os.File) (func(), error) {
	fd := f.Fd()
	return hideInput(
		func(t *syscall.Termios) error { return termios(fd, ioctlGetTermios, t) },
		func(t *syscall.Termios) error { return termios(fd, ioctlSetTermios, t) },
	)
}

func termios(fd, op uintptr, t *syscall.Termios) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, op, uintptr(unsafe.Pointer(t))); errno != 0 {
		return errno
	}
	return nil
}

// errEchoOn is a terminal whose echo did not go off.
var errEchoOn = errors.New("the echo did not go off")

// hideInput turns the echo off with get and set, and reads the modes back:
// echo that is still on is an error, and the modes are put back. The line
// stays a line: the terminal still edits it, and Ctrl-C still stops bean.
func hideInput(get, set func(*syscall.Termios) error) (func(), error) {
	var old syscall.Termios
	if err := get(&old); err != nil {
		return nil, err
	}
	quiet := old
	quiet.Lflag &^= syscall.ECHO
	if err := set(&quiet); err != nil {
		set(&old)
		return nil, err
	}
	var now syscall.Termios
	if err := get(&now); err != nil || now.Lflag&syscall.ECHO != 0 {
		set(&old)
		return nil, errEchoOn
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	done := make(chan struct{})
	var once sync.Once
	restore := func() { once.Do(func() { set(&old) }) }
	go func() {
		select {
		case s := <-sig:
			restore()
			os.Stderr.WriteString("\n")
			code := 130
			if s == syscall.SIGTERM {
				code = 143
			}
			os.Exit(code)
		case <-done:
		}
	}()
	return func() {
		signal.Stop(sig)
		close(done)
		restore()
	}, nil
}
