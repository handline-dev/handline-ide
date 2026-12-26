---
key: solo-app
title: "Solo app"
line: "One person's app, built by a lead and one builder. The smallest team that works."
tags: [web, ios, android, desktop]
agents:
  - job: lead
  - job: builder
    schedules:
      - cron: "0 17 * * 5"
        message: "List the week's changes in plain words."
---
The default when nothing else fits. The person sees a change as a picture or a result, not as a diff. Add a designer when screens need deciding, a merger when two builders collide on main.
