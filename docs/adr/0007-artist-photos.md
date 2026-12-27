# 7. Artist photos come with their credit

## Status

Accepted, 2026-12-27.

## Context

`image_url` was the image of the artist's Wikipedia article, without its author or license. The owner wants artist photos on the site. Most free licenses require naming the author and the license. An article can also show an image that is not freely licensed.

## Decision

- Only images hosted on Wikimedia Commons are used, because Commons accepts only free files.
- `image_credit` holds the author, license, license address and file page, read from Commons. If the file asks for a specific attribution, that is the author.
- An image without a license, or without an author unless Commons says attribution is not required, is left out.
- `image_url` is Commons' 1280 pixel wide version, or the original if it is smaller.

## Consequences

- An artist lookup makes one more request, to Commons. If it fails, Wikipedia is listed in `unavailable_sources`, and the text is still returned.
- Whoever shows the photo must show its credit.
