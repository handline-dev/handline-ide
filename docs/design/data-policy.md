# Where a team's data is kept

What Handline keeps on which device, what is copied where, and who approves it. The owner agreed to these rules on 2026-12-29. Parts
of them are still being built: "Not built yet" at the end lists those, and `docs/several-machines.md` says how it runs today.

## Two kinds of device

A device is **shared** or **unshared**. Only shared devices keep the team's data. One shared device at a time holds the originals:
the **main device**. Another device becomes the main one only while it is shared. The main device keeps the data whatever its own
Share says: Share decides whose work a device takes, and on the main device too only its own person's press turns that on.

| Data | Main device | Other shared devices | Unshared device |
|---|---|---|---|
| Tasks, comments, the team | original | copy | none |
| Agents' memory, attachments, team settings | original | copy | only what a session there needs |
| Everybody's chats and usage | original, a folder per person | copy, a folder per person | none |
| Commits of open tasks | original | copy | those of the work done there |
| Work folders, uncommitted edits | of the work done there | of the work done there | of the work done there |
| AI logins, secret values | its own | its own | its own |

- "None" means that Handline keeps no copy. The records a coding tool writes itself, for sessions run on that device, stay there.
- A login or a secret value is never copied. After another device becomes the main one, a secret that was put in on the old one is put
  in again.
- A person reads only their own chats in the app. The administrator of a shared device can read its disk, so sharing a device means
  trusting that person with everybody's chats. This is why it takes an approval.
- A device shared with some people only is a shared device all the same: whom it is shared with decides whose work it takes, not what
  it keeps.

## Becoming shared

- A device's own person turns Share on. When that person is an owner, their press is the approval.
- When they are a member, one owner approves; any one owner is enough. Until then the device counts as unshared everywhere: it keeps no
  copy, takes nobody else's work and cannot become the main device.
- Who approved and when is recorded and shown on the device's page. An owner's own press is recorded the same way.
- An approval lasts until Share is turned off. Turning it on again asks again.
- Only an owner in the app approves. An agent cannot, and a row an agent could write is not an approval.
- The Mac that made the team is its first main device and keeps the data from the start; it takes other people's work only once its
  person turns Share on. A person alone sees none of this; they are told once, when they invite the first teammate.

## Copying

- **One way:** from the main device to the other shared devices. Nothing writes to a copy.
- **How often:** a copy is at most about a minute behind.
- **Over which link:** a direct one only. Never over the relay, and not over phone data.
- **Turning Share off** deletes the copies on that device. On the main device it stops other people's work there and keeps the data;
  while the person has another shared device of their own that they may make the main one, it is refused, and that device becomes the
  main one first. Another person's shared device keeps its copy and can still take over.

## When a device is gone

- **The main device:** after two minutes the shared device with the freshest copy takes over. Up to the last minute may be lost. The
  old main device comes back as one that keeps a copy if its Share is on, and keeps none if it is off.
- **The only shared device:** nothing can take over, so the team waits until it is back. Settings says that there is no copy.
- **An unshared device:** the team loses nothing but uncommitted edits there. Its tasks wait, or a person takes them over by hand.
- An unshared device that cannot reach the main device shows no chats, its own person's included.

## Working on an unshared device

A person may always run their own agents on their own device, shared or not, for example for its simulators. Nobody else's work goes
there.

## Not built yet

Each change that builds one of these removes its line here.

- Agents' memory, attachments and team settings are not copied, so a takeover loses them.
