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

`workspaces.list` carries the last row of a workspace that is not dismissed as `last_action`; `action.dismiss` hides a finished one.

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

## The call, the board and the hold

`workspace.move` begins the move and answers at once with its row (`action`, as `last_action` has it); the move runs on in the
daemon. A resend of the same `request_id` answers that row and begins nothing. A refusal before the first stage (a machine Off or
offline, the target on another version, the target already the machine, no folder) is stored on a row that has failed, with its reason
in `said`, and is answered like any row; an unknown workspace or machine, or a workspace that moves already, has no row and is the error
alone. `wait: true` answers once the move has ended instead, as the call once did (the app's Move window asks for it until it follows the
row). `hl workspace move` reads the row until it ends.

What a move is, and at which stage and since when, is its running row (`stage`, `stage_at`): `workspaces.list` `moving` and the refusal
of a folder change or a delete while it moves read the row. The counts (bytes carried, worktrees made, who is still in a turn) are the
daemon process's own, only for the stage it has counted, and 0 otherwise. Nothing of a move outlives its process: a running row with no
mover in this process is ended by the first sweep, so there is no hold to rebuild at start-up (the placement hold is in memory, and
empty then).

## Temporary folders

A move's temporary folders (`.<name>.moving-<pid>-*` where the target stages what arrives, `.<name>.clone-<pid>-*` where git clones,
`handline-move-<pid>-*` for the bundles) carry the pid of the process that made them. The sweep asks every machine that is up, at most
every stream idle time, to remove those that are older than that and whose process is gone (`reap`). It looks beside the project paths
of the workspaces that do not move now and beside what moves made or left; what a running move names is left alone, as is any whose
process is alive.

## One form for the master

`workspaces.machine` is always a node id. A workspace made before the machine was set, which its readers took to be on the main
computer, was given that computer's node id by a migration, and nothing reads it as empty any more.
