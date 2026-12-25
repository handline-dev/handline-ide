# An open source library, kept by a lead, a builder and a docs keeper

A library with no screens of its own, kept by a lead, a builder and a docs keeper.

## The work

- One repository: the code, its tests and its docs.
- Work arrives as issues and as the maintainer's own ideas, a few at a time.
- Users depend on its behaviour, so a change that breaks them is the worst kind.

## The team

| Job | Owns | Does not do |
|---|---|---|
| Lead | The front door: sorts requests, splits large ones, answers the maintainer | Build large things itself |
| Builder | The code and its tests | Docs for users |
| Docs keeper | The guide, the examples and the changelog, kept true to the code | The code |

## The rules that make it work

- Work is a task with a stated end. A chat message starts no work.
- A change to behaviour comes with a test and a line in the changelog.
- A change that can break a user is said so at its finish, in plain words.

## When to grow it

- Many contributors: add a reviewer that did not write the change.
- Several packages: split the builder by package.
- Releases that take care: add an agent that owns the release steps.

## What it costs

- An AI plan with room for the work. Idle agents sleep and spend nothing, so the cost follows the work, not the head count.
