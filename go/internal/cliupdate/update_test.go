package cliupdate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
)

var tool = agent.Tool{Vendor: "x", Command: "xcli", NpmPackage: "@x/cli", InstallDirs: []string{".local/bin"}, Update: []string{"update"}}

func TestCapabilityFollowsTheInstallAndItsUpdater(t *testing.T) {
	prefix := t.TempDir()
	bin := filepath.Join(prefix, "Cellar", "xcli", "1", "bin", "xcli")
	write(t, bin, "#!/bin/sh\n")
	if canUpdate(bin, t.TempDir(), tool) {
		t.Fatal("missing brew reported as available")
	}
	write(t, filepath.Join(prefix, "bin", "brew"), "#!/bin/sh\n")
	if !canUpdate(bin, t.TempDir(), tool) {
		t.Fatal("brew install was not available")
	}
	other := filepath.Join(t.TempDir(), "xcli")
	write(t, other, "#!/bin/sh\n")
	if canUpdate(other, t.TempDir(), tool) {
		t.Fatal("unknown install reported as available")
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Dir(path), 0o755))
	must(os.WriteFile(path, []byte(text), 0o755))
}

// standIn is a CLI whose version is kept in a file beside it; its own update (arguments "update") writes the version in newer, and prints out.
func standIn(t *testing.T, path, newer, out string, code int) {
	t.Helper()
	ver := path + ".version"
	write(t, ver, "1.0.0")
	script := "#!/bin/sh\ncase \"$1\" in\n--version) echo \"xcli $(cat " + ver + ")\" ;;\nupdate) " + shellWrite(newer, ver) + " echo '" + out + "'; exit " + itoa(code) + " ;;\nesac\n"
	write(t, path, script)
}

func shellWrite(newer, ver string) string {
	if newer == "" {
		return ""
	}
	return "echo " + newer + " > " + ver + ";"
}

func itoa(n int) string { return string(rune('0' + n)) }

func TestAnOwnInstallUpdatesItselfAndIsJudgedByTheVersionRead(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin", "xcli")
	standIn(t, bin, "2.0.0", "done", 0)
	r := Update(context.Background(), tool, bin, home, nil)
	if r.Failed || r.Before != "1.0.0" || r.After != "2.0.0" || r.Command != bin+" update" {
		t.Fatalf("%+v", r)
	}
	// "up to date" printed with a zero exit, and the version unchanged: failed, whatever was said
	standIn(t, bin, "", "Claude is up to date!", 0)
	if r := Update(context.Background(), tool, bin, home, nil); !r.Failed || r.Reason != "There is no newer version" {
		t.Fatalf("%+v", r)
	}
}

func TestAHomebrewCaskIsUpdatedByTheBrewThatOwnsIt(t *testing.T) {
	prefix := t.TempDir()
	real := filepath.Join(prefix, "Caskroom", "xcli", "1.0.0", "bin", "xcli")
	standIn(t, real, "", "", 0)
	if err := os.MkdirAll(filepath.Join(prefix, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(prefix, "bin", "xcli")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(prefix, "bin", "brew"), "#!/bin/sh\necho 3.1.0 > "+real+".version\n")
	r := Update(context.Background(), tool, link, "/nowhere", nil)
	resolved, _ := filepath.EvalSymlinks(prefix)
	if r.Failed || r.After != "3.1.0" || r.Command != filepath.Join(resolved, "bin", "brew")+" upgrade --cask xcli" {
		t.Fatalf("%+v", r)
	}
	write(t, filepath.Join(prefix, "bin", "brew"), "#!/bin/sh\necho 'Warning: xcli 1.0.0 already installed'\n")
	standIn(t, real, "", "", 0)
	if r := Update(context.Background(), tool, link, "/nowhere", nil); !r.Failed || r.Reason != "Homebrew did not update it" {
		t.Fatalf("%+v", r)
	}
}

func TestAnNpmGlobalInstallIsUpdatedByTheNpmOfItsOwnPrefix(t *testing.T) {
	prefix := t.TempDir()
	real := filepath.Join(prefix, "lib", "node_modules", "@x", "cli", "bin", "xcli.js")
	standIn(t, real, "", "", 0)
	if err := os.MkdirAll(filepath.Join(prefix, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(prefix, "bin", "xcli")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(prefix, "bin", "npm"), "#!/bin/sh\necho 2.5.0 > "+real+".version\n")
	r := Update(context.Background(), tool, link, "/nowhere", nil)
	if r.Failed || r.After != "2.5.0" || !strings.HasSuffix(r.Command, " install -g --prefix "+resolvedPrefix(prefix)+" @x/cli@latest") || !strings.HasPrefix(r.Command, resolvedPrefix(prefix)+"/bin/npm ") {
		t.Fatalf("%+v", r)
	}
}

// A person who set npm's global folder has the tool there and npm elsewhere: the npm on PATH installs into that folder, with its own folder
// first on PATH so it finds its node.
func TestAnNpmGlobalFolderWithNoNpmInItIsUpdatedByTheNpmOnPath(t *testing.T) {
	prefix, elsewhere := t.TempDir(), t.TempDir()
	real := filepath.Join(prefix, "lib", "node_modules", "@x", "cli", "bin", "xcli.js")
	standIn(t, real, "", "", 0)
	if err := os.MkdirAll(filepath.Join(prefix, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(prefix, "bin", "xcli")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	// the stand-in npm writes the version only when it was told the folder and its own folder leads PATH
	write(t, filepath.Join(elsewhere, "npm"), "#!/bin/sh\ncase \"$PATH\" in \""+elsewhere+":\"*) ;; *) exit 1;; esac\n[ \"$3\" = --prefix ] && echo 2.5.0 > "+real+".version\n")
	t.Setenv("PATH", elsewhere+string(os.PathListSeparator)+os.Getenv("PATH"))
	r := Update(context.Background(), tool, link, "/nowhere", nil)
	if r.Failed || r.After != "2.5.0" || r.Command != filepath.Join(elsewhere, "npm")+" install -g --prefix "+resolvedPrefix(prefix)+" @x/cli@latest" {
		t.Fatalf("%+v", r)
	}
	t.Setenv("PATH", t.TempDir())
	if r := Update(context.Background(), tool, link, "/nowhere", nil); !r.Failed || r.Command != "" {
		t.Fatalf("no npm at all: %+v", r)
	}
}

func resolvedPrefix(prefix string) string {
	resolved, _ := filepath.EvalSymlinks(prefix)
	return resolved
}

func TestAWayItDoesNotKnowIsNotUpdatedFromHere(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "xcli")
	standIn(t, bin, "9.9.9", "", 0)
	r := Update(context.Background(), tool, bin, "/nowhere", nil)
	if !r.Failed || r.Command != "" || r.After != "" && r.After != r.Before {
		t.Fatalf("%+v", r)
	}
	if v, _ := os.ReadFile(bin + ".version"); strings.TrimSpace(string(v)) != "1.0.0" {
		t.Fatal("an install of an unknown way was run")
	}
}

func TestAnUpdateThatAsksForAPasswordSaysSo(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin", "xcli")
	standIn(t, bin, "", "sudo: a password is required", 1)
	if r := Update(context.Background(), tool, bin, home, nil); !r.Failed || r.Reason != "Needs a password" || !strings.Contains(r.Output, "password") {
		t.Fatalf("%+v", r)
	}
}

func TestTheOutputOfAnUpdateIsCleanedAndCutFromTheTop(t *testing.T) {
	var lines []string
	for i := 0; i < 40; i++ {
		lines = append(lines, "line "+itoa(i%10))
	}
	lines = append(lines, "\x1b[31mmail me at a.person@example.com\x1b[0m", "Authorization: Bearer "+strings.Repeat("a", 16), "token="+strings.Repeat("b", 12), "key sk-"+strings.Repeat("c", 36))
	out := Clean(strings.Join(lines, "\n"))
	for _, secret := range []string{"a.person@example.com", strings.Repeat("a", 16), strings.Repeat("b", 12), "sk-" + strings.Repeat("c", 8), "\x1b"} {
		if strings.Contains(out, secret) {
			t.Fatalf("%q reached the output: %q", secret, out)
		}
	}
	if got := strings.Count(out, "\n") + 1; got != OutputLines {
		t.Fatalf("%d lines, want %d", got, OutputLines)
	}
	if !strings.HasSuffix(out, "[secret]") {
		t.Fatalf("the end of the output was cut, not the top: %q", out)
	}
	if long := Clean(strings.Repeat("word ", 2000)); len(long) > OutputBytes {
		t.Fatalf("%d bytes", len(long))
	}
}

// Claude's own installer leaves a link in ~/.local/bin to a version's folder, which resolves on to a bundle under ~/.local/share: that is
// its own install, and the command shown is the link's path, not the version's folder an update replaces. A link into pnpm, or a copy
// built by hand, is not.
func TestAnInstallersLinkIsItsOwnAndAnotherLinkIsNot(t *testing.T) {
	home := t.TempDir()
	claude := agent.Tool{Vendor: "claude", Command: "claude", InstallDirs: []string{".claude/local"}, DataDirs: []string{".local/share/claude"}, Update: []string{"update"}}
	bundle := filepath.Join(home, ".local", "share", "claude", "versions", "bundles", "1.0.0", "claude")
	standIn(t, bundle, "2.0.0", "done", 0)
	version := filepath.Join(home, ".local", "share", "claude", "versions", "1.0.0")
	if err := os.Symlink(bundle, version); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, ".local", "bin", "claude")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(version, link); err != nil {
		t.Fatal(err)
	}
	r := Update(context.Background(), claude, link, home, nil)
	if r.Failed || r.Command != link+" update" || r.After != "2.0.0" {
		t.Fatalf("an installer's own link: %+v", r)
	}
	other := filepath.Join(t.TempDir(), "pnpm", "claude")
	standIn(t, other, "9.9.9", "", 0)
	pnpm := filepath.Join(home, ".local", "bin", "claude-pnpm")
	if err := os.Symlink(other, pnpm); err != nil {
		t.Fatal(err)
	}
	if s := WayOf(pnpm, home, claude); s.Way != Unknown {
		t.Fatalf("a link in the installer's folder to another install: %+v", s)
	}
}

// An update whose children outlive it and hold its output open ends at the limit, whole, and says it took too long.
func TestAnUpdateIsEndedAtTheLimitWithItsChildren(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin", "xcli")
	standIn(t, bin, "", "", 0)
	write(t, bin, "#!/bin/sh\ncase \"$1\" in\n--version) echo 'xcli 1.0.0' ;;\nupdate) sleep 30 & sleep 30 ;;\nesac\n")
	was := Limit
	Limit = time.Second
	defer func() { Limit = was }()
	started := time.Now()
	r := Update(context.Background(), tool, bin, home, nil)
	if !r.Failed || r.Reason != "The update took too long" || time.Since(started) > 15*time.Second {
		t.Fatalf("%+v after %v", r, time.Since(started))
	}
}

// A daemon or runner may exit while a run is under way: the run's log has no name for it to leave behind.
func TestARunsLogHasNoNameWhileItRuns(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	out, err := execRun(context.Background(), []string{"/bin/sh", "-c", `echo first; ls "$TMPDIR"; echo last >&2`})
	if err != nil || out != "first\nlast\n" {
		t.Fatalf("%q, %v", out, err)
	}
}

// A daemon killed while it reads a version leaves no file: the read makes none, so it works with no temp folder at all.
func TestAVersionReadMakesNoFile(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "xcli")
	standIn(t, bin, "", "", 0)
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	if v := Version(bin); v != "1.0.0" {
		t.Fatalf("read %q", v)
	}
}

func TestCleanTakesTheUserOutOfAnAddressAndSplitsProgressFrames(t *testing.T) {
	out := Clean("fetch https://someone:" + strings.Repeat("p", 6) + "@host.example/x\n10%\r50%\r100%")
	if strings.Contains(out, "someone") || strings.Contains(out, strings.Repeat("p", 6)) {
		t.Fatalf("the credentials of an address reached the output: %q", out)
	}
	if !strings.Contains(out, "50%\n100%") {
		t.Fatalf("progress frames were joined: %q", out)
	}
}
