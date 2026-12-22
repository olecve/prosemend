---
id: TASK-4
title: Review the macOS app's code
status: To Do
assignee: []
created_date: '2026-12-22T18:31:44Z'
labels:
  - macos
  - quality
dependencies: []
priority: high
ordinal: 4000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The Swift app (macos/) has not had a code review; the earlier review covered only the Go commits. It handles the clipboard, key events and a child process, so a bug there can lose a user's text or leave a server running.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Supervisor, Selection, HotKey, Panel, Window, Result and main.swift are reviewed for correctness bugs
- [ ] #2 Each finding is verified against the code; real ones are fixed with a test where the kit can test it
- [ ] #3 The clipboard is always put back, and the server always stops when the app quits
- [ ] #4 PanelModel logic (run, a result for an older text, load from History) is covered by swift tests
<!-- AC:END -->
