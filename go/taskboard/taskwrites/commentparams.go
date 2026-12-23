package taskwrites

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
)

// commentReq is task.comment.add's params, read and checked before the write.
type commentReq struct {
	tid       int64
	body      string
	now       bool
	reply     int64
	hasReply  bool
	revises   int64
	filePaths []string
	to        string // who the comment hands the task to, "" for none
	evidence  string // what a pass of the review it hands closes the task with
	later     string // the person a later step is for
	owner     string // the new assignee the comment goes with
	from      int64  // when the person it asks can first act on it, 0 for now
	page      bool   // the comment carries its writer's browser page to the person it asks
}

func commentParams(p map[string]any, home, me string) (*commentReq, error) {
	r := &commentReq{}
	var err error
	if r.tid, err = taskID(p); err != nil {
		return nil, err
	}
	if r.body, err = text(p, "text"); err != nil {
		return nil, err
	}
	if r.now, err = optionalBool(p, "now"); err != nil {
		return nil, err
	}
	if r.reply, r.hasReply, err = optionalTask(p, "reply"); err != nil {
		return nil, err
	}
	if r.revises, err = revisesParam(p); err != nil {
		return nil, err
	}
	if r.filePaths, err = attachments.FilePaths(p); err != nil {
		return nil, err
	}
	if r.to, r.evidence, err = turnParams(p, home); err != nil {
		return nil, err
	}
	if r.later, err = optText(p, "later"); err != nil {
		return nil, err
	}
	switch {
	case r.later != "" && !actor.IsPerson(r.later):
		return nil, rpc.BadParam("later names the person the step is for: human", "later")
	case r.later != "" && (r.to != "" || r.evidence != ""):
		return nil, rpc.BadParam("later asks nothing now, so it goes with no turn and no done", "later")
	case r.later != "" && actor.IsPerson(me):
		return nil, rpc.BadParam("later is an agent's step for a person", "later")
	}
	if r.owner, err = ownerParam(p, home, r.to != "" || r.evidence != "" || r.later != ""); err != nil {
		return nil, err
	}
	if r.from, err = fromParam(p, r.to); err != nil {
		return nil, err
	}
	if r.page, err = optionalBool(p, "page"); err != nil {
		return nil, err
	}
	if r.page && (!actor.IsPerson(r.to) || actor.KindOf(me) != actor.Agent) {
		return nil, rpc.BadParam("page goes with an agent's turn to a person: it puts the agent's browser page before them", "page")
	}
	return r, nil
}

// onPass is what a pass of the turn the comment hands does: close the task when it carries a done.
func (r *commentReq) onPass() string {
	if r.evidence != "" {
		return db.TurnOnPassDone
	}
	return ""
}
