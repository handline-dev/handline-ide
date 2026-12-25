# Handline

**Build your company out of agents.**

Handline is a Mac app that runs your Claude Code and Codex agents as one team. Drop in now and then
and make the calls. It keeps working while you're away, and a correction given once reaches every
agent.

**[Download for Mac](https://handline.dev)** (Apple silicon and Intel) · [Start guide](https://handline.dev/start) · [All builds](https://github.com/handline-dev/handline-ide/releases)

- Free software. It runs Claude Code or Codex on your own plan and sells no model usage.
- One computer needs no Handline account.
- Something broke? Tell us in [Issues](https://github.com/handline-dev/handline-ide/issues).

<a href="https://handline.dev"><img src="https://handline.dev/town-poster.jpg" width="720" alt="The Town, an office where each agent has a desk, beside the lead's chat: asked to add Apple Pay to checkout, the lead splits the work three ways and reports it ready for review"></a>

A founder hires people to get time back. One person can make only so many good decisions in a day,
and a company exists so that most of the work, and most of the small decisions, happen without them.

AI can do real work now. So you give work to one AI agent, then to three, then to ten. And instead
of getting time back, you lose it. Every agent asks you something. Every result waits for your look.
You answer a question you already answered last week, because the agent asking was not there to
hear it. By evening you have made dozens of small decisions and none of the large ones.

Handline is built for that person. With it you run AI agents as a company: they do the work, they
remember how you want it done, and only the decisions that are really yours reach you.

It is early. We use it every day to build Handline itself, and it does not yet do all of this as
well as it should. The Mac app installs from the latest [release](https://github.com/handline-dev/handline-ide/releases)
(a dmg for Apple silicon or Intel); these are early builds. To build it yourself, see
[docs/setup.md](docs/setup.md).

## Does this sound familiar?

- You gave work to a few agents. You cannot tell which one is working and which one has been waiting
  hours for your answer.
- You corrected an agent yesterday. Today another one makes the same mistake, and you explain it
  again.
- A button in your app looks wrong. You spend ten minutes describing in words where it is and how
  it should look. Circling it on the screen would have taken five seconds.
- A job you expected to take an hour took all day. Nobody can tell you whether the agent was working
  or waiting for something.

## Why not the tools that already exist?

Plenty of tools help you give work to AI: assign a ticket to an AI in a project tracker, line up
cards for AIs on a board, or circle a bug on a screenshot and send it. All of them answer one
question: how do I hand this to an AI?

Handline starts from the next question: when many agents work for one person, how does that person
keep up?

## What Handline is for

These are aims. What works now is under "What it does today".

1. **A company made of agents.** Each agent has a role and work of its own, like a person on a team.
   You see all of them in the Town, a small office where each agent has a desk, and you talk to the
   one whose work it is.
2. **Fewer decisions for you.** Only what needs you should reach you, as a decision with what you
   need to make it, for example a before and after picture with "I changed it like this. Is it OK?"
   Everything else runs out of sight, by rules you can read.
3. **Agents that learn how you work.** What you approve, what you send back and what you say along
   the way should be kept, so that every agent starts its next work knowing it. A correction given
   once should not have to be given twice.
4. **Nothing spent that need not be.** An agent that no longer needs its long conversation starts
   fresh from a short note of where it was, so you do not pay for it to reread hours of history.
   Your accounts and your computers are limited too, so new work should start only when there is
   room for it, without you keeping count.
5. **Every computer you have, working as one.** Add an old laptop, a small desktop or a server you
   rent, and Handline spreads the work across them.

You should still be able to see all of it:

- Every piece of work should say what it is waiting for: you, another piece of work, or free memory
  and processor time. Nothing should sit still without a reason you can see.
- You should see where the time went, and when something ran long, the agent that did it should
  explain why.

## What we hold to

1. You show what you want. A circle on the screen and one line is a complete order.
2. Work lives in tasks. Chat is where a task starts. Everything agreed is kept on the task, so it
   can be found later.
3. You decide and fixed rules run the rest. Which agent starts next and when is decided by rules you
   can read, not by another AI's judgment.
4. Some things only you may approve. An agent cannot approve its own work.

## What it should feel like

You open the app in the morning. It shows what finished overnight and the two things that wait for
you. One is a question with a before and after picture. You tap yes. The other is a review that
failed, with the reason in one line.

You notice a page looks wrong. You capture it, circle the field and type "line this up with the
others". That becomes a task. An agent picks it up when one is free, and an hour later the same task
asks you to look.

At the end of the week you look at one map of all the work: what is done, what is moving, and what
waits on you.

## What it does today

- The Town: every agent at its desk, so you see who is working and who waits for you.
- Orders by pointing at the screen, and the result reviewed inside the task.
- What you tell an agent about how you work, kept and given to every agent at its next start.
- New agent starts held while a computer is at the CPU limit you set, with its CPU and memory use shown.
- An agent done with a long conversation starts fresh from a short note of where it was.
- Command windows in the same app, next to the agents.
- Several computers joined into one, with the work spread across them.
- Other people joining your team by an invite link.
- A list of the requests that wait for you, in one place.
- An agent that can move between Claude Code and Codex.

## Where it is going

1. Pull requests, reviews and CI shown on the task, from GitHub or GitLab.
2. The app tells you what to look at now.

## Read next

- [docs/how-it-works.md](docs/how-it-works.md): the rules Handline follows, and why.
- [docs/setup.md](docs/setup.md): installing it, for developers.
- [docs/development.md](docs/development.md): working on Handline itself.

## License

Handline is free software under the [GNU Affero General Public License v3.0](LICENSE)
(AGPL-3.0-only). If you cannot meet its terms, a commercial license is available.

Contributions are accepted under the [contributor license agreement](CLA.md); see
[CONTRIBUTING.md](CONTRIBUTING.md).
