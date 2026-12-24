package session

import (
	"regexp"
	"strings"
)

// Push outcomes: what a Bash call's own result says of the git push it ran.
const (
	PushRefused = "refused" // GitHub refused it for credentials or permission
	PushDone    = "done"    // it reached GitHub and was accepted
)

var (
	refusedRE = regexp.MustCompile(`(?i)authentication failed|could not read (username|password)|permission to \S+ denied|` +
		`returned error: 40[13]|invalid username or password|password authentication was removed|repository not found|write access to repository not granted`)
	repoRE   = regexp.MustCompile(`github\.com[/:]([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+?)(?:\.git)?(?:[/'"\s:]|$)`)
	deniedRE = regexp.MustCompile(`(?i)permission to ([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+?)(?:\.git)? denied`)
)

// PushResult is what a finished Bash call (PostToolUse, or PostToolUseFailure) says of its git push to GitHub: the outcome and the repository
// (owner/name) it names, "" for no GitHub push in it. It is read from the call's own output; a push refused with no repository named is
// told by the folder's origin (git).
func PushResult(event, command, cwd string, raw map[string]any, git Git) (outcome, repo string) {
	pushes := pushesOf(command, cwd)
	if len(pushes) == 0 {
		return "", ""
	}
	text := toolOutput(raw)
	switch {
	case refusedRE.MatchString(text): // a push whose failure the command line masked (`| tail`, `|| true`) still says so
		outcome = PushRefused
	case event == "PostToolUse":
		outcome = PushDone
	default:
		return "", ""
	}
	if m := deniedRE.FindStringSubmatch(text); m != nil {
		return outcome, m[1]
	}
	if m := repoRE.FindStringSubmatch(text); m != nil {
		return outcome, m[1]
	}
	if m := repoRE.FindStringSubmatch(git(pushes[0].dir, "remote", "get-url", "origin")); m != nil {
		return outcome, m[1]
	}
	return "", ""
}

// toolOutput is the text a Bash call's result carries: its error, and its output as a string or as stdout and stderr.
func toolOutput(raw map[string]any) string {
	var b strings.Builder
	if s, ok := raw["error"].(string); ok {
		b.WriteString(s + "\n")
	}
	switch r := raw["tool_response"].(type) {
	case string:
		b.WriteString(r)
	case map[string]any:
		for _, k := range []string{"stdout", "stderr"} {
			if s, ok := r[k].(string); ok {
				b.WriteString(s + "\n")
			}
		}
	}
	return b.String()
}
