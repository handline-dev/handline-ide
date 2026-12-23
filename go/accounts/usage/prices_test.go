package usage

import (
	"math"
	"testing"
)

func TestProviderWithoutKnownPriceIsNotPriced(t *testing.T) {
	for _, test := range []struct {
		model  string
		priced bool
	}{
		{"unknown-model", true}, {"anthropic/claude-sonnet-5-5", true},
		{"local/gpt-oss", false}, {"ollama/qwen3", false},
	} {
		if Priced(test.model) != test.priced {
			t.Fatalf("priced %s", test.model)
		}
		if cost := Cost(test.model, Tokens{Inp: 1000000}, nil); (cost > 0) != test.priced {
			t.Fatalf("%s cost %v", test.model, cost)
		}
	}
}

// The want figures are the fixed list-price costs of these tokens.
func TestCostMatchesThePriceTable(t *testing.T) {
	tok := Tokens{Inp: 1000, CC: 2000, CR: 300000, Out: 500, Thinking: 200}
	for model, want := range map[string]float64{
		"claude-opus-5-5-x": 0.084, "claude-opus-4-1": 0.18, "claude-sonnet-5": 0.072, "claude-haiku-5-5": 0.036,
		"claude-sonnet-5-5": 0.042, "claude-fable-5-2": 0.108, "claude-fable-5-20260115": 0.36, "weird": 0.108, "claude-fable-5-1": 0.135, "Mythos-5": 0.36,
		// OpenAI's (codex's) at their list prices: Sol 2 with a 0.05x cached read, GPT-5.6 Sol 5 with a 6x output, Luna 0.1, a new GPT as Sol.
		"gpt-6.2-sol": 0.042, "gpt-5.6-sol": 0.1825, "gpt-6-luna": 0.0036, "gpt-7": 0.042,
	} {
		if got := Cost(model, tok, nil); math.Abs(got-want) > 1e-12 {
			t.Errorf("%s: %v, want %v", model, got, want)
		}
	}
}

func TestThinkingIsPricedOnceAndNeverMoreThanOut(t *testing.T) {
	by := ClassCosts("claude-sonnet-5", Tokens{Out: 100, Thinking: 400}, nil)
	if by["out"] != 0 || math.Abs(by["thinking"]-100*5*2/1e6) > 1e-15 {
		t.Fatalf("%v", by)
	}
}
