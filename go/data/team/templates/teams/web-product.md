---
key: web-product
title: "Web product"
line: "A web app and the service behind it, built and shipped every day."
tags: [web, backend]
agents:
  - job: lead
  - job: builder
    name: web
    owns: "The web app's screens and client code"
  - job: builder
    name: api
    owns: "The service and its database"
    schedules:
      - cron: "0 9 * * 1"
        message: "List slow endpoints from last week's logs and open a task for the worst."
  - job: designer
  - job: merger
rules: {land_by: merger}
---
A small web product with a site and a service behind it. Work arrives from one or two people who decide what to build next. A page change reaches the person as a before and after picture, and a finished change is read by a second agent before it lands.

Grow it: payments or legal text, add an agent that owns them; much research on other tools, add a researcher.
