# 2. A release is a MusicBrainz release group

## Status

Accepted, 2026-12-20.

## Context

MusicBrainz separates an album (release group) from its pressings (releases). Tracks, labels and barcodes exist only on pressings.

## Decision

A `Release` is one release group, identified by its MusicBrainz ID. It carries one `Edition` with tracks and labels: the official pressing with the earliest date, then the lowest ID. A full date sorts before a partial date in the same period.

## Consequences

- The edition can be a regional pressing. For OK Computer it is the Japanese one.
- A lookup returns at most 25 pressings, so larger groups need an extra request to list the official ones.
