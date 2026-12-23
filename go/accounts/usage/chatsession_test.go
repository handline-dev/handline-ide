package usage

import (
	"testing"

	"github.com/handline/handline/go/data/db"
)

func TestChatSessionEventChargesItsAgent(t *testing.T) {
	env, database, now := ownerEnv(t)
	if err := db.RecordChatSession(database, "a", "account", "chat-session"); err != nil {
		t.Fatal(err)
	}
	charger, err := env.NewCharger(database)
	if err != nil {
		t.Fatal(err)
	}
	charge, err := charger.At("chat-session", *now)
	if err != nil || charge.Agent != "a" {
		t.Fatalf("charge %+v, error %v", charge, err)
	}
}
