package runner

import "testing"

func TestACommitIsStampedWithTheStartKnownBeforeItWasRead(t *testing.T) {
	r, wt, _, _, _ := hookedWorktree(t)
	// A session kept by a runner from before reports its commit with no start until it reads it again.
	r.mu.Lock()
	s := r.sessions["bob"]
	s.Committed, s.Repo, s.CommittedStart = "before-the-upgrade", wt, ""
	r.sessions["bob"] = s
	r.mu.Unlock()

	r.keepStarts(map[string]any{"bob": "one", "nobody": "two"})
	r.mu.Lock()
	s = r.sessions["bob"]
	r.mu.Unlock()
	if head := gitT(t, "-C", wt, "rev-parse", "HEAD"); s.Committed != head || s.CommittedStart != "one" {
		t.Fatalf("after learning the start: %q stamped %q, want %q stamped one", s.Committed, s.CommittedStart, head)
	}

	// A start learned while HEAD is being read is not that read's.
	r.noteCommitWith("bob", s, func(args ...string) (string, error) {
		r.mu.Lock()
		s := r.sessions["bob"]
		s.Start = "two"
		r.sessions["bob"] = s
		r.mu.Unlock()
		return r.gitOut(args...)
	})
	r.mu.Lock()
	s = r.sessions["bob"]
	r.mu.Unlock()
	if s.CommittedStart != "one" {
		t.Fatalf("the read begun before the start is stamped %q", s.CommittedStart)
	}
}
