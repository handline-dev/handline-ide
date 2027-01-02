package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

func TestFreshDatabaseIsSetUpWhole(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if v, _ := version(db); v != LatestVersion() {
		t.Fatalf("version %d, want %d", v, LatestVersion())
	}
	var mode string
	db.QueryRow("PRAGMA journal_mode").Scan(&mode)
	if mode != "wal" {
		t.Fatalf("journal_mode %q", mode)
	}
	var cache int
	db.QueryRow("PRAGMA cache_size").Scan(&cache)
	if cache != -cacheKiB {
		t.Fatalf("cache_size %d, want %d", cache, -cacheKiB)
	}
	var mmap int64
	if err := db.QueryRow("PRAGMA mmap_size").Scan(&mmap); err != nil || mmap != mmapBytes {
		t.Fatalf("mmap_size %d, want %d", mmap, mmapBytes)
	}
	var busy, fk int
	db.QueryRow("PRAGMA busy_timeout").Scan(&busy)
	db.QueryRow("PRAGMA foreign_keys").Scan(&fk)
	if busy != busyTimeoutMS || fk != 1 {
		t.Fatalf("busy_timeout %d foreign_keys %d", busy, fk)
	}
}

func TestReopenChangesNothing(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db.sqlite")
	for i := 0; i < 2; i++ {
		db, err := Open(p)
		if err != nil {
			t.Fatal(err)
		}
		var n int
		db.QueryRow("SELECT COUNT(*) FROM schema_version").Scan(&n)
		if ms, _ := migrations(); n != len(ms) {
			t.Fatalf("open %d: %d version rows", i, n)
		}
		db.Close()
	}
}

func TestNewerDatabaseIsRefused(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db.sqlite")
	db, _ := Open(p)
	db.Exec("INSERT INTO schema_version(version, name, applied_at, additive) VALUES(999, 'future', 0, 0)")
	db.Close()
	if _, err := Open(p); !errors.Is(err, ErrSchema) {
		t.Fatalf("got %v", err)
	}
}

func TestADatabaseWithNoStepsIsRefused(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db.sqlite")
	db, _ := Open(p)
	db.Exec("DROP TABLE schema_version")
	db.Close()
	_, err := Open(p)
	if !errors.Is(err, ErrSchema) {
		t.Fatalf("got %v", err)
	}
}

func versions(t *testing.T, db *sql.DB) []int {
	t.Helper()
	rows, err := db.Query("SELECT version FROM schema_version ORDER BY version")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var v int
		rows.Scan(&v)
		out = append(out, v)
	}
	return out
}

func marks(t *testing.T, db *sql.DB) map[int]int {
	t.Helper()
	rows, err := db.Query("SELECT version, additive FROM schema_version")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[int]int{}
	for rows.Next() {
		var v, a int
		rows.Scan(&v, &a)
		out[v] = a
	}
	return out
}

// wantMarks is each step's additive mark as its file says it.
func wantMarks() map[int]int {
	ms, _ := migrations()
	want := map[int]int{}
	for _, m := range ms {
		if m.additive {
			want[m.version] = 1
		} else {
			want[m.version] = 0
		}
	}
	return want
}

// stampFuture is what code one step ahead leaves behind: a step this code does not know, with its mark.
func stampFuture(t *testing.T, p string, additive int) {
	t.Helper()
	db, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("INSERT INTO schema_version(version, name, applied_at, additive) VALUES(?, 'ahead', 0, ?)",
		LatestVersion()+1, additive); err != nil {
		t.Fatal(err)
	}
}

func TestAStepIsStampedWithWhetherItIsAdditive(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	want, got := wantMarks(), marks(t, db)
	for v, a := range want {
		if got[v] != a {
			t.Fatalf("marks %v, want %v", got, want)
		}
	}
}

// The steps are the files: by number, named from the file name, additive by the mark on the first line and only by it.
func TestTheStepsAreReadFromTheFilesAndTheirMarks(t *testing.T) {
	ms, err := migrations()
	if err != nil {
		t.Fatal(err)
	}
	files, _ := migrationFiles.ReadDir("migrations")
	if len(ms) != len(files) || ms[0].version != baseVersion || ms[0].name != baseName || ms[0].additive {
		t.Fatalf("%d steps of %d files, first %+v", len(ms), len(files), ms[0])
	}
	for i, m := range ms {
		marked := strings.HasPrefix(string(m.sql), "-- additive\n")
		if m.version != baseVersion+i || m.additive != marked {
			t.Fatalf("step %d: %d_%s additive %v, marked %v", i, m.version, m.name, m.additive, marked)
		}
	}
	if ms[1].name != "leases" || !ms[1].additive || ms[6].name != "drop_reports_to" || ms[6].additive {
		t.Fatalf("101 %+v, 106 %+v", ms[1].name, ms[6].name)
	}
}

func TestADatabaseAnAdditiveStepAheadIsUsedAsItIs(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db.sqlite")
	stampFuture(t, p, 1)
	db, err := Open(p)
	if err != nil {
		t.Fatalf("refused a step that only added: %v", err)
	}
	defer db.Close()
	if got := versions(t, db); len(got) != LatestVersion()-baseVersion+2 {
		t.Fatalf("nothing is stamped or removed: %v", got)
	}
}

func TestADatabaseAStepAheadThatIsNotAdditiveIsRefused(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db.sqlite")
	stampFuture(t, p, 0)
	if _, err := Open(p); !errors.Is(err, ErrSchema) || !errors.Is(err, ErrNewer) || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("got %v", err)
	}
}

func TestADatabaseAheadWithNoMarksIsRefused(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db.sqlite")
	stampFuture(t, p, 1)
	db, _ := sql.Open("sqlite", "file:"+p)
	if _, err := db.Exec("ALTER TABLE schema_version DROP COLUMN additive"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := Open(p); !errors.Is(err, ErrSchema) {
		t.Fatalf("a database that never said which steps only add is not trusted: %v", err)
	}
}

func TestEveryRequestHasItsOwnRef(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i := 0; i < 50; i++ {
		if _, err := db.Exec("INSERT INTO board_requests(ts, requester, target, body) VALUES(1, 'a', 'b', 'x')"); err != nil {
			t.Fatal(err)
		}
	}
	var rows, refs, good int
	db.QueryRow("SELECT COUNT(*), COUNT(DISTINCT ref), COALESCE(SUM(length(ref) = 12 AND ref NOT GLOB '*[^0-9a-f]*'), 0) FROM requests").
		Scan(&rows, &refs, &good)
	if rows != 50 || refs != rows || good != rows {
		t.Fatalf("%d rows, %d distinct refs, %d of 12 lowercase hex", rows, refs, good)
	}
	if _, err := db.Exec("INSERT INTO board_requests(ts, requester, target, body, ref) SELECT 1, 'a', 'b', 'x', ref FROM requests LIMIT 1"); err == nil {
		t.Fatal("a second request took a ref already in use")
	}
}

func TestTheOldLayoutIsRefused(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db.sqlite")
	db, _ := Open(p)
	db.Exec("INSERT INTO schema_version(version, name, applied_at, additive) VALUES(1, 'baseline', 0, 1)") // the old home's step 1
	db.Close()
	if _, err := Open(p); !errors.Is(err, ErrSchema) || !strings.Contains(err.Error(), "old layout") {
		t.Fatalf("got %v", err)
	}
}

func TestTheFirstStepIsTheBase(t *testing.T) {
	ms, err := migrations()
	if err != nil || ms[0].version != baseVersion || ms[0].additive {
		t.Fatalf("the first step is %v (%v): the base is step %d and not additive, so old code refuses it", ms, err, baseVersion)
	}
}

func TestConcurrentOpensOfANewDatabaseMakeItOnce(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db.sqlite")
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d, err := Open(p)
			if err == nil {
				d.Close()
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	db, _ := Open(p)
	defer db.Close()
	if got := versions(t, db); len(got) != LatestVersion()-baseVersion+1 {
		t.Fatalf("versions %v", got)
	}
}

func TestTheLeaseMaxRuleIsDropped(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ms, err := migrations()
	if err != nil {
		t.Fatal(err)
	}
	var step migration
	for _, m := range ms {
		if m.version == 115 {
			step = m
		}
	}
	for _, q := range []sqltext.SQL{
		"INSERT INTO workspace_settings(workspace, key, value, set_by, set_at) VALUES(0, 'lease_max.simulator', '1', 'p1', 1), (0, 'agent_cap', '3', 'p1', 1)",
		step.sql, // the step, run again on rows from before it
	} {
		if _, err := db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	var keys []string
	rows, err := db.Query("SELECT key FROM workspace_settings ORDER BY key")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	if strings.Join(keys, ",") != "agent_cap" {
		t.Fatalf("kept %v", keys)
	}
}

// A kept task result's on_main becomes the branch it was measured against, main, and whether it landed there.
func TestATaskResultNamesItsBranch(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ms, err := migrations()
	if err != nil {
		t.Fatal(err)
	}
	var step migration
	for _, m := range ms {
		if m.name == "task_result_branch" {
			step = m
		}
	}
	for _, q := range []sqltext.SQL{
		`INSERT INTO meta(name, value, updated) VALUES('task-result:1', '{"commit":"a","on_main":true}', 1),
			('task-result:2', '{"commit":"b","shots":[{"n":1,"bytes":2}]}', 1), ('task-result:3', '{"shots":[{"n":1,"bytes":2}]}', 1),
			('other', '{"on_main":true}', 1)`,
		step.sql,
	} {
		if _, err := db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range map[string]string{
		"task-result:1": `{"commit":"a","branch":"main","landed":true}`,
		"task-result:2": `{"commit":"b","shots":[{"n":1,"bytes":2}],"branch":"main","landed":false}`,
		"task-result:3": `{"shots":[{"n":1,"bytes":2}]}`,
		"other":         `{"on_main":true}`,
	} {
		var got string
		if err := db.QueryRow("SELECT value FROM meta WHERE name = ?", name).Scan(&got); err != nil || got != want {
			t.Fatalf("%s: %s, %v", name, got, err)
		}
	}
}

// Every connection the store opens leaves the WAL's checkpoints to the board's copy until AutoCheckpointPages.
func TestAWriterLeavesCheckpointsToTheBoardsCopy(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(3)
	for i := 0; i < 3; i++ {
		var n int
		if err := db.QueryRow("PRAGMA wal_autocheckpoint").Scan(&n); err != nil || n != AutoCheckpointPages {
			t.Fatalf("wal_autocheckpoint %d %v", n, err)
		}
	}
}

// A board behind this code that a daemon serves is not migrated by another opener: the serving daemon's code would stop matching it.
func TestABoardADaemonServesIsMigratedOnlyByThatDaemon(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db.sqlite")
	if err := create(p); err != nil { // a board at version 0: behind this code
		t.Fatal(err)
	}
	daemon, _, err := tryLock(p+".serve-lock", syscall.LOCK_EX)
	if err != nil || daemon == nil {
		t.Fatal(daemon, err)
	}
	if _, err := Open(p); !errors.Is(err, ErrSchema) || !strings.Contains(err.Error(), "a daemon (pid") {
		t.Fatalf("an opener migrated a served board: %v", err)
	}
	if d, _ := sql.Open("sqlite", p); d != nil {
		v, _ := version(d)
		d.Close()
		if v != 0 {
			t.Fatalf("version %d", v)
		}
	}
	daemon.Close()

	db, serving, err := Serve(p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if v, _ := version(db); v != LatestVersion() {
		t.Fatalf("the serving daemon left it at %d", v)
	}
	if f, _, _ := tryLock(p+".serve-lock", syscall.LOCK_SH); f != nil {
		t.Fatal("the serve lock is not held while the daemon serves")
	}
	other, err := Open(p) // a board this code matches is read by anyone
	if err != nil {
		t.Fatal(err)
	}
	other.Close()
	serving.Release()
	if f, _, _ := tryLock(p+".serve-lock", syscall.LOCK_EX); f == nil {
		t.Fatal("Release kept the serve lock")
	} else {
		f.Close()
	}
}

// The columns of a machine's On or Off, which a later step drops.
const (
	switchColumn  = "ALTER TABLE nodes ADD COLUMN working INTEGER NOT NULL DEFAULT 1 CHECK (working IN (0, 1))"
	minutesColumn = "ALTER TABLE device_minutes ADD COLUMN working INTEGER NOT NULL DEFAULT 1"
)

// A machine that was Off shares with nobody once the switch is gone; one that was On, and one that set no share, keep theirs.
func TestAMachineThatWasOffIsUnshared(t *testing.T) {
	db := runStep(t, 276, switchColumn, minutesColumn,
		"INSERT INTO nodes(id, joined_at, working, share) VALUES('a', 1, 0, 'team'), ('b', 1, 1, 'team'), ('c', 1, 0, NULL)")
	wantText(t, db, "SELECT group_concat(id || COALESCE(share, '-'), ' ') FROM (SELECT id, share FROM nodes ORDER BY id)", "aoff bteam c-")
}

// A machine on Run is On after the switch's step; one on Pause or Off is Off.
// runStep opens a fresh board, takes it back to before step version with before, and runs that step on it.
func runStep(t *testing.T, version int, before ...sqltext.SQL) *sql.DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, err := migrations()
	if err != nil {
		t.Fatal(err)
	}
	var step migration
	for _, m := range ms {
		if m.version == version {
			step = m
		}
	}
	for _, q := range append(before, step.sql) {
		if _, err := db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestRunIsOnAndPauseAndOffAreOff(t *testing.T) {
	db := runStep(t, 175,
		"ALTER TABLE nodes ADD COLUMN lending TEXT NOT NULL DEFAULT 'off' CHECK (lending IN ('run', 'pause', 'off'))",
		"INSERT INTO nodes(id, joined_at, lending) VALUES('a', 1, 'run'), ('b', 1, 'pause'), ('c', 1, 'off')")
	wantText(t, db, "SELECT group_concat(id || working, ' ') FROM (SELECT id, working FROM nodes ORDER BY id)", "a1 b0 c0")
}

func TestOwnToolTimeMigrationConservativelyKeepsOldActivity(t *testing.T) {
	db := runStep(t, 290, "ALTER TABLE agent_heard DROP COLUMN own_us",
		"INSERT INTO agent_heard(agent, at) VALUES('agent', 10)")
	wantText(t, db, "SELECT CAST(own_us AS TEXT) FROM agent_heard WHERE agent='agent'", "10999999")
}

func TestGitHubConnectionChangesAreCounted(t *testing.T) {
	database, err := Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	for _, statement := range []sqltext.SQL{
		"INSERT INTO github_connections(person,node,state) VALUES('p','n','connected')",
		"UPDATE github_connections SET state='refused' WHERE person='p' AND node='n'",
		"DELETE FROM github_connections WHERE person='p' AND node='n'",
	} {
		if _, err := database.Exec(string(statement)); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := database.QueryRow("SELECT n FROM table_changes WHERE name='github_connections'").Scan(&count); err != nil || count != 3 {
		t.Fatalf("connection changes=%d error=%v", count, err)
	}
}

func TestMessageTaskOriginMigrationKeepsExistingOrigins(t *testing.T) {
	db := runStep(t, 278,
		"ALTER TABLE tasks ADD COLUMN turn_origin INTEGER",
		"CREATE INDEX tasks_turn_origin ON tasks(turn_origin) WHERE turn_origin IS NOT NULL",
		"DROP INDEX tasks_from_request", "CREATE INDEX tasks_from_request ON tasks(from_request) WHERE from_request IS NOT NULL",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, from_request, turn_origin) VALUES(1, 'inferred', 'a1', 'a1', 1, NULL, 11), (2, 'explicit', 'a1', 'a1', 1, 22, 33), (3, 'none', 'a1', 'a1', 1, NULL, NULL), (4, 'duplicate explicit', 'a1', 'a1', 1, 22, NULL), (5, 'duplicate inferred', 'a1', 'a1', 1, NULL, 11), (6, 'origin already explicit', 'a1', 'a1', 1, NULL, 22)")
	wantText(t, db, "SELECT group_concat(id || ':' || COALESCE(from_request, '-'), ' ') FROM (SELECT id, from_request FROM tasks ORDER BY id)", "1:11 2:22 3:- 4:- 5:- 6:-")
	if _, err := db.Exec("SELECT turn_origin FROM tasks"); err == nil {
		t.Fatal("old origin column remains")
	}
}

// wantText fails t unless query reads want.
func wantText(t *testing.T, db *sql.DB, query sqltext.SQL, want string) {
	t.Helper()
	var got string
	if err := db.QueryRow(string(query)).Scan(&got); err != nil || got != want {
		t.Fatalf("%s: %q %v, want %q", query, got, err, want)
	}
}

// Every workspace goes to the current master's machine: on a promoted board, the row with the higher master number, not the first.
func TestWorkspacesGoToTheCurrentMastersMachine(t *testing.T) {
	db := runStep(t, 178,
		"ALTER TABLE workspaces DROP COLUMN machine",
		"INSERT INTO nodes(id, joined_at, master_number) VALUES('old', 1, 1), ('new', 2, 2), ('later', 3, 2)",
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '', 0), (2, 'lab', '', 0)")
	wantText(t, db, "SELECT group_concat(machine, ' ') FROM (SELECT machine FROM workspaces ORDER BY id)", "new new")
}

// Every person there at the step keeps account_split auto, as their agents ran before it was each person's own; a person added later has
// none, which is manual.
func TestThePeopleThereAtTheStepKeepAccountSplitAuto(t *testing.T) {
	db := runStep(t, 224,
		"ALTER TABLE people DROP COLUMN account_split",
		"INSERT INTO people(id, display_name, role, created_at) VALUES(7, 'A', 'owner', 0), (8, 'B', 'member', 0)")
	if _, err := db.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(9, 'C', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	wantText(t, db, "SELECT group_concat(id || ':' || COALESCE(account_split, '-'), ' ') FROM (SELECT * FROM people WHERE id >= 7 ORDER BY id)", "7:auto 8:auto 9:-")
}

// agentGroupsUndo is what takes a board back from the step that named the groups of a workspace's agents to the teams it had.
func agentGroupsUndo() []sqltext.SQL {
	return []sqltext.SQL{
		"DROP TRIGGER tc_agent_groups_i",
		"DROP TRIGGER tc_agent_groups_u",
		"DROP TRIGGER tc_agent_groups_d",
		"DROP TRIGGER tc_agent_group_changes_i",
		"DROP TRIGGER tc_agent_group_changes_u",
		"DROP TRIGGER tc_agent_group_changes_d",
		"DROP INDEX agent_groups_name",
		"DROP INDEX agent_group_changes_workspace",
		"ALTER TABLE agent_groups RENAME TO teams",
		"ALTER TABLE agent_group_changes RENAME TO team_changes",
		"ALTER TABLE agents RENAME COLUMN agent_group TO team",
		"CREATE UNIQUE INDEX teams_name ON teams(workspace, name COLLATE NOCASE)",
		"CREATE INDEX team_changes_workspace ON team_changes(workspace, id)",
		"UPDATE table_changes SET name = 'teams' WHERE name = 'agent_groups'",
		"UPDATE table_changes SET name = 'team_changes' WHERE name = 'agent_group_changes'",
		"CREATE TRIGGER tc_teams_i AFTER INSERT ON teams BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'teams'; END",
		"CREATE TRIGGER tc_teams_u AFTER UPDATE ON teams BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'teams'; END",
		"CREATE TRIGGER tc_teams_d AFTER DELETE ON teams BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'teams'; END",
		"CREATE TRIGGER tc_team_changes_i AFTER INSERT ON team_changes BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'team_changes'; END",
		"CREATE TRIGGER tc_team_changes_u AFTER UPDATE ON team_changes BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'team_changes'; END",
		"CREATE TRIGGER tc_team_changes_d AFTER DELETE ON team_changes BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'team_changes'; END",
	}
}

// The groups, their changes, an agent's group and a person's folded sections keep what they held under their old names.
func TestTheStepThatNamesGroupsKeepsWhatTeamsHeld(t *testing.T) {
	db := runStep(t, 251, append(agentGroupsUndo(),
		"INSERT INTO people(id, display_name, role, created_at) VALUES(1, 'A', 'owner', 0)",
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '', 0)",
		"INSERT INTO teams(id, workspace, name, place) VALUES(3, 1, 'Core', 1)",
		"INSERT INTO agents(id, workspace, name, owner, created_at, team) VALUES(7, 1, 'api', 'p1', 0, 3)",
		"INSERT INTO team_changes(workspace, by, at, op, what, touched) VALUES(1, 'p1', 0, 'make', 'made Core', '{\"teams\":[],\"agents\":[]}')",
		"INSERT INTO prefs(person, nav, updated_at) VALUES('p1', '{\"folded\":[\"w1\",\"team:3\"]}', 0)")...)
	wantText(t, db, "SELECT name || (SELECT agent_group FROM agents WHERE id = 7) FROM agent_groups", "Core3")
	wantText(t, db, "SELECT touched FROM agent_group_changes", `{"groups":[],"agents":[]}`)
	wantText(t, db, "SELECT nav FROM prefs", `{"folded":["w1","group:3"]}`)
	if _, err := db.Exec("INSERT INTO agent_groups(workspace, name, place) VALUES(1, 'App', 2)"); err != nil {
		t.Fatal(err)
	}
	wantText(t, db, "SELECT CAST(n AS TEXT) FROM table_changes WHERE name = 'agent_groups'", "2")
}

// nodeShareUndo is what takes a board back from the step that made a machine's lend its share to the lend it had.
func nodeShareUndo() []sqltext.SQL {
	return []sqltext.SQL{
		"ALTER TABLE nodes ADD COLUMN lend TEXT CHECK (lend IS NULL OR lend IN ('idle', 'always', 'never'))",
		"ALTER TABLE nodes DROP COLUMN share",
	}
}

// A machine that set a lend keeps its meaning as its share: always or idle shares with the team, never with nobody; one that set none
// still follows its person.
func TestTheStepThatMakesLendShareKeepsWhatAMachineSet(t *testing.T) {
	db := runStep(t, 252, append(nodeShareUndo(),
		"INSERT INTO nodes(id, joined_at, lend) VALUES('a', 1, 'always'), ('b', 1, 'idle'), ('c', 1, 'never'), ('d', 1, NULL)")...)
	wantText(t, db, "SELECT group_concat(id || ':' || COALESCE(share, '-'), ' ') FROM (SELECT id, share FROM nodes ORDER BY id)", "a:team b:team c:off d:-")
}

// A machine that shared with named people shares with nobody, and no row keeps the names.
func TestTheStepThatDropsNamedSharingTurnsItOff(t *testing.T) {
	db := runStep(t, 275, "ALTER TABLE nodes ADD COLUMN share_with TEXT",
		"INSERT INTO nodes(id, joined_at, share, share_with) VALUES('a', 1, 'people', '[\"p2\"]'), ('b', 1, 'team', NULL), ('c', 1, NULL, NULL)")
	wantText(t, db, "SELECT group_concat(id || ':' || COALESCE(share, '-'), ' ') FROM (SELECT id, share FROM nodes ORDER BY id)", "a:off b:team c:-")
	wantText(t, db, "SELECT CAST(count(*) AS TEXT) FROM pragma_table_info('nodes') WHERE name = 'share_with'", "0")
}

// firstMoved is the step that moved the token log into the person stores: the earliest step stepBack undoes, with every one after it.
const firstMoved = 259

// stepBack takes a board at the latest step back to before the steps that moved tables into the person stores: what they dropped is made
// again.
func stepBack(t *testing.T, p string) {
	t.Helper()
	undo(t, p, firstMoved, "CREATE TABLE transcript_events (agent TEXT NOT NULL, seq INTEGER NOT NULL, at INTEGER NOT NULL, kind TEXT NOT NULL, item INTEGER, "+
		"body TEXT NOT NULL, PRIMARY KEY (agent, seq))", "CREATE TABLE transcript_cursors (agent TEXT PRIMARY KEY, holder TEXT NOT NULL, seq INTEGER NOT NULL)",
		"CREATE TABLE token_calls (account TEXT NOT NULL, session TEXT NOT NULL, req TEXT NOT NULL, ts INTEGER NOT NULL, "+
			"model TEXT NOT NULL, cwd TEXT NOT NULL, side INTEGER NOT NULL DEFAULT 0, inp INTEGER NOT NULL, cc INTEGER NOT NULL, cr INTEGER NOT NULL, "+
			"out INTEGER NOT NULL, thinking INTEGER NOT NULL, cc1h INTEGER NOT NULL DEFAULT 0, agent TEXT NOT NULL DEFAULT '', task_id INTEGER, "+
			"node TEXT NOT NULL DEFAULT '', reported_usd REAL, PRIMARY KEY (session, req))",
		"CREATE TABLE session_starts (id INTEGER PRIMARY KEY AUTOINCREMENT, agent TEXT NOT NULL, ts INTEGER NOT NULL, session_id TEXT, cause TEXT NOT NULL, "+
			"resumed INTEGER NOT NULL, text TEXT NOT NULL, prompt TEXT NOT NULL, actor TEXT NOT NULL DEFAULT '', changed TEXT NOT NULL DEFAULT '', "+
			"changed_lines TEXT NOT NULL DEFAULT '')", "INSERT INTO table_changes(name) VALUES('session_starts')",
		"CREATE TABLE prompt_blocks (id INTEGER PRIMARY KEY AUTOINCREMENT, agent TEXT NOT NULL, kind TEXT NOT NULL, fingerprint TEXT NOT NULL, title TEXT NOT NULL, "+
			"panel TEXT NOT NULL, detail TEXT NOT NULL, answerable INTEGER NOT NULL DEFAULT 1, first_seen INTEGER NOT NULL, last_seen INTEGER NOT NULL, gone_at INTEGER, "+
			"answered_at INTEGER, answer_ok INTEGER, answer_label TEXT, answer_note TEXT, answer_by TEXT)", "INSERT INTO table_changes(name) VALUES('prompt_blocks')",
		"ALTER TABLE board_requests RENAME TO requests", "DROP TABLE request_counter",
		"ALTER TABLE task_refs RENAME COLUMN copied_at TO pushed_at", "ALTER TABLE task_refs DROP COLUMN folder", "ALTER TABLE task_refs DROP COLUMN reported_sha",
		"ALTER TABLE task_refs DROP COLUMN reported_node", "ALTER TABLE task_refs DROP COLUMN reported_agent", "ALTER TABLE task_refs DROP COLUMN reported_folder",
		"ALTER TABLE task_refs DROP COLUMN removed_at", "ALTER TABLE task_refs DROP COLUMN edits",
		"ALTER TABLE nodes ADD COLUMN keep_copy INTEGER NOT NULL DEFAULT 1 CHECK (keep_copy IN (0, 1))",
		"ALTER TABLE nodes DROP COLUMN cellular_limit", "DROP TABLE session_claims", "ALTER TABLE node_sessions DROP COLUMN session",
		"ALTER TABLE task_refs DROP COLUMN started_at", "DROP TABLE slow_spells", "DELETE FROM table_changes WHERE name = 'slow_spells'", "ALTER TABLE tasks DROP COLUMN own_part", "ALTER TABLE tasks DROP COLUMN device_by",
		"ALTER TABLE tasks DROP COLUMN device_auto", "ALTER TABLE agents DROP COLUMN device_pick",
		"ALTER TABLE tasks ADD COLUMN turn_origin INTEGER", "CREATE INDEX tasks_turn_origin ON tasks(turn_origin) WHERE turn_origin IS NOT NULL",
		"CREATE TABLE heavy_commands (workspace INTEGER NOT NULL, command TEXT NOT NULL, cheap INTEGER NOT NULL DEFAULT 0, at INTEGER NOT NULL, "+
			"PRIMARY KEY (workspace, command))", "ALTER TABLE nodes ADD COLUMN share_with TEXT", switchColumn, minutesColumn, "ALTER TABLE nodes DROP COLUMN own_tasks",
		"DROP INDEX events_task", "DROP TRIGGER removed_devices_on_delete", "DROP TABLE removed_devices",
		"ALTER TABLE people DROP COLUMN join_state", "ALTER TABLE people DROP COLUMN join_reason", "ALTER TABLE people DROP COLUMN retry_at",
		"DROP TABLE registration_removals", "DROP TABLE device_ask_rows", "DROP TABLE session_ends")
}

// dropAdded takes a column a step added off its table, when it is there.
func dropAdded(t *testing.T, db *sql.DB, table, column sqltext.SQL) {
	t.Helper()
	var present int
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?", string(table), string(column)).Scan(&present); err != nil {
		t.Fatal(err)
	}
	if present == 0 {
		return
	}
	if _, err := db.Exec(string("ALTER TABLE " + table + " DROP COLUMN " + column)); err != nil {
		t.Fatal(err)
	}
}

// undo makes what step dropped, or drops what a later step added (the statements), and forgets the step and every one after it.
func undo(t *testing.T, p string, step int, statements ...sqltext.SQL) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var wayApplied bool
	if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM schema_version WHERE version = 295)").Scan(&wayApplied); err != nil {
		t.Fatal(err)
	}
	if step <= 295 && wayApplied {
		for _, column := range []sqltext.SQL{"sending", "send_op", "send_note", "send_notices"} {
			if _, err := db.Exec(string("ALTER TABLE board_requests DROP COLUMN " + column)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if step <= 293 {
		if _, err := db.Exec("DROP TABLE IF EXISTS wake_launches"); err != nil {
			t.Fatal(err)
		}
	}
	var policyApplied bool
	if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM schema_version WHERE version = 292)").Scan(&policyApplied); err != nil {
		t.Fatal(err)
	}
	if step <= 292 && policyApplied {
		for _, statement := range []sqltext.SQL{
			"DROP INDEX nodes_one_solo_per_person",
			"ALTER TABLE nodes ADD COLUMN old_own_tasks TEXT CHECK (old_own_tasks IS NULL OR old_own_tasks IN ('first', 'when_full', 'picked'))",
			"UPDATE nodes SET old_own_tasks = CASE own_tasks WHEN 'standby' THEN 'picked' WHEN 'together' THEN 'when_full' END",
			"ALTER TABLE nodes DROP COLUMN own_tasks",
			"ALTER TABLE nodes RENAME COLUMN old_own_tasks TO own_tasks",
		} {
			if _, err := db.Exec(string(statement)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if step <= 291 {
		if _, err := db.Exec("DROP TABLE IF EXISTS github_connections"); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("DELETE FROM table_changes WHERE name = 'github_connections'"); err != nil {
			t.Fatal(err)
		}
	}
	if step <= 290 {
		dropAdded(t, db, "agent_heard", "own_us")
	}
	if step <= 296 {
		dropAdded(t, db, "task_change_commits", "release_notes")
	}
	for _, statement := range statements {
		if _, err := db.Exec(string(statement)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec("DELETE FROM schema_version WHERE version >= ?", step); err != nil {
		t.Fatal(err)
	}
}

func boardCopies(t *testing.T, p string) []string {
	t.Helper()
	files, err := filepath.Glob(p + ".v*.copy")
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestAPendingStepLeavesACopyAtTheOldVersionAndTwoAreKept(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db.sqlite")
	db, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	if got := boardCopies(t, p); len(got) != 0 {
		t.Fatalf("a new board has copies %v", got)
	}
	if db, err = Open(p); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if got := boardCopies(t, p); len(got) != 0 {
		t.Fatalf("nothing pending, but copies %v", got)
	}
	stepBack(t, p)
	old := firstMoved - 1
	for _, v := range []int{old - 2, old - 1} { // earlier copies: this run makes the third
		if err := os.WriteFile(p+".v"+strconv.Itoa(v)+".copy", []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if db, err = Open(p); err != nil {
		t.Fatal(err)
	}
	db.Close()
	want := []string{p + ".v" + strconv.Itoa(old-1) + ".copy", p + ".v" + strconv.Itoa(old) + ".copy"}
	if got := boardCopies(t, p); !reflect.DeepEqual(got, want) {
		t.Fatalf("copies %v, want %v", got, want)
	}
	cp, err := sql.Open("sqlite", "file:"+want[1]+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer cp.Close()
	if have, err := version(cp); err != nil || have != old {
		t.Fatalf("the copy is at %d (%v), want %d", have, err, old)
	}
}

func TestOpenKeepsAQuestionMarkAndPercentInThePath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a?b%25c#d")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "db.sqlite")
	db, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("the board is not at the path asked for: %v", err)
	}
}

// A person's state at the step comes from what the row said: no link yet is failed, an open invite is invited, a
// removed person is removing, and the rest have joined.
func TestThePeopleThereAtTheStepKeepTheStateTheirRowSaid(t *testing.T) {
	db := runStep(t, 286,
		"ALTER TABLE people DROP COLUMN join_state", "ALTER TABLE people DROP COLUMN join_reason", "ALTER TABLE people DROP COLUMN retry_at",
		"INSERT INTO people(id, display_name, role, created_at, invite_expires_at, removed_at) VALUES(7, 'A', 'owner', 0, NULL, NULL), (8, 'B', 'member', 0, 0, NULL), "+
			"(9, 'C', 'member', 0, 4102444800, NULL), (10, 'D', 'member', 0, 5, NULL), (11, 'E', 'member', 0, NULL, 5)")
	wantText(t, db, "SELECT group_concat(id || ':' || join_state, ' ') FROM (SELECT * FROM people WHERE id >= 7 ORDER BY id)", "7:joined 8:failed 9:invited 10:invited 11:removing")
}
