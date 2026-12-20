# 3. Metadata sources

## Status

Accepted, 2026-12-20.

## Context

Last.fm was planned, but its API access needs a paid subscription. The central service stores results permanently, so source terms must allow that.

## Decision

- MusicBrainz is required. Its failure fails the request.
- ListenBrainz (listening stats, similar artists) and Wikipedia (text, artist image) are optional. Their failure is reported in `unavailable_sources`.
- Both optional sources are found through MusicBrainz IDs and links, never by name, so they cannot attach the wrong artist.

Not used:

- Deezer: its terms forbid building a separate database or keeping local copies.
- iTunes: artwork and previews are licensed only for promoting store content.
- Discogs: its terms could not be read, so storage rights are unconfirmed.
- TheAudioDB: the free tier is for development projects and limits results.

## Consequences

- No API keys are needed.
- Genres and ratings from MusicBrainz are non-commercial only.
- Similar artists come from an experimental ListenBrainz host and may stop working.
- ListenBrainz's terms of service have not been reviewed.
