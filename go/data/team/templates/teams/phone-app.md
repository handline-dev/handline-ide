---
key: phone-app
title: "Phone app"
line: "An iPhone and Android app with its service, shipped to the stores each week."
tags: [ios, android, backend]
agents:
  - job: lead
  - job: builder
    name: ios
    owns: "The iPhone app"
  - job: builder
    name: android
    owns: "The Android app"
  - job: builder
    name: api
    schedules: []
    owns: "The service and its database"
  - job: designer
  - job: release
---
Two apps and a service behind them. Screens are designed once and built twice, so the designer hands each agreed design to both builders. The release agent keeps the weekly store build honest.
