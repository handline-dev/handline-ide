---
key: product-company
title: "Product company"
line: "A whole company of agents: desktop, phone, service and website, with an architect and an auditor."
tags: [web, ios, desktop, backend]
agents:
  - job: lead
  - job: architect
  - job: researcher
  - job: designer
  - job: builder
    name: screens
    schedules: []
    owns: "What the person sees: screens and flows"
  - job: builder
    name: app
    schedules: []
    owns: "The app below its screens: data, updates, connections"
  - job: builder
    name: service
    schedules: []
    owns: "The background service and its data"
  - job: merger
  - job: auditor
  - job: product
  - job: legal
rules: {land_by: merger}
---
One person's product built daily by many agents. Work is a task with a stated end. A screen change is a designer task first, a problem goes to the architect before anyone fixes it, and only the researcher studies other tools.

Start smaller: a small repository needs a lead and two builders. Add an agent only when a kind of work has no owner.
