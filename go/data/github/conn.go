package github

import (
	"encoding/hex"
	"strconv"
	"strings"
)

// ConnNumber reads a main-computer login identity; an old connection without one is number zero.
func ConnNumber(id string) (int64, bool) {
	if id == "" {
		return 0, true
	}
	number, suffix, ok := strings.Cut(id, "-")
	if !ok || number == "" || suffix == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(number, 10, 64)
	if err != nil || n < 1 || strconv.FormatInt(n, 10) != number {
		return 0, false
	}
	if _, err := hex.DecodeString(suffix); err != nil {
		return 0, false
	}
	return n, true
}
