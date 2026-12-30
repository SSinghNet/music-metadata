# 11. Rank artists and titles together in the release search

## Status

Accepted, 2026-12-30.

## Context

The owner wants the search for albums, EPs and singles to check artist names as well as titles. On 2026-12-30, a search of EPs for "burial" found 244, but the first 25 were all titled "Burial" or had it in the title. EPs by the artist Burial with other titles came later.

Looking for each word in the title, the artist and the credited name, as the search for tracks does, was tried first. It put artists that named an EP after themselves, such as "Burial Year" by Burial Year, ahead of both, because they match in every field. The other EPs by Burial started at place 30.

## Decision

- Each word must be in the title, the artist or the credited name. The artist and the credited name count 3 times. The title counts 5 times, but only if the word is not in the artist.
- The plain text is searched as before, as an alternative. Releases with only some of the words are still found, after the others.
- This applies only to `Search` for releases. The search for tracks and the queries of `Match` are unchanged.

## Consequences

- For "burial", EPs titled "Burial" come first and other EPs by Burial from place 12, so both are on the first page of 25.
- For "ok computer" and "burial untrue", the first result is still the album by Radiohead and the one by Burial.
- A title that is a common word in artist names moves down. Most of the first 25 albums for "blue" are now by artists called Blue. Adding the artist to the search finds such a title.
- The weights were checked with six searches. MusicBrainz's scores depend on how common a word is, so other searches can rank differently.
