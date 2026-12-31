package compose

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/taskmove"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/scheduler/worktreepaths"
)

// snapshotEdits is optional: no failure here holds the move.
func (p *taskMovePorts) snapshotEdits(plan taskmove.Plan, started bool) (string, string) {
	stayed := fmt.Sprintf("Uncommitted edits stay on %s.", p.reg.NodeName(plan.Move.From))
	if !started {
		return stayed, ""
	}
	for _, node := range []string{plan.Move.From, plan.Move.To} {
		if node != p.reg.Self && p.reg.WireWhy(node, runner.WireEdits, "carry uncommitted edits") != "" {
			return stayed, ""
		}
	}
	row, err := workrefs.CurrentRow(p.p.db, plan.Move.Task)
	if err != nil || row.SHA == "" || row.Folder == "" {
		return stayed, ""
	}
	deadline := time.Now().Add(time.Minute)
	var snapshot workbundle.EditSnapshot
	if plan.Move.From == p.reg.Self {
		snapshot, err = p.localEdits(plan.Agent, row, deadline)
	} else {
		snapshot, err = p.remoteEdits(plan, row, deadline)
	}
	if err != nil {
		return stayed, ""
	}
	if snapshot.SHA == "" && len(snapshot.Skipped) == 0 {
		return "There were no uncommitted edits to carry.", ""
	}
	if len(snapshot.Skipped) == 0 {
		return fmt.Sprintf("Uncommitted edits came along from %s.", p.reg.NodeName(plan.Move.From)), snapshot.SHA
	}
	names := make([]string, 0, min(5, len(snapshot.Skipped)))
	for _, name := range snapshot.Skipped[:min(5, len(snapshot.Skipped))] {
		names = append(names, strconv.QuoteToASCII(name))
	}
	more := ""
	if len(snapshot.Skipped) > 5 {
		more = fmt.Sprintf(" and %d more", len(snapshot.Skipped)-5)
	}
	if snapshot.SHA == "" {
		return fmt.Sprintf("Uncommitted edits %s%s stay on %s.", strings.Join(names, ", "), more, p.reg.NodeName(plan.Move.From)), ""
	}
	return fmt.Sprintf("Uncommitted edits came along from %s except %s%s, which stay there.", p.reg.NodeName(plan.Move.From), strings.Join(names, ", "), more), snapshot.SHA
}

func (p *taskMovePorts) localEdits(agent string, row workrefs.Row, deadline time.Time) (workbundle.EditSnapshot, error) {
	state, err := db.GetAgentState(p.p.db, agent)
	if err != nil {
		return workbundle.EditSnapshot{}, err
	}
	if state == nil || state.Worktree.String == "" {
		return workbundle.EditSnapshot{}, fmt.Errorf("the worktree is not recorded")
	}
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	snapshot, err := workbundle.CaptureEdits(ctx, worktreepaths.RecordedPath(state.Worktree.String), row.SHA, row.Task, row.Claim)
	if err != nil || snapshot.SHA == "" {
		return snapshot, err
	}
	cmd := gitrun.Command(ctx, "update-ref", workrefs.EditsRef(row.Task, row.Claim), snapshot.SHA)
	cmd.Dir = row.Folder
	cmd.Env = append(os.Environ(), gitrun.NoPrompts([]string{"https", "ssh", "git", "file"})...)
	return snapshot, cmd.Run()
}

func (p *taskMovePorts) remoteEdits(plan taskmove.Plan, row workrefs.Row, deadline time.Time) (workbundle.EditSnapshot, error) {
	var snapshot workbundle.EditSnapshot
	answer, err := p.reg.CallWithin(plan.Move.From, "runner.work.edits", map[string]any{"agent": plan.Agent, "task": row.Task, "claim": row.Claim, "head": row.SHA}, time.Until(deadline))
	if err != nil {
		return snapshot, err
	}
	snapshot.SHA, _ = answer["sha"].(string)
	if names, ok := answer["skipped"].([]any); ok {
		for _, value := range names {
			if name, ok := value.(string); ok {
				snapshot.Skipped = append(snapshot.Skipped, name)
			}
		}
	}
	if snapshot.SHA != "" {
		err = p.p.workPull(p.cfg).PullEditsLocked(row, snapshot.SHA, deadline, p.reg.CallWithin)
	}
	return snapshot, err
}
