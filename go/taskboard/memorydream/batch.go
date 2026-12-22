package memorydream

import (
	"maps"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/handline/handline/go/data/db"
)

var taskCitation = regexp.MustCompile(`\bT([1-9][0-9]*)\b`)

func (daily *Daily) pick(home *os.Root, candidate candidate, inputs []material) (batch, error) {
	if eligible, err := belongsTo(daily.DB, candidate.agent, candidate.person); err != nil || !eligible {
		return batch{}, err
	}
	role, canon, err := daily.Context(candidate.agent)
	if err != nil {
		return batch{}, err
	}
	release, err := daily.Idle(candidate.agent)
	if err != nil || release == nil {
		return batch{}, err
	}
	defer release()
	root, err := agentMemory(home, candidate.agent)
	if err != nil {
		return batch{}, err
	}
	defer root.Close()
	current, err := scan(root)
	if err != nil || current.stamp != candidate.before.stamp {
		return batch{}, err
	}
	input := material{Agent: candidate.agent, Role: role, Canon: canon, Tasks: map[string]string{}, Files: []topic{}}
	if !fits(inputs, input) {
		return batch{}, nil
	}
	offset := candidate.offset
	if offset < 0 || offset > len(current.files) {
		offset = 0
	}
	if len(inputs) != 0 && offset != 0 {
		return batch{}, nil
	}
	next := offset
	index := map[string]string{}
	for _, line := range strings.Split(current.index, "\n") {
		if parts := indexLine.FindStringSubmatch(line); parts != nil {
			index[parts[2]] = line
		}
	}
	for _, file := range current.files[offset:] {
		entry, err := loadTopic(root, file)
		if err != nil {
			return batch{}, err
		}
		trial := input
		if line := index[file.name]; line != "" {
			trial.Index += line + "\n"
		}
		trial.Files = append(input.Files, entry)
		trial.Tasks = maps.Clone(input.Tasks)
		if err := daily.addTaskStates(trial.Tasks, entry.Meta+"\n"+entry.Body); err != nil {
			return batch{}, err
		}
		if !fits(inputs, trial) {
			if len(inputs) != 0 {
				return batch{}, nil
			}
			if len(input.Files) != 0 {
				break
			}
			// A topic too large even on its own remains in the index but cannot be rewritten.
			trial.Files = []topic{{Name: file.name, ReadOnly: true}}
			trial.Tasks = input.Tasks
			if !fits(inputs, trial) {
				trial.Index = input.Index
			}
			if !fits(inputs, trial) {
				return batch{}, nil
			}
		}
		input = trial
		next++
	}
	whole := input
	whole.Index = current.index
	if len(input.Files) == len(current.files) && fits(inputs, whole) {
		input = whole
	}
	return batch{candidate: candidate, input: input, next: next}, nil
}

func loadTopic(root *os.Root, file source) (topic, error) {
	if file.size >= budget {
		return topic{Name: file.name, ReadOnly: true}, nil
	}
	contents, err := read(root, file.name, budget)
	if !utf8.ValidString(contents) {
		return topic{Name: file.name, ReadOnly: true}, err
	}
	return split(file.name, contents), err
}

func fits(inputs []material, input material) bool {
	message, err := promptFor(append(inputs, input))
	return err == nil && len(message) <= budget
}

func (daily *Daily) addTaskStates(tasks map[string]string, contents string) error {
	for _, match := range taskCitation.FindAllStringSubmatch(contents, -1) {
		if _, known := tasks[match[0]]; known {
			continue
		}
		id, err := strconv.ParseInt(match[1], 10, 64)
		if err != nil {
			continue
		}
		task, err := db.GetTask(daily.DB, id)
		if err != nil {
			return err
		}
		state := "missing"
		if task != nil {
			state, err = db.TaskState(daily.DB, task)
			if err != nil {
				return err
			}
		}
		tasks[match[0]] = state
	}
	return nil
}
