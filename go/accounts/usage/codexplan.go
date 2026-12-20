package usage

// codexVendor is the vendor whose accounts' plans are ChatGPT's, by the plan_type codex writes with its rate limits.
const codexVendor = "codex"

// codexPlan is one ChatGPT plan: the name OpenAI shows, its monthly fee in US dollars as OpenAI lists it (per seat for Business, monthly
// billing; 0 where none is listed), its weekly scale relative to Plus (0 unknown, taken as 1), and whether its allowance is weekly only,
// with no 5-hour limit (the Pro tiers and Business Premium).
type codexPlan struct {
	name       string
	fee, scale float64
	weekOnly   bool
}

// codexPlans are the ChatGPT plans by the plan_type codex writes. OpenAI publishes only the order of its plans' allowances, not their
// ratios, so a plan's scale is its fee over the fee of the plan it grows from: the Pro tiers over Plus, Business Premium over Business
// Standard, which OpenAI gives the same 5-hour estimates as Plus. Free, Enterprise and Edu list no fee; legacy Enterprise allowances
// match Plus per seat.
var codexPlans = map[string]codexPlan{
	"free":                        {"Free", 0, 0, false},
	"go":                          {"Go", 8, 0.4, false},
	"plus":                        {"Plus", 20, 1, false},
	"prolite":                     {"Pro 100", 100, 5, true},
	"pro":                         {"Pro 200", 200, 10, true},
	"promax":                      {"Pro 500", 500, 25, true},
	"team":                        {"Business", 25, 1, false},
	"self_serve_business_prolite": {"Business Premium", 125, 5, true},
	"business":                    {"Enterprise", 0, 1, false}, // codex's own status names this plan_type Enterprise
	"enterprise":                  {"Enterprise", 0, 1, false},
	"edu":                         {"Edu", 0, 1, false},
}

// CodexWeekOnly is whether the ChatGPT plan codex names has a weekly allowance and no 5-hour limit.
func CodexWeekOnly(planType string) bool { return codexPlans[planType].weekOnly }
