package session

import "testing"

func TestPermissionGuard(t *testing.T) {
	for cmd, want := range map[string]string{
		"screencapture -x /tmp/a.png":        ScreencaptureWhy,
		"/usr/sbin/screencapture -l 5 a.png": ScreencaptureWhy,
		"cd x && screencapture a.png":        ScreencaptureWhy,
		"echo hi; screencapture":             ScreencaptureWhy,
		"bash -c 'screencapture a.png'":      ScreencaptureWhy,
		"hl screen shot --app Finder":        "",
		"grep screencaptured notes":          "",
		"grep -rn 'screencapture ' go":       "",
		"ls ~/screencapture-notes":           "",
		"git commit -m 'no screencapture'":   "",

		"find / -type d -name 'x' -path '*node_modules*' 2>/dev/null | head": WholeDiskWhy,
		"find ~ -name x":                      WholeDiskWhy,
		"find -L ~/ -name x":                  WholeDiskWhy,
		`timeout 5 find "$HOME" -name x`:      WholeDiskWhy,
		"find ${HOME}/ -name x":               WholeDiskWhy,
		"find /Users -name x":                 WholeDiskWhy,
		"find /tmp /Users/ann -name x":        WholeDiskWhy,
		"find /System/Volumes/Data -name x":   WholeDiskWhy,
		"grep -rn foo /":                      WholeDiskWhy,
		"grep -r -A 3 foo ~":                  WholeDiskWhy,
		"grep -R -e foo ~":                    WholeDiskWhy,
		"grep --recursive foo -- /Users/ann/": WholeDiskWhy,
		"rg foo /":                            WholeDiskWhy,
		"rg --files ~":                        WholeDiskWhy,
		"fd foo ~":                            WholeDiskWhy,
		"fd -e go . /":                        WholeDiskWhy,
		"ls -lR ~":                            WholeDiskWhy,
		"du -sh ~":                            WholeDiskWhy,
		"x=$(find / -name x)":                 WholeDiskWhy,
		"find . ":                             "",
		"find . -path / -prune":               "",
		"find ~/workspaces/x":                 "",
		"find ~/Desktop -name x":              "",
		"find \"$HOME/workspaces\" -name x":   "",
		"find \"$DIR\" -name x":               "",
		"grep -r x ./src":                     "",
		"grep -rn / src":                      "",
		"grep -r -e / src":                    "",
		"grep foo /":                          "",
		"rg foo":                              "",
		"rg -g '*.go' /Users go":              "",
		"rg -t go -A 2 '$HOME' go":            "",
		"grep -rn --include '*.go' /Users/ .": "",
		"grep -rn -A 3 '~' docs":              "",
		"rg -t go foo ~":                      WholeDiskWhy,
		"rg / src":                            "",
		"fd foo":                              "",
		"ls ~":                                "",
		"ls -la /":                            "",
		"du -sh ~/workspaces":                 "",
		"echo 'find / -name x'":               "",
		"cat > a.sh <<'E'\nfind / -name x\nE": "",

		`osascript -e 'tell application "Finder" to activate'`:                 AppControlWhy,
		`osascript -e "tell app \"$APP\" to quit"`:                             AppControlWhy,
		`osascript -e 'tell application "System Events" to keystroke "a"'`:     AppControlWhy,
		"osascript <<'E'\ntell application \"Safari\"\nend tell\nE":            AppControlWhy,
		`osascript <<< 'tell application "Safari" to quit'`:                    AppControlWhy,
		`osascript -l JavaScript -e 'Application("Safari").quit()'`:            AppControlWhy,
		`osascript -e 'display notification "done" with title "x"'`:            "",
		`osascript -l JavaScript -e 'ObjC.import("CoreGraphics"); 1'`:          "",
		`osascript -l JavaScript -e 'Application.currentApplication().beep()'`: "",
		`osascript look.scpt`:                                        "",
		`grep -rn 'tell application' go`:                             "",
		"cat > a.scpt <<'E'\ntell application \"Safari\" to quit\nE": "",
	} {
		if got := PermissionGuard("Bash", map[string]any{"command": cmd}); got != want {
			t.Errorf("%q: %q", cmd, got)
		}
	}
	if PermissionGuard("Read", map[string]any{"command": "screencapture"}) != "" {
		t.Error("only Bash")
	}
}
