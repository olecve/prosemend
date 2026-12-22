---
id: TASK-9
title: Package the macOS app with the release
status: To Do
assignee: []
created_date: '2026-12-22T18:31:45Z'
labels:
  - macos
  - release
dependencies: []
priority: low
ordinal: 9000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
make package does not include Prosemend.app. Getting it to other people also needs it signed and notarized, or clear steps to open an unsigned app.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The macOS zip contains Prosemend.app next to prosemend and llama-server
- [ ] #2 The app finds prosemend inside the unpacked folder
- [ ] #3 Signing and notarization work with a Developer ID, or README explains how to open the app without one
- [ ] #4 The update script keeps the app up to date
<!-- AC:END -->
