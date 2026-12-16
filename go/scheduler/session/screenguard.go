package session

import (
	"path"
	"regexp"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// What an agent reads when its command would make macOS ask the person for a permission: what to use instead.
const (
	ScreencaptureWhy = "screencapture from the shell makes macOS ask for screen recording in the name of the terminal. Use hl screen shot --app <name> --why <what for> for a native window, hl browser shot <file> for a web page, hl sim screenshot <file> for a phone app."
	WholeDiskWhy     = "A search of the whole disk or the whole home folder makes macOS ask for the Desktop, Documents, Downloads and network folders. Name the folder you mean, such as the repo."
	AppControlWhy    = "osascript that controls another app makes macOS ask for that permission. Use hl browser for a web page, hl sim for a phone app, and hl screen shot --app <name> --why <what for> to look at a window."
)

// appControl is AppleScript or JXA that sends another app commands.
var appControl = regexp.MustCompile(`(?i)\btell\s+app(lication)?\b|\bSystem Events\b|\bApplication\s*\(`)

// wholeRoot is the disk, every home folder or one whole home folder, as a cleaned path.
var wholeRoot = regexp.MustCompile(`^(/|~|\$HOME|/Users|/Users/[^/]+|/System/Volumes/Data(/Users(/[^/]+)?)?)$`)

// PermissionGuard is the reason to refuse a Bash call with a command that goes round Handline to a macOS permission, "" to let it
// through. It reads the command line only, not a script file the command runs.
func PermissionGuard(tool string, toolInput any) string {
	in, _ := toolInput.(map[string]any)
	script, _ := in["command"].(string)
	if tool != "Bash" {
		return ""
	}
	why := ""
	eachCommand(script, 0, spelled, func(w []string, redirs []*syntax.Redirect) {
		if why != "" {
			return
		}
		switch name := path.Base(w[0]); name {
		case "screencapture":
			why = ScreencaptureWhy
		case "osascript":
			text := strings.Join(w[1:], "\n")
			for _, r := range redirs {
				for _, from := range []*syntax.Word{r.Hdoc, r.Word} { // <<EOF, <<<
					if from != nil {
						text += "\n" + spelled(from)
					}
				}
			}
			if appControl.MatchString(text) {
				why = AppControlWhy
			}
		default:
			for _, r := range searchRoots(name, w[1:]) {
				if wholeRoot.MatchString(path.Clean(r)) {
					why = WholeDiskWhy
				}
			}
		}
	})
	return why
}

// searchValueFlags are the common flags of a search by pattern that take the next word as their value, so it is not read as the pattern.
var searchValueFlags = map[string]map[string]bool{
	"grep": {"-A": true, "-B": true, "-C": true, "-m": true, "--include": true, "--exclude": true, "--exclude-dir": true},
	"rg": {"-A": true, "-B": true, "-C": true, "-m": true, "-g": true, "-t": true, "-T": true, "-j": true, "-r": true, "--glob": true,
		"--iglob": true, "--type": true, "--type-not": true, "--max-depth": true, "--sort": true},
	"fd": {"-e": true, "-t": true, "-d": true, "-E": true, "--extension": true, "--type": true, "--max-depth": true, "--exclude": true},
}

// searchRoots are the folders a command searches with all that is below them, none for a command that does not. The value of a flag
// not in searchValueFlags may be among them, read as a path.
func searchRoots(name string, args []string) []string {
	recursive, pattern := false, false // pattern: the first operand is what to look for
	switch name {
	case "find":
		for i, a := range args {
			if strings.HasPrefix(a, "-") && len(a) > 2 { // past -H, -L, -x: the expression
				return args[:i]
			}
		}
		return args
	case "du":
		recursive = true
	case "rg", "fd":
		recursive, pattern = true, true
	case "grep":
		pattern = true
	case "ls":
	default:
		return nil
	}
	var roots []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		short := strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--")
		switch {
		case a == "--":
			roots, i = append(roots, args[i+1:]...), len(args)
		case !strings.HasPrefix(a, "-"):
			roots = append(roots, a)
		case searchValueFlags[name][a]:
			i++
		case name == "rg" && a == "--files":
			pattern = false
		case (name == "grep" || name == "rg") && (a == "-e" || a == "-f"): // the pattern is the flag's value
			pattern = false
			i++
		case a == "--recursive" || (short && strings.Contains(a, "R")) || (name == "grep" && short && strings.Contains(a, "r")):
			recursive = true
		}
	}
	if !recursive {
		return nil
	}
	if pattern && len(roots) > 0 {
		return roots[1:]
	}
	return roots
}

// spelled is a word's text with its quotes removed and each expansion but $HOME as a bare $.
func spelled(w *syntax.Word) string {
	var b strings.Builder
	var add func(parts []syntax.WordPart)
	add = func(parts []syntax.WordPart) {
		for _, p := range parts {
			switch p := p.(type) {
			case *syntax.Lit:
				b.WriteString(p.Value)
			case *syntax.SglQuoted:
				b.WriteString(p.Value)
			case *syntax.DblQuoted:
				add(p.Parts)
			case *syntax.ParamExp:
				b.WriteString("$")
				if p.Param != nil && p.Param.Value == "HOME" {
					b.WriteString("HOME")
				}
			default:
				b.WriteString("$")
			}
		}
	}
	add(w.Parts)
	return b.String()
}
