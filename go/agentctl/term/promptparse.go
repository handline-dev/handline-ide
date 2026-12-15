package term

import (
	"strings"
)

var exitOptions = []string{"Exit and stop tasks", "Exit now"}

// DialogKind is `exit_confirm` for the exit confirmation (an option that exits, measured as "Exit and stop tasks" and "Exit
// now"), else `dialog`.
func DialogKind(labels []string) string {
	for _, l := range labels {
		l = strings.TrimSpace(l)
		for _, e := range exitOptions {
			if l == e {
				return "exit_confirm"
			}
		}
	}
	return "dialog"
}
