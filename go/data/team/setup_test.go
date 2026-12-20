package team

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fakeGitHubKey has a GitHub key's shape, built in two parts so no scan of the repo takes it for one.
const fakeGitHubKey = "ghp" + "_a1B2c3D4e5F6g7H8i9J0k1L2m3N4o5P6q7R8"

// setupFixture is a person's ~/.claude, ~/.claude.json and ~/.codex holding one or more of each kind, and a Handline home whose shared
// folder already has a skill of the same name with other content.
func setupFixture(t *testing.T) (home, user string) {
	t.Helper()
	home, user = t.TempDir(), t.TempDir()
	write := func(path, text string) { t.Helper(); writeFile(t, path, text) }
	write(filepath.Join(user, ".claude", "CLAUDE.md"), "# mine\n")
	write(filepath.Join(user, ".claude", "skills", "deploy", "SKILL.md"), "deploy\n")
	write(filepath.Join(user, ".claude", "skills", "deploy", "run.sh"), "echo hi\n")
	write(filepath.Join(user, ".claude", "skills", "lint", "SKILL.md"), "lint\n")
	write(filepath.Join(user, ".claude", "commands", "review.md"), "review $ARGUMENTS\n")
	write(filepath.Join(user, ".claude", "commands", "notes.txt"), "not a command\n")
	write(filepath.Join(user, ".claude", "agents", "critic.md"), "critic\n")
	write(filepath.Join(user, ".claude", "settings.json"), `{
  "model": "opus", "theme": "dark", "env": {"FOO": "bar"}, "statusLine": {"type": "command", "command": "line.sh"},
  "permissions": {"allow": ["Bash(npm test:*)", "Read"], "deny": ["Bash(rm:*)"], "defaultMode": "plan"},
  "enabledPlugins": {"lsp@market": true, "old@market": false},
  "hooks": {"Stop": [{"hooks": [{"type": "command", "command": "/usr/local/bin/notify.sh --loud"}]}]}
}`)
	write(filepath.Join(user, ".claude.json"), `{
  "oauthAccount": {"emailAddress": "person@example.com"},
  "projects": {"/x": {"mcpServers": {"project-only": {"command": "p"}}}},
  "mcpServers": {
    "github": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-github"], "env": {"GITHUB_PERSONAL_ACCESS_TOKEN": "`+fakeGitHubKey+`"}},
    "files": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem", "/tmp"]}
  }
}`)
	write(filepath.Join(user, ".codex", "AGENTS.md"), "# codex mine\n")
	write(filepath.Join(user, ".codex", "skills", "lint", "SKILL.md"), "lint\n")
	write(filepath.Join(user, ".codex", "skills", ".system", "x", "SKILL.md"), "built in\n")
	write(filepath.Join(user, ".codex", "prompts", "fix.md"), "fix it\n")
	write(filepath.Join(user, ".codex", "config.toml"), `model = "gpt-5"
[mcp_servers.linear]
url = "https://mcp.linear.app/sse"
bearer_token_env_var = "LINEAR_API_KEY"

[mcp_servers.off]
command = "x"
enabled = false
`)
	write(filepath.Join(home, "shared", ".claude", "skills", "lint", "SKILL.md"), "Handline's own lint\n")
	return home, user
}

func kindsByName(kinds []SetupKind) map[string]SetupKind {
	out := map[string]SetupKind{}
	for _, k := range kinds {
		out[k.Kind] = k
	}
	return out
}

func item(t *testing.T, k SetupKind, name string) SetupItem {
	t.Helper()
	for _, it := range k.Items {
		if it.Name == name {
			return it
		}
	}
	t.Fatalf("%s has no %q: %+v", k.Kind, name, k.Items)
	return SetupItem{}
}

// snapshot is every path under root with its content and mode, to show nothing there changed.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		st, _ := os.Lstat(p)
		b, _ := os.ReadFile(p)
		out[p] = st.Mode().String() + st.ModTime().String() + string(b)
		return nil
	})
	return out
}

func TestScanSetupListsEachKindWithCountsAndKeepsKeysAndHooksUnticked(t *testing.T) {
	home, user := setupFixture(t)
	kinds, err := ScanSetup(home, user)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, k := range kinds {
		order = append(order, k.Kind)
	}
	if want := setupKinds; !reflect.DeepEqual(order, want) {
		t.Fatalf("kinds %v, want %v", order, want)
	}
	by := kindsByName(kinds)
	counts := map[string]int{}
	for _, k := range kinds {
		counts[k.Kind] = k.Count
	}
	want := map[string]int{SetupInstructions: 2, SetupSkills: 1, SetupCommands: 2, SetupSubagents: 1, SetupPlugins: 1,
		SetupPermissions: 3, SetupMCPServers: 3, SetupHooks: 1}
	if !reflect.DeepEqual(counts, want) {
		t.Fatalf("counts %v, want %v", counts, want)
	}
	if lint := item(t, by[SetupSkills], "lint"); !lint.SameName || lint.Ticked || len(by[SetupSkills].Items) != 2 {
		t.Fatalf("a skill the shared folder has is skipped, once: %+v", by[SetupSkills].Items)
	}
	if gh := item(t, by[SetupMCPServers], "github"); !gh.NeedsKey || gh.Ticked || !reflect.DeepEqual(gh.Keys, []string{"GITHUB_PERSONAL_ACCESS_TOKEN"}) {
		t.Fatalf("github %+v", gh)
	}
	if lin := item(t, by[SetupMCPServers], "linear"); !lin.NeedsKey || lin.Ticked || lin.From != "codex" || !reflect.DeepEqual(lin.Keys, []string{"LINEAR_API_KEY"}) {
		t.Fatalf("linear %+v", lin)
	}
	if files := item(t, by[SetupMCPServers], "files"); files.NeedsKey || !files.Ticked || files.Detail != "npx" {
		t.Fatalf("files %+v", files)
	}
	if hook := item(t, by[SetupHooks], "notify.sh"); hook.Ticked || hook.Detail != "Stop" {
		t.Fatalf("hook %+v", hook)
	}
	for _, k := range kinds {
		for _, it := range k.Items {
			if strings.Contains(it.ID+it.Name+it.Detail, "ghp_") {
				t.Fatalf("a key reached the scan: %+v", it)
			}
		}
	}
}

func TestBringSetupCopiesWhatIsPickedWithoutKeysAndWritesNothingInThePersonsFolders(t *testing.T) {
	home, user := setupFixture(t)
	before := snapshot(t, user)
	kinds, err := ScanSetup(home, user)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, k := range kinds {
		for _, it := range k.Items {
			if it.Ticked || it.Name == "github" || it.Name == "lint" {
				ids = append(ids, it.ID)
			}
		}
	}
	brought, keys, err := BringSetup(home, user, ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(brought) != len(ids)-1 || !reflect.DeepEqual(keys, []string{"GITHUB_PERSONAL_ACCESS_TOKEN"}) {
		t.Fatalf("brought %v keys %v", brought, keys)
	}
	if !reflect.DeepEqual(snapshot(t, user), before) {
		t.Fatal("something under the person's home changed")
	}
	shared := filepath.Join(home, "shared")
	for _, p := range []string{".claude/CLAUDE.md", ".codex/AGENTS.md", ".claude/skills/deploy/run.sh", ".claude/commands/review.md",
		".claude/commands/fix.md", ".claude/agents/critic.md"} {
		if _, err := os.Stat(filepath.Join(shared, p)); err != nil {
			t.Fatalf("%s not brought: %v", p, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(shared, ".claude", "skills", "lint", "SKILL.md")); string(b) != "Handline's own lint\n" {
		t.Fatalf("a same-name skill replaced Handline's: %q", b)
	}
	settings, _ := os.ReadFile(filepath.Join(shared, ".claude", "settings.json"))
	for _, want := range []string{`"Bash(npm test:*)"`, `"Bash(rm:*)"`, `"lsp@market": true`} {
		if !strings.Contains(string(settings), want) {
			t.Fatalf("settings lack %s: %s", want, settings)
		}
	}
	for _, never := range []string{"opus", "dark", "FOO", "line.sh", "defaultMode", "old@market", "notify.sh"} {
		if strings.Contains(string(settings), never) {
			t.Fatalf("settings got %s: %s", never, settings)
		}
	}
	mcp, _ := os.ReadFile(filepath.Join(shared, "mcp.json"))
	if strings.Contains(string(mcp), "ghp_") || !strings.Contains(string(mcp), `"GITHUB_PERSONAL_ACCESS_TOKEN": "${GITHUB_PERSONAL_ACCESS_TOKEN}"`) ||
		strings.Contains(string(mcp), "project-only") || strings.Contains(string(mcp), "linear") {
		t.Fatalf("mcp.json %s", mcp)
	}

	again, err := ScanSetup(home, user)
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, k := range again {
		for _, it := range k.Items {
			left = append(left, it.Name)
		}
	}
	if want := []string{"linear", "notify.sh"}; !reflect.DeepEqual(left, want) {
		t.Fatalf("a scan after the bring shows %v, want only what is new or skipped %v", left, want)
	}
}

func TestScanSetupIsEmptyWhenThereIsNothingToBring(t *testing.T) {
	kinds, err := ScanSetup(t.TempDir(), t.TempDir())
	if err != nil || len(kinds) != 0 {
		t.Fatalf("%v %v", kinds, err)
	}
}

func TestStripKeysPutsAReferenceInEachKeysPlace(t *testing.T) {
	for _, c := range []struct{ in, out, keys string }{
		{`{"command":"x","args":["--api-key=` + fakeGitHubKey + `","--port","3000"]}`, `{"command":"x","args":["--api-key=${S_API_KEY}","--port","3000"]}`, "S_API_KEY"},
		{`{"command":"x","args":["--token","` + fakeGitHubKey + `"]}`, `{"command":"x","args":["--token","${S_TOKEN}"]}`, "S_TOKEN"},
		{`{"url":"https://h.example/mcp?key=abc&x=1","headers":{"Authorization":"Bearer ` + fakeGitHubKey + `"}}`,
			`{"url":"https://h.example/mcp?key=${S_KEY}&x=1","headers":{"Authorization":"Bearer ${S_TOKEN}"}}`, "S_TOKEN S_KEY"},
		{`{"command":"x","env":{"API_KEY":"${API_KEY}","HOME_DIR":"/tmp/a"}}`, `{"command":"x","env":{"API_KEY":"${API_KEY}","HOME_DIR":"/tmp/a"}}`, "API_KEY"},
		{`{"command":"x","args":["-y","@scope/server-name","/srv/projects"]}`, `{"command":"x","args":["-y","@scope/server-name","/srv/projects"]}`, ""},
		{`{"command":"npx","args":["mcp-remote","https://h.example/sse","--header","Authorization: Bearer ` + fakeGitHubKey + `"]}`,
			`{"command":"npx","args":["mcp-remote","https://h.example/sse","--header","Authorization: Bearer ${S_TOKEN}"]}`, "S_TOKEN"},
		{`{"command":"x","args":["postgresql://admin:hunter2pass@db.internal:5432/prod"],"env":{"DATABASE_URL":"postgres://u:pw1@h/db"}}`, // local-ref-ok: an address with a made-up password
			`{"command":"x","args":["postgresql://admin:${S_PASSWORD_2}@db.internal:5432/prod"],"env":{"DATABASE_URL":"postgres://u:${S_PASSWORD}@h/db"}}`,
			"S_PASSWORD S_PASSWORD_2"},
		{`{"command":"docker","args":["run","-e","GITHUB_TOKEN=` + fakeGitHubKey + `","img"]}`,
			`{"command":"docker","args":["run","-e","GITHUB_TOKEN=${GITHUB_TOKEN}","img"]}`, "GITHUB_TOKEN"},
		{`{"command":"sh","args":["-c","GITHUB_TOKEN=` + fakeGitHubKey + ` npx server"]}`,
			`{"command":"sh","args":["-c","GITHUB_TOKEN=${GITHUB_TOKEN} npx server"]}`, "GITHUB_TOKEN"},
	} {
		v, err := decodeOrdered(c.in)
		if err != nil {
			t.Fatal(err)
		}
		keys := stripKeys("s", v.(*jobj))
		if got := encodeCompact(v); got != c.out || strings.Join(keys, " ") != c.keys {
			t.Errorf("%s\n got %s %v\nwant %s %s", c.in, got, keys, c.out, c.keys)
		}
	}
}

func TestAHookKeepsItsShapeWithItsKeyTakenOut(t *testing.T) {
	entry := newJobj()
	entry.set("type", "command")
	fd, command := hookFound("Stop", "", entry, `API_TOKEN=`+fakeGitHubKey+` ~/bin/check.sh && curl -H "Authorization: Bearer `+fakeGitHubKey+`" https://x`)
	if want := `API_TOKEN=${API_TOKEN} ~/bin/check.sh && curl -H "Authorization: Bearer ${HOOK_STOP_TOKEN}" https://x`; command != want {
		t.Fatalf("got %s\nwant %s", command, want)
	}
	if fd.item.Name != "check.sh" || !fd.item.NeedsKey || strings.Contains(fd.item.ID, "ghp") {
		t.Fatalf("%+v", fd.item)
	}
	if hasKey("Bash(npm test:*)") || !hasKey(`Bash(curl -H "Authorization: Bearer `+fakeGitHubKey+`" x)`) {
		t.Fatal("a rule with a key in it is told from one without")
	}
}
