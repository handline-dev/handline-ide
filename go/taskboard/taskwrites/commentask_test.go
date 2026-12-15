package taskwrites

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/storetest"
)

// A comment asks the founder nothing, @human or not: their question is their turn on the task.
func TestACommentRaisesNoAsk(t *testing.T) {
	t.Parallel()
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.Exec(keyed(db, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 't', 'worker', 'manager', 1)"))
	srv := serverFor(t, db, "worker")
	for i, text := range []string{"@human which one?", "  \n@human which?", "thanks @human for the answer"} {
		r := call(t, srv, fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"task.comment.add","params":{"task":1,"text":%q,"request_id":"q%d"}}`, text, i))
		if r[0]["error"] != nil {
			t.Fatalf("%q: %v", text, r[0])
		}
	}
	var asks int
	db.QueryRow(keyed(db, "SELECT COUNT(*) FROM requests WHERE target = 'p1'")).Scan(&asks)
	if asks != 0 {
		t.Fatalf("comments asked the founder %d times", asks)
	}
}
