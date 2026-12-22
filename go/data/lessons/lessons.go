package lessons

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
)

// LessonsCap is the most bytes an agent's own lessons take in a launch prompt (Section); an add past it is refused, and a merge brings
// them back under it.
const LessonsCap = 3072

// PersonCap is the most bytes a person's rules keep, counted as a section: room for more than a launch prompt shows (showCap), so a rule
// said less often can still rise.
const PersonCap = 24 << 10

// Fits is whether lessons of agent's stay within the cap: an agent's under LessonsCap, a person's under PersonCap.
func Fits(agent string, lessons []Lesson) bool {
	limit := LessonsCap
	if actor.IsPerson(agent) {
		limit = PersonCap
	}
	return len(Section(agent, lessons)) <= limit
}

// Lesson is one thing an agent learned, from task Task when it names one (0 for none).
type Lesson struct {
	ID        int64
	Agent     string
	Text      string
	Task      int64
	CreatedAt int64
	CreatedBy string
	For       []string // a person's rule scope, empty before it has been scoped
	Said      string   // a reference cited when adding or merging a person's rules
}

// ErrLessonsFull is an add or merge that would take the lessons past LessonsCap.
var ErrLessonsFull = errors.New("lessons full")

// NotLiveLesson is a merge of a lesson that is not one of the agent's live ones.
type NotLiveLesson int64

func (n NotLiveLesson) Error() string {
	return fmt.Sprintf("lesson %d is not one of your live lessons", int64(n))
}

// LiveLessons are agent's lessons not removed or merged, oldest first.
func LiveLessons(q db.Q, agent string) ([]Lesson, error) {
	return readLessons(q, "", agent)
}

func readLessons(q db.Q, filter string, args ...any) ([]Lesson, error) {
	return db.Collect[Lesson](q.Query("SELECT id, agent, text, COALESCE(task, 0), created_at, created_by, rule_scope, said "+
		"FROM lessons WHERE agent = ? AND removed_at IS NULL "+filter+" ORDER BY id", args...))(scanLesson)
}

func scanLesson(rows *sql.Rows) (Lesson, error) {
	var lesson Lesson
	var scope string
	err := rows.Scan(&lesson.ID, &lesson.Agent, &lesson.Text, &lesson.Task, &lesson.CreatedAt, &lesson.CreatedBy, &scope, &lesson.Said)
	if err == nil && scope != "" {
		err = json.Unmarshal([]byte(scope), &lesson.For)
	}
	return lesson, err
}

// LessonsSection is the launch prompt's part that carries an agent's own lessons, "" for none.
func LessonsSection(lessons []Lesson) string {
	return section("# What you learned (your lessons)\nFrom the owner's notes when they sent your work back. Apply them to every task.", lessons)
}

// FounderSection is the launch prompt's part that carries the founder's lessons (rows whose agent is their key), "" for none.
func FounderSection(lessons []Lesson) string {
	return section(founderHead, lessons)
}

const founderHead = "# The owner's preferences\nWhat the owner said they want, kept by the agents who work for them. Follow them on every task."

// Section is the launch prompt section lessons of agent's go in: a person's are the founder's preferences.
func Section(agent string, lessons []Lesson) string {
	if actor.IsPerson(agent) {
		return FounderSection(lessons)
	}
	return LessonsSection(lessons)
}

// showCap is the most bytes of a person's rules a launch prompt shows: the most said first, a rule without a count as said once.
const showCap = 11 << 10

var (
	saidTimes = regexp.MustCompile(` \(said (\d+) times`)
	saidTail  = regexp.MustCompile(` \(said (?:once|\d+ times)(?:; .*)?\)$`)
	citedTail = regexp.MustCompile(` \(the (?:owner|founder), (comment [0-9]+|msg_[0-9a-f]+)\)$`)
)

// SplitRuleCitation reads the citation appended to a rule by older lesson add and merge commands.
func SplitRuleCitation(text string) (string, string) {
	match := citedTail.FindStringSubmatchIndex(text)
	if match == nil {
		return text, ""
	}
	return text[:match[0]], text[match[2]:match[3]]
}

// saidCount is how many times a person's rule says it was said, 1 when it does not say.
func saidCount(text string) int {
	if m := saidTimes.FindStringSubmatch(text); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 1
}

// PromptSection is the launch prompt's section of agent's lessons: all of an agent's own; of a person's, the most said rules up to
// showCap, in the order they were kept, each only its rule. Callers select the rules in scope before applying the cap.
func PromptSection(agent string, lessons []Lesson) string {
	if !actor.IsPerson(agent) {
		return LessonsSection(lessons)
	}
	byCount := slices.Clone(lessons)
	// a rule a person wrote by hand (no "said" tail) goes first, then the most said
	slices.SortStableFunc(byCount, func(a, b Lesson) int {
		if ha, hb := !saidTail.MatchString(a.Text), !saidTail.MatchString(b.Text); ha != hb {
			if ha {
				return -1
			}
			return 1
		}
		return saidCount(b.Text) - saidCount(a.Text)
	})
	used, shown := 0, map[int64]bool{}
	for _, l := range byCount {
		n := len(ruleText(l.Text)) + len("\n- ")
		if used+n > showCap {
			continue
		}
		used += n
		shown[l.ID] = true
	}
	var rules []Lesson
	for _, l := range lessons {
		if shown[l.ID] {
			rules = append(rules, Lesson{Text: ruleText(l.Text)})
		}
	}
	return section(founderHead, rules)
}

func ruleText(text string) string {
	text, _ = SplitRuleCitation(text)
	return saidTail.ReplaceAllString(text, "")
}

func section(head string, lessons []Lesson) string {
	if len(lessons) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(head)
	for _, l := range lessons {
		b.WriteString("\n- " + l.Text)
		if l.Task != 0 {
			fmt.Fprintf(&b, " (T%d)", l.Task)
		}
	}
	return b.String()
}

// AddLesson adds a lesson of agent's (a person's: the founder's), by `by`, refused with ErrLessonsFull when the section would pass LessonsCap.
func AddLesson(q db.Q, agent, text string, task int64, by string) (int64, error) {
	return AddCitedLesson(q, agent, text, task, by, "")
}

// AddCitedLesson adds a lesson with its source reference stored separately from the text.
func AddCitedLesson(q db.Q, agent, text string, task int64, by, said string) (int64, error) {
	live, err := LiveLessons(q, agent)
	if err != nil {
		return 0, err
	}
	if !Fits(agent, append(live, Lesson{Text: text, Task: task})) {
		return 0, ErrLessonsFull
	}
	return addLesson(q, Lesson{Agent: agent, Text: text, Task: task, CreatedBy: by, Said: said})
}

// addLesson is AddLesson past the cap check, for a caller that checked the whole set it writes.
func addLesson(q db.Q, lesson Lesson) (int64, error) {
	id, err := insertLesson(q, lesson)
	if err == nil && lesson.Task != 0 {
		_, err = db.AddEvent(q, lesson.CreatedBy, db.LessonKind,
			db.KV{K: "task_id", V: lesson.Task}, db.KV{K: "lesson", V: id}, db.KV{K: "text", V: lesson.Text})
	}
	return id, err
}

const checkMergeCap = true

// MergeLessons replaces lessons ids, each a live one of agent's, with one of text: they are kept, marked merged into it. Its task is the
// newest source's that names one. Refused with ErrLessonsFull when even the merge leaves the section past LessonsCap.
func MergeLessons(q db.Q, agent string, ids []int64, text, by, said string) (int64, error) {
	live, err := LiveLessons(q, agent)
	if err != nil {
		return 0, err
	}
	return mergeLessons(q, live, ids, Lesson{Agent: agent, Text: text, CreatedBy: by, Said: said}, checkMergeCap)
}

// Revision is one change to a set of lessons: text replaces the live lessons IDs (none for a new one), on task Task (0: a merge keeps its
// newest source's).
type Revision struct {
	IDs  []int64
	Text string
	Task int64
	For  []string
	Said string
}

// ReviseLessons makes revs to agent's lessons at once, each id in at most one of them: refused with ErrLessonsFull when the lessons they
// leave are past the cap, whatever order they are written in.
func ReviseLessons(q db.Q, agent string, revs []Revision, by string) error {
	live, err := LiveLessons(q, agent)
	if err != nil {
		return err
	}
	gone := map[int64]bool{}
	var after []Lesson
	for _, r := range revs {
		for _, id := range r.IDs {
			if gone[id] {
				return fmt.Errorf("lesson %d is in two revisions", id)
			}
			gone[id] = true
		}
		after = append(after, Lesson{Text: r.Text, Task: r.Task})
	}
	for _, l := range live {
		if !gone[l.ID] {
			after = append(after, l)
		}
	}
	if !Fits(agent, after) {
		return ErrLessonsFull
	}
	for _, r := range revs {
		lesson := Lesson{Agent: agent, Text: r.Text, Task: r.Task, CreatedBy: by, For: r.For, Said: r.Said}
		if len(r.IDs) == 0 {
			_, err = addLesson(q, lesson)
		} else {
			_, err = mergeLessons(q, live, r.IDs, lesson, !checkMergeCap)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func mergeLessons(q db.Q, live []Lesson, ids []int64, lesson Lesson, capped bool) (int64, error) {
	gone := map[int64]bool{}
	for _, id := range ids {
		gone[id] = true
	}
	var kept []Lesson
	given := lesson.Task
	for _, l := range live {
		if gone[l.ID] {
			delete(gone, l.ID)
			if l.Task != 0 && given == 0 {
				lesson.Task = l.Task
			}
		} else {
			kept = append(kept, l)
		}
	}
	for _, id := range ids {
		if gone[id] {
			return 0, NotLiveLesson(id)
		}
	}
	if capped && !Fits(lesson.Agent, append(kept, lesson)) {
		return 0, ErrLessonsFull
	}
	id, err := insertLesson(q, lesson)
	if err != nil {
		return 0, err
	}
	for _, old := range ids {
		res, err := q.Exec("UPDATE lessons SET removed_at = ?, removed_by = ?, merged_into = ? WHERE id = ? AND agent = ? AND removed_at IS NULL",
			db.Now(), lesson.CreatedBy, id, old, lesson.Agent)
		if err != nil {
			return 0, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("marking lesson %d merged: %w", old, err)
		}
		if n != 1 {
			return 0, fmt.Errorf("lesson %d changed while merging it", old)
		}
	}
	return id, nil
}

// RemoveLesson marks lesson id removed by `by`; false when there is no such live lesson.
func RemoveLesson(q db.Q, id int64, by string) (bool, error) {
	res, err := q.Exec("UPDATE lessons SET removed_at = ?, removed_by = ? WHERE id = ? AND removed_at IS NULL", db.Now(), by, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func insertLesson(q db.Q, lesson Lesson) (int64, error) {
	var t any
	if lesson.Task != 0 {
		t = lesson.Task
	}
	res, err := q.Exec("INSERT INTO lessons(agent, text, task, created_at, created_by, rule_scope, said) VALUES(?, ?, ?, ?, ?, ?, ?)",
		lesson.Agent, lesson.Text, t, db.Now(), lesson.CreatedBy, ruleScopeJSON(lesson.For), lesson.Said)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}
