// Package githubconn owns the main computer's durable GitHub connection states.
package githubconn

import (
	"errors"
	"fmt"

	"github.com/handline/handline/go/data/github"
)

type State string

const (
	NotConnected  State = "not_connected"
	Connected     State = "connected"
	Refused       State = "refused"
	Disconnecting State = "disconnecting"
)

// Row is the public account and the identities that fence its login and removal.
type Row struct {
	Person, Node           string
	State                  State
	Conn                   string
	ID                     int64
	Login, Name            string
	Attempt                string
	AttemptAt, Last, Since int64
}

type EventKind string

const (
	Connect    EventKind = "connect"
	Cancel     EventKind = "cancel"
	Disconnect EventKind = "disconnect"
	Report     EventKind = "report"
)

// Event compares an attempt with the one it acts on, or brings a device's ordered folder report.
type Event struct {
	Kind    EventKind
	Attempt string
	At      int64
	Present bool
	Unread  bool
	Who     github.Who
	Check   string // "taken", "refused", or "" before a check
	Legacy  bool
}

// Result asks the caller to send a fenced drop when Drop is true.
type Result struct {
	Row     Row
	Drop    bool
	Through int64
}

// Step applies one event; a refused event changes no row.
func Step(row Row, event Event) (Result, error) {
	if row.State == "" {
		row.State = NotConnected
	}
	result := Result{Row: row}
	switch event.Kind {
	case Connect:
		n, ok := github.ConnNumber(event.Attempt)
		if !ok || n <= row.Last || row.Attempt != "" || row.State == Disconnecting {
			return result, errors.New("a login cannot start in this state")
		}
		row.Last, row.Attempt, row.AttemptAt = n, event.Attempt, event.At
	case Cancel:
		if row.Attempt == "" || row.Attempt != event.Attempt {
			return result, errors.New("the login is no longer current")
		}
		row.Attempt, row.AttemptAt = "", 0
	case Disconnect:
		if row.State != Connected && row.State != Refused && (row.State != NotConnected || row.Attempt == "") {
			return result, errors.New("the connection cannot be disconnected in this state")
		}
		row.State, row.Attempt, row.AttemptAt = Disconnecting, "", 0
		result.Drop, result.Through = true, row.Last
	case Report:
		var err error
		row, result.Drop, result.Through, err = report(row, event)
		if err != nil {
			return result, err
		}
	default:
		return result, fmt.Errorf("unknown GitHub connection event %q", event.Kind)
	}
	result.Row = row
	return result, nil
}

func report(row Row, event Event) (Row, bool, int64, error) {
	if event.Unread {
		if row.State == Disconnecting {
			return row, true, row.Last, nil
		}
		return row, false, 0, nil
	}
	if !event.Present {
		switch row.State {
		case Disconnecting:
			row.State, row.Conn = NotConnected, ""
		case Connected, Refused:
			row.State = NotConnected
		}
		return row, false, 0, nil
	}
	if event.Who.ID <= 0 || event.Who.Login == "" {
		return row, false, 0, errors.New("invalid GitHub account")
	}
	if event.Check != "" && event.Check != "taken" && event.Check != "refused" {
		return row, false, 0, errors.New("invalid GitHub check")
	}
	id := event.Who.Conn
	if event.Legacy && (row.State == Connected || row.State == Refused) {
		id = row.Conn
	}
	number, valid := github.ConnNumber(id)
	if !valid {
		return row, false, 0, errors.New("invalid GitHub connection identity")
	}
	if row.State == Disconnecting {
		row.Last = max(row.Last, number)
		return row, true, row.Last, nil
	}
	switch {
	case row.Attempt != "" && id == row.Attempt:
		row.Attempt, row.AttemptAt = "", 0
		row.Conn, row.ID, row.Login, row.Name = id, event.Who.ID, event.Who.Login, event.Who.Name
		row.State, row.Since = Connected, event.At
	case id == row.Conn && (id != "" || row.Login != ""):
		row.ID, row.Login, row.Name = event.Who.ID, event.Who.Login, event.Who.Name
		if row.State == NotConnected {
			row.State, row.Since = Connected, event.At
		}
	case number > row.Last || id == "":
		row.Last = max(row.Last, number)
		row.Conn, row.ID, row.Login, row.Name = id, event.Who.ID, event.Who.Login, event.Who.Name
		row.State, row.Since = Connected, event.At
	default:
		if row.State == Connected || row.State == Refused {
			row.State = NotConnected
		}
		return row, true, number, nil
	}
	if event.Check == "refused" && row.State != Refused {
		row.State, row.Since = Refused, event.At
	}
	if event.Check == "taken" && row.State == Refused {
		row.State, row.Since = Connected, event.At
	}
	return row, false, 0, nil
}
