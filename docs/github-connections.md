# GitHub connections

Each person has a separate GitHub connection on each device. The main computer
keeps the connection state and the device reports its own folder. A login in
progress is kept alongside the existing connection, so cancelling a replacement
leaves that connection as it was.

```mermaid
stateDiagram-v2
  [*] --> NotConnected
  NotConnected --> Connecting: Connect
  Connected --> Connecting: Connect
  Refused --> Connecting: Connect
  Connecting --> Connected: Approved or cancelled over a connection
  Connecting --> Refused: Cancelled over a refused connection
  Connecting --> NotConnected: Cancelled without a connection
  Connected --> Refused: GitHub refuses the login
  Refused --> Connected: GitHub accepts the login
  Connected --> NotConnected: Device reports no connection
  Refused --> NotConnected: Device reports no connection
  Connected --> Disconnecting: Disconnect
  Refused --> Disconnecting: Disconnect
  Disconnecting --> NotConnected: Device reports removal
```

A disconnect waits for the device to report the removal, including while it is
offline. The refused state still uses the person's own GitHub folder for their
agents; disconnecting stops assigning that folder to new sessions.
