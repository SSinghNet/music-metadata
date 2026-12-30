package metadata

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	pb "github.com/SSinghNet/music-contracts/gen/go/music/metadata/v1"
	"google.golang.org/genproto/googleapis/type/date"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/SSinghNet/music-metadata/internal/musicbrainz"
)

var releaseTypeNames = map[pb.ReleaseType]string{
	pb.ReleaseType_RELEASE_TYPE_ALBUM:     "album",
	pb.ReleaseType_RELEASE_TYPE_EP:        "ep",
	pb.ReleaseType_RELEASE_TYPE_SINGLE:    "single",
	pb.ReleaseType_RELEASE_TYPE_BROADCAST: "broadcast",
	pb.ReleaseType_RELEASE_TYPE_OTHER:     "other",
}

func artistMessage(a musicbrainz.Artist) *pb.Artist {
	out := &pb.Artist{
		Id:             a.ID,
		Name:           a.Name,
		SortName:       a.SortName,
		Type:           artistType(a.Type),
		Disambiguation: a.Disambiguation,
		Country:        a.Country,
		BeginDate:      partialDate(a.LifeSpan.Begin),
		EndDate:        partialDate(a.LifeSpan.End),
		Ended:          a.LifeSpan.Ended,
		Genres:         genres(a.Genres),
		Links:          links(a.Relations),
		Rating:         rating(a.Rating),
	}
	if a.Area != nil {
		out.Area = a.Area.Name
	}
	for _, alias := range a.Aliases {
		if alias.Type != "Search hint" && alias.Name != a.Name && !slices.Contains(out.Aliases, alias.Name) {
			out.Aliases = append(out.Aliases, alias.Name)
		}
	}
	return out
}

func artistSummary(a musicbrainz.Artist) *pb.ArtistSummary {
	return &pb.ArtistSummary{
		Id:             a.ID,
		Name:           a.Name,
		Type:           artistType(a.Type),
		Disambiguation: a.Disambiguation,
		Country:        a.Country,
	}
}

func labelMessage(l musicbrainz.Label) *pb.LabelDetails {
	return &pb.LabelDetails{
		Id:        l.ID,
		Name:      l.Name,
		Country:   l.Country,
		BeginDate: partialDate(l.LifeSpan.Begin),
		EndDate:   partialDate(l.LifeSpan.End),
		Ended:     l.LifeSpan.Ended,
		Links:     links(l.Relations),
		Parents:   currentOwners(l.Relations),
	}
}

func currentOwners(relations []musicbrainz.Relation) []*pb.LabelRef {
	var out []*pb.LabelRef
	for _, r := range relations {
		owned := r.Type == "label ownership" && r.Direction == "backward"
		if !owned || r.Ended || r.Label == nil || slices.ContainsFunc(out, func(known *pb.LabelRef) bool { return known.GetId() == r.Label.ID }) {
			continue
		}
		out = append(out, &pb.LabelRef{Id: r.Label.ID, Name: r.Label.Name})
	}
	return out
}

func releaseMessage(rg musicbrainz.ReleaseGroup) *pb.Release {
	return &pb.Release{
		Id:               rg.ID,
		Title:            rg.Title,
		ArtistCredits:    artistCredits(rg.ArtistCredit),
		PrimaryType:      releaseType(rg.PrimaryType),
		SecondaryTypes:   rg.SecondaryTypes,
		FirstReleaseDate: partialDate(rg.FirstReleaseDate),
		Disambiguation:   rg.Disambiguation,
		Genres:           genres(rg.Genres),
		Links:            links(rg.Relations),
		CoverArtUrl:      releaseCoverURL(rg.ID),
		Rating:           rating(rg.Rating),
	}
}

func releaseSummary(rg musicbrainz.ReleaseGroup) *pb.ReleaseSummary {
	return &pb.ReleaseSummary{
		Id:               rg.ID,
		Title:            rg.Title,
		ArtistCredits:    artistCredits(rg.ArtistCredit),
		PrimaryType:      releaseType(rg.PrimaryType),
		SecondaryTypes:   rg.SecondaryTypes,
		FirstReleaseDate: partialDate(rg.FirstReleaseDate),
		CoverArtUrl:      releaseCoverURL(rg.ID),
	}
}

func editionMessage(r musicbrainz.Release) *pb.Edition {
	out := &pb.Edition{
		Id:             r.ID,
		Title:          r.Title,
		Date:           partialDate(r.Date),
		Country:        r.Country,
		Barcode:        r.Barcode,
		Disambiguation: r.Disambiguation,
	}
	for _, info := range r.LabelInfo {
		label := &pb.Label{CatalogNumber: info.CatalogNumber}
		if info.Label != nil {
			label.Id, label.Name = info.Label.ID, info.Label.Name
		}
		out.Labels = append(out.Labels, label)
	}
	for _, m := range r.Media {
		medium := &pb.Medium{Position: m.Position, Format: m.Format, Title: m.Title}
		for _, t := range m.Tracks {
			medium.Tracks = append(medium.Tracks, &pb.Track{
				Position:      t.Position,
				Number:        t.Number,
				Title:         t.Title,
				Duration:      duration(t.Length),
				RecordingId:   t.Recording.ID,
				ArtistCredits: artistCredits(t.ArtistCredit),
			})
		}
		out.Media = append(out.Media, medium)
	}
	return out
}

func editionSummaries(releases []musicbrainz.Release) []*pb.EditionSummary {
	releases = slices.SortedFunc(slices.Values(releases), func(a, b musicbrainz.Release) int {
		return cmp.Or(
			trueFirst(a.Status == "Official", b.Status == "Official"),
			cmp.Compare(sortableDate(a.Date), sortableDate(b.Date)),
			cmp.Compare(a.ID, b.ID),
		)
	})
	var out []*pb.EditionSummary
	for _, r := range releases {
		summary := &pb.EditionSummary{
			Id:             r.ID,
			Title:          r.Title,
			Disambiguation: r.Disambiguation,
			Date:           partialDate(r.Date),
			Country:        r.Country,
			Status:         r.Status,
			Format:         combinedFormat(r.Media),
		}
		for _, m := range r.Media {
			summary.TrackCount += m.TrackCount
		}
		out = append(out, summary)
	}
	return out
}

func combinedFormat(media []musicbrainz.Medium) string {
	var formats []string
	counts := map[string]int{}
	for _, m := range media {
		if m.Format == "" {
			continue
		}
		if counts[m.Format] == 0 {
			formats = append(formats, m.Format)
		}
		counts[m.Format]++
	}
	for i, format := range formats {
		if count := counts[format]; count > 1 {
			formats[i] = strconv.Itoa(count) + "×" + format
		}
	}
	return strings.Join(formats, " + ")
}

func recordingMessage(r musicbrainz.Recording) *pb.Recording {
	return &pb.Recording{
		Id:               r.ID,
		Title:            r.Title,
		ArtistCredits:    artistCredits(r.ArtistCredit),
		Duration:         duration(r.Length),
		Disambiguation:   r.Disambiguation,
		FirstReleaseDate: partialDate(r.FirstReleaseDate),
		Releases:         releasesContaining(r.Releases),
	}
}

func releasesContaining(editions []musicbrainz.Release) []*pb.ReleaseSummary {
	official := map[string]bool{}
	var groups []musicbrainz.ReleaseGroup
	for _, edition := range editions {
		group := edition.ReleaseGroup
		if _, seen := official[group.ID]; !seen {
			groups = append(groups, group)
		}
		official[group.ID] = official[group.ID] || edition.Status == "Official"
	}
	slices.SortFunc(groups, func(a, b musicbrainz.ReleaseGroup) int {
		return cmp.Or(
			trueFirst(official[a.ID], official[b.ID]),
			cmp.Compare(sortableDate(a.FirstReleaseDate), sortableDate(b.FirstReleaseDate)),
			cmp.Compare(a.ID, b.ID),
		)
	})
	var out []*pb.ReleaseSummary
	for _, group := range groups {
		out = append(out, releaseSummary(group))
	}
	return out
}

func trackMatch(r musicbrainz.Recording) *pb.ReleaseMatch {
	track := &pb.ReleaseSummary{Title: r.Title, ArtistCredits: artistCredits(r.ArtistCredit), FirstReleaseDate: partialDate(r.FirstReleaseDate)}
	if group := mainReleaseOf(r); group.ID != "" {
		track.Id, track.CoverArtUrl = group.ID, releaseCoverURL(group.ID)
		track.PrimaryType, track.SecondaryTypes = releaseType(group.PrimaryType), group.SecondaryTypes
	}
	return &pb.ReleaseMatch{Release: track, RecordingId: r.ID}
}

func mainReleaseOf(r musicbrainz.Recording) musicbrainz.ReleaseGroup {
	if len(r.Releases) == 0 {
		return musicbrainz.ReleaseGroup{}
	}
	return slices.MinFunc(r.Releases, func(a, b musicbrainz.Release) int {
		return cmp.Or(
			trueFirst(a.ReleaseGroup.ID != "", b.ReleaseGroup.ID != ""),
			trueFirst(a.Status == "Official", b.Status == "Official"),
			cmp.Compare(len(a.ReleaseGroup.SecondaryTypes), len(b.ReleaseGroup.SecondaryTypes)),
			cmp.Compare(sortableDate(a.Date), sortableDate(b.Date)),
			cmp.Compare(a.ReleaseGroup.ID, b.ReleaseGroup.ID),
		)
	}).ReleaseGroup
}

func duration(milliseconds int64) *durationpb.Duration {
	if milliseconds <= 0 {
		return nil
	}
	return durationpb.New(time.Duration(milliseconds) * time.Millisecond)
}

func artistCredits(credits []musicbrainz.ArtistCredit) []*pb.ArtistCredit {
	var out []*pb.ArtistCredit
	for _, c := range credits {
		out = append(out, &pb.ArtistCredit{ArtistId: c.Artist.ID, Name: c.Name, JoinPhrase: c.JoinPhrase})
	}
	return out
}

func genres(source []musicbrainz.Genre) []*pb.Genre {
	var out []*pb.Genre
	for _, g := range source {
		out = append(out, &pb.Genre{Name: g.Name, Votes: g.Count})
	}
	slices.SortFunc(out, func(a, b *pb.Genre) int {
		return cmp.Or(cmp.Compare(b.Votes, a.Votes), cmp.Compare(a.Name, b.Name))
	})
	return out
}

func links(relations []musicbrainz.Relation) []*pb.Link {
	var out []*pb.Link
	for _, r := range relations {
		if r.URL.Resource != "" {
			out = append(out, &pb.Link{Type: r.Type, Url: r.URL.Resource})
		}
	}
	return out
}

func rating(r musicbrainz.Rating) *pb.Rating {
	if r.Value == nil {
		return nil
	}
	return &pb.Rating{Value: *r.Value, Votes: r.Votes}
}

func wikidataID(relations []musicbrainz.Relation) string {
	for _, r := range relations {
		if r.Type == "wikidata" {
			return r.URL.Resource[strings.LastIndex(r.URL.Resource, "/")+1:]
		}
	}
	return ""
}

func releaseCoverURL(releaseGroupID string) string {
	return "https://coverartarchive.org/release-group/" + releaseGroupID + "/front-1200"
}

func editionCoverURL(editionID string) string {
	return "https://coverartarchive.org/release/" + editionID + "/front-1200"
}

func artistType(name string) pb.ArtistType {
	return pb.ArtistType(pb.ArtistType_value["ARTIST_TYPE_"+strings.ToUpper(name)])
}

func releaseType(name string) pb.ReleaseType {
	return pb.ReleaseType(pb.ReleaseType_value["RELEASE_TYPE_"+strings.ToUpper(name)])
}

func partialDate(value string) *date.Date {
	var parts [3]int32
	for i, text := range strings.SplitN(value, "-", 3) {
		n, err := strconv.ParseInt(text, 10, 32)
		if err != nil {
			break
		}
		parts[i] = int32(n)
	}
	if parts[0] == 0 {
		return nil
	}
	return &date.Date{Year: parts[0], Month: parts[1], Day: parts[2]}
}

func sortableDate(value string) string {
	const unknown = "9999-99-99"
	return value + unknown[min(len(value), len(unknown)):]
}

func trueFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	default:
		return 1
	}
}
