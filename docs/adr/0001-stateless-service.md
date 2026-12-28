# 1. Stateless service

## Status

Accepted, 2026-12-20.

## Context

A future central service will ingest `new-music-agg` events, look them up here, and own all persisted data.

## Decision

This service has no database and no cache. Memory holds only rate limiter state and lookups in progress. Identical concurrent `GetArtist` and `GetRelease` calls share one lookup, if they have the same priority (ADR 8).

## Consequences

- Every sequential lookup calls the upstream APIs, so callers must store results.
- A shared lookup stops when its last caller leaves, so an abandoned one uses no more requests.
- The rate limiter is per process, and MusicBrainz limits by IP. Two instances on one IP would exceed the limit.
