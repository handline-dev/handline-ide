package store

import (
	"database/sql"
	"embed"
	"fmt"
	"strconv"
	"strings"

	"github.com/handline/handline/go/kit/sqltext"
)

//go:embed migrations personmigrations
var migrationFiles embed.FS

// schemaSet is one database's steps: the folder they are in, and the number and name of the first.
type schemaSet struct {
	dir      string
	base     int
	baseName string
}

var (
	boardSet  = schemaSet{"migrations", baseVersion, baseName}
	personSet = schemaSet{"personmigrations", 1, "base"}
)

type migration struct {
	version  int
	name     string
	additive bool
	sql      sqltext.SQL
	// before, when set, runs outside the step's transaction first, for work SQL cannot do inside one (it opens other files).
	before func(db *sql.DB, path string) error
}

// additiveMark is an additive step's first line: a step that only adds, so code one step behind may still use the database.
const additiveMark = "-- additive"

// migrations are the steps in migrations/, one NNNN_name.sql file each, by number: the base first, then one number after another
// (tools/go_schema.py checks the same).
func migrations() ([]migration, error) { return boardSet.migrations() }

func (set schemaSet) migrations() ([]migration, error) {
	entries, err := migrationFiles.ReadDir(set.dir)
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, e := range entries { // ReadDir sorts by name, and the zero-padded number leads the name
		file := e.Name()
		num, name, ok := strings.Cut(strings.TrimSuffix(file, ".sql"), "_")
		version, err := strconv.Atoi(num)
		if !strings.HasSuffix(file, ".sql") || !ok || err != nil || len(num) != 4 || strings.Trim(num, "0123456789") != "" || name == "" {
			return nil, fmt.Errorf("migrations/%s: a step is named NNNN_name.sql", file)
		}
		if want := set.base + len(out); version != want {
			return nil, fmt.Errorf("migrations/%s: step %d is numbered %d", file, want, version)
		}
		body, err := sqltext.Embedded(migrationFiles, set.dir+"/"+file)
		if err != nil {
			return nil, err
		}
		first, _, _ := strings.Cut(string(body), "\n")
		out = append(out, migration{version, name, strings.TrimRight(first, "\r") == additiveMark, body, set.hooks()[version]})
	}
	if len(out) == 0 || out[0].name != set.baseName {
		return nil, fmt.Errorf("migrations: the first step is %d_%s", set.base, set.baseName)
	}
	return out, nil
}

// LatestVersion is the schema version this code knows.
func LatestVersion() int { return boardSet.latest() }

// The base is step 100, not 1, and is not additive: the old layout ran steps 1 to 51, so an old binary finds the new base newer than it
// knows and refuses it rather than running its own steps on top. A database with any step below the base is the old layout, which this
// code never reads.
const (
	baseVersion = 100
	baseName    = "base"
)

func (set schemaSet) latest() int {
	ms, err := set.migrations()
	if err != nil || len(ms) == 0 {
		return 0
	}
	return ms[len(ms)-1].version
}
