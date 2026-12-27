# 6. Edition covers

## Status

Accepted, 2026-12-27.

## Context

`music-central` keeps each edition as its own release. `cover_art_url` was always the release group's cover, so a deluxe edition got the original's.

## Decision

- When `GetRelease` is given an `edition_id` and MusicBrainz reports a front cover for that edition, `cover_art_url` is the edition's own Cover Art Archive cover.
- Otherwise it is the release group's cover, as before. This includes lookups without `edition_id`, even though they return an edition.

## Consequences

- No extra request is needed, because MusicBrainz reports the cover in the edition lookup.
- An edition without a front cover shows the release group's, which can be the original's.
