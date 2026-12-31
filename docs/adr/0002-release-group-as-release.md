# 2. A release is a MusicBrainz release group

## Status

Accepted, 2026-12-20.

## Context

MusicBrainz separates an album (release group) from its pressings (releases). Tracks, labels and barcodes exist only on pressings.

## Decision

A `Release` is one release group, identified by its MusicBrainz ID. It carries one `Edition` with tracks and labels: an official pressing that has the release group's own title, then the earliest date, then the lowest ID. If no official pressing has that title, the earliest one is used. A full date sorts before a partial date in the same period.

The title rule was added on 2026-12-27, after "wor$t man in america" got its tracks from an earlier Japanese pressing with a translated title and translated track names.

## Consequences

- The edition can be a regional pressing. For OK Computer it is the Japanese one.
- A lookup returns at most 25 pressings, so larger groups need an extra request for each 100 official ones.
