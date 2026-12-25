package devices

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"
)

type vectorSettings struct {
	Level      string   `json:"level"`
	Kinds      []string `json:"kinds"`
	Every      int      `json:"every"`
	QuietDays  []int    `json:"quiet_days"`
	QuietHours struct {
		On   bool   `json:"on"`
		From string `json:"from"`
		To   string `json:"to"`
	} `json:"quiet_hours"`
}

func (s vectorSettings) notices(tz string) Notices {
	return Notices{Level: s.Level, Kinds: s.Kinds, Every: s.Every, QuietDays: s.QuietDays, TZ: tz,
		QuietHours: QuietHours{On: s.QuietHours.On, From: s.QuietHours.From, To: s.QuietHours.To}}
}

// The rule is checked against the vector file the Mac's shell reads too: there is no second copy of it.
func TestTheScheduleRuleMatchesTheSharedVectors(t *testing.T) {
	raw, err := os.ReadFile("../../../contract/notice-schedule.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Schedule []struct {
			Name        string         `json:"name"`
			TZ          string         `json:"tz"`
			Settings    vectorSettings `json:"settings"`
			T           string         `json:"t"`
			WantShownAt string         `json:"want_shown_at"`
		} `json:"shown"`
		Allows []struct {
			Level   string   `json:"level"`
			Kinds   []string `json:"kinds"`
			Allowed []string `json:"allowed"`
		} `json:"levels"`
		Text []struct {
			Counts map[string]int `json:"counts"`
			Title  string         `json:"title"`
			Body   string         `json:"body"`
		} `json:"batches"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Schedule) == 0 || len(v.Allows) == 0 || len(v.Text) == 0 {
		t.Fatal("the vector file has an empty list")
	}
	for _, c := range v.Schedule {
		t.Run(c.Name, func(t *testing.T) {
			at, err1 := time.Parse(time.RFC3339, c.T)
			want, err2 := time.Parse(time.RFC3339, c.WantShownAt)
			if err1 != nil || err2 != nil {
				t.Fatal(err1, err2)
			}
			n := c.Settings.notices(c.TZ)
			if got := n.ShownAt(at); !got.Equal(want) {
				t.Fatalf("shown at %s, want %s", got.In(n.zone()), want)
			}
			if n.Held(at) != want.After(at) {
				t.Fatal("held does not follow the time it is shown")
			}
		})
	}
	for _, c := range v.Allows {
		n := Notices{Level: c.Level, Kinds: c.Kinds}
		got := []string{}
		for _, k := range NoticeKinds {
			if n.Allows(k) {
				got = append(got, k)
			}
		}
		if !slices.Equal(got, c.Allowed) && len(got)+len(c.Allowed) != 0 {
			t.Errorf("%s lets through %v, want %v", c.Level, got, c.Allowed)
		}
	}
	for _, c := range v.Text {
		if title, body := BatchText(c.Counts); title != c.Title || body != c.Body {
			t.Errorf("%v is %q, %q; want %q, %q", c.Counts, title, body, c.Title, c.Body)
		}
	}
}

func TestBatchTextCountsReplies(t *testing.T) {
	title, body := BatchText(map[string]int{"decide": 2, "done": 1, "reply": 2})
	if title != "5 waiting" || body != "2 Decide · 1 Done · 2 Reply" {
		t.Fatalf("%q, %q", title, body)
	}
}
