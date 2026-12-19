package lifecycle

import (
	"fmt"
	"math"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/states"
)

// moveReason is the sentence a move keeps for a person (moved_account's reason): why it left from, with the numbers read off from now.
func (m *Manager) moveReason(trigger, from string) string {
	st, name := m.Launch.AccountUsage(from), m.Launch.AccountLabel(from)
	short := &WakeWait{Account: from, Label: name, Window: st.ShortLabel, Reset: st.ShortReset}
	long := &WakeWait{Account: from, Label: name, Window: st.LongLabel, Reset: st.LongReset, IsLong: true}
	switch trigger {
	case "usage":
		if st.ShortTrusted != nil {
			short.Pct = *st.ShortTrusted
			return waitReason(short)
		}
	case "usage_7d":
		if st.LongTrusted != nil {
			long.Pct = *st.LongTrusted
			return waitReason(long)
		}
	case states.EarlyUsageTrigger:
		w := short
		switch {
		case st.LongTrusted != nil && *st.LongTrusted >= states.WeekLine(st.WeekLine):
			w = long
			w.Pct = *st.LongTrusted
		case st.ShortTrusted != nil:
			w.Pct = *st.ShortTrusted
		default:
			return states.MovedWhy(trigger, name)
		}
		return fmt.Sprintf("%s's %s was at %d%%, so it moved before running out%s.", name, windowWords(w.Window), w.Pct, resets(w, " (resets %s)"))
	}
	return states.MovedWhy(trigger, name)
}

// name is the account as a person sees it.
func (m *Manager) name(acct string) string { return m.Launch.AccountLabel(acct) }

// waitReason is a launch's move off the account w kept it from, said for a person.
func waitReason(w *WakeWait) string {
	if w.Paused {
		return w.Name() + " was paused."
	}
	return fmt.Sprintf("%s's %s was at %d%%%s.", w.Name(), windowWords(w.Window), w.Pct, resets(w, " (resets %s)"))
}

// resets is f with w's reset clock in it, "" when the reset is unknown.
func resets(w *WakeWait, f string) string {
	if w.Reset == 0 {
		return ""
	}
	return fmt.Sprintf(f, WaitClock(w, ""))
}

// windowWords is a window's label ("5h", "7d") as a person says it.
func windowWords(label string) string {
	switch label {
	case "7d":
		return "weekly limit"
	case "?", "":
		return "usage window"
	}
	if n := len(label); n > 1 && label[n-1] == 'h' {
		return label[:n-1] + "-hour window"
	}
	return label + " window"
}

// repickReason is agent's cold wake's move from own to to (WorthRepick): its prompt cache had expired and to's week needs more work
// per hour to be used by its end.
func (m *Manager) repickReason(agent, own, to string) string {
	there, here := m.Launch.Standing(agent, to), m.Launch.Standing(agent, own)
	against := ""
	if here.Known {
		against = fmt.Sprintf(" against %s on %s", usage.USDPerH(here.Gap), m.Launch.AccountLabel(own))
	}
	if !there.Known || there.Gap <= 0 {
		return "Its prompt cache had expired, so it moved to " + m.Launch.AccountLabel(to) + ", where it lasts longest" + lastsWords(there) + "."
	}
	return fmt.Sprintf("Its prompt cache had expired, so it moved to %s, whose week still needs %s of work to be used by its end%s%s.",
		m.Launch.AccountLabel(to), usage.USDPerH(there.Gap), against, lastsWords(there))
}

// landedWords is where a usage move went and why there, said for a person: the week gap it went to fill, or the runway when no week
// needs more.
func (m *Manager) landedWords(agent, to string) string {
	s := m.Launch.Standing(agent, to)
	if s.Known && s.Gap > 0 {
		return fmt.Sprintf(" It went to %s, whose week still needs %s of work to be used by its end%s.", m.name(to), usage.USDPerH(s.Gap), lastsWords(s))
	}
	if math.IsInf(s.RunwayS, 1) {
		return fmt.Sprintf(" It went to %s, where it lasts longest.", m.name(to))
	}
	return fmt.Sprintf(" It went to %s, where it lasts longest (%s).", m.name(to), s.RunwayWords())
}

// lastsWords is how long one more agent lasts on an account, ", lasting ~2h10m there", "" when that cannot be told.
func lastsWords(s usage.Standing) string {
	if math.IsInf(s.RunwayS, 1) {
		return ""
	}
	return ", lasting " + s.RunwayWords() + " there"
}
