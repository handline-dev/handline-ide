package team

// LoginNeed names the machine and tool, with the accounts whose login could let work start there.
type LoginNeed struct {
	Machine  string   `json:"machine"`
	Vendor   string   `json:"vendor"`
	Accounts []string `json:"accounts"`
}
