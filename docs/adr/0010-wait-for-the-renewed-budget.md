# 10. Wait for MusicBrainz's renewed budget

## Status

Accepted, 2026-12-30. Changes the first rule of ADR 9 for MusicBrainz.

## Context

During an import of 3,065 releases on 2026-12-30, MusicBrainz answered about 62 requests in 179 seconds and refused about 95, although we never sent more than 1 a second. The import took about 14 seconds for each release.

Sixteen requests sent about 4 seconds apart showed why. All 8 refusals had `X-RateLimit-Zone: global` and the text "The MusicBrainz web server is currently busy". None named our address or our User-Agent. The answers had `X-RateLimit-Limit: 1900` and a reset time on every second full second. As in ADR 9, all clients share a budget that renews every 2 seconds and was used up after about 0.8 to 1.3 seconds.

A packet capture of the import showed that every request sent in one half of the 2 seconds was refused. Part of that was our timing. A retry goes out 1 second after the refusal arrives, so each round trip moved the requests a little later, until all of them missed the budget. ADR 9 then searched for it again, one refusal at a time. A simulation of this gave 0.36 answers a second, the same as measured.

## Decision

- The client remembers when the last answered request was sent. After a refusal, a request that would come too late to be retried before the next renewal waits for the same moment of the next 2 seconds.
- After 10 answers in a row, one request goes at the normal time. If it is answered, requests go back to 1 a second.
- After a second refusal in a row, the remembered moment moves 0.236 seconds earlier. After a third it is forgotten, and the rule of ADR 9 searches for the budget again.
- This applies only to clients with a `Renewal`, which only MusicBrainz has.
- The first refusal starts a count. Five minutes later, one line in the log says how many requests were refused and which limit the server named.

## Consequences

- Requests are never closer together than 1 second, and `Retry-After` is still followed. We send fewer requests than before.
- In a simulation, answers rise from 0.36 to 0.48 a second when the budget lasts 0.8 seconds, and from 0.20 to 0.44 when it lasts 0.45. Refusals fall from 0.50 to 0.08 a second and from 0.63 to 0.13.
- When the budget lasts about 1.1 seconds there is no gain. Between about 1.4 and 1.7 seconds this is slower than before, by about a fifth to a quarter, because one request in 2 seconds is held back until the next try at full speed. When MusicBrainz refuses nothing, nothing changes.
- If MusicBrainz changes the 2 seconds, the remembered moment keeps failing and the rule of ADR 9 applies. This was not measured against the live service, because a second client would have broken the limit during the import.
- A limit other than `global` in the log means that our own requests are too many.
