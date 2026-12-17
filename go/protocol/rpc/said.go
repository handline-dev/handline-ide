package rpc

import "strings"

const saidMax = 200

// Said is the one line of why a change's maker gives in params' said, at most saidMax letters.
func Said(params map[string]any) string {
	s, _ := params["said"].(string)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > saidMax {
		s = string(r[:saidMax])
	}
	return s
}
