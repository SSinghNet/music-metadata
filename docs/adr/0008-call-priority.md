# 8. Interactive calls go before background calls

## Status

Accepted, 2026-12-27.

## Context

Imports and a person using the admin pages share one limit of 1 MusicBrainz request per second. On 2026-12-27 MusicBrainz answered about half of all requests with 503 and `Retry-After: 1`, because of its own global load. An admin search during an import failed with `UNAVAILABLE` after 19 seconds, when its 10 attempts were used up.

## Decision

- A caller marks a call as background with the gRPC metadata key `music-priority: background`. Any other value, or no key, is interactive.
- For every upstream, waiting interactive calls take their turn before waiting background calls. Within a class, the order is first come, first served.
- A call that retries joins the back of its class again. While it waits out `Retry-After` or a backoff, it does not hold a turn, except as described in ADR 9.
- A call fails at once if the calls ahead of it leave no turn before its deadline, or if its retry is due after it.
- Interactive and background calls never share a lookup, so an interactive call cannot get stuck behind a background one.
- MusicBrainz requests get 30 attempts instead of 10. At 1 request per second, the usual deadline of 30 seconds ends the call first.
- `Search` looks up artists and releases at the same time, so one can use a turn while the other waits to retry.

## Consequences

- The limit for each upstream is unchanged. A request already sent is not interrupted.
- Background calls can wait until their deadline while interactive calls keep coming.
- The same lookup made with both priorities at once costs two sets of requests.
- When MusicBrainz stays unavailable, a call now takes its whole deadline and usually fails with `DEADLINE_EXCEEDED` instead of `UNAVAILABLE`.
- In a simulation of `Search` alone, with 60% of requests refused at random, failures within 30 seconds fell from 1.2% to under 0.1%. The number of requests stayed about the same.
