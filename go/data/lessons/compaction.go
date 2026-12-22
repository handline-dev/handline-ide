package lessons

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
)

func lessonSnapshot(live []Lesson) string {
	var ids []string
	for _, lesson := range live {
		ids = append(ids, strconv.FormatInt(lesson.ID, 10))
	}
	return strings.Join(ids, ",")
}

// CompactionDue is whether a daily pass is ready for the agent's changed or nearly full lessons.
func CompactionDue(q db.Q, agent string, live []Lesson, now time.Time, every time.Duration) (bool, error) {
	var snapshot string
	var checked int64
	err := q.QueryRow("SELECT lessons, checked_at FROM lesson_fold_passes WHERE agent = ?", agent).Scan(&snapshot, &checked)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	return now.Sub(time.Unix(checked, 0)) >= every &&
		(snapshot != lessonSnapshot(live) || len(LessonsSection(live)) > LessonsCap/2), nil
}

// MarkCompacted records the live lesson ids after a successful pass.
func MarkCompacted(q db.Q, agent string, live []Lesson, now time.Time) error {
	_, err := q.Exec(`INSERT INTO lesson_fold_passes(agent, lessons, checked_at) VALUES (?, ?, ?)
		ON CONFLICT(agent) DO UPDATE SET lessons = excluded.lessons, checked_at = excluded.checked_at`,
		agent, lessonSnapshot(live), now.Unix())
	return err
}

// RuleReview is the latest queued rule compaction for a person. The card is published from this committed record.
type RuleReview struct {
	Person, ID, Plan string
	CreatedAt        int64
	Applied          bool
}

// StageRuleReview replaces the current proposal when its changes differ.
func StageRuleReview(q db.Q, person, plan string) error {
	_, err := q.Exec(`INSERT INTO rule_compaction_reviews(person, id, plan, created_at) VALUES (?, lower(hex(randomblob(6))), ?, ?)
		ON CONFLICT(person) DO UPDATE SET id = excluded.id, plan = excluded.plan, created_at = excluded.created_at, applied = 0
		WHERE plan != excluded.plan`, person, plan, db.Now())
	return err
}

// RuleReviews reads the latest reviews for publication and replacement of superseded cards.
func RuleReviews(q db.Q) ([]RuleReview, error) {
	return db.Collect[RuleReview](q.Query("SELECT person, id, plan, created_at, applied FROM rule_compaction_reviews ORDER BY person"))(
		func(rows *sql.Rows) (review RuleReview, err error) {
			err = rows.Scan(&review.Person, &review.ID, &review.Plan, &review.CreatedAt, &review.Applied)
			return review, err
		})
}

// CurrentRuleReview returns a person's latest review, or a zero value before the first.
func CurrentRuleReview(q db.Q, person string) (RuleReview, error) {
	var review RuleReview
	err := q.QueryRow("SELECT person, id, plan, created_at, applied FROM rule_compaction_reviews WHERE person = ?", person).
		Scan(&review.Person, &review.ID, &review.Plan, &review.CreatedAt, &review.Applied)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return review, err
}

// MarkReviewApplied records completion with the approved lesson writes.
func MarkReviewApplied(q db.Q, review RuleReview) error {
	_, err := q.Exec("UPDATE rule_compaction_reviews SET applied = 1 WHERE person = ? AND id = ?", review.Person, review.ID)
	return err
}

// LiveSuccessor follows lesson history to the live id, or zero if the lesson was removed without a replacement.
func LiveSuccessor(q db.Q, id int64) (int64, error) {
	var live int64
	err := q.QueryRow(`WITH RECURSIVE chain(id) AS (
		SELECT ? UNION SELECT merged_into FROM lessons JOIN chain USING (id) WHERE merged_into IS NOT NULL
	) SELECT COALESCE(MAX(lessons.id), 0) FROM lessons JOIN chain USING (id) WHERE removed_at IS NULL`, id).Scan(&live)
	return live, err
}
