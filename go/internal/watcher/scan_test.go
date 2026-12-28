package watcher

import (
	"database/sql"
	"sync"
	"testing"
)

type scanLog struct {
	name  string
	order *[]string
	mu    *sync.Mutex
}

func (r *scanLog) Name() string { return r.name }
func (r *scanLog) Scan(*sql.DB, Emit) error {
	r.mu.Lock()
	*r.order = append(*r.order, r.name)
	r.mu.Unlock()
	return nil
}

type orderedScanLog struct{ scanLog }

func (*orderedScanLog) ScanAfterOthers() {}

func TestScanRunsOrderedDetectorsAfterTheOthers(t *testing.T) {
	var order []string
	var mu sync.Mutex
	mk := func(n string) scanLog { return scanLog{name: n, order: &order, mu: &mu} }
	first, second := &orderedScanLog{mk("first")}, &orderedScanLog{mk("second")}
	w := &Watcher{Log: func(string, ...any) {}, Detectors: []Detector{first, &scanLog{name: "a", order: &order, mu: &mu},
		second, &scanLog{name: "b", order: &order, mu: &mu}}}
	w.Scan()
	if len(order) != 4 || order[2] != "first" || order[3] != "second" {
		t.Fatalf("order = %v, want the stand-alone detectors, then first, second", order)
	}
}
