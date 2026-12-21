---
id: TASK-3
title: Build a macOS menu bar app with a correction panel
status: In Progress
assignee: []
created_date: '2026-12-21T20:58:18Z'
updated_date: '2026-12-21T21:09:08Z'
labels:
  - macos
dependencies: []
ordinal: 3000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A small native macOS app (Swift, in macos/) that is the entry point: it starts and stops the prosemend server itself, and a global hotkey opens a panel next to the selected text with the result as a diff, the modes, Replace, Copy and Why. Step 1 of the macOS UI; the model picker in the app and the menu bar extras come later.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The app starts prosemend -plain with the last model, stops it on quit, and uses a server that already runs (the dashboard) instead
- [ ] #2 A global hotkey reads the selected text and opens a panel near the mouse
- [x] #3 The panel shows the result as a word diff, refused fixes and warnings, and the modes
- [ ] #4 Enter replaces the selection, Cmd+C copies, W shows Why, Esc closes without changes
- [x] #5 The clipboard is put back after reading or replacing, and the text never leaves memory or the machine
- [x] #6 make macos-app builds dist/Prosemend.app; swift test covers the client and the diff
- [x] #7 ADR, README and CLAUDE.md updated
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built in 2b28e6c, with -engine last (92a9db6) and the SIGHUP fix (22827ee) found on the way. Checked: the app uses a running dashboard's server; with none it starts prosemend -plain -engine last and stops it and llama-server on quit; --render draws the panel. Open: AC 2 and 4 need the Accessibility permission granted by hand, then a try in real apps (hotkey, Copy, Paste, panel keys).
<!-- SECTION:NOTES:END -->
