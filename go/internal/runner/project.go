package runner

import (
	"context"
	"errors"
	"os"
	"slices"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/team"
	chatreads "github.com/handline/handline/go/internal/chats"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// project is runner.project: the master makes a project's folder on this machine. op "check" reads a folder as a project keeps it,
// "make" makes a new one under this machine's projects folder past the taken ones, "init" makes a folder a git checkout, "clone" clones
// a repository, "undo" takes back what a failed create made; the ops of a move (projectdir.Ops) copy a project's folders to or from here.
// p's "machine" is this machine's name as the master knows it, which a refusal says.
func (r *Runner) project(p map[string]any) (any, error) {
	machine, _ := p["machine"].(string)
	if machine == "" {
		return nil, rpc.BadRequestError("machine is the runner's own name as the main computer knows it", "machine", rpc.InvalidParams)
	}
	if p["op"] == chatreads.RemoteOp { // the person's chats here, read for a call on another machine
		method, _ := p["method"].(string)
		return chatreads.Serve(method, p, chatreads.RootsOf(paths.UserHome(), r.cfg.Home, os.Getenv), time.Now())
	}
	if op, _ := p["op"].(string); slices.Contains(projectdir.Ops, op) {
		got, err := projectdir.Serve(op, p)
		if err != nil {
			return nil, projectRefusal(err)
		}
		return got, nil
	}
	limit := projectdir.InitLimit
	if p["op"] == "clone" {
		limit = projectdir.CloneLimit
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	go func() {
		select {
		case <-r.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	str := func(k string) string { s, _ := p[k].(string); return s }
	switch op := str("op"); op {
	case "check":
		top, git, err := team.Folder(str("folder"))
		if err != nil {
			return nil, projectRefusal(err)
		}
		return map[string]any{"top": top, "git": git}, nil
	case "make":
		taken, err := stringList(p, "taken")
		if err != nil {
			return nil, err
		}
		top, made, err := projectdir.Make(config.ProjectsFolder.Of(r.cfg.Home), str("name"), machine, func(dir string) (bool, error) {
			return slices.Contains(taken, dir), nil
		})
		if err != nil {
			return nil, projectRefusal(err)
		}
		return map[string]any{"top": top, "made": made}, nil
	case "init":
		path, err := absPath(p, "path")
		if err != nil {
			return nil, err
		}
		branch, why := projectdir.Init(ctx, path)
		if why != "" {
			return nil, rpc.Refused(path+" could not be made a git checkout: "+why, "state", "")
		}
		return map[string]any{"branch": branch}, nil
	case "clone":
		src, path := str("url"), str("path")
		if err := projectdir.CheckURL(src); err != nil {
			return nil, projectRefusal(err)
		}
		if path == "" {
			var err error
			if path, err = projectdir.CloneDest(src, config.ProjectsFolder.Of(r.cfg.Home), machine); err != nil {
				return nil, projectRefusal(err)
			}
		}
		if err := projectdir.Clone(ctx, src, path); err != nil {
			return nil, projectRefusal(err)
		}
		return map[string]any{"path": path}, nil
	case "undo":
		path, err := absPath(p, "path")
		if err != nil {
			return nil, err
		}
		gitMade, _ := p["git_made"].(bool)
		folderMade, _ := p["folder_made"].(bool)
		projectdir.Undo(path, gitMade, folderMade)
		return map[string]any{"accepted": true}, nil
	default:
		return nil, rpc.BadRequestError("op is check, make, init, clone or undo, not "+op, "op", rpc.InvalidParams)
	}
}

// projectRefusal is err as the master is told it.
func projectRefusal(err error) error {
	var r *projectdir.Refusal
	if errors.As(err, &r) && r.Field != "" {
		return rpc.BadRequestError(r.Why, r.Field, rpc.InvalidParams)
	}
	if errors.As(err, &r) || team.IsRefusal(err) {
		return rpc.Refused(err.Error(), "state", "")
	}
	return err
}
