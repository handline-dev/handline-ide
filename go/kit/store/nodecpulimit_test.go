package store

import "testing"

// A machine's CPU limit keeps its value through the step that adds 90, and the column then takes 90 and still refuses 100.
func TestNodeCPULimitTakesNinetyAndKeepsTheValues(t *testing.T) {
	db := atVersion(t, 241)
	for id, pct := range map[string]any{"a": 50, "b": nil, "c": 75} {
		if _, err := db.Exec("INSERT INTO nodes(id, joined_at, cpu_limit_pct) VALUES (?, 1, ?)", id, pct); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(string(step(t, "node_cpu_limit_90"))); err != nil {
		t.Fatal(err)
	}
	var a, c int
	var b *int
	if err := db.QueryRow("SELECT (SELECT cpu_limit_pct FROM nodes WHERE id='a'), (SELECT cpu_limit_pct FROM nodes WHERE id='b'), (SELECT cpu_limit_pct FROM nodes WHERE id='c')").Scan(&a, &b, &c); err != nil {
		t.Fatal(err)
	}
	if a != 50 || b != nil || c != 75 {
		t.Errorf("values after the step: %d %v %d", a, b, c)
	}
	if _, err := db.Exec("UPDATE nodes SET cpu_limit_pct = 90 WHERE id = 'a'"); err != nil {
		t.Errorf("90 refused: %v", err)
	}
	if _, err := db.Exec("UPDATE nodes SET cpu_limit_pct = 100 WHERE id = 'a'"); err == nil {
		t.Error("100 accepted")
	}
}
