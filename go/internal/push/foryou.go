package push

import (
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/data/stream"
)

// ForYouNote is the note of a for_you event, worded by the daemon's notice: an item that joins the count is shown with the notice's
// title and body, its id the note's id and the item what a tap opens; one whose kind is switched off is a badge update alone. One that
// leaves the count is a silent badge update that withdraws its notice, if any. A for_you.notice (a done task) is shown
// quietly. A deferred item left with for_you.closed and is never opened, so it sends nothing shown; one back from Later opens again. Any
// other event has no note.
func ForYouNote(e stream.Entry) (Note, bool) {
	data, _ := e.Data.(map[string]any)
	count, _ := data["count"].(int)
	notice, _ := data["notice"].(map[string]any)
	switch e.Type {
	case "for_you.opened":
		if notice == nil {
			return Note{Badge: count, Silent: true, Person: e.Agent}, true
		}
		it, _ := data["item"].(map[string]any)
		n := shown(notice, map[string]string{"kind": fmt.Sprint(it["kind"]), "id": fmt.Sprint(it["id"])}, count, e.Agent)
		if at, err := time.Parse(time.RFC3339, fmt.Sprint(it["since"])); err == nil {
			n.At = at.Unix() // the time a phone's schedule holds it by, as the batch of what it held reads it
		}
		return n, true
	case "for_you.notice":
		if notice == nil {
			return Note{}, false
		}
		kind, id, _ := strings.Cut(fmt.Sprint(notice["id"]), ":")
		return shown(notice, map[string]string{"kind": kind, "id": id}, count, e.Agent), true
	case "for_you.closed":
		id, _ := data["withdraw"].(string)
		return Note{Badge: count, Silent: true, Withdraw: id, Person: e.Agent}, true
	}
	return Note{}, false
}

func shown(notice map[string]any, tap map[string]string, count int, person string) Note {
	quiet, _ := notice["silent"].(bool)
	tap["ask"] = fmt.Sprint(notice["kind"])
	if subject, _ := notice["subject"].(string); subject != "" && tap["kind"] == "proposal" {
		tap["subject"] = subject
	}
	return Note{Title: fmt.Sprint(notice["title"]), Body: fmt.Sprint(notice["body"]), Data: tap, ID: fmt.Sprint(notice["id"]), Badge: count,
		Quiet: quiet, Person: person}
}

// Emit appends one event to the stream (stream.Hub.Append).
type Emit = func(stream.Entry) (*stream.Event, error)

// Tee is emit that also puts the note of each for_you event it appended.
func (s *Sender) Tee(emit Emit) Emit {
	return func(e stream.Entry) (*stream.Event, error) {
		ev, err := emit(e)
		if err == nil && e.Topic == "for_you" {
			if n, ok := ForYouNote(e); ok {
				s.Put(n)
			}
		}
		return ev, err
	}
}
