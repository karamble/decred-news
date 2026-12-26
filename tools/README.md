# Tools

- `check` validates new issues against WRITING.md and their data files:
  `go run ./tools/check journal/202402.md`.
- `harvest` collects a range of months into `data/YYYYMM.json` from GitHub
  (through `gh`, the repositories in `../sources.json`) and data.dcr.pw:
  `go run ./tools/harvest -from 2026-12`. Run it in the repository root.
  It also lists the uploads of the YouTube channels in `sources.json`
  (through `yt-dlp`, throttled; a monthly run picks the month's uploads
  from the channel's public feed and downloads only those, a backfill of
  older months walks the whole upload list) and transcribes each one but
  Shorts into `transcripts/<id>.txt`, one at a time (ffmpeg, then `voxtype`
  with the model in `harvest/voxtype.toml`; the audio is deleted). If
  YouTube asks to sign in to prove the requests are not a bot, the YouTube
  part stops; it never signs in or works around the check. Transcripts
  are kept out of git. `-videos-only` adds just the uploads to existing
  data files (`make videos FROM=... TO=...`); `-transcribe=false` skips the
  transcripts.
