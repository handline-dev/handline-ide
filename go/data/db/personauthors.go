package db

import (
	"database/sql"
	"errors"
)

// PersonAuthor is the author person's seats commit as, as their device last told; ok false when it has told none.
func PersonAuthor(q Q, person string) (name, email string, ok bool, err error) {
	err = q.QueryRow("SELECT name, email FROM person_authors WHERE person = ?", person).Scan(&name, &email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	return name, email, err == nil, err
}

// SetPersonAuthor keeps name and email as the author person's seats commit as, and says whether that changed what was kept.
func SetPersonAuthor(q Q, person, name, email string, now int64) (bool, error) {
	was, wasEmail, had, err := PersonAuthor(q, person)
	if err != nil || had && was == name && wasEmail == email {
		return false, err
	}
	_, err = q.Exec("INSERT INTO person_authors(person, name, email, updated_at) VALUES(?, ?, ?, ?) "+
		"ON CONFLICT(person) DO UPDATE SET name = excluded.name, email = excluded.email, updated_at = excluded.updated_at", person, name, email, now)
	return err == nil, err
}
