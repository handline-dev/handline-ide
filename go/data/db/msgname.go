package db

import (
	"regexp"
	"slices"
	"strings"

	"github.com/handline/handline/go/kit/policy"
	"github.com/handline/handline/go/kit/sqltext"
)

const (
	MsgPrefix    = policy.MsgPrefix
	MsgMinPrefix = policy.MsgMinPrefix
)

// MsgName is how request rid is named to agents: msg_ and the shortest prefix of its ref, of at least MsgMinPrefix, that begins no other
// ref. A request with no row is "an unknown message".
func MsgName(q Q, rid int64) string {
	var ref string
	if q.QueryRow("SELECT COALESCE(ref, '') FROM requests WHERE id = ?", rid).Scan(&ref) != nil || ref == "" {
		return "an unknown message"
	}
	return MsgNameOf(q, ref)
}

// MsgNameOf is MsgName for a request whose ref is in hand.
func MsgNameOf(q Q, ref string) string { return MsgNamesOf(q, []string{ref})[strings.ToLower(ref)] }

// MsgNamesOf is MsgNameOf of each ref, keyed by the ref lowercased, in one query. Refs are hex, so the refs a prefix begins stand
// together in order around the ref: only the refs just before and just after it can begin with the same prefix. Each is asked as an
// ordered first row, not MAX or MIN, which over the view of several stores reads every request.
func MsgNamesOf(q Q, refs []string) map[string]string {
	out := map[string]string{}
	if len(refs) == 0 {
		return out
	}
	vals := make([]any, len(refs))
	for i, r := range refs {
		vals[i] = strings.ToLower(r)
	}
	near := map[string][2]string{}
	rows, err := q.Query(string("WITH x(ref) AS (VALUES "+sqltext.Join(slices.Repeat([]sqltext.SQL{"(?)"}, len(vals)), ",")+") SELECT x.ref, "+
		"COALESCE((SELECT ref FROM requests WHERE ref < x.ref ORDER BY ref DESC LIMIT 1), ''), "+
		"COALESCE((SELECT ref FROM requests WHERE ref > x.ref ORDER BY ref LIMIT 1), '') FROM x"), vals...)
	if err == nil { // on a failed read every name is its shortest prefix
		defer rows.Close()
		for rows.Next() {
			var ref, before, after string
			if rows.Scan(&ref, &before, &after) == nil {
				near[ref] = [2]string{before, after}
			}
		}
		_ = rows.Err()
	}
	// begins is whether s is in the range of the refs that begin with p.
	begins := func(s, p string) bool { return s >= p && s < p+"g" }
	for _, v := range vals {
		ref, nb := v.(string), near[v.(string)]
		n := min(MsgMinPrefix, len(ref))
		for n < len(ref) && (begins(nb[0], ref[:n]) || begins(nb[1], ref[:n])) {
			n++
		}
		out[ref] = MsgPrefix + ref[:n]
	}
	return out
}

// Name is MsgName for a row in hand.
func (r *Request) Name(q Q) string {
	if r.Ref == "" {
		return MsgName(q, r.ID)
	}
	return MsgNameOf(q, r.Ref)
}

var (
	msgToken  = regexp.MustCompile(`(?i)\bmsg_[0-9a-f]+\b`)
	hashToken = regexp.MustCompile(`(?i)\b[0-9a-f]{7,12}\b`)
)

// MessageNamedIn is the first message id text names, "" for none: any msg_<hex>, or a bare 7 to 12 hex characters that begin a stored
// ref. A longer hex word, such as a full commit hash, is not one.
func MessageNamedIn(q Q, text string) string {
	if m := msgToken.FindString(text); m != "" {
		return m
	}
	for _, m := range hashToken.FindAllString(text, -1) {
		p := strings.ToLower(m)
		var n int
		if q.QueryRow("SELECT COUNT(*) FROM requests WHERE ref >= ? AND ref < ?", p, p+"g").Scan(&n) == nil && n > 0 {
			return m
		}
	}
	return ""
}
