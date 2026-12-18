package secrets

import (
	"cmp"
	"encoding/base64"
	"maps"
	"os"
	"slices"
	"strings"
)

// minLine is the shortest line of a multi-line value Masked masks on its own: a shorter one ("-----", a blank) is also ordinary output.
const minLine = 8

// Masked is rows with each value of the secrets named (name to its file, RunFiles) replaced by "[secret NAME]": the value as kept, its
// base64 (standard, unpadded or URL-safe, whole or wrapped at 64 or 76 as base64 tools print it), and each line of a multi-line value, so a
// key printed line by line is masked too. It reads each value, and keeps none. A file it cannot read, or one set again after since (unix
// seconds: the command may have printed the value before), leaves nothing to mask with: the rows are dropped for one that says so.
func Masked(rows []string, files map[string]string, since int64) []string {
	if len(files) == 0 || len(rows) == 0 {
		return rows
	}
	type piece struct{ text, name string }
	var pieces []piece
	for _, name := range slices.Sorted(maps.Keys(files)) {
		st, err := os.Stat(files[name])
		b, rerr := os.ReadFile(files[name])
		v := strings.TrimSpace(string(b))
		if err != nil || rerr != nil || v == "" || st.ModTime().Unix() > since {
			return []string{"[output not shown: secret " + name + " could not be masked]"}
		}
		texts := []string{v}
		for _, raw := range []string{string(b), v} {
			for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
				e := enc.EncodeToString([]byte(raw))
				texts = append(texts, e)
				for _, width := range []int{64, 76} {
					for i := 0; i < len(e); i += width {
						texts = append(texts, e[i:min(i+width, len(e))])
					}
				}
			}
		}
		texts = append(texts, strings.Split(v, "\n")...)
		for _, t := range texts {
			if t = strings.TrimSpace(t); t == v || len(t) >= minLine {
				pieces = append(pieces, piece{t, name})
			}
		}
	}
	slices.SortStableFunc(pieces, func(a, b piece) int { return cmp.Compare(len(b.text), len(a.text)) }) // a line is masked after its value
	out := make([]string, len(rows))
	for i, r := range rows {
		for _, p := range pieces {
			r = strings.ReplaceAll(r, p.text, "[secret "+p.name+"]")
		}
		out[i] = r
	}
	return out
}
