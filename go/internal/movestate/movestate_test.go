package movestate

import (
	"testing"
	"time"
)

func TestADoneNeverShowsOverItsTotalOnceTheTotalIsKnown(t *testing.T) {
	b := &Board{}
	at := time.Unix(100, 0)
	b.Begin(1, "r1", at)
	b.Stage(1, Send, at)
	b.Count(1, 50, 0) // total unknown yet
	if v, _ := b.Get(1); v.Done != 50 || v.Total != 0 {
		t.Fatalf("%+v", v)
	}
	b.Count(1, 120, 100) // a file grew meanwhile
	if v, _ := b.Get(1); v.Done != 100 || v.Total != 100 {
		t.Fatalf("%+v", v)
	}
	b.Count(1, -5, 100)
	if v, _ := b.Get(1); v.Done != 0 || v.To != "r1" {
		t.Fatalf("%+v", v)
	}
}

func TestAMoveIsThereOnlyWhileItRunsAndOnlyOneRunsPerWorkspace(t *testing.T) {
	b := &Board{}
	at := time.Unix(100, 0)
	if _, ok := b.Get(1); ok {
		t.Fatal("a move before it began")
	}
	if !b.Begin(1, "r1", at) || b.Begin(1, "r1", at) {
		t.Fatal("Begin did not refuse a second move")
	}
	if v, ok := b.Get(1); !ok || v.Stage != Wait || !v.Since.Equal(at) {
		t.Fatalf("%+v %v", v, ok)
	}
	b.End(1)
	if _, ok := b.Get(1); ok {
		t.Fatal("a move after it ended")
	}
}

func TestAStageMovesTheGenerationAtOnceAndACountOnlyOnceASecond(t *testing.T) {
	at := time.Unix(100, 0)
	b := &Board{Clock: func() time.Time { return at }}
	b.Begin(1, "r1", at)
	b.Stage(1, Send, at)
	g := b.Generation()
	at = at.Add(100 * time.Millisecond)
	b.Count(1, 1, 10)
	at = at.Add(100 * time.Millisecond)
	b.Count(1, 2, 10)
	if b.Generation() != g {
		t.Fatal("a count moved the generation inside a second")
	}
	// The count stalls: whoever asks again once the second has passed is told of the last one.
	at = at.Add(time.Second)
	if b.Generation() != g+1 {
		t.Fatalf("generation %d, want %d", b.Generation(), g+1)
	}
	if b.Generation() != g+1 {
		t.Fatal("the generation moved with nothing changed")
	}
	b.Stage(1, Place, at)
	if b.Generation() != g+2 {
		t.Fatal("a stage did not move the generation")
	}
}
