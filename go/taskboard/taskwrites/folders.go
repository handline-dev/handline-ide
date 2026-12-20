package taskwrites

import (
	"path"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/gitrun"
)

// Known folders: a screen fix takes its automatic OK only where the agent's own work has been approved by a person before. The record is
// derived on each read: the tasks the agent, its temps folded in, made Ready and a person OK'd, and the folders of the files their commits
// changed. An automatic OK adds nothing to it, so it grows only by a person's own looks.

// folderOf is the repo-relative folder a file is in, "." for the root.
func folderOf(p string) string { return path.Dir(p) }

// unknownFolders is why the judged files of agent's change to task tid may not take an automatic OK: the folders new to the agent, or that
// its record could not be read (fail closed); "" when every folder is known.
func unknownFolders(q db.Q, repo, agent string, tid int64, judged []gitrun.ChangedFile, okd *gitrun.Change) string {
	folders, err := newFolders(q, repo, agent, tid, judged, okd)
	switch {
	case err != nil:
		return "the folders " + addr.Ref(agent) + "'s approved work touched could not be read: " + err.Error()
	case len(folders) == 1:
		return "a folder new to " + addr.Ref(agent) + ": " + folders[0]
	case len(folders) > 1:
		return "folders new to " + addr.Ref(agent) + ": " + strings.Join(folders, ", ")
	}
	return ""
}

// newFolders are the folders of the judged files the agent's record does not hold, sorted; the task being judged is left out of the
// record, and the folders of its own OK'd change (okd, nil for none) count as known.
func newFolders(q db.Q, repo, agent string, tid int64, judged []gitrun.ChangedFile, okd *gitrun.Change) ([]string, error) {
	known, err := knownFolders(q, repo, agent, tid)
	if err != nil {
		return nil, err
	}
	if okd != nil {
		for _, f := range okd.Files {
			known[folderOf(f.Path)] = true
		}
	}
	var out []string
	for _, f := range judged {
		if d := folderOf(f.Path); !known[d] && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	slices.Sort(out)
	return out, nil
}

// knownFolders are the folders of the files changed in repo by the recorded commits of the tasks agent (or a temp of it) made Ready and a person
// OK'd, task tid left out.
func knownFolders(q db.Q, repo, agent string, tid int64) (map[string]bool, error) {
	tids, err := team.ApprovedTasksOf(q, agent, tid)
	if err != nil {
		return nil, err
	}
	recorded, err := db.RecordedCommits(q, tids)
	if err != nil {
		return nil, err
	}
	files, err := gitrun.FilesOfTasks(repo, recorded)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, ps := range files {
		for _, p := range ps {
			known[folderOf(p)] = true
		}
	}
	return known, nil
}
