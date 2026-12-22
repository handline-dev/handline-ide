package memorydream

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/handline/handline/go/kit/yamlcompat"
)

const budget = 128 << 10

//go:embed prompt.md
var prompt string

//go:embed schema.json
var schema string

type material struct {
	Agent string            `json:"agent"`
	Role  string            `json:"role"`
	Canon string            `json:"canon"`
	Index string            `json:"index"`
	Tasks map[string]string `json:"tasks"`
	Files []topic           `json:"files"`
}

type topic struct {
	Name     string `json:"name"`
	Meta     string `json:"frontmatter"`
	Body     string `json:"body"`
	ReadOnly bool   `json:"read_only,omitempty"`
}

func split(name, contents string) topic {
	file := topic{Name: name, Body: contents}
	if rest, ok := strings.CutPrefix(contents, "---\n"); ok {
		if meta, body, ok := strings.Cut(rest, "\n---\n"); ok {
			file.Meta, file.Body = meta, body
		}
	}
	return file
}

// ownerFact also protects unclassified files. A rewrite keeps the original frontmatter.
func (file topic) ownerFact() bool {
	value, err := yamlcompat.Parse(file.Meta)
	if err != nil {
		return true
	}
	meta, _ := value.(map[string]any)
	kind, _ := meta["type"].(string)
	if nested, ok := meta["metadata"].(map[string]any); ok && kind == "" {
		kind, _ = nested["type"].(string)
	}
	return kind != "project" && kind != "reference"
}

type plan struct {
	Agent   string   `json:"agent"`
	Index   string   `json:"index"`
	Actions []action `json:"actions"`
}

type action struct {
	File      string `json:"file"`
	Operation string `json:"operation"`
	Target    string `json:"target"`
	Body      string `json:"body"`
	Reason    string `json:"reason"`
	Evidence  string `json:"evidence"`
}

type changes struct {
	index    string
	rewrites map[string]string
	archive  []string
}

var indexLine = regexp.MustCompile(`^- \[([^\[\]]+)\]\(([^()]+)\) — (.+)$`)

func validate(input material, previous snapshot, output plan) (changes, error) {
	if len(input.Files) != len(output.Actions) {
		return changes{}, errors.New("memory plan did not cover every file")
	}
	files, actions := map[string]topic{}, map[string]action{}
	for _, file := range input.Files {
		files[file.Name] = file
	}
	for _, action := range output.Actions {
		if _, ok := files[action.File]; !ok || actions[action.File].File != "" {
			return changes{}, errors.New("memory plan repeated or named an unknown file")
		}
		if !singleLine(action.Reason) || !singleLine(action.Evidence) {
			return changes{}, errors.New("memory plan must give a reason and evidence for every file")
		}
		actions[action.File] = action
	}
	result := changes{rewrites: map[string]string{}}
	for _, file := range input.Files {
		action := actions[file.Name]
		if file.ReadOnly && action.Operation != "keep" {
			return changes{}, fmt.Errorf("cannot change the oversized topic %s", file.Name)
		}
		switch action.Operation {
		case "keep":
		case "rewrite":
			if strings.TrimSpace(action.Body) == "" ||
				(file.ownerFact() && !bodyIn(file.Body, action.Body, input.Canon)) {
				return changes{}, fmt.Errorf("rewrite loses the body of %s", file.Name)
			}
			if action.Body != file.Body {
				body := action.Body
				if file.Meta != "" {
					body = "---\n" + file.Meta + "\n---\n" + body
				}
				result.rewrites[file.Name] = body
			}
		case "merge-into":
			target := actions[action.Target]
			if action.Target == file.Name || target.Operation != "rewrite" {
				return changes{}, fmt.Errorf("merge has no rewritten target for %s", file.Name)
			}
			if file.ownerFact() && (!files[action.Target].ownerFact() || !bodyIn(file.Body, target.Body, input.Canon)) {
				return changes{}, fmt.Errorf("merge loses owner facts in %s", file.Name)
			}
			result.archive = append(result.archive, file.Name)
		case "archive":
			if file.ownerFact() && !bodyIn(file.Body, input.Canon) {
				return changes{}, fmt.Errorf("cannot archive owner facts in %s", file.Name)
			}
			result.archive = append(result.archive, file.Name)
		default:
			return changes{}, errors.New("memory plan has an unknown action")
		}
	}
	index, err := checkedIndex(previous, actions, output.Index)
	if err != nil {
		return changes{}, err
	}
	result.index = index
	return result, nil
}

func singleLine(value string) bool {
	return strings.TrimSpace(value) != "" && !strings.ContainsAny(value, "\r\n")
}

func bodyIn(body string, texts ...string) bool {
	known := map[string]bool{}
	for _, text := range texts {
		for _, line := range strings.Split(text, "\n") {
			known[strings.TrimSpace(line)] = true
		}
	}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !known[line] {
			return false
		}
	}
	return true
}

func checkedIndex(previous snapshot, actions map[string]action, proposed string) (string, error) {
	lines := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(proposed), "\n") {
		if line == "" {
			continue
		}
		parts := indexLine.FindStringSubmatch(line)
		if parts == nil || utf8.RuneCountInString(parts[3]) > 150 || strings.Contains(parts[3], "](") {
			return "", errors.New("memory index needs one link and a hook of up to 150 characters per line")
		}
		name := parts[2]
		if (actions[name].Operation != "keep" && actions[name].Operation != "rewrite") || lines[name] != "" {
			return "", errors.New("memory index repeated a link or linked to a file outside the retained batch")
		}
		lines[name] = line
	}
	for _, line := range strings.Split(previous.index, "\n") {
		if parts := indexLine.FindStringSubmatch(line); parts != nil && actions[parts[2]].File == "" {
			lines[parts[2]] = line
		}
	}
	var index strings.Builder
	for _, file := range previous.files {
		name := file.name
		switch actions[name].Operation {
		case "archive", "merge-into":
			continue
		case "keep", "rewrite":
			if lines[name] == "" {
				return "", errors.New("memory index omitted a retained file")
			}
		}
		line := lines[name]
		if line == "" {
			line = fmt.Sprintf("- [%s](%s) — Memory topic", strings.TrimSuffix(path.Base(name), ".md"), name)
		}
		index.WriteString(line + "\n")
	}
	return index.String(), nil
}

func promptFor(folders []material) (string, error) {
	data, err := json.Marshal(folders)
	return prompt + "\n" + string(data), err
}
