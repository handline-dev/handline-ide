package protected

import "encoding/json"

const proposalContextNS = "proposal-context"

// ProposalContext identifies the historical instruction versions used by a decided proposal's diff.
type ProposalContext struct {
	Subject  string                   `json:"subject"`
	State    string                   `json:"state"`
	Versions map[int]map[string]int64 `json:"versions"`
}

func (s *Store) PutProposalContext(id string, previous ProposalContext) error {
	raw, err := json.Marshal(previous)
	if err != nil {
		return err
	}
	return s.Put(proposalContextNS, id, string(raw))
}

func (s *Store) ProposalContext(id, subject, state string) map[int]map[string]int64 {
	raw, ok := s.Get(proposalContextNS, id)
	if !ok {
		return nil
	}
	var previous ProposalContext
	if json.Unmarshal([]byte(raw), &previous) != nil || previous.Subject != subject || previous.State != state {
		return nil
	}
	return previous.Versions
}
