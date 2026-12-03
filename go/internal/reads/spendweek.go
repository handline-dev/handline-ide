package reads

import (
	"sort"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/protocol/rpc"
)

// spendWeek is spend.week: this week's list-price spend since Monday, its share by model, and each agent's spend, tasks done and median
// cost per task.
func (e *Env) spendWeek(_ *rpc.Conn, _ map[string]any) (any, error) {
	since := usage.WeekStart(time.Now()).Unix()
	w, err := e.usageEnv().Week(e.DB, since)
	if err != nil {
		return nil, err
	}
	models := make([]string, 0, len(w.ByModel))
	for m := range w.ByModel {
		models = append(models, m)
	}
	sort.Slice(models, func(i, j int) bool { return w.ByModel[models[i]] > w.ByModel[models[j]] })
	byModel := make([]any, len(models))
	for i, m := range models {
		share := 0.0
		if w.USD > 0 {
			share = w.ByModel[m] / w.USD
		}
		byModel[i] = map[string]any{"model": m, "usd": w.ByModel[m], "share": share}
	}
	agents := make([]any, len(w.Agents))
	for i, a := range w.Agents {
		var med any
		if a.Tasks > 0 {
			med = a.Median
		}
		agents[i] = map[string]any{"agent": a.Agent, "usd": a.USD, "tasks_done": a.Tasks, "median_task_usd": med}
	}
	return map[string]any{"since": since, "usd": w.USD, "by_model": byModel, "agents": agents}, nil
}
