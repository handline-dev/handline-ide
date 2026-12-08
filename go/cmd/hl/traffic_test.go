package main

import (
	"strings"
	"testing"
	"time"
)

func TestTrafficTextGivesBytesPerDayOverTheTimeCounted(t *testing.T) {
	now := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	got := trafficText(obj{"days": 7.0, "since": "2026-01-01T00:00:00Z", "rows": []any{
		obj{"device": "phone", "traffic": "rest", "msgs_in": 3.0, "msgs_out": 5.0, "bytes_in": 1024.0, "bytes_out": 3 * 1024 * 1024.0, "peak_bps": 2048.0},
	}}, now)
	if !strings.Contains(got, "(2.0 days)") {
		t.Errorf("the window: %s", got)
	}
	if f := strings.Fields(strings.Split(got, "\n")[2]); strings.Join(f, " ") != "phone rest 3 5 1.0 KB 3.0 MB 1.5 MB 2.0 KB" {
		t.Errorf("the row: %q", f)
	}
	if got := trafficText(obj{"days": 7.0, "since": nil, "rows": []any{}}, now); got != "Nothing was counted in the last 7 days.\n" {
		t.Errorf("nothing counted: %q", got)
	}
}
