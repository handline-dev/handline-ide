package taskwrites

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

// givenAnswer is one answer a finish gives: line n, shown by a test (its name) or a picture (the path of a file on the same finish).
type givenAnswer struct {
	n           int64
	kind, value string
}

// answersParam is answers: a list of {n, test} or {n, picture}.
func answersParam(p map[string]any) ([]givenAnswer, error) {
	v, has := p["answers"]
	if !has || v == nil {
		return nil, nil
	}
	items, ok := v.([]any)
	if !ok {
		return nil, rpc.BadParam("answers is a list of {n, test} or {n, picture}", "answers")
	}
	var out []givenAnswer
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			return nil, rpc.BadParam("answers is a list of {n, test} or {n, picture}", "answers")
		}
		n, ok := rpc.AsInt(m["n"])
		if !ok || n < 1 {
			return nil, rpc.BadParam("an answer's n is the number of a line it answers", "answers")
		}
		test, isTest := m["test"].(string)
		pic, isPic := m["picture"].(string)
		switch {
		case isTest == isPic:
			return nil, rpc.BadParam(fmt.Sprintf("line %d's answer is one test or one picture", n), "answers")
		case isTest && strings.TrimSpace(test) != "":
			out = append(out, givenAnswer{n: n, kind: db.AnswerTest, value: strings.TrimSpace(test)})
		case isPic && strings.TrimSpace(pic) != "":
			out = append(out, givenAnswer{n: n, kind: db.AnswerPicture, value: strings.TrimSpace(pic)})
		default:
			return nil, rpc.BadParam(fmt.Sprintf("line %d's answer names no test or picture", n), "answers")
		}
	}
	return out, nil
}

// foundTest is a test answer as the change showed it, read before the write: the file it is in, else why it does not answer.
type foundTest struct {
	file, tip, why string
}

// lookTests finds each test answer of given in ch, task tid's change read from repo (unread says why it could not be, "" when it was).
func lookTests(repo string, tid int64, ch gitrun.Change, unread string, given []givenAnswer) map[string]foundTest {
	out := map[string]foundTest{}
	for _, a := range given {
		if a.kind != db.AnswerTest || out[a.value] != (foundTest{}) {
			continue
		}
		switch {
		case unread != "":
			out[a.value] = foundTest{why: fmt.Sprintf("T%d's change could not be read: %s", tid, unread)}
		case ch.ID == "":
			out[a.value] = foundTest{why: fmt.Sprintf("no change of T%d was read: commit on your branch before the finish, or name "+
				"the landed commit in the done", tid)}
		default:
			f, why := changedTest(repo, ch, a.value)
			out[a.value] = foundTest{file: f, tip: ch.Tip, why: why}
		}
	}
	return out
}

// finishFile is a file attached on a finish: the path it was given by, and the handoff's attachment or the done's shot number.
type finishFile struct {
	path, name, attachment string
	shot                   int64
}

// pictureOf is the file of files that path names: the same path, else the one file of that name.
func pictureOf(files []finishFile, p string) (finishFile, bool) {
	clean := filepath.Clean(p)
	var byName []finishFile
	for _, f := range files {
		if filepath.Clean(f.path) == clean {
			return f, true
		}
		if f.name == filepath.Base(clean) {
			byName = append(byName, f)
		}
	}
	if len(byName) == 1 {
		return byName[0], true
	}
	return finishFile{}, false
}

// checkAnswers is given as task tid's finish keeps it: each line one tid covers now, each test one its change adds
// or changes (tests, read before the write), each picture one of files. Else the refusal says why.
func checkAnswers(tx *sql.Tx, tid int64, given []givenAnswer, tests map[string]foundTest, files []finishFile) ([]db.LineAnswer, string, error) {
	if len(given) == 0 {
		return nil, "", nil
	}
	covers, err := db.TaskCovers(tx, tid)
	if err != nil {
		return nil, "", err
	}
	out := make([]db.LineAnswer, 0, len(given))
	for _, a := range given {
		if !slices.Contains(covers, a.n) {
			return nil, coverWhy(tid, a.n, covers), nil
		}
		la := db.LineAnswer{N: a.n, Kind: a.kind}
		if a.kind == db.AnswerTest {
			t := tests[a.value]
			if t.file == "" {
				return nil, fmt.Sprintf("line %d: %s", a.n, t.why), nil
			}
			la.Name, la.File, la.Sha = a.value, t.file, t.tip
		} else {
			f, ok := pictureOf(files, a.value)
			if !ok {
				return nil, fmt.Sprintf("line %d: %s is not a file attached on this finish (--attach on the handoff, --shot on the done)", a.n, a.value), nil
			}
			la.Name, la.Attachment, la.Shot = f.name, f.attachment, f.shot
		}
		out = append(out, la)
	}
	return out, "", nil
}

func coverWhy(tid, n int64, covers []int64) string {
	if len(covers) == 0 {
		return fmt.Sprintf("T%d covers no line, so it answers none: line %d is not its", tid, n)
	}
	return fmt.Sprintf("T%d does not cover line %d: it covers %s", tid, n, coversWords(covers))
}

// finishTests reads the test answers of a handoff of task tid to its land_by agent in the change screen read, from the folder it was read in.
func finishTests(tid int64, screen screenRead, given []givenAnswer) map[string]foundTest {
	repo := screen.repo
	unread := ""
	switch {
	case repo == "" || !screen.read:
		unread = "you have no repo set"
	case screen.unread:
		unread = screen.why
	}
	return lookTests(repo, tid, screen.change, unread, given)
}

// doneTests reads the test answers of a done of task tid in its change: the one read for the done (f), else the commit landed, the
// done's sha ("" for none), in repo; readErr is why the change could not be read.
func doneTests(f finishRead, readErr error, repo, landed string, tid int64, given []givenAnswer) map[string]foundTest {
	ch, unread := f.change, ""
	if f.repo != "" {
		repo = f.repo
	}
	if readErr != nil {
		unread = readErr.Error()
	}
	if ch.ID == "" && unread == "" && landed != "" {
		if c, err := gitrun.ChangeBetween(repo, landed+"^", landed); err == nil {
			ch = c
		}
	}
	return lookTests(repo, tid, ch, unread, given)
}
