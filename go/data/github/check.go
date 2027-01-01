package github

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Snapshot is the public identity and file identity before an external check.
type Snapshot struct {
	Who  Who
	file os.FileInfo
}

func (s Snapshot) Matches(other Snapshot) bool {
	return s.file != nil && other.file != nil && s.Who == other.Who && os.SameFile(s.file, other.file)
}

// SnapshotOf captures a connection under its folder lock.
func SnapshotOf(home, person string) (Snapshot, bool, error) {
	dir := Dir(home, person)
	if dir == "" {
		return Snapshot{}, false, nil
	}
	release, err := lockPerson(home, person)
	if err != nil {
		return Snapshot{}, false, err
	}
	defer release()
	who, status := inspectDir(dir)
	if status == absent {
		return Snapshot{}, false, nil
	}
	if status != present {
		return Snapshot{}, false, errors.New("the GitHub connection cannot be read")
	}
	file, err := os.Stat(filepath.Join(dir, whoFile))
	if err != nil {
		return Snapshot{}, false, err
	}
	return Snapshot{Who: who, file: file}, true, nil
}

// ApplyChecked discards an answer if the folder changed; a good answer updates only its public identity.
func ApplyChecked(home, person string, snapshot Snapshot, who *Who) (Snapshot, bool, error) {
	dir := Dir(home, person)
	if dir == "" {
		return Snapshot{}, false, nil
	}
	release, err := lockPerson(home, person)
	if err != nil {
		return Snapshot{}, false, err
	}
	defer release()
	current, status := inspectDir(dir)
	file, statErr := os.Stat(filepath.Join(dir, whoFile))
	if status != present || statErr != nil || !snapshot.Matches(Snapshot{Who: current, file: file}) {
		return Snapshot{}, false, nil
	}
	if who == nil {
		return snapshot, true, nil
	}
	if !who.valid() {
		return Snapshot{}, false, errors.New("the checked GitHub account is invalid")
	}
	who.Conn = current.Conn
	if *who == current {
		return snapshot, true, nil
	}
	data, err := json.Marshal(who)
	if err != nil {
		return Snapshot{}, false, err
	}
	temp, err := os.CreateTemp(dir, ".who-")
	if err != nil {
		return Snapshot{}, false, err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return Snapshot{}, false, err
	}
	if err := os.Rename(temp.Name(), filepath.Join(dir, whoFile)); err != nil {
		return Snapshot{}, false, err
	}
	file, err = os.Stat(filepath.Join(dir, whoFile))
	if err != nil {
		return Snapshot{}, false, err
	}
	return Snapshot{Who: *who, file: file}, true, nil
}
