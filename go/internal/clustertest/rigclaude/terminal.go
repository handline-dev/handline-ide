package main

import "golang.org/x/sys/unix"

func terminalLines() {
	state, err := unix.IoctlGetTermios(0, terminalGet)
	if err != nil {
		return
	}
	state.Lflag &^= unix.ICANON | unix.ECHO
	state.Iflag |= unix.ICRNL
	_ = unix.IoctlSetTermios(0, terminalSet, state)
}
