package procload

import "testing"

func TestMinutesAtOrOverCountsTheLastHoursMinutesByTheirMean(t *testing.T) {
	var h Hour
	now := int64(100 * 60)
	h.Add(now-61*60, 90) // older than the hour
	h.Add(now-30*60, 80)
	h.Add(now-30*60+1, 40) // that minute's mean is 60
	h.Add(now-10*60, 50)
	h.Add(now, 75)
	if got := h.MinutesAtOrOver(now, 50); got != 3 {
		t.Fatalf("at or over 50: %d", got)
	}
	if got := h.MinutesAtOrOver(now, 75); got != 1 {
		t.Fatalf("at or over 75: %d", got)
	}
}
