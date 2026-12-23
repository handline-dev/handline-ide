package accountsrv_test

import (
	"testing"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/accountsrv/accounttest"
)

// The author an account's commits carry is the typed one, else its sign-in's default; setting and clearing it goes to the server.
func TestTheCommitAuthorIsTheTypedOneElseTheDefault(t *testing.T) {
	srv := accounttest.Start()
	defer srv.Close()
	client := accountsrv.New(srv.URL)
	key := accounttest.AppKey("")
	got, err := client.AppAccount(key)
	if err != nil {
		t.Fatal(err)
	}
	if a, ok := got.CommitAuthor(); !ok || a.Email != "owner@example.com" || got.Account.Author != nil {
		t.Fatalf("default: %+v %v", a, ok)
	}
	got, err = client.SetAuthor(key, accountsrv.CommitAuthor{Name: "Sam", Email: "sam@example.org"})
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := got.CommitAuthor(); a.Name != "Sam" || a.Email != "sam@example.org" {
		t.Fatalf("typed: %+v", a)
	}
	if _, err := client.SetAuthor(key, accountsrv.CommitAuthor{Name: "", Email: "bad"}); !accountsrv.Is(err, "bad_request") {
		t.Fatalf("an author with no name or a bad email: %v", err)
	}
	got, err = client.ClearAuthor(key)
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := got.CommitAuthor(); a.Email != "owner@example.com" {
		t.Fatalf("cleared: %+v", a)
	}
}
