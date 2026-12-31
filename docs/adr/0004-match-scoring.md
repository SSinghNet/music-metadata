# 4. Match scoring

## Status

Accepted, 2026-12-20.

## Context

Scraped titles have to be matched to MusicBrainz. Its search score is relative to the other results, so the top result can score 100 and still be wrong.

## Decision

- Confidence is title similarity times artist similarity, from edit distance on normalized text. A match needs 0.8.
- Titles with different numbers score at most 0.5, so "Vol. 1" does not match "Vol. 2".
- Edition words at the end of a title, "(feat. X)", and the articles "a" and "the" are ignored at a small cost. "The" in an artist name is too. Ignored edition words are reported, as described in ADR 5.
- "Self-titled" and "s/t" are read as the artist's name.
- "OST" and "Original Motion Picture Soundtrack" are read as "soundtrack". A score stays different from a soundtrack. If both titles have such wording, only the rest of the titles is compared, at a small cost if the wording differs.
- A credited artist before a colon at the start of a title is ignored at a small cost.
- Any other bracketed text in a scraped title is ignored, for a score of 0.85, only if the release is within 14 days of `reference_date` and the text does not name another version, such as remixes, live or a volume.
- A subtitle after a colon in a scraped title is ignored under the same conditions and for the same score.
- The search also looks for the title written as one word, so "Harbor Light" finds "Harborlight".
- Artists are compared one by one and as one joined string, because scraped names can be split or joined wrongly.
- A single scores lower when an album was requested.
- Equal albums are ordered by fewest secondary types, then distance from `reference_date`.
- A MusicBrainz title or artist name that starts with the whole scraped one scores 0.85, but only if the release date is known to the month and within 90 days of `reference_date`. Titles of live, remix, DJ-mix and demo releases are excluded. If two longer titles tie, there is no match. There is none either if one of the excluded releases has the same longer title, artist and date range.
- An album number in brackets, such as "(LP4)", is ignored under the conditions for bracketed text, if the release is an album without secondary types. It is not reported as an edition.
- Two kinds of release are doubtful matches, with a score of 0.8. Both must be albums, dated within 14 days of `reference_date`, and credited only to scraped artists, by exact name or alias:
  - A live album whose title is the scraped one followed by a bracket, colon or dash, such as "(Live)", and which credits every scraped artist. The rest of the title must not name a volume, part, remix, demo, or a numbered night, day, set or show, or have a number at its start, at its end or right after "live". Years and dates are allowed. A place that ends in a number, such as "Studio 54", is not, because it looks the same as a second volume.
  - An album without secondary types that has the scraped title and credits only some of several scraped artists, including the first.
- A doubtful match is accepted only after the search by artist ID has run, and any other match goes before it. It is rejected if either search finds another release that is not a live, remix, DJ-mix or demo release, credits one of the scraped artists or a similar name, and has a similar, longer or shorter title, at any date. A single does not count against the second kind.
- Bracketed notes in scraped artist names are ignored at a small cost.
- Spellings such as "V/A" and "Various" are read as "Various Artists".
- If nothing matches by name, artists are looked up by name, alias and sort name, and the search is repeated with their IDs.
- Only the first 5 artists are looked up. If more than 25 IDs are found, only artists with exactly the scraped name, as name, alias or sort name, are kept where there are any, and at most 100 IDs, shared evenly between the artists.
- Tracks skip live and unofficial releases, then prefer the earliest release, then the one named after the track.
- Remaining ties go to the lowest ID, because MusicBrainz returns equal results in varying order and has duplicate entries.
- Rules describe a kind of difference. Exceptions for single titles or artists are not added.

## Consequences

- A live track released only on a live album is not matched.
- Without `reference_date`, releases with the same title and artist cannot be told apart, and longer titles are not accepted.
- An unmatched release costs extra requests for the artist lookup.
- The limits on that lookup were added on 2026-12-31. Three artists with very common names made an address of over 12,000 characters, and 32 artists needed 33 requests, more than the 30 seconds of a call allow at one a second. A release found only through an ID that was left out is not matched.
- The wording rules for soundtracks, excluded releases with the same title, "the", subtitles and one-word titles were added on 2026-12-29. A check found "Easy Rider" matched to the soundtrack of "Deep Cover", the DJ mix "DJ-Kicks" by Djrum matched to an EP of the same title, and releases missed for these differences.
- The rules for album numbers and doubtful matches were added on 2026-12-30. An import missed "The Montreux Years" by Roberta Flack, "VOLUMES: ONE" by Bon Iver, "American Football (LP4)", "CIANI/ORKEST" by Suzanne Ciani with two others, and "Deuce" by Manu Delago and Max ZT.
- A doubtful match costs the extra requests of an unmatched release. If MusicBrainz lacks the scraped album but has a live album of that name from the same fortnight, or one by the first artist alone, that one is matched.
- The other rules came from 870 releases scraped on 2026-12-20. The weights and threshold were chosen by judgement.
