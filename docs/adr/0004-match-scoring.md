# 4. Match scoring

## Status

Accepted, 2026-12-20.

## Context

Scraped titles have to be matched to MusicBrainz. Its search score is relative to the other results, so the top result can score 100 and still be wrong.

## Decision

- Confidence is title similarity times artist similarity, from edit distance on normalized text. A match needs 0.8.
- Titles with different numbers score at most 0.5, so "Vol. 1" does not match "Vol. 2".
- Suffixes such as "(Deluxe Edition)" and "(feat. X)" are ignored at a small cost.
- Artists are compared one by one and as one joined string, because scraped names can be split or joined wrongly.
- A single scores lower when an album was requested.
- Equal albums are ordered by fewest secondary types, then distance from `reference_date`.
- Tracks skip live and unofficial releases, then prefer the earliest release.

## Consequences

- A live track released only on a live album is not matched.
- Without `reference_date`, releases with the same title and artist cannot be told apart.
- The weights and threshold were chosen by judgement and checked on a few examples. They have not been tuned on real scraped data.
