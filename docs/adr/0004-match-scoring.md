# 4. Match scoring

## Status

Accepted, 2026-12-20.

## Context

Scraped titles have to be matched to MusicBrainz. Its search score is relative to the other results, so the top result can score 100 and still be wrong.

## Decision

- Confidence is title similarity times artist similarity, from edit distance on normalized text. A match needs 0.8.
- Titles with different numbers score at most 0.5, so "Vol. 1" does not match "Vol. 2".
- Edition words at the end of a title, "(feat. X)", and the articles "a" and "the" are ignored at a small cost. Ignored edition words are reported, as described in ADR 5.
- "Self-titled" and "s/t" are read as the artist's name.
- "OST" and "Original Motion Picture Soundtrack" are read as "soundtrack". A score stays different from a soundtrack.
- A credited artist before a colon at the start of a title is ignored at a small cost.
- Any other bracketed text in a scraped title is ignored, for a score of 0.85, only if the release is within 14 days of `reference_date` and the text does not name another version, such as remixes, live or a volume.
- Artists are compared one by one and as one joined string, because scraped names can be split or joined wrongly.
- A single scores lower when an album was requested.
- Equal albums are ordered by fewest secondary types, then distance from `reference_date`.
- A MusicBrainz title or artist name that starts with the whole scraped one scores 0.85, but only if the release date is known to the month and within 90 days of `reference_date`. Titles of live, remix, DJ-mix and demo releases are excluded. If two longer titles tie, there is no match.
- Bracketed notes in scraped artist names are ignored at a small cost.
- Spellings such as "V/A" and "Various" are read as "Various Artists".
- If nothing matches by name, artists are looked up by name, alias and sort name, and the search is repeated with their IDs.
- Tracks skip live and unofficial releases, then prefer the earliest release, then the one named after the track.
- Remaining ties go to the lowest ID, because MusicBrainz returns equal results in varying order and has duplicate entries.
- Rules describe a kind of difference. Exceptions for single titles or artists are not added.

## Consequences

- A live track released only on a live album is not matched.
- Without `reference_date`, releases with the same title and artist cannot be told apart, and longer titles are not accepted.
- An unmatched release costs extra requests for the artist lookup.
- The rules came from 870 releases scraped on 2026-12-20. The weights and threshold were chosen by judgement.
