package landok

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/gitrun"
)

// rebase is an OK'd change (work, over seed) whose base main then moved (main), and the tip its agent rebased it to: main with work's
// files and then tip's written over them, "" deleting a file.
type rebase struct{ seed, work, main, tip map[string]string }

// kept is Kept of the rebased tip over the OK'd change, the OK given through a Ready so Holds reads it too.
func (c rebase) kept(t *testing.T) (string, bool) {
	t.Helper()
	e := newRepoEnv(t)
	e.files(c.seed)
	e.git("commit", "-q", "--allow-empty", "-m", "seed more")
	base := e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "-b", "work")
	e.files(c.work)
	oked := e.commit("the change (T8)")
	e.ok(8, base, oked)
	e.git("checkout", "-q", "main")
	e.files(c.main)
	e.commit("main moves")
	e.git("checkout", "-q", "-b", "rebased")
	e.files(c.work)
	e.files(c.tip)
	tip := e.commit("the change (T8)")
	ch, err := gitrun.ChangeAt(e.repo, tip)
	if err != nil {
		t.Fatal(err)
	}
	held, err := Holds(e.d, e.repo, 8, ch)
	if err != nil {
		t.Fatal(err)
	}
	if held.Rebased != held.Holds {
		t.Fatalf("held %+v: a rebased change holds as rebased", held)
	}
	return held.Why, held.Holds
}

func (e *repoEnv) files(fs map[string]string) {
	e.t.Helper()
	for name, body := range fs {
		if body == "" {
			e.git("rm", "-q", "-f", name)
			continue
		}
		e.write(name, body)
	}
}

func wantKept(t *testing.T, c rebase, kind string) {
	t.Helper()
	why, kept := c.kept(t)
	if !kept || !strings.Contains(why, kind) {
		t.Fatalf("kept %v (%q), want kept by %q", kept, why, kind)
	}
}

func wantReady(t *testing.T, c rebase) {
	t.Helper()
	if why, kept := c.kept(t); kept {
		t.Fatalf("kept (%q), want Ready: the change has a line of its own main did not make", why)
	}
}

// A word main renamed on the screen, carried into the change's own line that merged cleanly.
var renamed = rebase{
	seed: map[string]string{"apps/web/src/b.tsx": "<Button label=\"Resume\" />\n<p>x</p>\n<p>y</p>\n"},
	work: map[string]string{"apps/web/src/b.tsx": "<Button label=\"Resume\" />\n<p>x</p>\n<p>y</p>\n<Hint text=\"Resume later\" />\n"},
	main: map[string]string{"apps/web/src/b.tsx": "<Button label=\"Continue\" />\n<p>x</p>\n<p>y</p>\n"},
	tip:  map[string]string{"apps/web/src/b.tsx": "<Button label=\"Continue\" />\n<p>x</p>\n<p>y</p>\n<Hint text=\"Continue later\" />\n"},
}

func TestAWordMainRenamedOnTheScreenKeepsTheOK(t *testing.T) {
	wantKept(t, renamed, "main's rename Resume -> Continue")
}

func TestAScreenWordMainDidNotChangeIsReady(t *testing.T) {
	c := renamed
	c.tip = map[string]string{"apps/web/src/b.tsx": "<Button label=\"Continue\" />\n<p>x</p>\n<p>y</p>\n<Hint text=\"Continue soon\" />\n"}
	wantReady(t, c)
}

func TestAnImportPathMainRepathedKeepsTheOK(t *testing.T) {
	wantKept(t, rebase{
		seed: map[string]string{"go/b.go": "package a\n\nimport \"x/old/pkg\"\n"},
		work: map[string]string{"go/c.go": "package a\n\nimport p \"x/old/pkg\"\n\nvar C = pkg.C\n"},
		main: map[string]string{"go/b.go": "package a\n\nimport \"x/new/pkg\"\n"},
		tip:  map[string]string{"go/c.go": "package a\n\nimport p \"x/new/pkg\"\n\nvar C = pkg.C\n"},
	}, "main's rename old -> new")
}

func TestAFormatterRewrapKeepsTheOK(t *testing.T) {
	wantKept(t, rebase{
		work: map[string]string{"go/a.go": "package a\n\nvar x = f(alpha, beta)\n"},
		main: map[string]string{"go/b.go": "package a\n"},
		tip:  map[string]string{"go/a.go": "package a\n\nvar x = f(\n\talpha,\n\tbeta)\n"},
	}, kindSpace)
}

func TestAMigrationMovedToTheNextNumberKeepsTheOK(t *testing.T) {
	wantKept(t, rebase{
		seed: map[string]string{"go/db/0001_a.sql": "CREATE TABLE a (x);\n", "go/db/manifest.go": "package db\n\nconst Version = 1\n"},
		work: map[string]string{"go/db/0002_work.sql": "ALTER TABLE a ADD y;\n", "go/db/manifest.go": "package db\n\nconst Version = 2\n"},
		main: map[string]string{"go/db/0002_main.sql": "CREATE TABLE b (x);\n", "go/db/manifest.go": "package db\n\nconst Version = 2\n"},
		tip:  map[string]string{"go/db/0002_work.sql": "", "go/db/0003_work.sql": "ALTER TABLE a ADD y;\n", "go/db/manifest.go": "package db\n\nconst Version = 3\n"},
	}, "a file moved as it was, "+kindRenumber)
}

func TestAGeneratedFileKeepsTheOK(t *testing.T) {
	wantKept(t, rebase{
		seed: map[string]string{".gitattributes": "gen/* linguist-generated\n", "gen/api.ts": "export const a = 1\n"},
		work: map[string]string{"gen/api.ts": "export const a = 1\nexport const w = 2\n"},
		main: map[string]string{"go/b.go": "package a\n"},
		tip:  map[string]string{"gen/api.ts": "export const a = 1\nexport const w = 2\nexport const m = 3\n"},
	}, "generated files")
}

func TestAnAddedLineInAFileNotGeneratedIsReady(t *testing.T) {
	wantReady(t, rebase{
		work: map[string]string{"go/a.go": "package a\n\nvar w = 1\n"},
		main: map[string]string{"go/b.go": "package a\n"},
		tip:  map[string]string{"go/a.go": "package a\n\nvar w = 1\nvar more = 2\n"},
	})
}

func TestATestChangeBesideACodeLineOfItsOwnIsReady(t *testing.T) {
	c := rebase{
		seed: map[string]string{"go/a_test.go": "package a\n"},
		work: map[string]string{"go/a.go": "package a\n\nvar w = 1\n"},
		main: map[string]string{"go/b.go": "package a\n"},
		tip:  map[string]string{"go/a_test.go": "package a\n\nvar t = 1\n"},
	}
	wantKept(t, c, "test files")
	c.tip["go/a.go"] = "package a\n\nvar w = 2\n"
	wantReady(t, c)
}

// conflicted is a line the change and main both edited, resolved in the tip as resolved says.
func conflicted(resolved string) rebase {
	return rebase{
		seed: map[string]string{"apps/web/src/b.tsx": "<p>a</p>\nimport { A } from \"x\"\n<p>c</p>\n"},
		work: map[string]string{"apps/web/src/b.tsx": "<p>a</p>\nimport { A, B } from \"x\"\n<p>c</p>\n", "go/w.go": "package a\n"},
		main: map[string]string{"apps/web/src/b.tsx": "<p>a</p>\nimport { A, C } from \"x\"\n<p>c</p>\n"},
		tip:  map[string]string{"apps/web/src/b.tsx": "<p>a</p>\n" + resolved + "\n<p>c</p>\n"},
	}
}

func TestAConflictTakenFromEitherSideOrTheirUnionKeepsTheOK(t *testing.T) {
	wantKept(t, conflicted(`import { A, B } from "x"`), "") // its own lines as they were: KeptFrom holds it
	wantKept(t, conflicted(`import { A, C } from "x"`), "a conflict taken from main's side")
	wantKept(t, conflicted(`import { A, B, C } from "x"`), "a conflict taken as a union of both sides")
}

func TestAConflictLineThatIsNeitherSideIsReady(t *testing.T) {
	wantReady(t, conflicted(`import { A, B, D } from "x"`))
}

// Lines of the agent's own that only look like adapting to main stay Ready.
func TestOwnLinesThatLookLikeAdaptingAreNoFit(t *testing.T) {
	f := &fitter{main: map[string][]hunk{
		"go/other.go": {{minus: []string{"if (a == b) {", "on := false"}, plus: []string{"if (a != b) {", "on := true"}}},
		"a.css":       {{minus: []string{"color: red;"}, plus: []string{"color: blue;"}}},
	}}
	for _, c := range [][2]string{
		{"{isAdmin == true && <Delete/>}", "{isAdmin != true && <Delete/>}"}, // an operator main changed elsewhere
		{"if (x) {", "if (!x) {"},
		{"<Button>Sign in</Button>", "<Button>Signin</Button>"}, // a space inside a word
		{"padding: 8px;", "padding: 48px;"},                     // digits with no moved file
	} {
		if k, ok := f.lineFits("a.css", c[0], c[1]); ok {
			t.Errorf("%q -> %q fits as %q", c[0], c[1], k)
		}
	}
	if k, ok := f.lineFits("a.tsx", "on := false", "on := true"); !ok || k != "main's rename false -> true" {
		t.Errorf("a substitution main made: %q %v", k, ok)
	}
	if union(`<B label="Save" />`, `<B label="Save" size="sm" />`, `<B label="Save" size="sm" label="sm" />`) ||
		union("ok = !allowed", "ok = allowed && ready", "ok = !!allowed && ready") {
		t.Error("a union that repeats a name or an operator")
	}
}
