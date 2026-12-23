// Package sqltext is the type of query text written in the code. A constant becomes SQL by itself; a string made at run time does
// not, so the compiler refuses to join a typed value into a query. The lint (go/ruleguard) holds every query call to a constant or
// to string(SQL).
package sqltext

import (
	"embed"
	"strconv"
	"strings"
)

// SQL is query text the code itself wrote: constants, and fragments assembled from other SQL by Join and Marks.
type SQL string

// Embedded is the text of a file the program embeds: written in the code's own tree and carried inside the binary.
func Embedded(files embed.FS, name string) (SQL, error) {
	body, err := files.ReadFile(name)
	return SQL(body), err
}

// Marks is n placeholders, "?,?,?", for an IN list or a VALUES row.
func Marks(n int) SQL { return SQL(strings.TrimSuffix(strings.Repeat("?,", n), ",")) }

// Join is parts separated by sep: a column list or the sets of an UPDATE. Each part is fixed text, never a value.
func Join(parts []SQL, sep SQL) SQL {
	texts := make([]string, len(parts))
	for i, part := range parts {
		texts[i] = string(part)
	}
	return SQL(strings.Join(texts, string(sep)))
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// LikePrefix is the argument of `LIKE ? ESCAPE '\'` that matches text starting with s.
func LikePrefix(s string) string { return likeEscaper.Replace(s) + "%" }

// LikeContains is the argument of `LIKE ? ESCAPE '\'` that matches text holding s.
func LikeContains(s string) string { return "%" + likeEscaper.Replace(s) + "%" }

// ReplaceAll is s with every old replaced by new: all three are query text, so the result is too.
func ReplaceAll(s, old, new SQL) SQL {
	return SQL(strings.ReplaceAll(string(s), string(old), string(new)))
}

// Quoted is the fixed words as a comma list of SQL strings, 'a', 'b', for an IN list written in the code.
func Quoted(words []SQL) SQL {
	quoted := make([]SQL, len(words))
	for i, word := range words {
		quoted[i] = "'" + word + "'"
	}
	return Join(quoted, ", ")
}

// Ident is name as a quoted identifier, for a table or column named by the database's own schema (a test that walks every table).
// A name from anywhere else is not an identifier: it is a value.
func Ident(name string) SQL { return SQL(`"` + strings.ReplaceAll(name, `"`, `""`) + `"`) }

// Strings is the words as plain strings, to bind where the same list is also an argument.
func Strings(words []SQL) []string {
	out := make([]string, len(words))
	for i, word := range words {
		out[i] = string(word)
	}
	return out
}

// Split is the parts of s between sep, for rewriting each of a fixed list.
func Split(s, sep SQL) []SQL {
	var out []SQL
	for _, part := range strings.Split(string(s), string(sep)) {
		out = append(out, SQL(part))
	}
	return out
}

// Int is a whole number written into the text, as one of a set the code itself fixes (a column offset); a value from a caller is a ?
// argument.
func Int(n int) SQL { return SQL(strconv.Itoa(n)) }

var uriEscaper = strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23")

// FileDSN is the connection string of the SQLite file at path with options (a query string without the "?"): a ? or # or % in the path
// is part of the name, not the start of the options or an escape.
func FileDSN(path, options string) string {
	dsn := "file:" + uriEscaper.Replace(path)
	if options != "" {
		dsn += "?" + options
	}
	return dsn
}
