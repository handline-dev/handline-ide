package team

import (
	"slices"
	"testing"

	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/sqltext"
)

// A seat copies the columns of copiedAgentColumns and none else; a column the agents table gains is either a setting (read from the
// agent's row) or must be put on one side of that line here.
func TestSeatColumnsAreEveryAgentColumn(t *testing.T) {
	d, err := store.Shared(paths.DBFile(newHome(t)))
	if err != nil {
		t.Fatal(err)
	}
	cols, err := textColumn(d, "SELECT name FROM pragma_table_info('agents')")
	if err != nil {
		t.Fatal(err)
	}
	own := []string{"id", "name", "created_at", "hired_from", "hired_for", "agent_group", "template", "job", "device_pick"}
	for _, col := range cols {
		_, setting := settingColumn(col)
		copied := slices.ContainsFunc(copiedAgentColumns, func(c sqltext.SQL) bool { return string(c) == col })
		switch {
		case slices.Contains(own, col) && !copied && !setting:
		case setting && col != "look" && !copied:
		case copied:
		default:
			t.Errorf("column %s is neither copied to a seat nor its own: put it in copiedAgentColumns or the list of its own", col)
		}
	}
	for _, col := range copiedAgentColumns {
		if !slices.Contains(cols, string(col)) {
			t.Errorf("copied column %s is no column of agents", col)
		}
	}
}
