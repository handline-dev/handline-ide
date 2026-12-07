package push

import (
	"context"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/stream"
)

// ForYouNote is the note of a for_you event, worded by the daemon's notice: an item that joins the count is shown with the notice's
// title and body, its id the collapse id and the item what a tap opens; one whose kind is switched off is a badge update alone. One that
// leaves the count is a silent badge update carrying the notice id it withdraws, if any. A for_you.notice (a done task) is shown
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
		return shown(notice, map[string]string{"kind": fmt.Sprint(it["kind"]), "id": fmt.Sprint(it["id"])}, count, e.Agent), true
	case "for_you.notice":
		if notice == nil {
			return Note{}, false
		}
		kind, id, _ := strings.Cut(fmt.Sprint(notice["id"]), ":")
		return shown(notice, map[string]string{"kind": kind, "id": id}, count, e.Agent), true
	case "for_you.closed":
		n := Note{Badge: count, Silent: true, Person: e.Agent}
		if id, _ := data["withdraw"].(string); id != "" {
			n.Data = map[string]string{"withdraw": id}
		}
		return n, true
	}
	return Note{}, false
}

func shown(notice map[string]any, tap map[string]string, count int, person string) Note {
	quiet, _ := notice["silent"].(bool)
	return Note{Title: fmt.Sprint(notice["title"]), Body: fmt.Sprint(notice["body"]), Data: tap, Collapse: fmt.Sprint(notice["id"]), Badge: count,
		Quiet: quiet, Person: person}
}

// Emit appends one event to the stream (stream.Hub.Append).
type Emit = func(stream.Entry) (*stream.Event, error)

// Tee is emit that also puts each for_you event it appended on notes for Watch. It never waits: with notes full the event is logged and
// gets no note, so a slow push service does not hold the caller.
func (s *Sender) Tee(emit Emit, notes chan<- stream.Entry) Emit {
	return func(e stream.Entry) (*stream.Event, error) {
		ev, err := emit(e)
		if err == nil && e.Topic == "for_you" {
			select {
			case notes <- e:
			default:
				s.log("push: the queue is full, no note for %s", e.Type)
			}
		}
		return ev, err
	}
}

// Watch sends the note of each event from events, one at a time and in order, until stop or events closes.
func (s *Sender) Watch(stop <-chan struct{}, events <-chan stream.Entry) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	for {
		select {
		case <-stop:
			return
		case e, open := <-events:
			if !open {
				return
			}
			if n, ok := ForYouNote(e); ok {
				if err := s.Notify(ctx, n); err != nil {
					s.log("push: %v", err)
				}
			}
		}
	}
}

// Platforms is the platforms s sends to, none when push is off.
func (s *Sender) Platforms() []string {
	out := []string{}
	for _, p := range []string{"apns", "fcm"} {
		if s.On(p) {
			out = append(out, p)
		}
	}
	return out
}
