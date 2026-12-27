# Writing a Decred Journal issue

From January 2024 on, each issue is written from one data file,
`data/YYYYMM.json`, made by `go run ./tools/harvest -from YYYY-MM`. The
file holds the month's merged pull requests, commits, releases and new
repositories on GitHub (the list in `sources.json`), chain figures, treasury
spends, Politeia votes and consensus agendas, and the uploads of the YouTube
channels in `sources.json` (the official Decred channel, DecredTV). The
harvest also transcribes each upload but Shorts into `transcripts/<id>.txt`;
the transcripts stay out of git and are only read to write the gists. Issues up to December 2023 are
the original Journal; their only addition is an `**Average price**: $X`
line at the top of their Network section, in their own style.

## Rules

- **Only what the data file says.** Every fact in the issue comes from the
  month's data file (and, for a video's gist, its transcript), and every
  development, release and proposal line links its source (pull request,
  release, proposal, transaction). Nothing from memory or other months.
- **For people, not for developers.** Say what changed for users, node
  operators, stakers and traders first; the internals only when they are the
  news. Skip dependency bumps, CI changes, typo fixes and refactors unless
  they matter, or fold them into one line.
- **Compact.** About 800 to 1500 words, not counting the Media section. Short bullets, plain sentences, past
  tense. A reader should get the month in five minutes.
- **Neutral.** The month's average price (`avgPriceUsd` in the data file)
  is the only price figure, a plain row in the Network table: no price talk,
  no predictions, no investment advice, no hype, and no name or link for
  where the price comes from. Report votes and outcomes as they were.
- **House style.** ASCII hyphens only, no em or en dashes, no emoji.
  Amounts as `8,177 DCR` and `$85,000`. GitHub handles as `@name`.
- **Never name the AI model providers behind our own products.**

## File

`journal/YYYYMM.md`, starting with front matter:

```yaml
---
title: Decred Journal - January 2024
month: 2024-01
summary: One sentence that says what the month was about.
highlights:
  - Three to five highlights, one sentence each, the most important first.
backfilled: true
---
```

`backfilled: true` marks issues written after the fact from public records
(January 2024 to November 2026). The page shows the title and highlights, so
the body starts with the first section and has no H1.

## Sections

Leave out a section the month has nothing for.

1. `## Network` - a table of the month's start and end: ticket price, ticket
   pool, supply, and an `| Average price | | $16.10 |` row; the ticket price
   range; mining difficulty change. Then one
   or two sentences: blocks, transactions, tickets bought, votes, fees.
2. `## Releases` - one bullet per release: **project version** (date), what
   it brings for users in one line, link.
3. `## Development` - `###` per project with activity, in this order where
   present: dcrd, dcrwallet, Decrediton, DCRDEX and Bison Wallet, Bison
   Relay, Cryptopower, vspd, dcrdata, Politeia, Lightning (dcrlnd),
   decred.org and docs, Other. Two to six bullets each, merged related pull
   requests together, links as `([#1234](url))`.
4. `## Governance` - proposals whose vote ended: **name** by @author,
   approved or rejected, yes share and turnout, amount, and one line on what
   it funds (from the proposal text). Then votes started and new proposals,
   treasury spends (amount in DCR with the USD value at the month's average
   price, `8,177 DCR (about $131,650 at the month's average price)`, date,
   link) and consensus agenda events.
5. `## Ecosystem` - community projects outside the decred organization:
   jzbz's Decred projects, decredcommunity's projects, new repositories.
6. `## Media` - the month's uploads of the official Decred YouTube channel,
   under `### Videos`, oldest first; every upload in the data file. Each
   video but a Short is a bold title line followed by its gist:

   ```
   **[Is Your Public Key a Ticking Time Bomb?](https://www.youtube.com/watch?v=NNTDwUq2OxE)** (December 22, 7 min)

   One or two paragraphs.
   ```

   - The title as in the data file, made ASCII (an em dash becomes " - ").
     After the date the length in minutes, and `live` for a past live
     stream: `(December 21, live, 73 min)`.
   - The gist is one or two paragraphs, at most 200 words, written from the
     transcript: what the video covers and what it argues, attributed to
     the speakers ("Jake Yocom-Piatt argues ..."), never stated as fact by
     the Journal. A short explainer usually needs one paragraph, a long
     talk two.
   - Names as the video description spells them (the transcript is
     machine-made and mishears names). Name a speaker only when the title,
     description or the Journal's own record makes it certain; otherwise
     "the host". No he or she for a speaker whose pronouns the video does
     not state: the name, "the host", or they.
   - A video or clip credited to a maker only in a transcript ("Phoenix
     Screen made a video ...") is "the channel's video"; name the maker
     only when a title or description does.
   - An upload without speech (a short screen demo whose transcript comes
     back empty) still gets a gist: one to three sentences from its title
     and description, saying what it shows, with no claim about narration
     or sound and without the description's money or fee figures.
   - No price talk, predictions or market calls, even from market videos:
     say what topics were discussed, not where the price is going.
   - No quotes longer than a few words, and nothing from the transcript is
     copied into the repository.
   - The former Bison Wallet team (bisoncraft): their work in Decred before
     they left is covered like any other, neutrally (the January 2026 Bison
     Wallet developer interview is listed with a gist, karamble
     2026-12-26). Their departure, renamed accounts and new project after
     leaving are never covered, and the team is never judged in the
     Journal's voice. bisoncraft is never a source.
   - Shorts get no gist: one closing line, `Shorts: [Title](url) (November
     8), [Title](url) (November 20).`
   - Leave the section out when the month has no uploads.
7. `## Contributors` - one paragraph thanking everyone with merged work or
   commits that month, by handle, in two groups: first the core
   contributors, with work in the decred organization (`decred/`
   repositories), then the community and ecosystem contributors (every
   other repository in sources.json: Bison Relay, Cryptopower, jzbz's and
   karamble's projects). Someone with work in both is thanked once, with
   the core contributors. Each group keeps the data file's order, most work
   first. The data file marks the core contributors (`"core": true`) and
   lists them first; data files harvested before December 2026 lack the
   field, so there a handle is core when it has a pull request or commit in
   a `decred/` repository. The form: "Thanks to everyone with merged work
   or commits in June. Core contributors in the decred organization:
   @davecgh, @jrick and @martonp. Community and ecosystem contributors:
   @karamble and @miki-totefu." (singular "contributor" for a group of one;
   leave out a group with nobody in it).
8. `## About this issue` - for backfilled issues: "This issue was written in
   2026 from the public record: GitHub, the Decred chain through
   data.dcr.pw, Politeia, and the official Decred YouTube channel. It covers
   development, governance, the network and the channel's videos; other
   community, media and market news of the time are not included."
   Link the data file:
   `https://github.com/karamble/decred-news/blob/master/data/YYYYMM.json`.

## January 2024

The original team left a partial draft for January 2024 (branch
`draft202401` of xaur/decred-news, copied to `data/202401.draft.md`). Its
release write-ups may be used next to the data file; credit it in the About
section.

## Cover

Each issue opens with its cover, `img/YYYYMM.01.768.webp`, placed as the
first line of the body: `![<Month YYYY> cover](../img/YYYYMM.01.768.webp)`.
The background is an abstract digital-light image (1536x768, no text or
logos) themed on the month's biggest story, generated with photoproduct;
`tools/cover/cover.sh background.png "<Month YYYY>" img/YYYYMM.01.768.webp`
adds the Decred logo tile and the "DECRED JOURNAL" box and writes an
optimised WebP.
