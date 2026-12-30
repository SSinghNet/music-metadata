# 10. Wait for MusicBrainz's renewed budget

## Status

Accepted, 2026-12-30. Changes the first rule of ADR 9 for MusicBrainz. Corrected the same day: the `search` limit is shared too.

## Context

During an import of 3,065 releases on 2026-12-30, MusicBrainz answered about 62 requests in 179 seconds and refused about 95, although we never sent more than 1 a second. The import took about 14 seconds for each release.

Sixteen requests sent about 4 seconds apart showed why. All 8 refusals had `X-RateLimit-Zone: global` and the text "The MusicBrainz web server is currently busy". None named our address or our User-Agent. The answers had `X-RateLimit-Limit: 1900` and a reset time on every second full second. As in ADR 9, all clients share a budget that renews every 2 seconds and was used up after about 0.8 to 1.3 seconds.

A packet capture of the import showed that every request sent in one half of the 2 seconds was refused. Part of that was our timing. A retry goes out 1 second after the refusal arrives, so each round trip moved the requests a little later, until all of them missed the budget. ADR 9 then searched for it again, one refusal at a time. A simulation of this with budgets of about 0.8 seconds gave 0.36 to 0.39 answers a second, and 0.35 were measured.

## Decision

- The client remembers when the last answered request was sent. After a refusal, a request that would come too late to be retried before the next renewal waits for the same moment of the next 2 seconds.
- After 5 answers in a row, one request goes at the normal time. If it is answered, requests go back to 1 a second.
- If a request at the normal time is refused, the remembered moment moves 0.1 seconds earlier, because two requests 1 second apart only fit if the first comes early. Once that is too early and is refused, it moves back and stays there until requests are at 1 a second again.
- After a second refusal in a row, the remembered moment moves 0.236 seconds earlier. After a third it is forgotten, and the rule of ADR 9 searches for the budget again.
- This applies only to clients with a `Renewal`, which only MusicBrainz has. A `Renewal` that leaves no time for a retry is ignored.
- The first refusal starts a count. Five minutes later, the log says how many requests each host refused, with one line for each limit it named.

## Consequences

- Requests are never closer together than 1 second, and `Retry-After` is still followed. We send fewer requests than before.
- The table is from a simulation with the real client: 20 random starts of 20 minutes each, with one lookup after another. "Varying" budgets differ by up to 0.25 seconds each time. "Pausing" means that 4 of 10 lookups come up to 1.5 seconds after the previous one.

| Budget lasts | Answers a second before, steady | After | Before, pausing | After |
| --- | --- | --- | --- | --- |
| 0.45 s | 0.27 | 0.50 | 0.26 | 0.46 |
| 0.8 s, varying | 0.39 | 0.50 | 0.39 | 0.49 |
| 0.95 s, varying | 0.45 | 0.51 | 0.45 | 0.51 |
| 1.1 s | 1.00 | 0.98 | 0.61 | 0.58 |
| 1.1 s, varying | 0.54 | 0.56 | 0.52 | 0.53 |
| 1.2 s, varying | 0.66 | 0.64 | 0.59 | 0.56 |
| 1.3 s, varying | 0.98 | 0.88 | 0.68 | 0.60 |
| 1.5 s, varying | 1.00 | 0.99 | 0.77 | 0.64 |

- Refusals fall from 0.41 to 0.62 a second to about 0.10 to 0.15, when the budget lasts up to 1.1 seconds and varies, or less.
- With a budget of about 1.2 seconds or more, this is somewhat slower than before, by up to about a sixth for an import with pauses. When MusicBrainz refuses nothing, nothing changes.
- The first version tried full speed after 10 answers and did not move the remembered moment. With budgets of 1.1 to 1.5 seconds it lost up to 0.4 answers a second.
- A person's lookup while nothing else runs can wait longer in the worst case, 15 seconds instead of 11 in the simulation, but is faster on average with short budgets.
- If MusicBrainz changes the 2 seconds, the remembered moment keeps failing and the rule of ADR 9 applies. This was not measured against the live service, because a second client would have broken the limit during the import.
- `global` and `search` in the log are limits that all clients share, and do not mean that our own requests are too many. [MetaBrainz explained on 2026-12-29](https://blog.metabrainz.org/2026/12/29/overloaded-apis-503-responses-and-the-global-rate-limit/) that it lets through about 800 requests a second in total, and at most 400 searches a second. Any other limit in the log needs a look.
- Both limits are paced the same way. In the first 40 minutes after the release, 52 of 476 refusals named `search`. Whether that limit renews at the same moment as the other was not measured.
