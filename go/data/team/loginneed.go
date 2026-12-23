package team

// LoginNeed names the machine and tool, with the accounts whose login could let work start there.
type LoginNeed struct {
	Machine  string   `json:"machine"`
	Vendor   string   `json:"vendor"`
	Accounts []string `json:"accounts"`
	// ToolMissing is set when the machine lacks the tool itself, so a login cannot help before the tool is installed.
	ToolMissing bool `json:"tool_missing,omitempty"`
}
