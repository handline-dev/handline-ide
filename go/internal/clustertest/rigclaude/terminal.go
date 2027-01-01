package main

import "golang.org/x/sys/unix"

func terminalLines() func() {
	state, err := unix.IoctlGetTermios(0, terminalGet)
	if err != nil {
		return func() {}
	}
	original := *state
	state.Lflag &^= unix.ICANON | unix.ECHO
	state.Iflag |= unix.ICRNL
	_ = unix.IoctlSetTermios(0, terminalSet, state)
	return func() { _ = unix.IoctlSetTermios(0, terminalSet, &original) }
}
