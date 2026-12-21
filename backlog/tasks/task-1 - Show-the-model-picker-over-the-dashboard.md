---
id: TASK-1
title: Show the model picker over the dashboard
status: Done
assignee: []
created_date: '2026-12-21T18:53:50Z'
updated_date: '2026-12-21T18:55:58Z'
labels:
  - tui
dependencies: []
ordinal: 1000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Pressing m replaces the whole dashboard with the model picker, so the text and its result are out of sight while you switch models. Show the picker as a box over the dashboard instead, and keep the picker's keys and downloads working.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 m opens the picker as a box over the dashboard
- [x] #2 esc closes it and the dashboard is as before
- [x] #3 The picker works as before: choose, download, cancel, rescan, pasted links
- [x] #4 Small windows still show the picker's keys
- [x] #5 The first start (no model yet) still shows the picker on its own
- [x] #6 README and tests updated
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Done in the commit "Show the model picker as a box over the dashboard". Lip Gloss v2's Compositor draws the box over the faded dashboard; Canvas.Compose of plain layers ignores X/Y. Full screen stays for the first start and windows under 60x16.
<!-- SECTION:NOTES:END -->
