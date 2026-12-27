# Bench faults

Faults act on a named instance. A returned function undoes the fault unless stated otherwise.

| Action | Undo |
| --- | --- |
| `fault.offline()`, `fault.relayOnly()`, `fault.online()`, `fault.slow(settings)` | Restore the previous network state. |
| `fault.killDaemon()` | Wait for the app to restart its daemon. |
| `fault.stopDaemon()` | Start the daemon through the app. |
| `fault.quitApp()`, `fault.openApp()` | Reopen or quit the same instance and home. |
| `fault.sleep()`, `fault.wake()` | Wake or sleep the instance. |
| `fault.logout(account)`, `fault.login(account)` | Log in or log out the fake account. |
| `fault.wall(account)`, `fault.lift(account)` | Lift or restore the fake usage wall. |
| `people.remove(personName)`, `leave()`, `fault.removedBy(device)` | None; reset by a fresh run. |

An offline fake login is available only while the instance's daemon is stopped. Rejoining after a removal is a separate product action and creates a new relationship.
