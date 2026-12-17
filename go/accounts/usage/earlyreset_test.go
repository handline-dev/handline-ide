package usage

import "testing"

// early's week was 96 used when it reset half a week early, its reset time kept; small's reading fell 3 points then, a correction.
func TestAWeekThatResetEarlyIsAResetThen(t *testing.T) {
	now := int64(1_800_000_000)
	fell, reset := now-4*86400, now+2*86400
	rows := []sampleRow{
		headroomRow("early", fell-60, 0, 0, 96, reset), headroomRow("small", fell-60, 0, 0, 53, reset),
		headroomRow("early", fell, 0, 0, 0, reset-1), headroomRow("small", fell, 0, 0, 50, reset),
		headroomRow("early", now, 0, 0, 80, reset), headroomRow("small", now, 0, 0, 70, reset),
	}
	h := headroom(rows, now-5*86400, now+WeekS, 3600, 3600, nil, nil)
	if r := h.Accounts[0].Resets; len(r) != 2 || r[0] != (HeadroomReset{At: fell, Window: "7d", Unused: 4, HasUnused: true}) || r[1].At != reset {
		t.Errorf("early's resets: %+v", r)
	}
	if r := h.Accounts[1].Resets; len(r) != 1 || r[0].At != reset {
		t.Errorf("small's: %+v", r)
	}
}
