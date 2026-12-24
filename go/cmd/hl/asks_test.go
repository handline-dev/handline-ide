package main

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestASettingCallPrintsDoneOrTheCardItBecame(t *testing.T) {
	r := newRig(t)
	root, _ := filepath.EvalSymlinks(r.root)
	calls := r.daemon(map[string]string{
		"workspace.set":  `{"accepted":false,"proposal":"1f","said":"Waiting for the owner: Add folder /x to workspace shop"}`,
		"device.revoke":  `{"accepted":true,"said":"device d1 revoked"}`,
		"lesson.remove":  `{"accepted":true,"said":"lesson 12 removed"}`,
		"data.keep_copy": `{"accepted":true,"said":"copy kept"}`,
		"daemon.resume":  `{"accepted":true,"said":"daemon resumed"}`,
	})
	for _, c := range []struct {
		args []string
		out  string
	}{
		{[]string{"workspace", "add-folder", "shop", "sub"}, "Waiting for the owner: Add folder /x to workspace shop (card 1f)\n"},
		{[]string{"device", "revoke", "d1"}, "Done: device d1 revoked\n"},
		{[]string{"lesson", "remove", "12"}, "Done: lesson 12 removed\n"},
		{[]string{"data", "keep-copy", "n1", "on"}, "Done: copy kept\n"},
		{[]string{"daemon", "resume"}, "Done: daemon resumed\n"},
	} {
		if out, errs, code := r.run(asAgent, c.args...); code != 0 || errs != "" || out != c.out {
			t.Errorf("%v: %d %q %q", c.args, code, out, errs)
		}
	}
	want := []string{
		`workspace.set {"add_folder":"` + filepath.Join(root, "sub") + `","workspace":"shop"}`,
		`device.revoke {"device":"d1"}`,
		`lesson.remove {"id":12}`,
		`data.keep_copy {"node":"n1","on":true}`,
		`daemon.resume {}`,
	}
	if got := sent(calls()); !reflect.DeepEqual(got, want) {
		t.Errorf("calls\n got  %v\n want %v", got, want)
	}
}

func TestASettingCallWithWrongArgumentsSaysItsForm(t *testing.T) {
	r := newRig(t)
	r.daemon(nil)
	for _, c := range [][]string{{"workspace", "add-folder", "shop"}, {"lesson", "remove", "x"}, {"data", "keep-copy", "n1", "maybe"}, {"github", "disconnect", "me"}} {
		if _, errs, code := r.run(asAgent, c...); code != 2 || !strings.Contains(errs, "usage: hl "+c[0]+" "+c[1]) {
			t.Errorf("%v: %d %q", c, code, errs)
		}
	}
}

func TestAWrongVerbNamesTheRightOnesForItsNoun(t *testing.T) {
	r := newRig(t)
	r.daemon(nil)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"workspace", "addfolder", "shop", "x"}, "did you mean: hl workspace add-folder <workspace> <path>"},
		{[]string{"person", "delete", "p3"}, "settings you can ask for: hl person invite"},
		{[]string{"daemon", "stop"}, "hl daemon pause"},
		{[]string{"device", "revok", "d1"}, "did you mean: hl device revoke <device>"},
	} {
		if _, errs, code := r.run(asAgent, c.args...); code != 2 || !strings.Contains(errs, c.want) {
			t.Errorf("%v: %d %q", c.args, code, errs)
		}
	}
}

func TestProposingAnExistingWorkspaceNamesTheAddFolderCall(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"workspaces.list": `{"workspaces":[{"key":"w1","name":"shop"}]}`})
	out, _, code := r.run(asAgent, "propose", "workspace", "shop", "--member", "sea", "--repo", "/x", "--why", "more code")
	if code != 1 || !strings.Contains(out, "hl workspace add-folder shop <path>") {
		t.Errorf("%d %q", code, out)
	}
	if got := sent(calls()); len(got) != 1 || !strings.HasPrefix(got[0], "workspaces.list") {
		t.Errorf("a proposal was sent for an existing workspace: %v", got)
	}
}
