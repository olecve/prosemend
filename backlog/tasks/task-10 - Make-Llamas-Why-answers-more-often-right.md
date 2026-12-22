---
id: TASK-10
title: Make Llama's Why answers more often right
status: To Do
assignee: []
created_date: '2026-12-22T18:31:45Z'
labels:
  - prompts
dependencies: []
priority: low
ordinal: 10000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
On the made-up samples, about 3 explanations per run from Llama are wrong, against 1-2 from Gemma. Earlier prompt changes made Llama copy the example's wording.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 An explain eval of made-up samples runs with make eval, not a scratch script
- [ ] #2 Llama's wrong lines drop without Gemma's getting worse
- [ ] #3 Tests stay model-free
<!-- AC:END -->
