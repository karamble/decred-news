# Writing a Decred Journal issue

From January 2024 on, each issue is written from one data file,
`data/YYYYMM.json`, made by `go run ./tools/harvest -from YYYY-MM`. The
file holds the month's merged pull requests, commits, releases and new
repositories on GitHub (the list in `sources.json`), chain figures, treasury
spends, Politeia votes and consensus agendas. Issues up to December 2023 are
the original Journal; their only addition is an `**Average price**: $X`
line at the top of their Network section, in their own style.

## Rules

- **Only what the data file says.** Every fact in the issue comes from the
  month's data file, and every development, release and proposal line links
  its source (pull request, release, proposal, transaction). Nothing from
  memory or other months.
- **For people, not for developers.** Say what changed for users, node
  operators, stakers and traders first; the internals only when they are the
  news. Skip dependency bumps, CI changes, typo fixes and refactors unless
  they matter, or fold them into one line.
- **Compact.** About 800 to 1500 words. Short bullets, plain sentences, past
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
6. `## Contributors` - one paragraph thanking everyone with merged work or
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
7. `## About this issue` - for backfilled issues: "This issue was written in
   2026 from the public record: GitHub, the Decred chain through
   data.dcr.pw, and Politeia. It covers development, governance and the
   network; community, media and market news of the time are not included."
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
