package devices

import (
	"fmt"
	"strings"
	"time"
)

// The notice levels a phone chooses between, and the kinds a notice can be (the Notice.kind of reads).
const (
	LevelEverything = "everything"
	LevelNeedsMe    = "needs_me"
	LevelNothing    = "nothing"
	LevelCustom     = "custom"
)

// NoticeKinds is every notice kind in the order a batch lists them; ReplyKind follows them, a chat message held the same way.
var NoticeKinds = []string{"allow", "decide", "review", "by_hand", "done"}

// ReplyKind is the count of unread chat replies in a batch, after the notice kinds.
const ReplyKind = "reply"

// EveryChoices are the minutes a phone can hold its notices for; 0 is right away.
var EveryChoices = []int{0, 30, 45, 60, 120, 180}

// QuietHours is a window of the day with no notices; From and To are "HH:MM" in the phone's own zone.
type QuietHours struct {
	On       bool
	From, To string
}

// DefaultQuietHours is the window a phone shows before it chooses its own.
var DefaultQuietHours = QuietHours{From: "22:00", To: "08:00"}

// Allows is whether a notice of kind passes the phone's level.
func (n Notices) Allows(kind string) bool {
	switch n.Level {
	case LevelNothing:
		return false
	case LevelEverything:
		return true
	case LevelCustom:
		for _, k := range n.Kinds {
			if k == kind {
				return true
			}
		}
		return false
	}
	return kind != "done"
}

// Holds is whether the phone's notices are kept for a batch: it has a period, or a quiet time that is not over yet is possible.
func (n Notices) Holds() bool {
	return n.Every > 0 || len(n.QuietDays) > 0 || n.QuietHours.On
}

func (n Notices) zone() *time.Location {
	if loc, err := time.LoadLocation(n.TZ); err == nil && n.TZ != "" {
		return loc
	}
	return time.UTC
}

// minutes is "HH:MM" as minutes of the day; false when it is not one.
func minutes(clock string) (int, bool) {
	var h, m int
	if _, err := fmt.Sscanf(clock, "%d:%d", &h, &m); err != nil || h < 0 || h > 23 || m < 0 || m > 59 || len(clock) != 5 {
		return 0, false
	}
	return h*60 + m, true
}

// ValidClock is whether s is an "HH:MM" time of day.
func ValidClock(s string) bool { _, ok := minutes(s); return ok }

// Quiet is whether t falls on a quiet day or inside the quiet hours, in the phone's zone.
func (n Notices) Quiet(t time.Time) bool { return n.quietIn(t, n.zone()) }

func (n Notices) quietIn(t time.Time, loc *time.Location) bool {
	t = t.In(loc)
	for _, d := range n.QuietDays {
		if d == int(t.Weekday()) {
			return true
		}
	}
	if !n.QuietHours.On {
		return false
	}
	from, ok1 := minutes(n.QuietHours.From)
	to, ok2 := minutes(n.QuietHours.To)
	if !ok1 || !ok2 || from == to {
		return false
	}
	now := t.Hour()*60 + t.Minute()
	if from < to {
		return now >= from && now < to
	}
	return now >= from || now < to
}

// nextSlot is the first slot strictly after t: a time since local midnight that is a whole multiple of Every minutes.
func (n Notices) nextSlot(t time.Time) time.Time {
	loc := n.zone()
	t = t.In(loc)
	y, mo, d := t.Date()
	for day := 0; ; day++ {
		for at := 0; at < 24*60; at += n.Every {
			if slot := time.Date(y, mo, d+day, at/60, at%60, 0, 0, loc); slot.After(t) {
				return slot
			}
		}
	}
}

// maxQuietMinutes bounds the walk past a quiet time: a phone with every day quiet is never shown anything, and this ends the walk.
const maxQuietMinutes = 8 * 24 * 60

// ShownAt is when a notice that opens at t is shown to the phone: t itself when it goes at once, else the first slot after t that is not
// quiet, or the end of the quiet time when a slot falls inside it.
func (n Notices) ShownAt(t time.Time) time.Time {
	s, loc := t, n.zone()
	if n.Every > 0 {
		s = n.nextSlot(t)
	} else if n.quietIn(t, loc) {
		s = t
	} else {
		return t
	}
	for i := 0; i < maxQuietMinutes && n.quietIn(s, loc); i++ {
		s = s.Truncate(time.Minute).Add(time.Minute)
	}
	return s
}

// ShownAtCalm is ShownAt for a phone that also shows what it holds once every agent has stopped: calm is when they had been still for
// long enough (the zero time for not yet), and a notice that opens before it is shown then, not at its slot, unless that time is quiet,
// when it waits for the quiet time to end as ever.
func (n Notices) ShownAtCalm(t, calm time.Time) time.Time {
	shown := n.ShownAt(t)
	if calm.IsZero() || n.Every == 0 {
		return shown
	}
	at, loc := t, n.zone()
	if calm.After(at) {
		at = calm
	}
	for i := 0; i < maxQuietMinutes && n.quietIn(at, loc); i++ {
		at = at.Truncate(time.Minute).Add(time.Minute)
	}
	if at.Before(shown) {
		return at
	}
	return shown
}

// Held is whether a notice that opens at t is kept for a batch.
func (n Notices) Held(t time.Time) bool { return n.ShownAt(t).After(t) }

// BatchText is the title and body of the notice that stands for what is held: counts by notice kind (and ReplyKind).
func BatchText(counts map[string]int) (title, body string) {
	total := 0
	var parts []string
	for _, k := range append(append([]string{}, NoticeKinds...), ReplyKind) {
		if c := counts[k]; c > 0 {
			total += c
			parts = append(parts, fmt.Sprintf("%d %s", c, kindWord[k]))
		}
	}
	return fmt.Sprintf("%d waiting", total), strings.Join(parts, " · ")
}

var kindWord = map[string]string{"allow": "Allow", "decide": "Decide", "review": "Review", "by_hand": "By hand", "done": "Done", ReplyKind: "Reply"}

// BatchID is the id of the one notice that stands for a phone's held notices.
const BatchID = "batch"
