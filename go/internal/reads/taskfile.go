package reads

import (
	"path/filepath"

	"github.com/handline/handline/go/internal/filerw"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

func (e *Env) taskFile(_ *rpc.Conn, params map[string]any) (any, error) {
	task, err := optInt(params, "task")
	if err != nil || task == nil {
		return nil, rpc.BadParam("task is a task number", "task")
	}
	values := make(map[string]string)
	for _, key := range []string{"repo", "commit", "path"} {
		value, err := optStr(params, key)
		if err != nil || value == nil || *value == "" {
			return nil, rpc.BadParam(key+" is required", key)
		}
		values[key] = *value
	}
	if (len(values["commit"]) != 40 && len(values["commit"]) != 64) || !hexSHA.MatchString(values["commit"]) {
		return nil, rpc.BadParam("commit is a full commit id", "commit")
	}
	if filerw.SecretPath(pathspec(values["path"])) {
		return nil, rpc.Refused("this file may contain credentials", "denied", "")
	}
	from, err := optInt(params, "from")
	if err != nil || from == nil || *from < 1 {
		return nil, rpc.BadParam("from is a positive line number", "from")
	}
	to, err := optInt(params, "to")
	if err != nil || to == nil || *to < *from || *to-*from >= gitrun.LinesMax {
		return nil, rpc.BadParam("to must be within 2000 lines of from", "to")
	}
	commits, err := e.commitsForTask(*task)
	if err != nil {
		return nil, err
	}
	root, err := sectionRoot(commits, values["repo"], values["commit"], values["path"])
	if err != nil {
		return nil, err
	}
	if root == "" {
		return nil, rpc.NotFoundError("file section not found")
	}
	lines, err := gitrun.Lines(root, values["commit"], pathspec(values["path"]), int(*from), int(*to))
	if err != nil {
		return nil, err
	}
	return map[string]any{"lines": lines.Lines, "total": lines.Total, "from": lines.From, "to": min(lines.To, lines.Total)}, nil
}

// sectionRoot finds a file section the caller can see in task.changes, either for one commit or for the whole contiguous range.
func sectionRoot(commits []*taskCommit, repo, commit, path string) (string, error) {
	key := fileKey{repo, path}
	for _, c := range commits {
		if c.sha != commit || filepath.Base(c.root) != repo {
			continue
		}
		for _, file := range c.files {
			if (fileKey{file.repo, file.path}) == key && !file.binary {
				return c.root, nil
			}
		}
	}
	if len(commits) == 0 || !contiguous(commits) || commits[len(commits)-1].sha != commit || filepath.Base(commits[0].root) != repo {
		return "", nil
	}
	files, err := filesOf(commits, nil)
	if err != nil {
		return "", err
	}
	for _, file := range files {
		if (fileKey{file.repo, file.path}) == key && !file.binary {
			return commits[0].root, nil
		}
	}
	return "", nil
}
