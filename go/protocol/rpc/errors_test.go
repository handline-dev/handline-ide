package rpc

import (
	"reflect"
	"testing"
)

// A settled refusal says the end as it holds, who settled it and where when that is known, and is worded in one place.
func TestSettledRefusalWordsTheEndAndNamesWhoSettledIt(t *testing.T) {
	t.Parallel()
	e := SettledRefusal(Settled{Outcome: "approved", Same: true, By: "Alex", Device: "iPhone", At: 100})
	if e.RPCCode != RefusedCode || e.Message != "Already approved on iPhone by Alex" || e.Data["gate"] != "settled" || e.Data["reason"] != e.Message {
		t.Fatalf("%+v", e)
	}
	want := map[string]any{"outcome": "approved", "same": true, "by": "Alex", "device": "iPhone", "at": int64(100)}
	if !reflect.DeepEqual(e.Data["settled"], want) {
		t.Fatalf("settled %v, want %v", e.Data["settled"], want)
	}
	bare := SettledRefusal(Settled{Outcome: "ended"})
	if bare.Message != "Already ended" || !reflect.DeepEqual(bare.Data["settled"], map[string]any{"outcome": "ended", "same": false, "by": nil, "device": nil, "at": nil}) {
		t.Fatalf("what the daemon does not know is null: %+v", bare)
	}
}

func TestSettledGoneIsARemoveOfWhatIsNotThere(t *testing.T) {
	t.Parallel()
	e := SettledGone("device", "d7")
	if e.Message != "no device d7 here; nothing to remove" || e.Data["gate"] != "settled" || e.Data["settled"].(map[string]any)["outcome"] != "removed" ||
		e.Data["settled"].(map[string]any)["same"] != true {
		t.Fatalf("%+v", e)
	}
}
