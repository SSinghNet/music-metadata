# music-metadata

Stateless gRPC and HTTP service for looking up artists and releases. It merges MusicBrainz, ListenBrainz and Wikipedia, and needs no API keys. It stores nothing, so callers should save what they fetch.

The contract is in [music-contracts](https://github.com/SSinghNet/music-contracts).

## Run

```sh
go run ./cmd/server
```

gRPC listens on `GRPC_PORT` (9090) and HTTP on `PORT` (8081). Set `USER_AGENT` to identify a fork to the upstream APIs.

| HTTP | RPC |
| --- | --- |
| `GET /v1/search?query=radiohead` | `Search` |
| `GET /v1/artists/{id}` | `GetArtist` |
| `GET /v1/artists/{id}/releases?types=RELEASE_TYPE_ALBUM` | `ListArtistReleases` |
| `GET /v1/labels/{id}` | `GetLabel` |
| `GET /v1/releases/{id}` | `GetRelease` |
| `GET /v1/releases/{id}/editions` | `ListEditions` |
| `GET /v1/tracks/{id}` | `GetTrack` |
| `POST /v1/releases:match` | `MatchRelease` |

```sh
curl -X POST localhost:8081/v1/releases:match -d '{
  "title": "Igor",
  "artists": ["Tyler, The Creator"],
  "kind": "RELEASE_KIND_ALBUM"
}'
```

`Search` finds artists and releases. `types` limits it to one of them, or finds tracks with `ENTITY_TYPE_TRACK`, and `release_types` limits the releases to types such as `RELEASE_TYPE_EP`. Searches for releases and tracks look for each word in the title and the artist. Tracks need every word, but releases with only some of the words are found too. Each track has its own title, artists and date, with the ID, type and cover of one release it is on.

Calls that nobody is waiting for, such as imports, should send the gRPC metadata key `music-priority: background`. While both kinds wait for an upstream's rate limit, all other calls go first. Any other value, or no key, means a person is waiting.

`GET /healthz` reports health. There is also a CLI:

```sh
go run ./cmd/musicmetadata -query "Radiohead"
```

## Using the results

- IDs are MusicBrainz IDs. A merged ID still works, but the response carries the current one, so store the ID from the response.
- An empty `match` is normal for new music. The release may not be in MusicBrainz yet, so try again later.
- Set `reference_date` on every match. It tells apart releases with the same title, such as Weezer's self-titled albums, and lets a shortened title match its full one.
- If a match has an `edition_note`, such as "Deluxe Edition", the scraped title named a specific edition. Pass its `edition_id` to `GET /v1/releases/{id}?edition_id=` to get that edition's tracks and cover. If `edition_id` is empty, MusicBrainz does not list that edition, and the tracks would be the original's.
- `GET /v1/releases/{id}/editions` lists every edition of a release, official ones first, then the earliest. A release with more than 100 editions takes one MusicBrainz request for each 100.
- A track ID is a MusicBrainz recording ID, such as the `recording_id` of a track match. `GET /v1/tracks/{id}` lists each release the track appears on once, official ones first, then the earliest.
- `match` is also empty when two releases fit equally well. Both are in `candidates`.
- `unavailable_sources` lists optional sources that failed. Fetch again later to fill the gaps.
- `cover_art_url` is not checked and can return 404. With an `edition_id`, it is that edition's own cover if MusicBrainz lists one, and otherwise the release's.
- MusicBrainz allows 1 request per second per IP and drops searches when it is busy. Use deadlines of about 30 seconds, keep concurrency low, requests under 64 KB, and retry `UNAVAILABLE` and `DEADLINE_EXCEEDED`. `INTERNAL` means the source rejected the lookup or its answer was not valid, so an immediate retry will not help. Run one instance per IP.

## Licences

| Data | Licence |
| --- | --- |
| MusicBrainz names, dates, credits, links | CC0 |
| MusicBrainz genres and ratings | CC BY-NC-SA 3.0: non-commercial, with credit |
| Wikipedia `bio` and `description` | CC BY-SA 4.0: show `source_url` |
| `image_url` | Varies by image: show `image_credit` |
| Cover art | Varies by image |
