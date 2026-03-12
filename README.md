# package-footprint

`package-footprint` is a local terminal inventory tool for one job: give you a single, categorized view of globally installed packages across package managers, with footprint and path details that are otherwise spread across unrelated commands.

It is split into two layers:

- a shell collector that queries `brew`, `npm`, `bun`, `pip`, `uv`, `cargo`, and `gem`
- a Go + Bubble Tea TUI that lets you browse that inventory by package-manager type

## What It Looks Like

### Bubble Tea TUI

![package-footprint TUI overview](docs/screenshots/tui-overview.svg)

### Saved Summary Report

![package-footprint summary report](docs/screenshots/summary-report.svg)

## What This Tool Is

This is not a package manager. It is a cross-manager inventory browser.

It answers questions like:

- What do I have installed globally through `brew`, `npm`, `bun`, `pip`, `uv`, `cargo`, and `gem`?
- Which manager is consuming the most disk?
- Which specific package is the heaviest inside a manager?
- Where is a package actually installed?
- Where do the manager caches live?

## What It Shows

For each package manager, it collects:

- package count
- installed footprint
- cache footprint
- install roots
- cache roots
- bin roots
- per-package version
- per-package size estimate
- per-package path
- manager-specific notes

## Package Managers Covered

- Homebrew formulas and casks
- npm global packages
- Bun global packages
- Python packages visible to `python3 -m pip`
- `uv` tools
- Cargo installs
- Ruby gems

## Quick Start

Open the TUI:

```bash
cd ~/Desktop/package-footprint
./view.sh
```

Open the TUI without refreshing first:

```bash
./view.sh --no-refresh
```

Open the TUI in watch mode:

```bash
./watch.sh 60
```

Refresh the snapshot only:

```bash
./collect.sh --quiet
```

Open the saved text reports:

```bash
./view.sh summary
./view.sh full
```

## TUI Controls

- `tab`: switch between the manager list and package list
- `j` / `k` or arrow keys: move selection
- `/`: filter packages in the selected manager
- `s`: switch sorting between size and name
- `r`: refresh now
- `w`: toggle watch mode
- `q`: quit

## Modes

`./view.sh`

- builds the local Go binary if needed
- refreshes the inventory on startup
- opens the Bubble Tea interface

`./view.sh --no-refresh`

- skips the startup refresh
- uses the current `output/snapshot.json`
- starts faster when you just want to inspect existing data

`./watch.sh 60`

- opens the same TUI
- refreshes every 60 seconds
- useful if you are actively installing/uninstalling things

`./view.sh summary`

- does not open the TUI
- shows the saved compact text summary

`./view.sh full`

- does not open the TUI
- shows the saved full text report

## Project Layout

- [collect.sh](collect.sh): refreshes raw inventory data
- [main.go](main.go): entrypoint for the TUI
- [app.go](app.go): Bubble Tea layout, navigation, refresh behavior
- [data.go](data.go): snapshot loading and shared formatting helpers
- [render-report.js](render-report.js): generates the plain-text reports from the collected snapshot
- [view.sh](view.sh): builds and launches the app
- [watch.sh](watch.sh): launches watch mode

## Generated Files

The collector writes to `output/`:

- `snapshot.json`: structured data used by the TUI
- `summary.txt`: compact report
- `report.txt`: full text report
- `packages.tsv`: one row per package
- `managers.tsv`: one row per manager

These are generated artifacts and are ignored by git.

## Notes

- Size numbers are directory-size approximations.
- Cargo package rows show installed binary sizes, while Cargo cache size is tracked separately.
- The collector pins common Homebrew and user-level binary paths so the same toolchain is used consistently from Finder and from the terminal.

## Regenerating README Screenshots

The screenshots in `docs/screenshots/` are generated from live output:

```bash
cd ~/Desktop/package-footprint
./collect.sh --quiet
go run . --dump-ui --no-refresh --dump-width 154 --dump-height 36 > tmp/tui-overview.txt
cp output/summary.txt tmp/summary-view.txt
node scripts/render-readme-shot.js tmp/tui-overview.txt docs/screenshots/tui-overview.svg "package-footprint TUI overview"
node scripts/render-readme-shot.js tmp/summary-view.txt docs/screenshots/summary-report.svg "package-footprint summary report"
```
