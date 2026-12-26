---
key: data-pipeline
title: "Data pipeline"
line: "Jobs that move and reshape data every night, with a weekly numbers report."
tags: [data, backend]
agents:
  - job: lead
  - job: builder
    name: pipeline
    owns: "The jobs, their schedules and their tests"
    schedules:
      - cron: "0 7 * * *"
        message: "Check last night's runs; fix or report a failed one."
  - job: analyst
  - job: reviewer
---
A failed run is the pipeline builder's first, whoever noticed it. The analyst reads the results, the reviewer reads each change to a job.
