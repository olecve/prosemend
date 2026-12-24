---
id: TASK-5
title: Choose a model in the macOS app on first run
status: In Progress
assignee: []
created_date: '2026-12-22T18:31:44Z'
updated_date: '2026-12-24T20:41:00Z'
labels:
  - macos
dependencies: []
priority: high
ordinal: 5000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The app starts the server with -engine last. On a Mac where no model has loaded yet this fails, and the user must open the terminal dashboard to pick and download one. A fresh install should work from the app alone.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 With no model loaded before, the app shows a model picker instead of an error
- [ ] #2 The picker lists the downloaded models and the catalog, and shows download progress
- [x] #3 After a model loads, the app runs as today, and later launches start it without asking
- [x] #4 README describes the first run from the app
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Checked live on 2026-12-24 with a fresh folder: picker shown, Start ran a model, the next launch started it without asking. Download progress is tested only in the kit and Go tests; a real download in the app is not yet tried (ADR 0019 stays Proposed until then).
<!-- SECTION:NOTES:END -->
