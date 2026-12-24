# Changing a setting (`hl workspace`, `hl device`, ...)

Each setting a person changes in the app has one `hl` call, named by the app's label. You make the same call a person does. When the change is not yours to make alone, the daemon turns the call into a card for the owner and the call prints `Waiting for the owner: <label> (card <id>)`; the owner's Approve makes the change and you are told. A change made at once prints `Done: <what changed>`.

- Workspace: `hl workspace add-folder <workspace> <path>`, `remove-folder <workspace> <path>`, `rename <workspace> <name>`, `delete <workspace> [--worktree save|force]`, `move <workspace> <machine name or node id>`.
- Devices: `hl device rename <device> "<name>"`, `revoke <device>`, `make-master <device>`.
- People: `hl person invite [--role owner|member]`, `role <person> <owner|member>`, `remove <person>`.
- Office: `hl office offer <workspace> <layout>`.
- Daemon: `hl daemon pause [--until <time>]`, `hl daemon resume`.
- `hl desk pin <desk> <agent|founder>`, `hl github disconnect <login> --machine <node id>`, `hl access remove-rule <agent> "<rule>"`, `hl screen stop-allowing <bundle id>`, `hl agent forget <agent> <note>`, `hl lesson remove <id>`, `hl data keep-copy <node id> on|off`, `hl account remove <account>`, `hl folder clone <url> [--path <folder>] [--machine <node id>]`, `hl tools install <claude|codex|git>`.
- Any of these takes `--why "<reason>"`: the owner reads it on the card. `hl workspace move` printed by the owner prints each stage of the move as it runs.
- A repo's setup script is the owner's alone: ask in a task.
- A word that is none of these prints the right ones for its noun.
