package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"regexp"
)

// pictureRef is a picture's absolute path in a prompt.
var pictureRef = regexp.MustCompile(`/[^\s"'<>()\[\]` + "`" + `]+\.(?i:png|jpe?g|gif|webp)`)

// maxPictureSums is the most pictures of a prompt that are hashed, and maxPictureBytes the largest one read.
const (
	maxPictureSums  = 16
	maxPictureBytes = 20 << 20
)

// pictureSums are the content hashes (sha256, hex) of the pictures a fresh-eyes prompt names by absolute path, each once; a path that
// cannot be read, or is no file or too large, has none.
func pictureSums(prompt string) []string {
	sums := []string{}
	seen := map[string]bool{}
	for _, path := range pictureRef.FindAllString(prompt, -1) {
		if seen[path] || len(sums) == maxPictureSums {
			continue
		}
		seen[path] = true
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() > maxPictureBytes {
			continue
		}
		if b, err := os.ReadFile(path); err == nil {
			sum := sha256.Sum256(b)
			sums = append(sums, hex.EncodeToString(sum[:]))
		}
	}
	return sums
}
