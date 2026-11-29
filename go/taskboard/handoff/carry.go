package handoff

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// saysNothing is whether a note is the single word the ask offers for having nothing to hand over.
func saysNothing(note string) bool {
	return strings.EqualFold(strings.TrimRight(strings.TrimSpace(note), "."), "nothing")
}

// carriedNote is the note the agent last wrote, from the newest archived record that holds one (a "nothing" is passed over), and the
// heading it is carried under, counting the fresh sessions begun since; "" when there is none. A carried note is never archived again,
// so it is carried from where it was written.
func (e *Env) carriedNote(agent string) (note, heading string, err error) {
	files, err := archived(e.Home, agent)
	if err != nil {
		return "", "", err
	}
	names := make([]string, 0, len(files))
	for f := range files {
		names = append(names, f)
	}
	sort.Slice(names, func(i, j int) bool {
		if a, b := files[names[i]], files[names[j]]; !a.Equal(b) {
			return a.After(b)
		}
		return names[i] > names[j]
	})
	for _, f := range names {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue // swept meanwhile
		}
		if note = NoteOf(string(raw)); note == "" || saysNothing(note) {
			continue
		}
		at := files[f]
		var starts int
		// the second the record was archived in may hold the next session's start; the session that wrote it began before
		if err := e.DB.QueryRow("SELECT COUNT(*) FROM session_starts WHERE agent = ? AND resumed = 0 AND ts >= ?", agent, at.Unix()).Scan(&starts); err != nil {
			return "", "", err
		}
		plural := "s"
		if starts == 1 {
			plural = ""
		}
		return note, fmt.Sprintf("written by the agent at %s, carried over %d restart%s:", at.Format(capturedLayout), starts, plural), nil
	}
	return "", "", nil
}
