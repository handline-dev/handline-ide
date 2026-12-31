package runner

// The requests bound to one holder instance (package holder, instance.go), as the master sends them over the link.

import (
	"errors"
	"path/filepath"

	"github.com/handline/handline/go/agentctl/holder"
	"github.com/handline/handline/go/protocol/rpc"
)

func (r *Runner) chatIdentify(p map[string]any) (any, error) {
	name, _ := p["holder"].(string)
	sock := r.chatSocket(name)
	if sock == "" {
		return nil, rpc.BadRequestError("holder names a holder here", "holder", rpc.InvalidParams)
	}
	instance, err := holder.Identify(sock)
	if err != nil {
		return nil, rpc.NotFoundError("no holder " + name + " here told its instance: " + err.Error())
	}
	return map[string]any{"instance": instance}, nil
}

// chatWriteBound gives one holder instance a line, once. Every answer is a result that says what became of the line, so that an
// error of the call itself can only mean the master does not know.
func (r *Runner) chatWriteBound(p map[string]any) (any, error) {
	name, _ := p["holder"].(string)
	instance, _ := p["instance"].(string)
	line, _ := p["line"].(string)
	sock := r.chatSocket(name)
	if sock == "" || instance == "" || line == "" {
		return nil, rpc.BadRequestError("holder names a holder here, instance is its instance and line is a line", "holder", rpc.InvalidParams)
	}
	// Keyed by the instance too: a line one instance took says nothing of the next one at the name.
	err := r.writeOnce(sock, instance+"\x00"+line, func() error { return holder.WriteTo(sock, instance, []byte(line)) })
	if err == nil {
		return map[string]any{"accepted": true}, nil
	}
	return map[string]any{"accepted": false, "error": "could not write to " + name + ": " + err.Error(),
		"replaced": errors.Is(err, holder.ErrReplaced), "unsettled": errors.Is(err, holder.ErrUnsettled)}, nil
}

// chatServes says whether any holder here is instance, whatever name it serves under. It is an error, not a no, while a live holder
// does not answer: that one may be it.
func (r *Runner) chatServes(p map[string]any) (any, error) {
	instance, _ := p["instance"].(string)
	if instance == "" {
		return nil, rpc.BadRequestError("instance is a holder's instance", "instance", rpc.InvalidParams)
	}
	listed, err := r.chatList()
	if err != nil {
		return nil, err
	}
	var unsure error
	for _, name := range listed.(map[string]any)["holders"].([]string) {
		serves, err := holder.ServesHere(filepath.Join(r.cfg.Home, "chat", name), instance)
		if serves {
			return map[string]any{"serves": true}, nil
		}
		unsure = errors.Join(unsure, err)
	}
	if unsure != nil {
		return nil, unsure
	}
	return map[string]any{"serves": false}, nil
}
