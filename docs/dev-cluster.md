# A main computer and runners on one Mac

`hl dev cluster up [--runners N]` builds `handlined` and `hl` from the checkout you are in (or `--worktree`), starts a
main computer on `127.0.0.1:7461` and runners on 7462 upward, each with its own home under `~/.handline-dev/cluster`, and joins
each runner with `hl device join`. Each node also has a user home of its own, `~/.handline-dev/cluster/user/<node>`, which is its `HOME` and where
its protected store is: what a device keeps there (a conversation, a login, a CLI's config) is not found by another, as on two
machines, and never the real ones. `status` prints the line to talk to each node; `down` stops them and keeps the homes and their
`handlined.log`. The next `up` starts afresh. Loopback and plain HTTP only.

Go tests get the same through `internal/clustertest`: `clustertest.Start(t, opts)` returns the joined nodes (`Call`,
`Hl`, `Kill`, `Stop`, `Restart`) and stops and removes them when the test ends.

## The rows of work going to another device

`HANDLINE_RIG=1 tools/test-go.sh ./internal/clustertest -run TestRigRows -v` (skipped without `HANDLINE_RIG=1`; the nightly run sets it) runs every row of `rigRows` (`go/internal/clustertest/rig_test.go`) on
a cluster of its own and prints a table of the row, its status and what it saw; `HANDLINE_RIG_TABLE=<file>` writes the table there too.
Each device runs a stand-in `claude` (`go/internal/clustertest/rigclaude`) that keeps its conversations under its own account folder,
refuses a `--resume` of one it does not have (as the real one does), opens a session with a peer inbox and a transcript, takes the messages
sent to it, and reads what its launch prompt names. A row can ask it to die at its next start (`rig.flag`). Its starts, ends and taken-in
messages are in `<root>/starts/<agent>.*`, so a row can tell which device a start ran on.

A row is a name, a function that makes the situation and says what it saw, and `known`: a text its failure shows on main today. A row with `known`
set turns red when it passes or fails any other way, so the mark goes with the fix. To add one, add an entry to `rigRows` using `newRig`, `newTask` and `movedTo`.
