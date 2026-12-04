# Self-Update Scripts in Release Packages

## Status

Accepted

## Context and Problem Statement

The author installs prosemend from the release zips (v0.0.1 and v0.0.2 so far) and tests each one on Windows. A new
release meant downloading the zip by hand and moving `models/` (several GB), `style.md` and the edited `prompt-*.md`
files ([ADR 0009](0009-editable-prompts-in-files.md)) into the new folder. The author asked for "a script to auto
update similar to dreambridge". `dreambridge` ships `update.bat`, `update.ps1` and `update.sh` in its packages,
with `scripts/update_test.go` that runs them against a fake GitHub.

[ADR 0007](0007-download-catalog-models-from-the-picker.md) keeps prosemend's own outgoing requests to model
downloads the user starts. This record does not change that.

Decided by olecve on 2026-12-04. The options below other than the chosen one were not discussed; they are the
obvious alternatives, listed here for the record.

How does an installed package get to the newest release without losing the user's files?

## Decision Drivers

* One step (double-click on Windows) from an old to the newest release
* `models/`, `style.md` and `prompt-*.md` stay where they are
* A bad or partial download, or a file Windows holds open, never leaves a broken folder
* prosemend itself makes no new network requests
* Same approach and tests as `dreambridge`

## Considered Options

* Update scripts in the package, ported from `dreambridge`
* An update command inside prosemend
* No updater: download each release by hand

## Decision Outcome

Chosen option: "Update scripts in the package, ported from `dreambridge`", because the author asked for it, and
`dreambridge`'s scripts already handle the checksum, the rollback, a running program, two updates at once and
paths with `[ ]` in them, with tests.

### Consequences

* Good, because `update.bat` (Windows) and `./update.sh` (macOS) check the newest release on GitHub, ask, download
  the zip, check it against `SHA256SUMS`, and swap the program files. The previous files go to
  `.update/previous/`, and a failed swap puts them back.
* Good, because the Windows script picks the x64 or Arm package from the machine field in the installed
  `prosemend.exe`'s PE header, so an Arm install stays Arm. `dreambridge`'s script always took x64.
* Good, because prosemend stays as it was: the scripts are separate programs that reach GitHub only when the user
  runs them.
* Bad, because releases have only Windows zips for now (no macOS runner, see `README.md`), so `update.sh` finds no
  package until a macOS zip is uploaded to the release.
* Bad, because the scripts are shell and PowerShell, not Go, so they are tested by running them
  (`scripts/update_test.go`), not by unit tests.

### Confirmation

* `scripts/update_test.go` runs the scripts against a fake GitHub on localhost: install the newest release and keep
  the user's files, refuse a zip that does not match `SHA256SUMS`, refuse while prosemend runs, put the previous
  version back after a failed move, one update at a time, CRLF line ends in `update.bat`, and (Windows only) pick
  the package that matches the installed `prosemend.exe`.
* On macOS these tests run `update.sh`; CI runs them on Linux (`update.sh`) and Windows (`update.ps1`).
* Not yet confirmed: a real update from one GitHub release to the next.

## Pros and Cons of the Options

### Update scripts in the package, ported from `dreambridge`

* Good, because a running `prosemend.exe` is not involved: the script refuses while it runs, and Windows can then
  replace every file.
* Good, because the code and its tests already exist.
* Bad, because there are two scripts (PowerShell and sh) to keep in step.

### An update command inside prosemend

* Good, because it would be Go, in one place, and could show the new version in the dashboard.
* Bad, because Windows cannot replace a running `prosemend.exe`, so it would still need a helper process or script.
* Bad, because prosemend would make requests to GitHub, which ADR 0007 keeps out.

### No updater: download each release by hand

* Good, because there is nothing to build or test.
* Bad, because the user moves several GB of models and the edited files by hand for each release.

## More Information

* `scripts/update.sh`, `scripts/update.ps1`, `scripts/update.bat`, `scripts/update_test.go`, `scripts/package.sh`
* Ported from `dreambridge`'s `scripts/update.*` with the names changed (`PROSEMEND_UPDATE_API`,
  `PROSEMEND_UPDATE_PLATFORM`, `llamacpp/`).
* Revisit when releases leave pre-release (the scripts take the newest release, pre-releases included), when a
  macOS zip is published with each release, or when the user wants the dashboard to show that a newer release
  exists.
