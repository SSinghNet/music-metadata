# 9. Do not keep missing MusicBrainz's shared budget

## Status

Accepted, 2026-12-28. Changes one rule of ADR 8. For MusicBrainz, ADR 10 changes when the first rule applies.

## Context

On 2026-12-28, during an import, 8 of 11 interactive searches failed after 30 seconds, and the others took at most about 1 second. A packet capture showed one request every 1.00 seconds for 110 seconds, all refused with 503.

Response headers and send times fit one explanation. All clients share a budget of 400 requests that renews about every 2 seconds. It was used up within about half a second. Two things then went wrong:

- A full queue sent requests exactly 1 second apart. Once both halves of the 2 seconds fell outside the open part, every later request did too.
- `Retry-After: 1` ends just after the next turn, so a background call took that turn. An interactive call got every second turn, which was always the refused half.

This is not documented by MusicBrainz and can change.

## Decision

- After two or more refusals in a row, the next turn comes 1.236 intervals after the last request instead of 1. Repeated steps of that size spread evenly over any short period. The first refusal keeps the interval, because one refusal between two successes is normal.
- A background call gives up its turn if an interactive retry is due less than one interval later. ADR 8 let the background call go first.
- `Retry-After` is followed exactly, without added jitter and without the earlier 10 second cap. If it is longer than 10 seconds, all calls to that upstream wait, up to an hour.

The rules apply to every upstream and do not depend on the length of the period.

## Consequences

- Requests are never closer together than before.
- Five live searches for artists and releases during the same import took 3 to 16 seconds, and none failed.
- In a simulation with that budget during an import, failures within 30 seconds fell from 91% to 0 for such searches. With searches for one type, they fell from 60% to 0, and the import got about 1.4 times as many answers.
- A turn can stay unused for up to one interval while an interactive retry is due.
- Search is still slower than 1 request per second allows, because MusicBrainz refuses more than half of the requests.
