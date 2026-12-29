package reads

import (
	"strings"

	"github.com/handline/handline/go/taskboard/attachments"
)

// taskImages is TaskDetail.attachments: every image still kept that a text of the task read as `task` names, each once. A client draws
// those texts itself (the brief, the evidence, an ask, a note), so it needs each picture's size before the picture arrives.
func taskImages(images *attachments.Store, task map[string]any) []any {
	var texts []string
	add := func(row map[string]any, fields ...string) {
		for _, f := range fields {
			if s, ok := row[f].(string); ok {
				texts = append(texts, s)
			}
		}
	}
	each := func(list any, fields ...string) {
		rows, _ := list.([]any)
		for _, r := range rows {
			if row, ok := r.(map[string]any); ok {
				add(row, fields...)
			}
		}
	}
	add(task, "body", "evidence")
	each(task["turns"], "ask", "evidence")
	turns, _ := task["turns"].([]any)
	for _, t := range turns {
		if turn, ok := t.(map[string]any); ok {
			each(turn["earlier"], "ask")
		}
	}
	each(task["timeline"], "text", "note")
	each(task["handoffs"], "note")
	return images.MapsWith(nil, strings.Join(texts, "\n"))
}
