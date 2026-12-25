# Moving a workspace to another machine

`workspace.move` puts a workspace's project at the same paths on another machine of the cluster and sets `workspaces.machine`, so its
agents' next sessions start there. This is how it stands as built; `go/internal/wsmove` is the code and
`go/internal/projectdir/movematrix_test.go` the scenarios that check the copy.

## The record

Each move is one row of `actions` (kind `move`, subject the workspace's key), written by `go/data/actions`, the only writer. Its
`facts` hold `from`, `to`, `made_on_target` (paths the move made on the target, written before anything can fail that needs them gone),
`old_copy` and `old_keep` (what it leaves on the old machine, and the folders in it that stay) and `old_removed_at`.

| `state` | Meaning |
|---|---|
| `running` | A mover runs it, or the daemon that ran it died: a running row whose workspace has no live mover in this process is rolled back by the next sweep. |
| `done` | The machine was set in the same transaction that closed the row. Its old copy is removed by the sweep. |
| `failed` | It stopped, `said` says why as the person reads it. `made_on_target` is what is still to take away. |
| `cancelled` | The owner cancelled it (`hl workspace cancel-move`, `workspace.move.cancel`) before the commit. What it made on the target is taken away, as for `failed`. |

`workspaces.list` carries the last row of a workspace that is not dismissed as `last_action`.

## Stages

`wait` (agents' turns end, sessions let go), `clone` (the target clones each folder that has a remote), `send` (what the remote lacks goes
over), `place` (the target puts it in place), then the commit. Each stage is written to the row as it begins. A move off a machine that
has been offline for a minute has only `clone`, from the remote, and leaves nothing to remove: work not pushed from the old machine is
still there.

## Cancel and give up

A cancel works at every stage until the commit: the mover looks for it between steps, before each piece and every second while the
target puts the copy in place, then sends `abort` to both machines. The target's placing stops between two worktrees and takes away
what it made. A placing is never removed under: the target's `remove` skips every path a placing is making, and a master whose
`unpacked` call is not answered asks the target to abort and waits until `status` says no placing is under way before it removes
anything. Calls that block on a machine (a clone, a pack) end when that machine answers, so a cancel waits for the call in flight. Each
worktree is staged beside the path it is made at, on that path's volume.

## What is true when

- Before the commit, the project is on the old machine and `workspaces.machine` names it. Whatever the move made on the target is in
  `made_on_target`.
- The commit is one transaction: `workspaces.machine`, the row's facts and its end. After it the project is on the target.
- A failure or a restart before the commit leaves the project where it was. The sweep, every tick, removes `made_on_target` on the target
  (when it can be reached; otherwise it tries again) and closes a row that has no mover as `failed` with "The move to X stopped when the
  daemon restarted, so W stays on Y.".
- After the commit the sweep removes `old_copy` from the old machine except `old_keep`, once the workspace is not on that machine. A
  project moved back keeps its copy. A new move into a machine first removes the old copies it left there.

## Not built yet

The stage board and the placement hold are still in memory (a restart forgets them); `workspace.move` answers when the move ends, not
at once, and a resend does not return the row; "on the master" is still written two ways in `workspaces.machine`; a runner does not
reap staging folders no row names; a failed move's refusals before the first stage are not stored; there is no call to dismiss a
`last_action`.
