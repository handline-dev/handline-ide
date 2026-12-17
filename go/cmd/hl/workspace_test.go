package main

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestWorkspaceNewRenameDeleteCallTheOwnersMethods(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"workspace.create": `{"accepted":true,"operation":"op1"}`,
		"workspace.set": `{"accepted":true,"said":"workspace shop is store"}`, "workspace.delete": `{"accepted":true,"said":"workspace store deleted"}`})
	root, _ := filepath.EvalSymlinks(r.root)
	for _, c := range []struct {
		args []string
		out  string
	}{
		{[]string{"workspace", "new", "shop", "--folder", "sub"}, "workspace shop: making it on the git checkout of " + filepath.Join(root, "sub") + " and starting its lead (operation op1)\n"},
		{[]string{"workspace", "new", "here"}, "workspace here: making it on the git checkout of " + root + " and starting its lead (operation op1)\n"},
		{[]string{"workspace", "rename", "shop", "--to", "store"}, "workspace shop is store"},
		{[]string{"workspace", "delete", "store", "--worktree", "save"}, "workspace store deleted"},
	} {
		if out, errs, code := r.run(nil, c.args...); code != 0 || errs != "" || !strings.HasPrefix(out, c.out) {
			t.Errorf("%v: %d %q %q", c.args, code, out, errs)
		}
	}
	if _, errs, code := r.run(nil, "workspace", "new"); code != 0 || errs != "" {
		t.Errorf("workspace new with no name, for the daemon to name from the folder: %d %q", code, errs)
	}
	for _, args := range [][]string{{"workspace"}, {"workspace", "new", "a", "b"}, {"workspace", "rename", "shop"}, {"workspace", "rename", "shop", "--to", ""},
		{"workspace", "delete", "a", "--worktree", "keep"}, {"workspace", "move", "a"}} {
		if _, errs, code := r.run(nil, args...); code != 2 || !strings.Contains(errs, "arguments not understood") {
			t.Errorf("%v: %d %q", args, code, errs)
		}
	}
	for _, args := range [][]string{{"workspace", "delete", "store"}, {"workspace", "new"}} {
		if out, _, code := r.run(asAgent, args...); code != 1 || !strings.Contains(out, "hl propose workspace") {
			t.Errorf("%v: an agent is not pointed to a proposal: %d %q", args, code, out)
		}
	}
	want := []string{
		`workspace.create {"folder":"` + filepath.Join(root, "sub") + `","name":"shop"}`,
		`workspace.create {"folder":"` + root + `","name":"here"}`,
		`workspace.set {"name":"store","workspace":"shop"}`,
		`workspace.delete {"workspace":"store","worktree":"save"}`,
		`workspace.create {"folder":"` + root + `"}`,
	}
	if got := sent(calls()); !reflect.DeepEqual(got, want) {
		t.Errorf("calls\n got  %v\n want %v", got, want)
	}
}

func TestAWorkspaceCallTheDaemonRefusesSaysWhyAndFails(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{"workspace.set": "error:an agent of shop has a session running"})
	if out, _, code := r.run(nil, "workspace", "rename", "shop", "--to", "store"); code != 1 || !strings.Contains(out, "session running") {
		t.Errorf("%d %q", code, out)
	}
}
