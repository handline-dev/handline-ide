package rulesfold

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/lessons"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
)

type canonLine struct {
	ID     int      `json:"id"`
	Source string   `json:"source"`
	Text   string   `json:"text"`
	For    []string `json:"for"`
}

type canonText struct {
	source, text string
}

func readCanon(q db.Q, agents []lessons.RuleAgent) ([]canonLine, error) {
	roster := team.NewRosterOn(q, "")
	workspaceRules := map[string]string{}
	projectRules := map[string]string{}
	var lines []canonLine
	byText := map[string]int{}
	for _, agent := range agents {
		texts, err := agentCanon(q, roster, agent, workspaceRules, projectRules)
		if err != nil {
			return nil, err
		}
		for _, text := range texts {
			for index, line := range strings.Split(text.text, "\n") {
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				at, exists := byText[line]
				if !exists {
					at = len(lines)
					byText[line] = at
					lines = append(lines, canonLine{ID: at + 1, Text: line, Source: fmt.Sprintf("%s:%d", text.source, index+1)})
				}
				if !slices.Contains(lines[at].For, agent.Key) {
					lines[at].For = append(lines[at].For, agent.Key)
				}
			}
		}
	}
	return lines, nil
}

func agentCanon(q db.Q, roster *team.Roster, agent lessons.RuleAgent, workspaceRules, projectRules map[string]string) ([]canonText, error) {
	workspace, err := db.InstructionOwner(q, agent.Key, db.PartRules)
	if err != nil {
		return nil, err
	}
	if _, loaded := workspaceRules[workspace]; !loaded {
		workspaceRules[workspace], err = db.InstructionText(q, workspace, db.PartRules)
		if err != nil {
			return nil, err
		}
	}
	base, err := team.AgentInstruction(q, agent.Key, db.PartBase)
	if err != nil {
		return nil, err
	}
	repo, err := roster.ReadRepo(agent.Key)
	if err != nil {
		return nil, err
	}
	if _, loaded := projectRules[repo]; !loaded {
		projectRules[repo] = mainAgentsFile(repo)
	}
	return []canonText{{"Workspace rules", workspaceRules[workspace]}, {agent.Name + " base", base},
		{filepath.Base(repo) + "/AGENTS.md", projectRules[repo]}}, nil
}

func mainAgentsFile(repo string) string {
	if repo == "" {
		return ""
	}
	ref := gitrun.BaseOf(repo).FullRef()
	if ref == "" {
		return ""
	}
	result := gitrun.RunTimeout(repo, 10*time.Second, "show", ref+":AGENTS.md")
	if result.RC != 0 {
		return ""
	}
	return result.Stdout
}

func coveredBy(line canonLine, scope []string, agents []lessons.RuleAgent) bool {
	if line.ID == 0 {
		return false
	}
	if len(scope) == 0 || slices.Contains(scope, "all") {
		return len(line.For) == len(agents)
	}
	for _, key := range scope {
		if !slices.Contains(line.For, key) {
			return false
		}
	}
	return true
}
