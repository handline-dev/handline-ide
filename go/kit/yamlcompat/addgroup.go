package yamlcompat

import "strings"

// GroupOfOldAdds gives pairs read from a proposal file that was written when the agent grouping was called a team: an add change's
// team key is its group key. A kept proposal file is never rewritten by the step that renamed the stored names, so a pending add, single or
// inside a bundle (`i<n>.team`), is read through this. A team change's own fields, and an add that already has a group, are left as they are.
func GroupOfOldAdds(pairs []Pair) []Pair {
	kinds := map[string]any{}
	has := map[string]bool{}
	for _, p := range pairs {
		has[p.Key] = true
		if p.Key == "kind" || strings.HasSuffix(p.Key, ".kind") {
			kinds[p.Key] = p.Val
		}
	}
	out := append([]Pair(nil), pairs...)
	for i, p := range out {
		prefix, isTeam := strings.CutSuffix(p.Key, "team")
		if !isTeam || (prefix != "" && (!strings.HasPrefix(prefix, "i") || !strings.HasSuffix(prefix, "."))) {
			continue
		}
		if kinds[prefix+"kind"] != "add" || has[prefix+"group"] {
			continue
		}
		out[i].Key = prefix + "group"
	}
	return out
}
