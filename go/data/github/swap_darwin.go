package github

import "golang.org/x/sys/unix"

func exchangeDirs(from, to string) error {
	return unix.RenamexNp(from, to, unix.RENAME_SWAP)
}
