# Review record: main

Target: main. Last reviewed commit: 79cc115, with no uncommitted changes.

## Rounds

- Rounds 1 to 9, 2026-12-15 and 2026-12-16: every finding fixed, dropped or settled. The fixed ones, and what each round checked, are in this file at 79cc115.
- Round 10, 2026-12-16, fast, 434368d..79cc115, ship; no finding.

## Settled decisions

Decisions no ADR holds; those of ADR 0017, 0018 and 0019 are not repeated here.

- git cannot bound an HTTPS connect, so nerve bounds and retries attempts of `fetch`, `push` and `ls-remote`; other git commands keep one attempt.
- Up to 3 attempts within the caller's budget. An attempt is stopped and tried again only when the remote has not answered within 15 s, seen through git's packet trace on fd 3; once it answers, the attempt may take what is left.
- No user doc says old `overlays/` files are no longer read: no migration help.
- A value the Brain sets is nerve's from then on, even where the checkout held it first and nothing was written. ADR 0018 says "once written"; sync.md says the wider rule.
- Drift is a value the Brain sets that its file holds otherwise than both the Brain and what nerve last wrote, a value there before nerve wrote it included.
- EvDropped keeps Project "" for the user settings; only syncing the user's file got its own kinds.

## Findings
