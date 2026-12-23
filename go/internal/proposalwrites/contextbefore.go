package proposalwrites

import (
	"context"
	"database/sql"
	"slices"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
)

type decisionReader struct{ *sql.Conn }

func (reader decisionReader) QueryRow(query string, args ...any) *sql.Row {
	// Forwards the text of a caller whose own call the lint already checked.
	return reader.QueryRowContext(context.Background(), query, args...) //nolint:gocritic
}

func (reader decisionReader) Query(query string, args ...any) (*sql.Rows, error) {
	return reader.QueryContext(context.Background(), query, args...) //nolint:gocritic
}

// instructionVersionID identifies the version in force; zero records that there is none.
func instructionVersionID(q interface{ QueryRow(string, ...any) *sql.Row }, owner, part string) (int64, error) {
	version, err := db.CurrentInstruction(q, owner, part)
	if err != nil || version == nil {
		return 0, err
	}
	return version.ID, nil
}

func (p *Prop) rememberRejectedInstructions(q decisionReader) {
	p.previous = make(map[int]map[string]int64)
	for index, item := range stepsOf(p) {
		if item.kind() != "context" {
			continue
		}
		key, err := paths.AgentKeyIn(q, item.str("agent"))
		if err != nil || key == "" {
			continue
		}
		versions := make(map[string]int64)
		for _, pair := range item.setPairs() {
			part := pair[0]
			if !slices.Contains(team.InstructionParts, part) {
				continue
			}
			owner, err := db.InstructionOwner(q, key, part)
			if err == nil {
				if id, err := instructionVersionID(q, owner, part); err == nil {
					versions[part] = id
				}
			}
		}
		if len(versions) != 0 {
			p.previous[index] = versions
		}
	}
}

func (e *Env) keepProposalContext(p *Prop, state string) {
	if len(p.previous) == 0 {
		return
	}
	context := protected.ProposalContext{Subject: p.subject(), State: state, Versions: p.previous}
	if err := protected.New(e.Home).PutProposalContext(p.id(), context); err != nil {
		e.logf("  proposal: %s: could not keep previous instruction versions: %v", p.id(), err)
	}
}
