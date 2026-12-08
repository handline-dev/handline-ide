package traffic

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/storetest"
)

func TestEnvelopeStopsAtTheMessagesBody(t *testing.T) {
	for _, c := range []struct{ raw, method, id string }{
		{`{"jsonrpc":"2.0","id":7,"method":"screen.attach","params":{"x":1}}`, "screen.attach", "n7"},
		{`{"id":"d3","jsonrpc":"2.0","method":"webtab.list","params":{}}`, "webtab.list", "sd3"},
		{`{"jsonrpc":"2.0","method":"screen_frame","params":{"data":"AAAA"}}`, "screen_frame", ""},
		{`{"id":7,"jsonrpc":"2.0","result":{"method":"screen.x"}}`, "", "n7"},
		{`{"error":{"code":-32000,"message":"gone"},"id":7,"jsonrpc":"2.0"}`, "", "n7"},
		{`{"jsonrpc":"2.0","id":3,"method":"screen.shot","params":{}}`, "screen.shot", "n3"},
		{`{"params":{"method":"screen.x"},"method":"chat.send","id":1}`, "", ""}, // nothing after the body is read
		{`not json`, "", ""},
	} {
		if m, id := envelope([]byte(c.raw)); m != c.method || id != c.id {
			t.Errorf("%s: got %q %q, want %q %q", c.raw, m, id, c.method, c.id)
		}
	}
}

type fakeTr struct{ in [][]byte }

func (f *fakeTr) ReadMessage(time.Duration) ([]byte, error) {
	b := f.in[0]
	f.in = f.in[1:]
	return b, nil
}
func (f *fakeTr) WriteMessage([]byte) error { return nil }
func (f *fakeTr) Pending() bool             { return false }

func TestTransportCountsScreenCallsTheirAnswersAndTheDevice(t *testing.T) {
	m := &Meter{now: func() time.Time { return time.Unix(7200+5, 0) }}
	hello := []byte(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{}}`)
	attach := []byte(`{"jsonrpc":"2.0","id":2,"method":"screen.attach","params":{}}`)
	tr := Wrap(&fakeTr{in: [][]byte{hello, attach}}, m, func(id string) string { return map[string]string{"dev_a": "ios"}[id] })
	_, _ = tr.ReadMessage(0) // before the hello names its device: other
	tr.BindDevice("dev_a")
	_, _ = tr.ReadMessage(0)
	answer := []byte(`{"id":2,"jsonrpc":"2.0","result":{}}`)
	_ = tr.WriteMessage(answer)
	_ = tr.WriteMessage(answer) // a second answer to the same id is no longer a screen call's
	frame := []byte(`{"jsonrpc":"2.0","method":"screen_frame","params":{}}`)
	_ = tr.WriteMessage(frame)
	asked := []byte(`{"id":"d1","jsonrpc":"2.0","method":"webtab.list","params":{}}`)
	_ = tr.WriteMessage(asked)
	tr.Transport.(*fakeTr).in = [][]byte{[]byte(`{"jsonrpc":"2.0","id":"d1","result":{}}`)}
	_, _ = tr.ReadMessage(0)

	got := func(device, traffic string) cell {
		c := m.cells[key{7200, device, traffic}]
		if c == nil {
			return cell{}
		}
		return *c
	}
	if c := got(Other, Rest); c.msgsIn != 1 || c.bytesIn != int64(len(hello)) {
		t.Errorf("the hello: %+v", c)
	}
	sIn := int64(len(attach)) + int64(len(`{"jsonrpc":"2.0","id":"d1","result":{}}`))
	sOut := int64(len(answer) + len(frame) + len(asked))
	if c := got(Phone, Screen); c.msgsIn != 2 || c.msgsOut != 3 || c.bytesIn != sIn || c.bytesOut != sOut {
		t.Errorf("the phone's screen traffic: %+v", c)
	}
	if c := got(Phone, Rest); c.msgsOut != 1 || c.bytesOut != int64(len(answer)) {
		t.Errorf("the phone's other traffic: %+v", c)
	}
	if c := got(All, Screen); c.msgsIn != 2 || c.msgsOut != 3 {
		t.Errorf("all: %+v", c)
	}
}

func TestMeterKeepsThePeakSecondAndFlushesHours(t *testing.T) {
	db := storetest.Open(t)
	now := time.Unix(3600*10+10, 0)
	m := &Meter{now: func() time.Time { return now }}
	m.Add(Computer, Rest, In, 100)
	m.Add(Computer, Rest, Out, 50) // the same second: 150
	now = now.Add(time.Second)
	m.Add(Computer, Rest, In, 120)
	if err := m.Flush(db); err != nil {
		t.Fatal(err)
	}
	m.Add(Computer, Rest, In, 10) // a later flush adds to the hour and keeps its peak
	now = time.Unix(3600*11+1, 0)
	m.Add(App, Screen, Out, 1000)
	if err := m.Flush(db); err != nil {
		t.Fatal(err)
	}
	if _, kept := m.cells[key{3600 * 10, Computer, Rest}]; kept {
		t.Error("an ended hour written is still kept")
	}
	var msgsIn, bytesIn, bytesOut, peak int64
	if err := db.QueryRow("SELECT msgs_in, bytes_in, bytes_out, peak_bps FROM traffic_hours WHERE hour = ? AND device = ? AND traffic = ?",
		3600*10, Computer, Rest).Scan(&msgsIn, &bytesIn, &bytesOut, &peak); err != nil {
		t.Fatal(err)
	}
	if msgsIn != 3 || bytesIn != 230 || bytesOut != 50 || peak != 150 {
		t.Errorf("hour 10: %d msgs in, %d in, %d out, peak %d", msgsIn, bytesIn, bytesOut, peak)
	}

	rows, first, err := Read(db, time.Unix(3600*10, 0))
	if err != nil {
		t.Fatal(err)
	}
	if first.Unix() != 3600*10 || len(rows) != 4 {
		t.Fatalf("read: from %v, %+v", first, rows)
	}
	if r := rows[0]; r.Device != All || r.Traffic != Rest || r.BytesIn != 230 || r.PeakBps != 150 {
		t.Errorf("all rest: %+v", r)
	}
	if rows, _, _ := Read(db, time.Unix(3600*11, 0)); len(rows) != 2 || rows[0].Device != All || rows[0].Traffic != Screen || rows[1].Device != App {
		t.Errorf("a window from hour 11: %+v", rows)
	}
}

func TestTrafficGetTakesOneToAYearOfDays(t *testing.T) {
	h := Handler(storetest.Open(t), time.Now)
	for _, bad := range []any{json.Number("0"), json.Number("367"), json.Number("-1"), json.Number("1.5"), "7"} {
		if _, err := h(nil, map[string]any{"days": bad}); err == nil {
			t.Errorf("days %v: taken", bad)
		}
	}
	got, err := h(nil, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if r := got.(map[string]any); r["days"] != int64(7) || r["since"] != nil || len(r["rows"].([]map[string]any)) != 0 {
		t.Errorf("an empty read: %+v", r)
	}
}

func TestMeterForgetsAnEndedHourWrittenBeforeItEnded(t *testing.T) {
	db := storetest.Open(t)
	now := time.Unix(3600*10+10, 0)
	m := &Meter{now: func() time.Time { return now }}
	m.Add(Phone, Rest, In, 5)
	if err := m.Flush(db); err != nil {
		t.Fatal(err)
	}
	now = time.Unix(3600*11, 0)
	if err := m.Flush(db); err != nil {
		t.Fatal(err)
	}
	if len(m.cells) != 0 {
		t.Errorf("kept %d cells of an ended hour", len(m.cells))
	}
}

func TestAFailedScreenCallsAnswerIsScreenAndAShotIsNot(t *testing.T) {
	m := &Meter{now: func() time.Time { return time.Unix(0, 0) }}
	input := []byte(`{"jsonrpc":"2.0","id":4,"method":"screen.input","params":{}}`)
	shot := []byte(`{"jsonrpc":"2.0","id":5,"method":"screen.shot","params":{}}`)
	tr := Wrap(&fakeTr{in: [][]byte{input, shot}}, m, func(string) string { return "" })
	_, _ = tr.ReadMessage(0)
	_, _ = tr.ReadMessage(0)
	failed := []byte(`{"error":{"code":-32000,"message":"gone"},"id":4,"jsonrpc":"2.0"}`)
	_ = tr.WriteMessage(failed)
	if c := m.cells[key{0, Other, Screen}]; c == nil || c.msgsIn != 1 || c.msgsOut != 1 || c.bytesOut != int64(len(failed)) {
		t.Errorf("screen: %+v", c)
	}
	if c := m.cells[key{0, Other, Rest}]; c == nil || c.msgsIn != 1 || c.bytesIn != int64(len(shot)) {
		t.Errorf("rest: %+v", c)
	}
}
