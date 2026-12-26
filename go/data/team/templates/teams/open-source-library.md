---
key: open-source-library
title: "Open-source library"
line: "A library with users: fixes, issue triage, docs and releases."
tags: [library]
agents:
  - job: lead
  - job: builder
  - job: issue-triager
  - job: docs-writer
  - job: merger
rules: {land_by: merger}
---
A library other people depend on. Issues arrive from strangers, so one agent sorts them and the builder only sees real bugs. Docs and changelog follow what merged.
