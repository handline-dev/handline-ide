package rpc

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestAnAskLabelFillsItsParamsAndDropsAGroupWhoseParamIsNotGiven(t *testing.T) {
	t.Parallel()
	const template = "Change workspace {workspace}[: rename it to {name}][; add folder {add_folder}]"
	for _, c := range []struct {
		params map[string]any
		want   string
	}{
		{map[string]any{"workspace": "shop"}, "Change workspace shop"},
		{map[string]any{"workspace": "shop", "add_folder": "/x"}, "Change workspace shop; add folder /x"},
		{map[string]any{"workspace": "shop", "name": "store", "add_folder": "/x"}, "Change workspace shop: rename it to store; add folder /x"},
		{map[string]any{"workspace": "shop", "name": ""}, "Change workspace shop"},
	} {
		if got := askLabel(template, c.params); got != c.want {
			t.Errorf("%v: %q, want %q", c.params, got, c.want)
		}
	}
	if got := askLabel("Keep a copy on {node}: {on}", map[string]any{"node": "n1", "on": true}); got != "Keep a copy on n1: true" {
		t.Errorf("%q", got)
	}
}

func TestACallAnAgentAsksForIsCheckedAgainstTheSpecsParams(t *testing.T) {
	t.Parallel()
	sp, ok := Spec("workspace.set")
	if !ok || sp.Asks == "" {
		t.Fatal("workspace.set carries x-asks")
	}
	for _, c := range []struct {
		params map[string]any
		field  string // "" for a call that passes
	}{
		{map[string]any{"workspace": "shop", "add_folder": "/x", "request_id": "r"}, ""},
		{map[string]any{"add_folder": "/x", "request_id": "r"}, "workspace"},
		{map[string]any{"workspace": "shop", "nope": 1, "request_id": "r"}, "nope"},
		{map[string]any{"workspace": json.Number("3"), "request_id": "r"}, "workspace"},
		{map[string]any{"workspace": "shop"}, "request_id"},
	} {
		err := checkAsked(sp, c.params)
		if c.field == "" {
			if err != nil {
				t.Errorf("%v: %v", c.params, err)
			}
			continue
		}
		var e *Error
		if !errors.As(err, &e) || e.Data["field"] != c.field || !strings.Contains(e.Message, c.field) {
			t.Errorf("%v: %v", c.params, err)
		}
	}
}
