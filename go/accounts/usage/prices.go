package usage

import "strings"

// What a token costs, by model and by kind. Only ratios enter a share, so these are list prices in USD per million
// input tokens; output is 5x the input price, a cache write 1.25x and a cache read 0.1x except where OutputMult and CacheReadMult say
// otherwise. OpenAI's models (codex's) are at their standard prices up to 272,000 input tokens; a longer prompt costs more there, which
// is not counted.

// priceEntry is one pattern of the model id and its input price. The table runs most specific first: a model is priced by the first
// pattern its id contains.
type priceEntry struct {
	Pattern string
	USD     float64
}

// InputPrices is the list price of input tokens in USD per million, by model pattern, the first that matches wins.
var InputPrices = []priceEntry{
	{"fable-5-2", 8}, {"mythos-5-2", 8}, {"fable-5-1", 10}, {"mythos-5-1", 10}, {"fable", 10}, {"mythos", 10},
	{"opus-5-5", 4}, {"opus", 5}, {"sonnet-5-5", 2}, {"sonnet-5", 2}, {"sonnet", 3}, {"haiku", 1},
	{"gpt-6.3-astra", 8}, {"gpt-6.2-astra", 8}, {"gpt-6.2-sol", 2}, {"gpt-6.1-sol", 2}, {"gpt-6.1-terra", 1},
	{"gpt-6-astra", 10}, {"gpt-6-sol", 2}, {"gpt-6-luna", 0.1},
	{"gpt-5.6-sol", 5}, {"gpt-5.6-terra", 2}, {"gpt-5.6-luna", 0.2}, {"gpt-5.5", 5}, {"gpt", 2},
}

// DefaultPattern prices a model that matches none.
const DefaultPattern = "sonnet"

// Priced says whether a provider's list prices are represented by this table.
func Priced(model string) bool {
	provider, _, hasProvider := strings.Cut(model, "/")
	return !hasProvider || provider == "anthropic" || provider == "openai"
}

func callCost(model string, tokens Tokens, table []priceEntry, reported *float64) (float64, bool) {
	if reported != nil && *reported > 0 {
		return *reported, true
	}
	if !Priced(model) {
		return 0, false
	}
	return Cost(model, tokens, table), true
}

// CacheReadMult is a cache read as a multiple of the input price where it is not 0.1x.
var CacheReadMult = map[string]float64{
	"opus-5-5": 0.05, "sonnet-5-5": 0.05, "fable-5-2": 0.025, "mythos-5-2": 0.025, "fable-5-1": 0.025, "mythos-5-1": 0.025,
	"gpt-6.3-astra": 0.05, "gpt-6.2-astra": 0.05, "gpt-6.2-sol": 0.05, "gpt-6.1-sol": 0.05, "gpt-6.1-terra": 0.05, "gpt": 0.05,
}

// OutputMult is output (and thinking) as a multiple of the input price where it is not 5x.
var OutputMult = map[string]float64{"gpt-5.6-sol": 6, "gpt-5.6-terra": 6, "gpt-5.6-luna": 6, "gpt-5.5": 6}

// Kinds in the order token_calls keeps them, with their multiple of the model's input price.
var kindMult = []struct {
	Kind string
	Mult float64
}{{"inp", 1}, {"cc", 1.25}, {"cr", 0.1}, {"out", 5}, {"thinking", 5}}

// Tokens is one call's (or one span's) tokens by class. CC1h is the part of CC written to the hour-long cache.
type Tokens struct {
	Inp      int64 `json:"inp"`
	CC       int64 `json:"cc"`
	CR       int64 `json:"cr"`
	Out      int64 `json:"out"`
	Thinking int64 `json:"thinking"`
	CC1h     int64 `json:"cc1h"`
}

// CacheHourMult is what a cache write held for an hour costs, as a multiple of the input price; a 5-minute one costs the cc multiple.
const CacheHourMult = 2.0

// PatternOf is the first pattern of table that model contains, not followed by a digit (a dated fable-5-2025... is not fable-5-2), else the default one.
func PatternOf(model string, table []priceEntry) string {
	m := strings.ToLower(model)
	for _, p := range table {
		if containsWhole(m, p.Pattern) {
			return p.Pattern
		}
	}
	return DefaultPattern
}

func containsWhole(s, pat string) bool {
	for i := strings.Index(s, pat); i >= 0; {
		end := i + len(pat)
		if end == len(s) || s[end] < '0' || s[end] > '9' {
			return true
		}
		j := strings.Index(s[i+1:], pat)
		if j < 0 {
			return false
		}
		i += 1 + j
	}
	return false
}

// ClassCosts is the USD each kind of these tokens costs at list price, by kind. Thinking is a part of Out, so Out here
// is what is left of it and they are priced once, as thinking.
func ClassCosts(model string, t Tokens, table []priceEntry) map[string]float64 {
	if !Priced(model) {
		return map[string]float64{"inp": 0, "cc": 0, "cr": 0, "out": 0, "thinking": 0}
	}
	if table == nil {
		table = InputPrices
	}
	pat := PatternOf(model, table)
	base := priceOf(InputPrices, DefaultPattern)
	if p, ok := lookupPrice(table, pat); ok {
		base = p
	}
	think := min(t.Thinking, t.Out)
	counts := map[string]int64{"inp": t.Inp, "cc": t.CC, "cr": t.CR, "out": t.Out - think, "thinking": think}
	out := map[string]float64{}
	for _, k := range kindMult {
		m := k.Mult
		switch k.Kind {
		case "cr":
			if r, ok := CacheReadMult[pat]; ok {
				m = r
			}
		case "out", "thinking":
			if r, ok := OutputMult[pat]; ok {
				m = r
			}
		}
		units := float64(counts[k.Kind]) * m
		if k.Kind == "cc" {
			hour := min(max(t.CC1h, 0), t.CC)
			units = float64(t.CC-hour)*m + float64(hour)*CacheHourMult
		}
		out[k.Kind] = units * base / 1_000_000
	}
	return out
}

func lookupPrice(table []priceEntry, pat string) (float64, bool) {
	for _, p := range table {
		if p.Pattern == pat {
			return p.USD, true
		}
	}
	return 0, false
}

func priceOf(table []priceEntry, pat string) float64 { p, _ := lookupPrice(table, pat); return p }

// Cost is the sum of ClassCosts.
func Cost(model string, t Tokens, table []priceEntry) float64 {
	by := ClassCosts(model, t, table)
	var sum float64
	for _, k := range kindMult { // a fixed order keeps the float sum the same on every run
		sum += by[k.Kind]
	}
	return sum
}
