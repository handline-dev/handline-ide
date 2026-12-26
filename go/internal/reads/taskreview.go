package reads

import "github.com/handline/handline/go/data/db"

// reviewOf is TaskDetail's and a sub-task's review: how a story's sub-task stands with the founder, nil when it was never Ready.
func (e *Env) reviewOf(tid int64) (any, error) {
	r, err := db.TaskReview(e.DB, tid)
	if err != nil || r == nil {
		return nil, err
	}
	out := map[string]any{"ready": r.Ready, "land_by": r.LandBy, "comment": r.Comment, "at": ts(r.At), "redo": r.Redo, "ok": r.OK, "auto": r.OK && r.Auto}
	if r.OK && r.OKFrom != 0 {
		out["ok_from"] = r.OKFrom
	}
	if r.Request != "" {
		out["request"] = r.Request
	}
	if r.FreshEyes != "" {
		out["fresh_eyes"] = r.FreshEyes
	}
	if r.NoScreen != "" {
		out["no_screen"] = r.NoScreen
	}
	if r.Summary != "" {
		out["summary"] = map[string]any{"line": r.Summary, "before": r.Before, "why": r.Why, "now": r.Now}
	}
	if r.Pull != nil {
		out["pull"] = map[string]any{"kind": r.Pull.Kind, "repo": r.Pull.Repo, "number": r.Pull.Number, "head": r.Pull.Head}
	}
	return out, nil
}
