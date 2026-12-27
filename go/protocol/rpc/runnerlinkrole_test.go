package rpc

import "testing"

// A runner joined by a member connects with that member's device token, so the calls a runner makes for its own agents (launch and the
// agent's files; the gate `node` keeps each to an agent placed on that runner) are open to a member, not only the owner.
func TestAMembersRunnerMayLaunchAndSendFilesOfItsOwnAgents(t *testing.T) {
	for _, name := range []string{"node.launch", "node.agent_files", "node.agent_upload"} {
		found := false
		for _, m := range specMethods {
			if m.Name == name {
				found = true
				if m.Role != "member" {
					t.Errorf("%s needs %q: a member's runner link is refused", name, m.Role)
				}
			}
		}
		if !found {
			t.Errorf("%s is not in the contract", name)
		}
	}
}
