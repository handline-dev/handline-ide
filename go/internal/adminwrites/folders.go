package adminwrites

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/sysres"
)

// folder.clone waits for git (Waits), and the caller hanging up stops it.

// optionalText marks a param that may be left out.
const optionalText = false

// Init is projectdir.Init until the caller hangs up.
func Init(c *rpc.Conn, path string) (branch, why string) {
	ctx, cancel := callContext(c, projectdir.InitLimit)
	defer cancel()
	return projectdir.Init(ctx, path)
}

// folderClone clones url on machine (a node id; this one when not given or this one's), into path or its repository's name under
// that machine's projects folder.
func (e *Env) folderClone(c *rpc.Conn, p map[string]any) (any, error) {
	src, _ := p["url"].(string)
	src = strings.TrimSpace(src)
	if err := projectdir.CheckURL(src); err != nil {
		return nil, Refusal(err)
	}
	path, given, err := text(p, "path", false)
	if err != nil {
		return nil, err
	}
	machine, _, err := text(p, "machine", optionalText)
	if err != nil {
		return nil, err
	}
	if machine != "" && machine != joined.NodeIDOf(e.Home) {
		return e.cloneOn(c, machine, src, path)
	}
	if !given {
		if path, err = projectdir.CloneDest(src, config.ProjectsFolder.Of(e.Home), sysres.OwnName(e.DB, e.Home)); err != nil {
			return nil, Refusal(err)
		}
	}
	ctx, cancel := callContext(c, projectdir.CloneLimit)
	defer cancel()
	if err := projectdir.Clone(ctx, src, path); err != nil {
		return nil, Refusal(err)
	}
	path = filepath.Clean(path)
	return wrote(c, projectdir.Shown(src)+" is cloned into "+path, map[string]any{"path": path})
}

// cloneOn has machine clone src into path ("" for its default).
func (e *Env) cloneOn(c *rpc.Conn, machine, src, path string) (any, error) {
	if e.Machine == nil {
		return nil, rpc.BadParam("machine "+machine+" is not one this daemon reaches", "machine")
	}
	on, err := e.Machine(machine)
	if err != nil {
		return nil, Refusal(err)
	}
	got, err := on.Project("clone", map[string]any{"url": src, "path": path}, projectdir.CloneLimit+30*time.Second)
	if err != nil {
		return nil, Refusal(err)
	}
	path, _ = got["path"].(string)
	return wrote(c, projectdir.Shown(src)+" is cloned into "+path+" on "+on.Name(), map[string]any{"path": path})
}

// Refusal is err as the caller is told it: a projectdir.Refusal as bad params or a refusal, anything else refused as it says.
func Refusal(err error) *rpc.Error {
	var r *projectdir.Refusal
	if errors.As(err, &r) && r.Field != "" {
		return rpc.BadParam(r.Why, r.Field)
	}
	var re *rpc.Error
	if errors.As(err, &re) {
		return re
	}
	return refused(err.Error(), "state")
}

// callContext ends at limit or when the caller hangs up.
func callContext(c *rpc.Conn, limit time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	go func() {
		select {
		case <-c.Done():
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}
