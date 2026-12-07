package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
)

// The review levels: how many of an agent's finished tasks of one kind of work the founder looks at.
const (
	LevelEvery      = "every"        // each one is Ready for the founder (the default)
	LevelOneInTwo   = "one_in_two"   // one in two is; the others take an automatic OK
	LevelOneInThree = "one_in_three" // one in three is
	LevelOneInFive  = "one_in_five"  // one in five is
	LevelNever      = "never"        // none is, but for a finish that may not skip the founder
)

// Levels are the levels from the most looked at to the least.
var Levels = []string{LevelEvery, LevelOneInTwo, LevelOneInThree, LevelOneInFive, LevelNever}

// LevelEach is the n of "1 in n" for level: 1 for every, 0 for never.
func LevelEach(level string) int {
	return map[string]int{LevelEvery: 1, LevelOneInTwo: 2, LevelOneInThree: 3, LevelOneInFive: 5}[level]
}

// The kinds of work a task's changed files make it, each with its own level.
const (
	WorkContract = "contract" // contract and data: the contract, migrations, a store's schema; always every
	WorkScreen   = "screen"   // files that draw a screen (IsScreen)
	WorkDaemon   = "daemon"   // other code
	WorkDocs     = "docs"     // docs, markdown, or a change of only deletions
)

// Works are the kinds of work from the most looked at by default to the least.
var Works = []string{WorkContract, WorkScreen, WorkDaemon, WorkDocs}

// WorkOf is the kind of work a change to the file at p is; ui answers for its JavaScript package (IsScreen).
func WorkOf(p string, ui UIPackages) string {
	switch top, _, _ := strings.Cut(p, "/"); {
	case top == "contract" || slices.Contains(strings.Split(path.Dir(p), "/"), "migrations") ||
		path.Ext(p) == ".sql" && strings.Contains(path.Base(p), "schema"):
		return WorkContract
	case IsScreen(p, ui):
		return WorkScreen
	case top == "docs" || path.Ext(p) == ".md":
		return WorkDocs
	}
	return WorkDaemon
}

// screenExts are the files that draw a screen whatever project they are in: views, styles, images, shaders and 3D models.
var screenExts = []string{".tsx", ".jsx", ".vue", ".svelte", ".css", ".scss", ".html", ".swift", ".kt", ".dart",
	".png", ".svg", ".jpg", ".jpeg", ".webp", ".gif", ".metal", ".glsl", ".wgsl", ".obj", ".mtl", ".usdz", ".gltf", ".glb"}

// uiFrameworks are the dependencies that make a JavaScript package's code screen code.
var uiFrameworks = []string{"react", "react-dom", "react-native", "vue", "svelte", "preact", "solid-js", "@angular/core", "electron"}

// UIPackages answers whether the JavaScript package the folder dir is in (its nearest package.json) is a UI package.
type UIPackages func(dir string) bool

// IsScreen is whether a change to the file at p is screen work, by what the file is: not under a docs folder or Markdown; a view, style,
// image, shader or 3D file; or JavaScript or TypeScript in a UI package.
func IsScreen(p string, ui UIPackages) bool {
	if slices.Contains(strings.Split(strings.ToLower(path.Dir(p)), "/"), "docs") || strings.EqualFold(path.Ext(p), ".md") {
		return false
	}
	switch ext := strings.ToLower(path.Ext(p)); {
	case slices.Contains(screenExts, ext):
		return true
	case ext == ".ts" || ext == ".js" || ext == ".mjs":
		return ui(path.Dir(p))
	}
	return false
}

type jsPackage struct {
	Name                                            string
	Dependencies, DevDependencies, PeerDependencies map[string]any
}

// UIPackagesAt is UIPackages for commit rev of repo. A package is UI when it lists a UI framework, or a UI package of the repo lists it
// among its runtime dependencies. A package.json that cannot be read or parsed is UI: the gate fails closed.
func UIPackagesAt(repo, rev string) UIPackages {
	files, err := gitrun.FilesNamed(repo, rev, "package.json")
	if err != nil {
		return func(string) bool { return true }
	}
	dirs := uiDirs(files)
	return func(dir string) bool {
		for {
			if ui, ok := dirs[dir]; ok {
				return ui
			}
			if dir == "." || dir == "/" {
				return false
			}
			dir = path.Dir(dir)
		}
	}
}

// uiDirs is, for each folder holding one of files (package.json text by path), whether its package is UI.
func uiDirs(files map[string]string) map[string]bool {
	pkgs := map[string]jsPackage{}
	byName := map[string]string{}
	ui := map[string]bool{}
	var todo []string
	for p, text := range files {
		var pkg jsPackage
		broken := json.Unmarshal([]byte(text), &pkg) != nil
		pkgs[p] = pkg
		if broken && !ui[p] {
			ui[p] = true
			todo = append(todo, p)
		}
		if pkg.Name != "" {
			byName[pkg.Name] = p
		}
		for _, deps := range []map[string]any{pkg.Dependencies, pkg.DevDependencies, pkg.PeerDependencies} {
			for _, f := range uiFrameworks {
				if _, ok := deps[f]; ok && !ui[p] {
					ui[p] = true
					todo = append(todo, p)
				}
			}
		}
	}
	for len(todo) > 0 { // what a UI package runs with is UI too
		p := todo[0]
		todo = todo[1:]
		for dep := range pkgs[p].Dependencies {
			if q, ok := byName[dep]; ok && !ui[q] {
				ui[q] = true
				todo = append(todo, q)
			}
		}
	}
	out := map[string]bool{}
	for p := range pkgs {
		out[path.Dir(p)] = ui[p]
	}
	return out
}

// TestPath is whether the file at p is a test: under a test folder, or named as one (x_test.go, x.test.ts, x.spec.tsx).
func TestPath(p string) bool {
	for _, d := range strings.Split(path.Dir(p), "/") {
		if d == "test" || d == "tests" || d == "__tests__" || d == "testdata" {
			return true
		}
	}
	base := path.Base(p)
	return strings.HasSuffix(strings.TrimSuffix(base, path.Ext(base)), "_test") || strings.Contains(base, ".test.") || strings.Contains(base, ".spec.")
}

// WorksOf are the kinds of work a task that changed files is, in Works order: docs alone for only deletions outside contract and data,
// none for no files.
func WorksOf(files []gitrun.TaskFile, ui UIPackages) []string {
	seen := map[string]bool{}
	onlyDeleted := len(files) > 0
	for _, f := range files {
		seen[WorkOf(f.Path, ui)] = true
		onlyDeleted = onlyDeleted && f.Deleted
	}
	if onlyDeleted && !seen[WorkContract] {
		return []string{WorkDocs}
	}
	var out []string
	for _, w := range Works {
		if seen[w] {
			out = append(out, w)
		}
	}
	return out
}

// AutoVerdictBy is who an automatic OK is by: no person, so the record leaves it out.
const AutoVerdictBy = "auto"

// LevelAt is an agent's review level at a kind of work now, the row that set it (0 for every by default) and the newest event then.
type LevelAt struct {
	Work  string
	Level string
	Row   int64
	After int64
}

// LevelAgent is the agent whose levels and record agent's work counts in: for a temp, the agent it was hired from; else agent.
func LevelAgent(q Q, agent string) (string, error) { return paths.KnowsAs(q, agent) }

// madeBy is the SQL condition that event r was made by an agent (?1 of the two ?) or one of its temps (the second ?).
const madeBy = "(r.agent = ? OR r.agent IN (SELECT 'a' || id FROM agents WHERE hired_from = ?))"

// ReviewLevel is agent's level at work under model (a temp's is its agent's, LevelAgent): every for contract, for no row, or for a row set
// under another model.
func ReviewLevel(q Q, agent, work, model string) (LevelAt, error) {
	l := LevelAt{Work: work, Level: LevelEvery}
	if work == WorkContract {
		return l, nil
	}
	agent, err := LevelAgent(q, agent)
	if err != nil {
		return l, err
	}
	var rowModel string
	err = q.QueryRow("SELECT level, id, after_event, model FROM review_levels WHERE agent = ? AND work = ? ORDER BY id DESC LIMIT 1",
		agent, work).Scan(&l.Level, &l.Row, &l.After, &rowModel)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return LevelAt{Work: work, Level: LevelEvery}, nil
	case err == nil && rowModel != model:
		return LevelAt{Work: work, Level: LevelEvery}, nil
	}
	return l, err
}

// Strictest is the most looked-at of levels: a task of several kinds of work is looked at as the strictest of them asks; every for none.
func Strictest(levels []LevelAt) LevelAt {
	if len(levels) == 0 {
		return LevelAt{Level: LevelEvery}
	}
	return slices.MinFunc(levels, func(a, b LevelAt) int { return slices.Index(Levels, a.Level) - slices.Index(Levels, b.Level) })
}

// SetReviewLevel records agent's level (its agent's for a temp) at work while it runs model, by `by`, why (set or redo), on task when a
// Redo moved it (0 for none).
func SetReviewLevel(q Q, agent, work, model, level, by, why string, task int64) error {
	agent, err := LevelAgent(q, agent)
	if err != nil {
		return err
	}
	var t any
	if task != 0 {
		t = task
	}
	_, err = q.Exec("INSERT INTO review_levels(agent, work, model, level, at, by, why, task, after_event) "+
		"VALUES(?, ?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(id), 0) FROM events))", agent, work, model, level, Now(), by, why, t)
	return err
}

// LevelDown is the level one step less looked at, "" from never.
func LevelDown(level string) string {
	for i, l := range Levels {
		if l == level && i+1 < len(Levels) {
			return Levels[i+1]
		}
	}
	return ""
}

// Why a look is no first-look OK.
const (
	MissSendBack = "send_back" // the founder's first verdict was Send back
	MissComment  = "comment"   // the founder wrote on the task between its first Ready and his OK
	MissFix      = "fix"       // after his OK, a task was opened to serve his comment on it (task.new request)
	MissReplaced = "replaced"  // the Ready he approved replaced one he was looking at (ReadyReplaces)
)

// Look is one of an agent's tasks the founder gave a verdict on: why it was no OK at first ("" when it was), and when.
type Look struct {
	Task int64
	Miss string
	At   int64
}

// OKFirst is whether the founder approved it at once, asking for nothing.
func (k Look) OKFirst() bool { return k.Miss == "" }

// readyOf is the SQL condition that a Ready event r was made by agent or its temps (madeBy, two ?), running model (?), of work (?).
const readyOf = madeBy + " AND json_extract(r.payload, '$.model') = ? AND EXISTS (SELECT 1 FROM json_each(r.payload, '$.works') WHERE value = ?)"

// A look's task and verdict event, in a json_each row of [task, verdict] pairs.
const (
	lookTask    = "json_extract(j.value, '$[0]')"
	lookVerdict = "json_extract(j.value, '$[1]')"
)

// founderSpoke is the verdicts of the looks (?1, [task, verdict] pairs) whose task a person commented on between its first Ready (?2) and
// the verdict, leaving out the comment the verdict was recorded from; read from the comment_add events, so ordered with Ready and verdict.
const founderSpoke = "SELECT " + lookVerdict + " FROM json_each(?1) j WHERE EXISTS (SELECT 1 FROM events WHERE kind = 'comment_add' AND " +
	eventTask + " = " + lookTask + " AND agent GLOB 'p[0-9]*' AND id < " + lookVerdict + " AND id > (SELECT MIN(id) FROM events WHERE kind = ?2 AND " +
	eventTask + " = " + lookTask + ") AND json_extract(payload, '$.comment') NOT IN (SELECT COALESCE(json_extract(payload, '$.evidence'), 0) " +
	"FROM events WHERE id = " + lookVerdict + " UNION SELECT COALESCE(json_extract(payload, '$.comment'), 0) FROM events WHERE id = " + lookVerdict + "))"

// lastServing is, for each task of the looks (?1), the last task_new after event ?2 serving the founder's comment on it (task.new
// request): a look was fixed later when that comes after its verdict. ?2, the first verdict, keeps the scan to the rows that can count.
const lastServing = "SELECT json_extract(payload, '$." + TaskServes + "'), MAX(id) FROM events WHERE kind = 'task_new' AND id > ?2 AND json_extract(payload, '$." +
	TaskServes + "') IN (SELECT " + lookTask + " FROM json_each(?1) j) GROUP BY 1"

// TaskServes is the task_new field naming the task whose founder comment the new task serves (task.new request).
const TaskServes = "serves"

// ReviewRecord is agent's looks at level l (ReviewLevel) while it or its temps run model, oldest first: each task made Ready of l's work
// whose first verdict by a person came after the level was set, and why it was no OK at first (Miss). Automatic OKs are no look.
func ReviewRecord(q Q, agent, model string, l LevelAt) ([]Look, error) {
	agent, err := LevelAgent(q, agent)
	if err != nil {
		return nil, err
	}
	// Only tasks with a verdict after the level can hold a look, so the first verdicts are found among those. Whose look it is: who made the
	// Ready the verdict answered, since an OK hands the task on to its land_by agent.
	rows, err := q.Query("SELECT f.task, json_extract(e.payload, '$.verdict'), e.ts, e.id, COALESCE(json_extract(r.payload, '$."+ReadyReplaces+"'), 0) FROM events e JOIN ("+
		"SELECT "+eventTask+" AS task, MIN(id) AS first FROM events WHERE kind = ? AND agent != ? AND "+eventTask+" IN ("+
		"SELECT "+eventTask+" FROM events WHERE kind = ? AND id > ?) GROUP BY 1) f ON e.id = f.first "+
		"JOIN events r ON r.id = (SELECT id FROM events WHERE kind = ? AND "+eventTask+" = f.task AND id < f.first ORDER BY id DESC LIMIT 1) "+
		"WHERE f.first > ? AND "+readyOf+" ORDER BY e.id",
		VerdictKind, AutoVerdictBy, VerdictKind, l.After, ReadyKind, l.After, agent, agent, model, l.Work)
	if err != nil {
		return nil, err
	}
	var out []Look
	var verdicts []int64 // each look's verdict event
	var replaced []bool  // whether the Ready it answered replaced another
	for rows.Next() {
		var k Look
		var verdict string
		var id int64
		var replaces bool
		if err := rows.Scan(&k.Task, &verdict, &k.At, &id, &replaces); err != nil {
			rows.Close()
			return nil, err
		}
		if verdict != VerdictOK {
			k.Miss = MissSendBack
		}
		out, verdicts, replaced = append(out, k), append(verdicts, id), append(replaced, replaces)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	var pairs [][2]int64 // the looks OK so far, read as one set
	first := int64(0)
	for i, k := range out {
		if k.Miss == "" {
			if len(pairs) == 0 {
				first = verdicts[i]
			}
			pairs = append(pairs, [2]int64{k.Task, verdicts[i]})
		}
	}
	if len(pairs) == 0 {
		return out, nil
	}
	b, err := json.Marshal(pairs)
	if err != nil {
		return nil, err
	}
	spoke, err := int64Set(q, founderSpoke, string(b), ReadyKind)
	if err != nil {
		return nil, err
	}
	served, err := int64Map(q, lastServing, string(b), first)
	if err != nil {
		return nil, err
	}
	for i := range out {
		k := &out[i]
		switch {
		case k.Miss != "":
		case spoke[verdicts[i]]:
			k.Miss = MissComment
		case replaced[i]:
			k.Miss = MissReplaced
		case served[k.Task] > verdicts[i]:
			k.Miss = MissFix
		}
	}
	return out, nil
}

// int64Set is the one int64 column of query's rows as a set.
func int64Set(q Q, query string, args ...any) (map[int64]bool, error) {
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out[v] = true
	}
	return out, rows.Err()
}

// int64Map is query's rows of two int64 columns as a map of the first to the second.
func int64Map(q Q, query string, args ...any) (map[int64]int64, error) {
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var k, v int64
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// StepAfter is how many first-look OKs in a row at a level offer the founder the next level down.
const StepAfter = 10

// LearnedEnough is whether a record at l says the agent may be looked at less at l's work: not at never nor contract and data, and its
// last StepAfter looks all OK at first. ok is how many of its last StepAfter were.
func LearnedEnough(l LevelAt, record []Look) (yes bool, ok int) {
	for _, k := range record[max(0, len(record)-StepAfter):] {
		if k.OKFirst() {
			ok++
		}
	}
	return l.Level != LevelNever && l.Work != WorkContract && ok == StepAfter, ok
}

// AgentWorks are the kinds of work agent (its agent, for a temp) or its temps have finished a task of or it has a level at, in Works order.
func AgentWorks(q Q, agent string) ([]string, error) {
	agent, err := LevelAgent(q, agent)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query("SELECT j.value FROM events r, json_each(r.payload, '$.works') j WHERE r.kind = ? AND "+madeBy+
		" UNION SELECT work FROM review_levels WHERE agent = ?", ReadyKind, agent, agent, agent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var w string
		if err := rows.Scan(&w); err != nil {
			return nil, err
		}
		seen[w] = true
	}
	var out []string
	for _, w := range Works {
		if seen[w] {
			out = append(out, w)
		}
	}
	return out, rows.Err()
}
