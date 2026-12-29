package workcopy

import "sync"

var taskLocks [64]sync.Mutex

// LockTask serializes all copies of a task through a move's closing transaction.
func LockTask(task int64) func() {
	lock := &taskLocks[uint64(task)%uint64(len(taskLocks))]
	lock.Lock()
	return lock.Unlock
}
