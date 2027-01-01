# 4. Match scoring

## Status

Accepted, 2026-12-20. Changed on 2027-01-01: an artist name that is only similar needs proof.

## Context

Scraped titles have to be matched to MusicBrainz. Its search score is relative to the other results, so the top result can score 100 and still be wrong.

## Decision

- Confidence is title similarity times artist similarity, from edit distance on normalized text. A match needs 0.8.
- An artist name that is only similar needs proof. Without it, a release that would match scores 0.75 and stays a candidate. One of these is enough:
  - MusicBrainz lists the scraped name as another name of that artist: an alias, the sort name or the credited name.
  - The release date and `reference_date` are both known to the day and at most 90 days apart. For a track, this is the recording's first release date, where MusicBrainz has one, because a reissue can be recent. If that first date has no day, the date is no proof, even if the release itself is dated to the day.
- Names are the same, and need no proof, if they differ only in case, accents, punctuation, spaces, "and" or "&", "the", or a bracketed note in the scraped name. "ACDC" is the same as "AC/DC". A longer name accepted by the rule for longer names below needs no other proof.
- With several artists, each credited artist is compared with each scraped one. Proof is needed if a scraped artist and a credited artist are both left without the same name on the other side. If only one side has an artist left, as with a guest that only MusicBrainz credits, none is needed. Scraped names that are joined in one text, also with "vs." or "y", are the same if they are the credited names in order, each under any of its names. A guest that only one side names does need proof if the scraped names are joined in one text.
- Titles with different numbers score at most 0.5, so "Vol. 1" does not match "Vol. 2".
- Numbers in titles are compared by value, however they are written, so the "Two" in "Volume Two" equals the "II" in "Volume II" and the "2" in "Volume 2". Other words, such as "Volume" and "Vol.", are still compared as text. These are read as numbers:
  - Roman numerals of two or more letters, up to 39, anywhere.
  - A single "i", "v" or "x", or a number word up to twelve, right after a series word such as "volume", "part" or "side", or as the last of several words, also when edition words follow. The "one" in "no one" is not a number, but the one in "No. One", with a full stop, is.
  - A letter from a to d right after a series word.
- Brackets that are ignored for their edition words still count if they number a volume, part or other series. "(Vol. 1 EP)" does not match "(Vol. 2 EP)" or a title without the volume. "(10th Anniversary Edition)" is still ignored, and so are guests, as in "(feat. No I.D.)".
- If one title names a version (live, remix, demo, acoustic, instrumental, sped up or slowed) in brackets, after a dash or after a colon, and the other does not, the title scores at most 0.5, and the rules below for longer titles, brackets and subtitles do not apply. The rule for doubtful matches still does. It is not another version if:
  - the found release has that secondary type, for albums only, because a remix release can also contain the original track,
  - the other title has the word without brackets, as in "Harbor Live",
  - the text also has "deluxe", "special", "expanded", "anniversary" or "bonus", as in "Deluxe Edition, Demos and Outtakes". In text such as "Legacy Edition with Live Tracks" or "Remastered + Demos", the added tracks are ignored in both titles and the rest is checked.
- For tracks, the recording's disambiguation counts as part of its title for this rule.
- Accents are ignored, and letters such as "ø", "ł" and "æ" are read as "o", "l" and "ae", but Japanese voicing marks and the parts of a Korean syllable are not, because they make another letter.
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
- If nothing matches by name, artists are looked up by name, alias and sort name, and the search is repeated with their IDs. This is skipped if the best release lacks only proof of its artist.
- Only the first 5 artists are looked up. If more than 25 IDs are found, only artists with exactly the scraped name, as name, alias or sort name, are kept where there are any, and at most 100 IDs, shared evenly between the artists.
- Tracks skip live and unofficial releases, then prefer the earliest release, then the one named after the track.
- Remaining ties go to the lowest ID, because MusicBrainz returns equal results in varying order and has duplicate entries.
- Rules describe a kind of difference. Exceptions for single titles or artists are not added.

## Consequences

- A live track released only on a live album is not matched.
- Without `reference_date`, releases with the same title and artist cannot be told apart, and longer titles are not accepted.
- An unmatched release costs extra requests for the artist lookup.
- The limits on that lookup were added on 2026-12-31. In tests with made-up artists, three names with 100 namesakes each made an address of over 12,000 characters, and a release by 32 artists needed 33 requests if none was found and 34 otherwise, more than the 30 seconds of a call allow at one a second. A release found only through an ID that was left out is not matched.
- The wording rules for soundtracks, excluded releases with the same title, "the", subtitles and one-word titles were added on 2026-12-29. A check found "Easy Rider" matched to the soundtrack of "Deep Cover", the DJ mix "DJ-Kicks" by Djrum matched to an EP of the same title, and releases missed for these differences.
- The rules for album numbers and doubtful matches were added on 2026-12-30. An import missed "The Montreux Years" by Roberta Flack, "VOLUMES: ONE" by Bon Iver, "American Football (LP4)", "CIANI/ORKEST" by Suzanne Ciani with two others, and "Deuce" by Manu Delago and Max ZT.
- The rules for written numbers, versions and voicing marks were added on 2026-12-31. An audit found that long titles differing only in a Roman numeral, a number word or "(Live)" scored above 0.8, and that "ガラス" equalled "カラス". The title scores of 518 scraped or imported releases that were matched after a first miss did not change.
- A track such as "Harbor Live" does not match a recording of that title with the disambiguation "live", because it looks the same as "Live Forever" and a live recording of it.
- A numeral or version word that only one side has for the same release is a miss. A wrong match is stored without notice, while a miss is retried and then shown to the admin.
- A doubtful match costs the extra requests of an unmatched release. If MusicBrainz lacks the scraped album but has a live album of that name from the same fortnight, or one by the first artist alone, that one is matched.
- The rule for similar artist names was decided by the owner on 2027-01-01. In a test, "Home" by The Beaches matched "Home" by The Beatles, because the names are 82% similar. A second check of similarity would have passed them too.
- MusicBrainz's search answers already contain the aliases and sort names, so the proof costs no extra request.
- Because the second search is skipped, a release that can only be found through an alias is not found if the first search has a similar artist without proof. It is not among the candidates either.
- A misspelled artist matches only if the release date is close. Otherwise it is a miss, also if MusicBrainz knows the release date only to the month or year.
- The other rules came from 870 releases scraped on 2026-12-20. The weights and threshold were chosen by judgement.
