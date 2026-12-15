package usage

// Reading is what one poll of an account found: the shape U1's meter hands to usage.Record, and the only thing the status reader and
// the meter share. A nil Pct is a window the payload did not report.
type Reading struct {
	Account string
	At      int64 // unix seconds
	// Said is when the vendor gave the figures, for a vendor whose CLI keeps them in its own files on each machine (team.LocalLimits);
	// 0 for one asked at At.
	Said    int64
	Windows []ReadingWindow
	// Extra is the account's extra usage as the answer named it; nil when it named none (unknown, never zero).
	Extra *Extra
	// Models is the weekly windows the plan keeps for one model family apart from the account's own; nil when the answer named none
	// (unknown), empty when it said there are none.
	Models []ModelWindow
}

// ModelWindow is a weekly window kept for one model family, Name as the vendor labels it (Fable).
type ModelWindow struct {
	Name string
	ReadingWindow
}

// ReadingWindow is one window of a Reading.
type ReadingWindow struct {
	Minutes int
	Pct     *int
	Reset   int64 // 0: unknown
}

// RolledOver is ws at now: a window whose reset has passed has nothing spent in it, and no reset known.
func RolledOver(ws []ReadingWindow, now int64) []ReadingWindow {
	out := make([]ReadingWindow, 0, len(ws))
	for _, w := range ws {
		if w.Reset != 0 && w.Reset <= now {
			w.Pct, w.Reset = new(int), 0
		}
		out = append(out, w)
	}
	return out
}
