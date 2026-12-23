package sqltext

import "testing"

func TestMarksAndJoin(t *testing.T) {
	if got := Marks(3); got != "?,?,?" {
		t.Fatalf("Marks(3) = %q", got)
	}
	if got := Marks(0); got != "" {
		t.Fatalf("Marks(0) = %q", got)
	}
	if got := Join([]SQL{"a = ?", "b = ?"}, ", "); got != "a = ?, b = ?" {
		t.Fatalf("Join = %q", got)
	}
}

func TestLikeEscapesWildcards(t *testing.T) {
	if got := LikePrefix(`a_b%c\d`); got != `a\_b\%c\\d%` {
		t.Fatalf("LikePrefix = %q", got)
	}
	if got := LikeContains("x_y"); got != `%x\_y%` {
		t.Fatalf("LikeContains = %q", got)
	}
}

func TestFileDSNKeepsOddPathCharactersInTheName(t *testing.T) {
	if got := FileDSN("/h/a?b#c%d/db.sqlite", "mode=ro"); got != "file:/h/a%3Fb%23c%25d/db.sqlite?mode=ro" {
		t.Fatalf("FileDSN = %q", got)
	}
	if got := FileDSN("/h/db.sqlite", ""); got != "file:/h/db.sqlite" {
		t.Fatalf("FileDSN without options = %q", got)
	}
}
