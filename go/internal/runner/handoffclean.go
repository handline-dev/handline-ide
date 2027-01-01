package runner

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

const handoffSweepEvery = 10 * time.Minute
const handoffPrefix = "refs/handline/handoff/"

type handoffRef struct {
	repo, ref, sha string
	task           int64
}

func (r *Runner) wakeHandoffCleanup() {
	select {
	case r.handoffWake <- struct{}{}:
	default:
	}
}

// sweepHandoffs runs separately from the board and work mirrors, including over a relay.
func (r *Runner) sweepHandoffs() {
	defer r.wg.Done()
	timer := time.NewTicker(handoffSweepEvery)
	defer timer.Stop()
	for {
		select {
		case <-r.stop:
			return
		case <-timer.C:
		case <-r.handoffWake:
		}
		if err := r.cleanHandoffs(); err != nil {
			r.cfg.Log("runner: closed handoff refs: %v", err)
		}
	}
}

func (r *Runner) cleanHandoffs() error {
	link, _ := r.linkedHow()
	r.pulling.Lock()
	leading := r.leading
	r.pulling.Unlock()
	if link == nil || leading {
		return nil
	}
	answer, err := link.Call("node.work.mirror", map[string]any{"handoff_tasks": []int64{}}, hlclient.Quick)
	if err != nil {
		return err
	}
	list, ok := answer["folders"].([]any)
	if !ok {
		return nil // an older main computer cannot answer this question
	}
	folders := make([]string, 0, len(list))
	for _, item := range list {
		if folder, ok := item.(string); ok && folder != "" {
			folders = append(folders, folder)
		}
	}
	return r.cleanHandoffFolders(folders, func(tasks []int64) (map[string]any, error) {
		return link.Call("node.work.mirror", map[string]any{"handoff_tasks": tasks}, hlclient.Quick)
	})
}

// cleanHandoffFolders keeps refs when the answer is missing or a bring has finished since the scan began.
func (r *Runner) cleanHandoffFolders(folders []string, ask func([]int64) (map[string]any, error)) error {
	r.workFetching.Lock()
	version := r.workFetchVersion
	r.workFetching.Unlock()
	refs := []handoffRef{}
	ids, seen := []int64{}, map[int64]bool{}
	for _, folder := range folders {
		out := gitrun.RunTimeout(folder, workbundle.Limit, "for-each-ref", "--format=%(objectname) %(refname)", handoffPrefix)
		if out.RC != 0 {
			continue // a missing or unreadable copy is tried again later
		}
		for _, line := range strings.Split(out.Stdout, "\n") {
			sha, ref, ok := strings.Cut(line, " ")
			task, err := strconv.ParseInt(strings.TrimPrefix(ref, handoffPrefix), 10, 64)
			if !ok || err != nil || task <= 0 || ref != handoffHold(task) || !workbundle.ObjectName(sha) {
				continue
			}
			refs = append(refs, handoffRef{folder, ref, sha, task})
			if !seen[task] {
				ids, seen[task] = append(ids, task), true
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	drop := map[int64]bool{}
	for first := 0; first < len(ids); first += 500 {
		answer, err := ask(ids[first:min(first+500, len(ids))])
		if err != nil {
			return err
		}
		closed, ok := answer["closed"].([]any)
		if !ok {
			return nil
		}
		for _, value := range closed {
			if task, ok := rpc.AsInt(value); ok && seen[task] {
				drop[task] = true
			}
		}
	}
	r.workFetching.Lock()
	defer r.workFetching.Unlock()
	if version != r.workFetchVersion {
		return nil
	}
	for _, ref := range refs {
		if drop[ref.task] {
			if out := gitrun.RunTimeout(ref.repo, workbundle.Limit, "update-ref", "-d", ref.ref, ref.sha); out.RC != 0 {
				return fmt.Errorf("remove %s: %s", ref.ref, strings.TrimSpace(out.Stderr))
			}
		}
	}
	return nil
}
