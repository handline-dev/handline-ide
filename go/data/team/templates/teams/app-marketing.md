---
key: app-marketing
title: "App marketing"
line: "Telling people about an app: posts, store page, competitors and the numbers."
tags: [ios, android, content]
suggest: false
agents:
  - job: lead
  - job: marketer
  - job: store-page-writer
  - job: researcher
    owns: "What similar apps announce"
    schedules:
      - cron: "0 10 * * 3"
        message: "Find what similar apps announced this week, with links."
  - job: analyst
---
The work after the app exists. The marketer drafts, the person posts. The analyst's weekly numbers say which post or store change moved anything.
