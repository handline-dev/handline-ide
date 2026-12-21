package agent

import (
	"os"
	"path/filepath"
	"sync"
)

type TranscriptOrder int

const (
	FirstTranscript TranscriptOrder = iota
	LastTranscript
)

type transcriptKey struct{ config, session string }

type transcriptMatch struct {
	pattern string
	paths   [2]string
}

// Bound the cache so it cannot grow with session history.
const maxTranscriptMatches = 4096

var transcriptCache = struct {
	sync.Mutex
	matches  map[transcriptKey]transcriptMatch
	revision uint64
}{matches: make(map[transcriptKey]transcriptMatch)}

// FindTranscriptPath returns the first or last match of the vendor's pattern relative to config.
// Only hits are kept: a session can write its first file after a lookup, or its file can move to a different folder.
func FindTranscriptPath(config, session, pattern string, order TranscriptOrder) string {
	key := transcriptKey{config, session}
	transcriptCache.Lock()
	cached, revision := transcriptCache.matches[key], transcriptCache.revision
	transcriptCache.Unlock()
	if path := cached.paths[order]; cached.pattern == pattern && path != "" {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}

	matches, _ := filepath.Glob(filepath.Join(config, pattern))
	var found transcriptMatch
	if len(matches) > 0 {
		found = transcriptMatch{pattern, [2]string{matches[0], matches[len(matches)-1]}}
	}
	transcriptCache.Lock()
	defer transcriptCache.Unlock()
	if transcriptCache.revision == revision && transcriptCache.matches[key] == cached {
		if len(matches) == 0 {
			delete(transcriptCache.matches, key)
		} else {
			if len(transcriptCache.matches) >= maxTranscriptMatches {
				clear(transcriptCache.matches)
			}
			transcriptCache.matches[key] = found
		}
	}
	return found.paths[order]
}

// ForgetTranscriptPath evicts a known change, such as a copy written beside an existing transcript.
func ForgetTranscriptPath(config, session string) {
	transcriptCache.Lock()
	defer transcriptCache.Unlock()
	delete(transcriptCache.matches, transcriptKey{config, session})
	transcriptCache.revision++
}
