# Tools

- `check` validates new issues against WRITING.md and their data files:
  `go run ./tools/check journal/202402.md`.
- `harvest` collects a range of months into `data/YYYYMM.json` from GitHub
  (through `gh`, the repositories in `../sources.json`) and data.dcr.pw:
  `go run ./tools/harvest -from 2026-12`. Run it in the repository root.
