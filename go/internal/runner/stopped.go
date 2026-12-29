package runner

import "maps"

// A stopped session's folder is kept until a session is opened for the agent again, or the main computer releases it: a task moved
// elsewhere is copied from it once nothing writes there any more. It is still a folder this runner opened for that agent, never one the
// master names. It is no session: nothing but runner.work.pull reads it.

// keepStopped keeps the folder of agent's session s, which ended. Called with r.mu held. The record says Rescued and names no terminal,
// so a build from before it, reading it as a session, only forgets it and never takes its folder's work.
func (r *Runner) keepStopped(agent string, s session) {
	if s.Folder != "" {
		r.ended[agent] = session{Folder: s.Folder, Stopped: true, Rescued: true}
	}
}

// keptInFile is runner.json's content: the sessions, and the stopped ones marked so. An agent is in one of the two. Called with r.mu held.
func (r *Runner) keptInFile() map[string]session {
	all := maps.Clone(r.sessions)
	maps.Copy(all, r.ended)
	return all
}

// splitStopped moves the stopped sessions runner.json listed out of the sessions.
func (r *Runner) splitStopped() {
	for agent, s := range r.sessions {
		if s.Stopped {
			r.ended[agent] = s
			delete(r.sessions, agent)
		}
	}
}

// releaseWork is runner.work.release: the main computer needs the folder of agent's stopped session no more. None kept is fine.
func (r *Runner) releaseWork(agent string) (any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.ended, agent)
	return map[string]any{"accepted": true}, r.save() // saved even when none was kept, so a release tried again after a failed save writes
}
