package lessons

import "github.com/handline/handline/go/data/db"

// AddLesson adds a lesson of agent's, by `by`, with no said reference.
func AddLesson(q db.Q, agent, text string, task int64, by string) (int64, error) {
	return AddCitedLesson(q, agent, text, task, by, "")
}
