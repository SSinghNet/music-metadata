# 5. Report the requested edition

## Status

Accepted, 2026-12-20.

## Context

A deluxe or anniversary edition can have different tracks from the original, so the difference matters. MusicBrainz usually keeps both as editions of one release group and names the difference in the edition's title or disambiguation.

## Decision

- A match is still a release group. If the scraped title has text the group's title lacks, such as "Super Deluxe", the match returns it as `edition_note`.
- `edition_id` is the official edition whose title or disambiguation contains every word of the note, ignoring "edition" and "version". Ties go to the fewest extra words, then the date closest to `reference_date`, then the lowest ID.
- If no edition fits, `edition_id` is empty. Another edition is never substituted silently.
- `GetRelease` accepts `edition_id` and returns that edition. Without it, the edition from ADR 2 is returned.

## Consequences

- Callers must pass `edition_id` on to `GetRelease`, or they get the original's tracks.
- The original and the deluxe share one release ID. Callers that list them separately need the release ID and the edition together.
- A match with a note costs one extra request.
