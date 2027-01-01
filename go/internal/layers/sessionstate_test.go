package layers

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	// sessionColumns are the agent_state columns data/sessionstate alone writes.
	sessionColumns = regexp.MustCompile(`\b(state|terminal|closed_at|resume_session|wake_at|detail|park_reason|stop_\w+)\b`)
	// sessionWrite is a statement that writes agent_state, under any schema or alias; its submatches are how it writes.
	sessionWrite = regexp.MustCompile(`(?is)\b(INSERT\s+(?:OR\s+\w+\s+)?INTO|REPLACE\s+INTO|UPDATE(?:\s+OR\s+\w+)?|DELETE\s+FROM)\s+` +
		`(?:[@\w]+\.)?["\x60\[]?agent_state\b["\x60\]]?(.*)`)
	insertColumns = regexp.MustCompile(`(?is)^\s*(?:AS\s+\w+\s*)?\(([^)]*)\)`)
	upsertSets    = regexp.MustCompile(`(?is)\bDO\s+UPDATE\s+SET\b(.*)`)
	updateSets    = regexp.MustCompile(`(?is)\bSET\b(.*)`)
	// builtColumn is a column a statement takes from a variable (stringOf reads one as ?), which cannot be told apart.
	builtColumn   = regexp.MustCompile(`(?:^|,)\s*\?\s*(?:=|$)`)
	rowExists     = "INSERT INTO agent_state(agent, state, updated) VALUES(?,?,?) ON CONFLICT(agent) DO NOTHING"
	sessionOwners = map[string]bool{"data/sessionstate": true, "data/sessionstate/sessiontest": true}
)

// writesSession is whether any statement of text writes a column of a session's state.
func writesSession(text string) bool {
	return slices.ContainsFunc(strings.Split(text, ";"), statementWritesSession)
}

// statementWritesSession: DELETE drops every column, and an insert with no column list fills them all.
func statementWritesSession(statement string) bool {
	m := sessionWrite.FindStringSubmatch(statement)
	if m == nil || statement == rowExists {
		return false
	}
	verb, rest := strings.ToUpper(m[1]), m[2]
	var written string
	switch {
	case strings.HasPrefix(verb, "DELETE"):
		return true
	case strings.HasPrefix(verb, "UPDATE"):
		set := updateSets.FindStringSubmatch(rest)
		if set == nil {
			return true
		}
		written = set[1]
		if where := strings.LastIndex(strings.ToUpper(written), "WHERE"); where >= 0 { // the last: a value may be a query with its own
			written = written[:where]
		}
	default:
		columns := insertColumns.FindStringSubmatch(rest)
		if columns == nil {
			return true
		}
		written = columns[1]
		if upsert := upsertSets.FindStringSubmatch(rest); upsert != nil {
			written += "," + upsert[1]
		}
	}
	return sessionColumns.MatchString(written) || builtColumn.MatchString(written)
}

func TestOnlyTheSessionPackageWritesASessionsState(t *testing.T) {
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		// kit/store holds the schema and its migrations.
		if d.IsDir() && (d.Name() == "vendor" || d.Name() == "testdata" || rel == "kit/store" || sessionOwners[rel]) {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if i, ok := n.(*ast.ImportSpec); ok && strings.Contains(i.Path.Value, "data/sessionstate/sessiontest") && !strings.HasSuffix(filepath.Dir(rel), "test") {
				t.Errorf("%s imports sessiontest, which only tests use", rel)
			}
			s, ok := stringOf(n)
			if !ok {
				return true
			}
			if writesSession(s) {
				t.Errorf("%s writes a session's state: tell data/sessionstate what happened\n\t%s", rel, s)
			}
			return false
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTheSessionWriteCheckSeesEachForm(t *testing.T) {
	for _, s := range []string{
		"UPDATE agent_state SET state = 'IDLE' WHERE agent = ?",
		"UPDATE agent_state SET node = ?, closed_at = NULL WHERE agent = ?",
		"UPDATE agent_state SET stop_tries = stop_tries + 1",
		"INSERT INTO agent_state(agent, state, updated, terminal) VALUES(?,?,?,?)",
		"INSERT INTO agent_state(agent, node) VALUES(?,?) ON CONFLICT(agent) DO UPDATE SET wake_at = 0",
		"DELETE FROM agent_state WHERE agent = ?",
		"UPDATE @store.agent_state SET state = ?",
		"UPDATE OR IGNORE main.agent_state AS s SET detail = ?",
		"UPDATE agent_state SET account = (SELECT x FROM t WHERE y), state = 'IDLE' WHERE agent = ?",
		"UPDATE agent_state SET node = ?; UPDATE agent_state SET state = ?",
		"INSERT INTO agent_state VALUES(?,?)",
		"UPDATE agent_state SET  ?  = ? WHERE agent = ?",
	} {
		if !writesSession(s) {
			t.Errorf("not seen as a write: %s", s)
		}
	}
	for _, s := range []string{
		rowExists,
		"UPDATE agent_state SET node = NULL WHERE node = ? AND state = 'RUNNING'",
		"UPDATE agent_state SET current_task = ?, updated = ? WHERE agent = ?",
		"SELECT state FROM agent_state",
	} {
		if writesSession(s) {
			t.Errorf("seen as a write: %s", s)
		}
	}
}
