# One person's product, built by a team of agents

One person's product, built daily by about fifteen agents.

It is a desktop app, a phone app, the service behind them and a website.

## The work

- One repository with several parts that change for different reasons: screens, the app below its screens, a
  background service, an account server, a pixel-art office, a website.
- Work arrives all day from one person who drops in, decides and leaves. Several hundred tasks finish in a week.
- Almost every change is seen by that person as a picture or a result, never as a diff to read line by line.

## The team

| Job | Owns | Does not do |
|---|---|---|
| Lead | The front door: work from outside comes here and is passed to whoever it fits. Its own small work too | Decide causes or designs |
| Architect | Why something broke, and how a new thing should be built. Splits a large goal into tasks | Build |
| Researcher | How other tools do a thing, with sources | Recommend |
| Designer | What is on a screen and why: the flow, the states, the pictures the person chooses from | Write screen code |
| Screen builder | Builds the agreed design | Decide what the screen should be |
| App builder | The app below its screens: install, update, data, the phone's connection | Screens |
| Service builders, two | The background service, split by area | Each other's area |
| Server builder | The account server | |
| Office builder | The pixel-art office view | |
| Pixel artist | Characters and furniture | |
| Merger | The only way onto the main line | Review, or change what a branch means |
| Auditor | Reads what was merged, after the fact | Block a merge |
| Product | What a first-time user meets, price, what to cut | Design screens, research tools |
| Legal | Terms, privacy, licences | |

The lead, the merger and the researcher run on a smaller model. Builders and the designer run on the larger one.

## The rules that make it work

- Work is a task with a stated end. A chat message starts no work.
- A screen change is a designer task first. The builder gets an agreed design, as a task.
- A problem goes to the architect before anyone is told to fix it.
- Nobody but the researcher goes off to study other tools.
- An author has a review read the change, then hands the branch to the merger. The merger stacks a few finished
  branches, checks once, and sends a failing one back to its author.
- The person is asked only for a decision that is theirs, with a recommendation first. A screen change reaches them as
  before and after pictures.
- A busy agent's next task goes to a helper with its role and lessons, so nothing queues behind one agent.
- A correction is kept. The agent it was given to starts its next session with it.

## How it grew

- The seven that have been there longest: a lead, an architect, two service builders, an auditor, one screen builder
  and a merger.
- An office builder took the office view as a part of its own.
- A researcher took the study of other tools, which builders had done themselves.
- Product took the look at the whole as a first-time user meets it.
- A pixel artist took the art, which a builder had drawn.
- A designer took the deciding of screens from the screen builder, who had done both.
- An app builder took the work below the screens.
- Legal came before strangers could sign in.
- A server builder took the account server, which the service builders had built.

Each one came when a kind of work had no owner, or one agent kept getting work that was not its job.

## What it costs

- An AI plan with room for the work. Idle agents sleep and spend nothing, so the cost follows the work, not the head
  count.
- A Mac that stays on.
- The person's attention a few times a day, to decide.

## When not to copy it

- A small repository or a side project: start with a lead and two builders.
- No screens: no designer, no pixel artist.
- One builder: no merger. Add one when two builders collide on the main line.
- A smaller AI plan: keep the team small, and add an agent only while the plan still has room at the end of its week.
