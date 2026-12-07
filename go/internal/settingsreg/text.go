package settingsreg

import (
	"fmt"
	"strconv"
	"strings"
)

// A value as text, the way `hl propose settings` writes it and a settings proposal's card shows it: on or off for a bool, a whole
// number, a comma list, else the text itself.

// ParseText is text as a value of d's kind; false when it is none.
func ParseText(d Def, text string) (any, bool) {
	switch d.Kind {
	case Bool:
		switch text {
		case "true", "on":
			return true, true
		case "false", "off":
			return false, true
		}
		return nil, false
	case Int:
		n, err := strconv.ParseInt(text, 10, 64)
		return n, err == nil
	case Number:
		f, err := strconv.ParseFloat(text, 64)
		return f, err == nil
	case List:
		out := []any{}
		for _, s := range strings.Split(text, ",") {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
		return out, true
	}
	return text, true
}

// TextOf is v as ParseText reads it back: "" for no value.
func TextOf(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case bool:
		if x {
			return "on"
		}
		return "off"
	case string:
		return x
	}
	if n, ok := asInt(v); ok {
		return strconv.FormatInt(n, 10)
	}
	if l, ok := asList(v); ok {
		return strings.Join(l, ",")
	}
	return fmt.Sprint(v)
}
