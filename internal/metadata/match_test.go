package metadata

import (
	"context"
	"errors"
	"fmt"
	"testing"

	pb "github.com/SSinghNet/music-contracts/gen/go/music/metadata/v1"
	"google.golang.org/genproto/googleapis/type/date"

	"github.com/SSinghNet/music-metadata/internal/musicbrainz"
)

func credit(names ...string) []musicbrainz.ArtistCredit {
	var out []musicbrainz.ArtistCredit
	for i, n := range names {
		c := musicbrainz.ArtistCredit{Name: n}
		if i < len(names)-1 {
			c.JoinPhrase = " & "
		}
		out = append(out, c)
	}
	return out
}

func matchAlbum(t *testing.T, groups []musicbrainz.ReleaseGroup, req *pb.MatchReleaseRequest) *pb.MatchReleaseResponse {
	t.Helper()
	req.Kind = pb.ReleaseKind_RELEASE_KIND_ALBUM
	catalog := &fakeCatalog{groups: musicbrainz.Page[musicbrainz.ReleaseGroup]{Items: groups}}
	resp, err := NewService(catalog).MatchRelease(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestMatchAlbumAccepts(t *testing.T) {
	cases := []struct {
		name, title, foundTitle string
		artists, foundArtists   []string
	}{
		{"exact", "OK Computer", "OK Computer", []string{"Radiohead"}, []string{"Radiohead"}},
		{"accents and quotes", "Dont Delete the Kisses", "Don’t Delete the Kisses", []string{"Beyonce"}, []string{"Beyoncé"}},
		{"deluxe suffix", "OK Computer (Deluxe Edition)", "OK Computer", []string{"Radiohead"}, []string{"Radiohead"}},
		{"split band name", "Igor", "IGOR", []string{"Tyler", "The Creator"}, []string{"Tyler, The Creator"}},
		{"whole band name", "Igor", "IGOR", []string{"Tyler, The Creator"}, []string{"Tyler, The Creator"}},
		{"joined collaborators", "Alfredo", "Alfredo", []string{"Freddie Gibbs and The Alchemist"}, []string{"Freddie Gibbs", "The Alchemist"}},
		{"punctuation only", "!!!", "!!!", []string{"!!!"}, []string{"!!!"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := matchAlbum(t, []musicbrainz.ReleaseGroup{{ID: "1", Title: c.foundTitle, ArtistCredit: credit(c.foundArtists...)}},
				&pb.MatchReleaseRequest{Title: c.title, Artists: c.artists})
			if resp.Match == nil {
				t.Fatalf("no match: %v", resp.Candidates)
			}
		})
	}
}

func TestMatchAlbumRejectsButKeepsCandidates(t *testing.T) {
	cases := []struct {
		name  string
		group musicbrainz.ReleaseGroup
	}{
		{"other volume", musicbrainz.ReleaseGroup{Title: "Mixtape Vol. 2", ArtistCredit: credit("Artist")}},
		{"other artist", musicbrainz.ReleaseGroup{Title: "Mixtape Vol. 1", ArtistCredit: credit("Somebody")}},
		{"single of the same name", musicbrainz.ReleaseGroup{Title: "Mixtape Vol. 1", PrimaryType: "Single", ArtistCredit: credit("Artist")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := matchAlbum(t, []musicbrainz.ReleaseGroup{c.group}, &pb.MatchReleaseRequest{Title: "Mixtape Vol. 1", Artists: []string{"Artist"}})
			if resp.Match != nil || len(resp.Candidates) != 1 {
				t.Fatalf("resp = %v", resp)
			}
		})
	}
}

func TestReferenceDateSeparatesSelfTitledAlbums(t *testing.T) {
	groups := []musicbrainz.ReleaseGroup{
		{ID: "blue", Title: "Weezer", FirstReleaseDate: "1994-05-10", ArtistCredit: credit("Weezer")},
		{ID: "black", Title: "Weezer", FirstReleaseDate: "2019-03-01", ArtistCredit: credit("Weezer")},
	}
	resp := matchAlbum(t, groups, &pb.MatchReleaseRequest{Title: "Weezer", Artists: []string{"Weezer"}, ReferenceDate: &date.Date{Year: 2019, Month: 3, Day: 4}})
	if resp.Match.GetRelease().GetId() != "black" {
		t.Fatalf("match = %v", resp.Match)
	}
}

func TestMatchTrackPrefersOriginalOfficialRelease(t *testing.T) {
	release := func(id, date, status string, secondary ...string) musicbrainz.Release {
		return musicbrainz.Release{Status: status, Date: date, ReleaseGroup: musicbrainz.ReleaseGroup{ID: id, SecondaryTypes: secondary}}
	}
	catalog := &fakeCatalog{
		recordings: []musicbrainz.Recording{
			{ID: "r1", Title: "Airbag", ArtistCredit: credit("Radiohead"), Releases: []musicbrainz.Release{
				release("bootleg", "1996", "Bootleg"),
				release("compilation", "1996", "Official", "Compilation"),
				release("ep", "1998-04-20", "Official"),
			}},
			{ID: "r2", Title: "Airbag", ArtistCredit: credit("Radiohead"), Releases: []musicbrainz.Release{release("album", "1997-05-21", "Official")}},
		},
		groups: musicbrainz.Page[musicbrainz.ReleaseGroup]{Items: []musicbrainz.ReleaseGroup{{ID: "album", Title: "OK Computer"}}},
	}
	resp, err := NewService(catalog).MatchRelease(context.Background(), &pb.MatchReleaseRequest{
		Title: "Airbag", Artists: []string{"Radiohead"}, Kind: pb.ReleaseKind_RELEASE_KIND_TRACK})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Match.GetRelease().GetTitle() != "OK Computer" || resp.Match.RecordingId != "r2" || len(resp.Candidates) != 3 {
		t.Fatalf("resp = %v", resp)
	}
}

func TestMatchWithNoResults(t *testing.T) {
	for _, kind := range []pb.ReleaseKind{pb.ReleaseKind_RELEASE_KIND_ALBUM, pb.ReleaseKind_RELEASE_KIND_TRACK} {
		resp, err := NewService(&fakeCatalog{}).MatchRelease(context.Background(), &pb.MatchReleaseRequest{Title: "x", Artists: []string{"y"}, Kind: kind})
		if err != nil || resp.Match != nil {
			t.Errorf("%v: resp=%v err=%v", kind, resp, err)
		}
	}
}

func TestMatchRejectsIncompleteRequests(t *testing.T) {
	for _, req := range []*pb.MatchReleaseRequest{
		{Artists: []string{"y"}, Kind: 1}, {Title: "x", Artists: []string{" "}, Kind: 1}, {Title: "x", Artists: []string{"y"}},
	} {
		if _, err := NewService(&fakeCatalog{}).MatchRelease(context.Background(), req); !errors.Is(err, ErrInvalid) {
			t.Errorf("%v: err = %v", req, err)
		}
	}
}

func TestExtendedTitleNeedsCloseDateAndNoVariant(t *testing.T) {
	base := musicbrainz.ReleaseGroup{Title: "Harbor (Original Score)", FirstReleaseDate: "2026-11-20", SecondaryTypes: []string{"Soundtrack"}, ArtistCredit: credit("Ana", "Bo")}
	changed := func(change func(*musicbrainz.ReleaseGroup)) musicbrainz.ReleaseGroup {
		rg := base
		change(&rg)
		return rg
	}
	cases := []struct {
		name  string
		group musicbrainz.ReleaseGroup
		want  bool
	}{
		{"close date", base, true},
		{"old release", changed(func(rg *musicbrainz.ReleaseGroup) { rg.FirstReleaseDate = "2019-11-20" }), false},
		{"year only", changed(func(rg *musicbrainz.ReleaseGroup) { rg.FirstReleaseDate = "2026" }), false},
		{"undated", changed(func(rg *musicbrainz.ReleaseGroup) { rg.FirstReleaseDate = "" }), false},
		{"remix version", changed(func(rg *musicbrainz.ReleaseGroup) { rg.SecondaryTypes = []string{"Remix"} }), false},
		{"longer word", changed(func(rg *musicbrainz.ReleaseGroup) { rg.Title = "Harborside Nights" }), false},
		{"other artist", changed(func(rg *musicbrainz.ReleaseGroup) { rg.ArtistCredit = credit("Someone Else") }), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := matchAlbum(t, []musicbrainz.ReleaseGroup{c.group}, &pb.MatchReleaseRequest{
				Title: "Harbor", Artists: []string{"Ana and Bo"}, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}})
			if (resp.Match != nil) != c.want {
				t.Fatalf("resp = %v", resp)
			}
		})
	}
}

func TestScrapedTitleLongerThanFoundTitleIsNotExtended(t *testing.T) {
	resp := matchAlbum(t, []musicbrainz.ReleaseGroup{{Title: "Harbor", FirstReleaseDate: "2026-11-20", ArtistCredit: credit("Ana")}},
		&pb.MatchReleaseRequest{Title: "Harbor Remixes", Artists: []string{"Ana"}, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}})
	if resp.Match != nil {
		t.Fatalf("match = %v", resp.Match)
	}
}

func TestArtistNameVariations(t *testing.T) {
	cases := []struct {
		name, wanted, found, released string
		want                          bool
	}{
		{"bracketed note", "Mira (Jo B. Lane)", "Mira", "2019-01-01", true},
		{"longer name, close date", "Nilo", "NILO ** 4ever", "2026-11-20", true},
		{"longer name, old date", "Nilo", "Nilo Santos", "2019-01-01", false},
		{"V/A", "V/A", "Various Artists", "2019-01-01", true},
		{"V.A.", "V.A.", "Various Artists", "2019-01-01", true},
		{"Various", "Various", "Various Artists", "2019-01-01", true},
		{"missing article", "Red Pines", "The Red Pines", "2019-01-01", true},
		{"extra article", "The Red Pines", "Red Pines", "2019-01-01", true},
		{"only an article in common", "The Pines", "The Court", "2026-11-20", false},
		{"similar initials", "V/B", "Various Artists", "2026-11-20", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := matchAlbum(t, []musicbrainz.ReleaseGroup{{Title: "Harbor", FirstReleaseDate: c.released, ArtistCredit: credit(c.found)}},
				&pb.MatchReleaseRequest{Title: "Harbor", Artists: []string{c.wanted}, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}})
			if (resp.Match != nil) != c.want {
				t.Fatalf("resp = %v", resp)
			}
		})
	}
}

func TestArtistIsResolvedByAliasOnlyWhenNameSearchFails(t *testing.T) {
	native := musicbrainz.Artist{ID: "a1", Name: "山田花子", SortName: "Yamada, Hanako"}
	release := musicbrainz.ReleaseGroup{ID: "rg1", Title: "Harbor", ArtistCredit: []musicbrainz.ArtistCredit{{Name: native.Name, Artist: musicbrainz.Artist{ID: "a1"}}}}
	request := func() *pb.MatchReleaseRequest {
		return &pb.MatchReleaseRequest{Title: "Harbor", Artists: []string{"Hanako Yamada"}, Kind: pb.ReleaseKind_RELEASE_KIND_ALBUM}
	}

	catalog := &fakeCatalog{artists: musicbrainz.Page[musicbrainz.Artist]{Items: []musicbrainz.Artist{{ID: "a2", Name: "Hanako"}, native}}, groupsByArtistID: []musicbrainz.ReleaseGroup{release}}
	resp, err := NewService(catalog).MatchRelease(context.Background(), request())
	if err != nil || resp.Match.GetRelease().GetId() != "rg1" {
		t.Fatalf("resp=%v err=%v", resp, err)
	}

	catalog = &fakeCatalog{groups: musicbrainz.Page[musicbrainz.ReleaseGroup]{Items: []musicbrainz.ReleaseGroup{{ID: "rg2", Title: "Harbor", ArtistCredit: credit("Hanako Yamada")}}}}
	resp, err = NewService(catalog).MatchRelease(context.Background(), request())
	if err != nil || resp.Match.GetRelease().GetId() != "rg2" || catalog.artistLookups != 0 {
		t.Fatalf("resp=%v err=%v lookups=%d", resp, err, catalog.artistLookups)
	}
}

func TestTrackPrefersReleaseNamedAfterItOnTheSameDay(t *testing.T) {
	on := func(id, title string) musicbrainz.Release {
		return musicbrainz.Release{Status: "Official", Date: "2026-10-16", ReleaseGroup: musicbrainz.ReleaseGroup{ID: id, Title: title}}
	}
	catalog := &fakeCatalog{recordings: []musicbrainz.Recording{{ID: "r1", Title: "Harbor", ArtistCredit: credit("Ana"),
		Releases: []musicbrainz.Release{on("ep", "Night Songs"), on("single", "Harbor")}}}}
	resp, err := NewService(catalog).MatchRelease(context.Background(), &pb.MatchReleaseRequest{
		Title: "Harbor", Artists: []string{"Ana"}, Kind: pb.ReleaseKind_RELEASE_KIND_TRACK})
	if err != nil || resp.Match.GetRelease().GetId() != "single" {
		t.Fatalf("resp=%v err=%v", resp, err)
	}
}

func TestEquallyExtendedTitlesAreAmbiguous(t *testing.T) {
	volume := func(title, released string) musicbrainz.ReleaseGroup {
		return musicbrainz.ReleaseGroup{Title: title, FirstReleaseDate: released, ArtistCredit: credit("Ana")}
	}
	request := func() *pb.MatchReleaseRequest {
		return &pb.MatchReleaseRequest{Title: "Harbor", Artists: []string{"Ana"}, ReferenceDate: &date.Date{Year: 2026, Month: 11, Day: 27}}
	}
	volumes := []musicbrainz.ReleaseGroup{volume("Harbor (Vol. I)", "2026-11-26"), volume("Harbor (Vol. II)", "2026-11-27")}
	if resp := matchAlbum(t, volumes, request()); resp.Match != nil || len(resp.Candidates) != 2 {
		t.Fatalf("resp = %v", resp)
	}
	resp := matchAlbum(t, append(volumes, volume("Harbor", "2020-01-01")), request())
	if resp.Match.GetRelease().GetTitle() != "Harbor" {
		t.Fatalf("exact title should win: %v", resp)
	}
}

func TestIdenticalReleasesMatchTheSameIDInAnyOrder(t *testing.T) {
	one := musicbrainz.ReleaseGroup{ID: "a", Title: "Harbor", FirstReleaseDate: "2026-11-20", ArtistCredit: credit("Ana")}
	two := one
	two.ID = "b"
	for _, groups := range [][]musicbrainz.ReleaseGroup{{one, two}, {two, one}} {
		resp := matchAlbum(t, groups, &pb.MatchReleaseRequest{Title: "Harbor", Artists: []string{"Ana"}})
		if resp.Match.GetRelease().GetId() != "a" {
			t.Fatalf("match = %v", resp.Match)
		}
	}
}

func TestTitleWordingVariations(t *testing.T) {
	cases := []struct {
		name, wanted, found, released string
		secondary                     []string
		want                          bool
	}{
		{"edition word without brackets", "Harbor Deluxe", "Harbor", "2019-01-01", nil, true},
		{"deluxe inside a title", "Deluxe Harbor", "Harbor", "2026-12-04", nil, false},
		{"OST", "Harbor (OST)", "Harbor: Original Motion Picture Soundtrack", "2019-01-01", []string{"Soundtrack"}, true},
		{"plain soundtrack", "Harbor Soundtrack", "Harbor (Official Motion Picture Soundtrack)", "2019-01-01", []string{"Soundtrack"}, true},
		{"soundtrack is not score", "Harbor (Original Score)", "Harbor (Original Soundtrack)", "2026-12-04", []string{"Soundtrack"}, false},
		{"article", "Harbor (Prelude)", "Harbor: The Prelude", "2019-01-01", nil, true},
		{"self-titled", "Self-Titled", "Ana Reyes", "2019-01-01", nil, true},
		{"s/t", "s/t", "Ana Reyes", "2019-01-01", nil, true},
		{"self-titled with a note", "Self-Titled (Gold)", "Ana Reyes", "2026-12-01", nil, true},
		{"album really called self-titled", "Self-Titled", "Self Titled", "2019-01-01", nil, true},
		{"self-titled is not any album", "Self-Titled", "Harbor", "2026-12-04", nil, false},
		{"credited name before title", "Ana Reyes: Complete Works", "Complete Works", "2019-01-01", nil, true},
		{"uncredited name before title", "Bo Lindqvist: Complete Works", "Complete Works", "2026-12-04", nil, false},
		{"bracketed note, same fortnight", "Harbor (All the Takes)", "Harbor", "2026-12-01", nil, true},
		{"bracketed note, earlier release", "Harbor (All the Takes)", "Harbor", "2026-10-20", nil, false},
		{"flips", "Harbor (Flips)", "Harbor", "2026-12-04", nil, false},
		{"remixes", "Harbor (Remixes)", "Harbor", "2026-12-04", nil, false},
		{"live", "Harbor (Live at Home)", "Harbor", "2026-12-04", nil, false},
		{"volume", "Harbor (Vol. II)", "Harbor", "2026-12-04", nil, false},
		{"part number", "Harbor (2)", "Harbor", "2026-12-04", nil, false},
		{"soundtrack of another film", "Harbor Lights (Music From the Soundtrack)", "Marble Court: Music From the Original Motion Picture Soundtrack", "2026-12-04", []string{"Soundtrack"}, false},
		{"soundtrack of the same film", "Harbor (Music From the Soundtrack)", "Harbor: Original Motion Picture Soundtrack", "2019-01-01", []string{"Soundtrack"}, true},
		{"soundtrack named only as such", "Soundtrack", "Original Soundtrack", "2019-01-01", []string{"Soundtrack"}, true},
		{"subtitle, same fortnight", "Harbor: A Tribute to Bo Lind", "Harbor", "2026-12-01", nil, true},
		{"subtitle, earlier release", "Harbor: A Tribute to Bo Lind", "Harbor", "2026-10-20", nil, false},
		{"live subtitle", "Harbor: Live at Home", "Harbor", "2026-12-04", nil, false},
		{"remix subtitle", "Harbor: The Remixes", "Harbor", "2026-12-04", nil, false},
		{"volume subtitle", "Harbor: Vol. II", "Harbor", "2026-12-04", nil, false},
		{"spacing", "Harbor Light", "Harborlight", "2019-01-01", nil, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := matchAlbum(t, []musicbrainz.ReleaseGroup{{Title: c.found, FirstReleaseDate: c.released, SecondaryTypes: c.secondary, ArtistCredit: credit("Ana Reyes")}},
				&pb.MatchReleaseRequest{Title: c.wanted, Artists: []string{"Ana Reyes"}, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}})
			if (resp.Match != nil) != c.want {
				t.Fatalf("resp = %v", resp)
			}
		})
	}
}

func TestMatchReportsTheRequestedEdition(t *testing.T) {
	edition := func(id, title, comment, released string) musicbrainz.Release {
		return musicbrainz.Release{ID: id, Title: title, Disambiguation: comment, Date: released, Status: "Official"}
	}
	editions := []musicbrainz.Release{
		edition("original", "Harbor", "", "1996-07-16"),
		edition("anniversary", "Harbor", "30th Anniversary Deluxe Edition", "2026-12-01"),
		edition("old-deluxe", "Harbor (deluxe)", "", "2006-01-01"),
		edition("deluxe", "Harbor", "Deluxe Edition", "2026-12-01"),
		{ID: "bootleg", Title: "Harbor", Disambiguation: "super deluxe", Status: "Bootleg"},
	}
	cases := []struct{ title, found, note, id string }{
		{"Harbor (Deluxe Edition)", "Harbor", "Deluxe Edition", "deluxe"},
		{"Harbor Deluxe", "Harbor", "Deluxe", "deluxe"},
		{"Harbor (30th Anniversary Edition)", "Harbor", "30th Anniversary Edition", "anniversary"},
		{"Harbor (Super Deluxe)", "Harbor", "Super Deluxe", ""},
		{"Harbor 30 Year Anniversary Edition", "Harbor", "30 Year Anniversary Edition", ""},
		{"Harbor 30th Anniversary Edition", "Harbor", "30th Anniversary Edition", "anniversary"},
		{"Harbor (^_^) EP", "Harbor (^_^)", "", ""},
		{"Harbor", "Harbor", "", ""},
		{"Harbor EP", "Harbor", "", ""},
		{"Harbor (feat. Bo)", "Harbor", "", ""},
		{"Harbor (Deluxe)", "Harbor (Deluxe)", "", ""},
	}
	for _, c := range cases {
		t.Run(c.title, func(t *testing.T) {
			catalog := &fakeCatalog{editions: editions, groups: musicbrainz.Page[musicbrainz.ReleaseGroup]{Items: []musicbrainz.ReleaseGroup{{ID: "rg", Title: c.found, ArtistCredit: credit("Ana")}}}}
			resp, err := NewService(catalog).MatchRelease(context.Background(), &pb.MatchReleaseRequest{
				Title: c.title, Artists: []string{"Ana"}, Kind: pb.ReleaseKind_RELEASE_KIND_ALBUM, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}})
			if err != nil || resp.Match == nil {
				t.Fatalf("resp=%v err=%v", resp, err)
			}
			if resp.Match.EditionNote != c.note || resp.Match.EditionId != c.id {
				t.Fatalf("note=%q id=%q", resp.Match.EditionNote, resp.Match.EditionId)
			}
			if (catalog.editionLookups > 0) != (c.note != "") {
				t.Fatalf("lookups = %d", catalog.editionLookups)
			}
		})
	}
}

func TestRequestedEditionSeparatesSelfTitledAlbums(t *testing.T) {
	on := func(released string) *date.Date { return partialDate(released) }
	deluxe := func(id, released string) []musicbrainz.Release {
		return []musicbrainz.Release{{ID: id, Title: "Ana", Disambiguation: "deluxe edition", Date: released, Status: "Official"}}
	}
	groups := []musicbrainz.ReleaseGroup{
		{ID: "blue", Title: "Ana", ArtistCredit: credit("Ana"), FirstReleaseDate: "1994-05-10"},
		{ID: "green", Title: "Ana", ArtistCredit: credit("Ana"), FirstReleaseDate: "2001-05-15"},
		{ID: "live", Title: "Ana", ArtistCredit: credit("Ana"), FirstReleaseDate: "2004-01-01", SecondaryTypes: []string{"Live"}},
	}
	for _, c := range []struct {
		name, title string
		reference   *date.Date
		editions    map[string][]musicbrainz.Release
		id, edition string
		lookups     int
	}{
		{"only an older album has it", "Ana (Deluxe Edition)", on("2004-03-25"), map[string][]musicbrainz.Release{"blue": deluxe("blue-deluxe", "2004-03-23")}, "blue", "blue-deluxe", 2},
		{"both have it", "Ana (Deluxe Edition)", on("2004-03-25"), map[string][]musicbrainz.Release{"blue": deluxe("blue-deluxe", "2004-03-23"), "green": deluxe("green-deluxe", "2011-01-01")}, "blue", "blue-deluxe", 2},
		{"the closest album has the closest edition", "Ana (Deluxe Edition)", on("2011-01-05"), map[string][]musicbrainz.Release{"blue": deluxe("blue-deluxe", "2004-03-23"), "green": deluxe("green-deluxe", "2011-01-01")}, "green", "green-deluxe", 2},
		{"none has it", "Ana (Deluxe Edition)", on("2004-03-25"), nil, "green", "", 2},
		{"an old edition of a namesake", "Ana (Deluxe Edition)", on("2001-05-15"), map[string][]musicbrainz.Release{"blue": deluxe("blue-deluxe", "2004-03-23")}, "green", "", 2},
		{"an undated edition of a namesake", "Ana (Deluxe Edition)", on("2004-03-25"), map[string][]musicbrainz.Release{"blue": deluxe("blue-deluxe", "")}, "green", "", 2},
		{"no reference date", "Ana (Deluxe Edition)", nil, map[string][]musicbrainz.Release{"green": deluxe("green-deluxe", "2011-01-01")}, "green", "green-deluxe", 2},
		{"a less likely release has it", "Ana (Deluxe Edition)", on("2004-03-25"), map[string][]musicbrainz.Release{"live": deluxe("live-deluxe", "2004-03-23")}, "green", "", 2},
		{"no edition is named", "Ana", on("2004-03-25"), map[string][]musicbrainz.Release{"blue": deluxe("blue-deluxe", "2004-03-23")}, "green", "", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			catalog := &fakeCatalog{editionsByGroup: c.editions, groups: musicbrainz.Page[musicbrainz.ReleaseGroup]{Items: groups}}
			resp, err := NewService(catalog).MatchRelease(context.Background(), &pb.MatchReleaseRequest{
				Title: c.title, Artists: []string{"Ana"}, Kind: pb.ReleaseKind_RELEASE_KIND_ALBUM, ReferenceDate: c.reference})
			if err != nil || resp.Match == nil {
				t.Fatalf("match = %v, error = %v", resp.GetMatch(), err)
			}
			if resp.Match.Release.Id != c.id || resp.Match.EditionId != c.edition || catalog.editionLookups != c.lookups {
				t.Errorf("got %s, edition %q after %d lookups, want %s, %q after %d", resp.Match.Release.Id, resp.Match.EditionId, catalog.editionLookups, c.id, c.edition, c.lookups)
			}
			if len(resp.Candidates) != len(groups) || resp.Candidates[0] != resp.Match {
				t.Errorf("the match is not the first of %d candidates", len(groups))
			}
			for _, other := range resp.Candidates[1:] {
				if other.EditionNote != "" || other.EditionId != "" || other.Release.Id == c.id {
					t.Errorf("candidate = %v", other)
				}
			}
		})
	}
}

func TestDateWithoutADayIsTheMiddleOfItsMonth(t *testing.T) {
	groups := []musicbrainz.ReleaseGroup{{ID: "1", Title: "Title", FirstReleaseDate: "2026-03", ArtistCredit: credit("Artist")}}
	for _, day := range []int32{1, 28} {
		resp := matchAlbum(t, groups, &pb.MatchReleaseRequest{
			Title: "Title (Songs From Home)", Artists: []string{"Artist"}, ReferenceDate: &date.Date{Year: 2026, Month: 3, Day: day},
		})
		if resp.Match == nil {
			t.Errorf("day %d: no match", day)
		}
	}
}

func TestVariantWithTheSameLongerTitleIsAmbiguous(t *testing.T) {
	group := func(title, released, artist string, secondary ...string) musicbrainz.ReleaseGroup {
		return musicbrainz.ReleaseGroup{Title: title, FirstReleaseDate: released, SecondaryTypes: secondary, ArtistCredit: credit(artist)}
	}
	accepted := group("Harbor: Ana", "2026-10-16", "Ana")
	for _, c := range []struct {
		name  string
		other musicbrainz.ReleaseGroup
		want  bool
	}{
		{"same title", group("Harbor - Ana", "2026-10-30", "Ana", "DJ-mix"), false},
		{"other title", group("Harbor: Remixes", "2026-10-30", "Ana", "Remix"), true},
		{"other artist", group("Harbor: Ana", "2026-10-30", "Bo", "DJ-mix"), true},
		{"old release", group("Harbor: Ana", "2019-10-30", "Ana", "DJ-mix"), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			resp := matchAlbum(t, []musicbrainz.ReleaseGroup{accepted, c.other}, &pb.MatchReleaseRequest{
				Title: "Harbor", Artists: []string{"Ana"}, ReferenceDate: &date.Date{Year: 2026, Month: 10, Day: 30}})
			if (resp.Match != nil) != c.want || len(resp.Candidates) != 2 {
				t.Fatalf("resp = %v", resp)
			}
		})
	}
	resp := matchAlbum(t, []musicbrainz.ReleaseGroup{group("Harbor", "2026-10-16", "Ana"), group("Harbor", "2026-10-30", "Ana", "Live")},
		&pb.MatchReleaseRequest{Title: "Harbor", Artists: []string{"Ana"}, ReferenceDate: &date.Date{Year: 2026, Month: 10, Day: 30}})
	if resp.Match == nil {
		t.Fatal("an exact title should still match")
	}
}

func TestSearchAlsoLooksForTheTitleAsOneWord(t *testing.T) {
	for title, want := range map[string]string{
		"Harbor Light":          "Harbor Light harborlight",
		"Harbor":                "Harbor",
		"Harbor Light (Deluxe)": "Harbor Light harborlight",
	} {
		if got := (wantedRelease{title: title}).searchTitle(); got != want {
			t.Errorf("%q: got %q, want %q", title, got, want)
		}
	}
}

func known(names ...string) []musicbrainz.ArtistCredit {
	credits := credit(names...)
	for i, name := range names {
		credits[i].Artist = musicbrainz.Artist{ID: name, Name: name}
	}
	return credits
}

func matchKnownArtists(t *testing.T, byName, byID []musicbrainz.ReleaseGroup, req *pb.MatchReleaseRequest) *pb.MatchReleaseResponse {
	t.Helper()
	req.Kind = pb.ReleaseKind_RELEASE_KIND_ALBUM
	catalog := &fakeCatalog{groups: musicbrainz.Page[musicbrainz.ReleaseGroup]{Items: byName}, groupsByArtistID: byID}
	for _, name := range req.Artists {
		catalog.artists.Items = append(catalog.artists.Items, musicbrainz.Artist{ID: name, Name: name})
	}
	resp, err := NewService(catalog).MatchRelease(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func expectMatch(t *testing.T, resp *pb.MatchReleaseResponse, want string) {
	t.Helper()
	if got := resp.Match.GetRelease().GetId(); got != want {
		t.Errorf("got %q, want %q: %v", got, want, resp)
	}
}

func TestLiveReleaseIsMatchedOnlyWithoutDoubt(t *testing.T) {
	ana, both := []string{"Ana Reyes"}, []string{"Ana Reyes", "Bo Lindqvist"}
	group := func(id, title, released, kind string, credits []musicbrainz.ArtistCredit, secondary ...string) musicbrainz.ReleaseGroup {
		return musicbrainz.ReleaseGroup{ID: id, Title: title, FirstReleaseDate: released, PrimaryType: kind, SecondaryTypes: secondary, ArtistCredit: credits}
	}
	album := func(title, released string, secondary ...string) musicbrainz.ReleaseGroup {
		return group("live", title, released, "Album", known(ana...), append(secondary, "Live")...)
	}
	studio := func(title, released, kind string, credits ...string) musicbrainz.ReleaseGroup {
		return group("studio", title, released, kind, known(credits...))
	}
	live := album("Harbor (Live)", "2026-12-04")
	for _, c := range []struct {
		name, title string
		artists     []string
		groups      []musicbrainz.ReleaseGroup
		want        string
	}{
		{"live in brackets", "Harbor", ana, []musicbrainz.ReleaseGroup{live}, "live"},
		{"live with a subtitle", "HARBOR: ONE", ana, []musicbrainz.ReleaseGroup{album("Harbor One: Songs From Concerts 2019-2023 Ana 6 Piece Band", "2026-12-04")}, "live"},
		{"longer name", "Harbor", ana, []musicbrainz.ReleaseGroup{album("Harbor Lights (Live)", "2026-12-04")}, ""},
		{"a month apart", "Harbor", ana, []musicbrainz.ReleaseGroup{album("Harbor (Live)", "2026-11-04")}, ""},
		{"undated", "Harbor", ana, []musicbrainz.ReleaseGroup{album("Harbor (Live)", "")}, ""},
		{"similar artist", "Harbor", ana, []musicbrainz.ReleaseGroup{group("live", "Harbor (Live)", "2026-12-04", "Album", known("Ana Reyez"), "Live")}, ""},
		{"live with an artist who was not scraped", "Harbor", ana, []musicbrainz.ReleaseGroup{group("live", "Harbor (Live)", "2026-12-04", "Album", known("Ana Reyes", "City Orchestra"), "Live")}, ""},
		{"live by both artists", "Harbor", both, []musicbrainz.ReleaseGroup{group("live", "Harbor (Live)", "2026-12-04", "Album", known(both...), "Live")}, "live"},
		{"live by one of the artists", "Harbor", both, []musicbrainz.ReleaseGroup{live}, ""},
		{"live EP", "Harbor", ana, []musicbrainz.ReleaseGroup{group("live", "Harbor (Live)", "2026-12-04", "EP", known(ana...), "Live")}, ""},
		{"live remixes", "Harbor", ana, []musicbrainz.ReleaseGroup{album("Harbor (Live)", "2026-12-04", "Remix")}, ""},
		{"remixes in the title", "Harbor", ana, []musicbrainz.ReleaseGroup{album("Harbor (Live Remixes)", "2026-12-04")}, ""},
		{"volume", "Harbor", ana, []musicbrainz.ReleaseGroup{album("Harbor: Volume 2", "2026-12-04")}, ""},
		{"volume without a number", "Harbor", ana, []musicbrainz.ReleaseGroup{album("Harbor (Live, Vol. Two)", "2026-12-04")}, ""},
		{"part", "Harbor", ana, []musicbrainz.ReleaseGroup{album("Harbor - Live Part II", "2026-12-04")}, ""},
		{"number", "Harbor", ana, []musicbrainz.ReleaseGroup{album("Harbor: II (Live)", "2026-12-04")}, ""},
		{"number after a sign", "Harbor", ana, []musicbrainz.ReleaseGroup{album("Harbor (Live) #2", "2026-12-04")}, ""},
		{"night", "Harbor", ana, []musicbrainz.ReleaseGroup{album("Harbor: Live, Night Two", "2026-12-04")}, ""},
		{"two live releases", "Harbor", ana, []musicbrainz.ReleaseGroup{live, album("Harbor: Live at Home", "2026-12-04")}, ""},
		{"studio album", "Harbor", ana, []musicbrainz.ReleaseGroup{live, studio("Harbor", "2019-01-01", "Album", ana...)}, "studio"},
		{"undated studio album", "Harbor", ana, []musicbrainz.ReleaseGroup{live, studio("Harbor", "", "Album", ana...)}, "studio"},
		{"studio album with a longer title", "Harbor", ana, []musicbrainz.ReleaseGroup{live, studio("Harbor: Ten Songs", "2026-12-01", "Album", ana...)}, "studio"},
		{"older studio album with a longer title", "Harbor", ana, []musicbrainz.ReleaseGroup{live, studio("Harbor: Ten Songs", "2019-12-01", "Album", ana...)}, ""},
		{"single of the same name", "Harbor", ana, []musicbrainz.ReleaseGroup{live, studio("Harbor", "2026-10-01", "Single", ana...)}, ""},
		{"studio album spelled differently", "Harbour", ana, []musicbrainz.ReleaseGroup{album("Harbour (Live)", "2026-12-04"), studio("Harbor", "2019-01-01", "Single", ana...)}, ""},
		{"studio album without the brackets", "Harbor (Suite)", ana, []musicbrainz.ReleaseGroup{album("Harbor (Suite) [Live]", "2026-12-04"), studio("Harbor", "2026-10-04", "Album", ana...)}, ""},
		{"studio album without the subtitle", "Harbor: Ten Songs", ana, []musicbrainz.ReleaseGroup{album("Harbor: Ten Songs - Live", "2026-12-04"), studio("Harbor", "2026-10-04", "Album", ana...)}, ""},
		{"studio album without the article and EP", "The Harbor EP", ana, []musicbrainz.ReleaseGroup{album("The Harbor EP (Live)", "2026-12-04"), studio("Harbor", "2026-10-04", "Single", ana...)}, ""},
		{"studio album by one of the artists", "Harbor", both, []musicbrainz.ReleaseGroup{group("live", "Harbor (Live)", "2026-12-04", "Album", known(both...), "Live"), studio("Harbor", "2026", "Album", ana...)}, ""},
		{"studio album by the artist's group", "Harbor", ana, []musicbrainz.ReleaseGroup{live, studio("Harbor", "2019-11-30", "Album", "Ana Reyes Quintet")}, ""},
		{"single by the leader of the group", "Harbor", []string{"Ana Reyes Quintet"}, []musicbrainz.ReleaseGroup{group("live", "Harbor (Live)", "2026-12-04", "Album", known("Ana Reyes Quintet"), "Live"), studio("Harbor", "2026-10-01", "Single", ana...)}, ""},
		{"other match with the same score", "Coast", ana, []musicbrainz.ReleaseGroup{album("Coast (Live)", "2026-12-04"), group("other", "Coasy", "2026-12-04", "Album", known(ana...), "Compilation", "Soundtrack")}, "other"},
		{"studio album with a guest", "Harbor", ana, []musicbrainz.ReleaseGroup{live, studio("Harbor", "2019-11-30", "Album", "Ana Reyes", "Orchestra of the Northern Coast")}, "studio"},
		{"album of the same name by another artist", "Harbor", ana, []musicbrainz.ReleaseGroup{live, studio("Harbor", "2026-10-01", "Album", "Ulla Berg")}, "live"},
	} {
		t.Run(c.name, func(t *testing.T) {
			expectMatch(t, matchKnownArtists(t, c.groups, c.groups, &pb.MatchReleaseRequest{Title: c.title, Artists: c.artists, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}}), c.want)
		})
	}
}

func TestLiveReleaseIsNotOneOfASeries(t *testing.T) {
	for title, want := range map[string]bool{
		"Harbor (Live 2)":              false,
		"Harbor (Live) II":             false,
		"Harbor (Live) 2":              false,
		"Harbor (Live II: Oslo)":       false,
		"Harbor (Live in Oslo) 3":      false,
		"Harbor: Live in Oslo, Two":    false,
		"Harbor: Live, Day 2":          false,
		"Harbor: Day One (Live)":       false,
		"Harbor (Live, Set II)":        false,
		"Harbor (Live, Show #3)":       false,
		"Harbor (Live, 2nd Night)":     false,
		"Harbor: Second Night":         false,
		"Harbor: Live, the Third Show": false,
		"Harbor (Live, 1st Set)":       false,
		"Harbor (Live 2, 4 May 2026)":  false,

		"Harbor (Live)":                                      true,
		"Harbor (Live 2026)":                                 true,
		"Harbor: Live in 1999":                               true,
		"Harbor (Live '99)":                                  true,
		"Harbor: Live 2019-2023":                             true,
		"Harbor: Live 2019–23":                               true,
		"Harbor (Live in Oslo)":                              true,
		"Harbor (Live at the Night & Day Café)":              true,
		"Harbor: Live on 42nd Street":                        true,
		"Harbor: Live at Sunset":                             true,
		"Harbor: Live on New Year's Day 2026":                true,
		"Harbor (Live 4 December 2026)":                      true,
		"Harbor (Live in Oslo, December 4)":                  true,
		"Harbor (Live in Oslo, Dec. 4th)":                    true,
		"Harbor (Live 04.12.2026)":                           true,
		"Harbor (Live 2026-12-04)":                           true,
		"Harbor (Live 12/4/26)":                              true,
		"Harbor: Songs From Concerts 2019-2023 6 Piece Band": true,
	} {
		t.Run(title, func(t *testing.T) {
			groups := []musicbrainz.ReleaseGroup{{ID: "live", Title: title, FirstReleaseDate: "2026-12-04", PrimaryType: "Album", SecondaryTypes: []string{"Live"}, ArtistCredit: known("Ana Reyes")}}
			resp := matchKnownArtists(t, groups, groups, &pb.MatchReleaseRequest{Title: "Harbor", Artists: []string{"Ana Reyes"}, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}})
			if (resp.Match != nil) != want {
				t.Errorf("resp = %v", resp)
			}
		})
	}
}

func TestMainArtistIsEnoughOnlyWithoutDoubt(t *testing.T) {
	ana, both := []string{"Ana Reyes"}, []string{"Ana Reyes", "Bo Lindqvist"}
	three := []string{"Ana Reyes", "City Orchestra", "Bo Lindqvist"}
	group := func(id, title, released, kind string, credited []string, secondary ...string) musicbrainz.ReleaseGroup {
		return musicbrainz.ReleaseGroup{ID: id, Title: title, FirstReleaseDate: released, PrimaryType: kind, SecondaryTypes: secondary, ArtistCredit: known(credited...)}
	}
	alone := group("alone", "Harbor", "2026-12-03", "Album", ana)
	for _, c := range []struct {
		name, title string
		artists     []string
		groups      []musicbrainz.ReleaseGroup
		want        string
	}{
		{"main artist only", "Harbor", both, []musicbrainz.ReleaseGroup{alone}, "alone"},
		{"main artist of three", "Harbor", three, []musicbrainz.ReleaseGroup{alone}, "alone"},
		{"two of three", "Harbor", three, []musicbrainz.ReleaseGroup{group("two", "Harbor", "2026-12-03", "Album", both)}, "two"},
		{"other artist only", "Harbor", both, []musicbrainz.ReleaseGroup{group("other", "Harbor", "2026-12-03", "Album", []string{"Bo Lindqvist"})}, ""},
		{"main artist with someone else", "Harbor", both, []musicbrainz.ReleaseGroup{group("other", "Harbor", "2026-12-03", "Album", []string{"Ana Reyes", "Cy Marsh"})}, ""},
		{"similar main artist", "Harbor", both, []musicbrainz.ReleaseGroup{group("other", "Harbor", "2026-12-03", "Album", []string{"Ana Reyez"})}, ""},
		{"similar title", "Harbor", both, []musicbrainz.ReleaseGroup{group("other", "Harbors", "2026-12-03", "Album", ana)}, ""},
		{"longer title", "Harbor", both, []musicbrainz.ReleaseGroup{group("other", "Harbor (Suite)", "2026-12-03", "Album", ana)}, ""},
		{"a month apart", "Harbor", both, []musicbrainz.ReleaseGroup{group("other", "Harbor", "2026-11-03", "Album", ana)}, ""},
		{"year only", "Harbor", both, []musicbrainz.ReleaseGroup{group("other", "Harbor", "2026", "Album", ana)}, ""},
		{"solo EP", "Harbor", both, []musicbrainz.ReleaseGroup{group("other", "Harbor", "2026-12-03", "EP", ana)}, ""},
		{"solo single", "Harbor", both, []musicbrainz.ReleaseGroup{group("other", "Harbor", "2026-12-03", "Single", ana)}, ""},
		{"unknown type", "Harbor", both, []musicbrainz.ReleaseGroup{group("other", "Harbor", "2026-12-03", "", ana)}, ""},
		{"remixes", "Harbor", both, []musicbrainz.ReleaseGroup{group("other", "Harbor", "2026-12-03", "Album", ana, "Remix")}, ""},
		{"compilation", "Harbor", both, []musicbrainz.ReleaseGroup{group("other", "Harbor", "2026-12-03", "Album", ana, "Compilation")}, ""},
		{"various artists", "Harbor", []string{"V/A", "Bo Lindqvist"}, []musicbrainz.ReleaseGroup{group("other", "Harbor", "2026-12-03", "Album", []string{"Various Artists"})}, ""},
		{"album by both", "Harbor", both, []musicbrainz.ReleaseGroup{alone, group("both", "Harbor", "2026-12-01", "Album", both)}, "both"},
		{"longer album with someone else", "Harbor", both, []musicbrainz.ReleaseGroup{alone, group("other", "Harbor: Duets", "2026-12-04", "Album", []string{"Ana Reyes", "B. Lind Project"})}, ""},
		{"earlier single", "Harbor", both, []musicbrainz.ReleaseGroup{alone, group("single", "Harbor", "2026-10-01", "Single", ana)}, "alone"},
		{"two albums", "Harbor", both, []musicbrainz.ReleaseGroup{alone, group("again", "Harbor", "2026-12-04", "Album", ana)}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			expectMatch(t, matchKnownArtists(t, c.groups, c.groups, &pb.MatchReleaseRequest{Title: c.title, Artists: c.artists, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}}), c.want)
		})
	}
}

func TestDoubtfulMatchWaitsForTheSearchByArtistID(t *testing.T) {
	under := func(name, id, current string) musicbrainz.ArtistCredit {
		return musicbrainz.ArtistCredit{Name: name, Artist: musicbrainz.Artist{ID: id, Name: current}}
	}
	album := func(id, title, released string, credits []musicbrainz.ArtistCredit, secondary ...string) musicbrainz.ReleaseGroup {
		return musicbrainz.ReleaseGroup{ID: id, Title: title, FirstReleaseDate: released, PrimaryType: "Album", SecondaryTypes: secondary, ArtistCredit: credits}
	}
	alias := func(id, name, other string) musicbrainz.Artist {
		return musicbrainz.Artist{ID: id, Name: name, Aliases: []musicbrainz.Alias{{Name: other}}}
	}
	reya := alias("a1", "Reya", "Ana Reyes")
	live := album("live", "Harbor (Live)", "2026-12-04", []musicbrainz.ArtistCredit{under("Ana Reyes", "a1", "Reya")}, "Live")
	studio := album("studio", "Harbor", "2026-12-01", []musicbrainz.ArtistCredit{under("Reya", "a1", "Reya")})
	solo := album("solo", "Harbor", "2026-12-04", []musicbrainz.ArtistCredit{under("Ana Reyes", "a1", "Ana Reyes")})
	joint := album("joint", "Harbor", "2026-12-04", []musicbrainz.ArtistCredit{under("Ana Reyes", "a1", "Ana Reyes"), under("B. Lind Project", "b1", "B. Lind Project")})
	unknown := album("unknown", "Harbor", "2026-12-04", []musicbrainz.ArtistCredit{under("Ana Reyes", "a1", "Ana Reyes"), under("The Lind Project of the Coast", "b1", "The Lind Project of the Coast")})
	older := album("older", "Harbor: Ten Songs", "2019-12-01", []musicbrainz.ArtistCredit{under("Ana Reyes", "a1", "Reya")})
	ana, bo := musicbrainz.Artist{ID: "a1", Name: "Ana Reyes"}, alias("b1", "B. Lind Project", "Bo Lindqvist")
	one, both := []string{"Ana Reyes"}, []string{"Ana Reyes", "Bo Lindqvist"}
	for _, c := range []struct {
		name         string
		artists      []string
		known        []musicbrainz.Artist
		byName, byID []musicbrainz.ReleaseGroup
		want         string
	}{
		{"studio album under a new name", one, []musicbrainz.Artist{reya}, []musicbrainz.ReleaseGroup{live}, []musicbrainz.ReleaseGroup{live, studio}, "studio"},
		{"live release confirmed", one, []musicbrainz.Artist{reya}, []musicbrainz.ReleaseGroup{live}, []musicbrainz.ReleaseGroup{live}, "live"},
		{"doubt found only by name", one, []musicbrainz.Artist{reya}, []musicbrainz.ReleaseGroup{live, older}, []musicbrainz.ReleaseGroup{live}, ""},
		{"artist not found", one, nil, []musicbrainz.ReleaseGroup{live}, nil, ""},
		{"nothing found by ID", one, []musicbrainz.Artist{reya}, []musicbrainz.ReleaseGroup{live}, nil, ""},
		{"joint album under an alias", both, []musicbrainz.Artist{ana, bo}, []musicbrainz.ReleaseGroup{solo, joint}, []musicbrainz.ReleaseGroup{solo, joint}, "joint"},
		{"joint album under an unknown name", both, []musicbrainz.Artist{ana}, []musicbrainz.ReleaseGroup{solo}, []musicbrainz.ReleaseGroup{solo, unknown}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			catalog := &fakeCatalog{artists: musicbrainz.Page[musicbrainz.Artist]{Items: c.known}, groups: musicbrainz.Page[musicbrainz.ReleaseGroup]{Items: c.byName}, groupsByArtistID: c.byID}
			resp, err := NewService(catalog).MatchRelease(context.Background(), &pb.MatchReleaseRequest{
				Title: "Harbor", Artists: c.artists, Kind: pb.ReleaseKind_RELEASE_KIND_ALBUM, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}})
			if err != nil {
				t.Fatal(err)
			}
			expectMatch(t, resp, c.want)
		})
	}

	failing := &artistsUnavailable{fakeCatalog{groups: musicbrainz.Page[musicbrainz.ReleaseGroup]{Items: []musicbrainz.ReleaseGroup{live}}}}
	resp, err := NewService(failing).MatchRelease(context.Background(), &pb.MatchReleaseRequest{
		Title: "Harbor", Artists: one, Kind: pb.ReleaseKind_RELEASE_KIND_ALBUM, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}})
	if !errors.Is(err, errArtistsUnavailable) {
		t.Fatalf("resp = %v, err = %v", resp, err)
	}
}

var errArtistsUnavailable = errors.New("artists unavailable")

type artistsUnavailable struct{ fakeCatalog }

func (*artistsUnavailable) FindArtists(context.Context, string) ([]musicbrainz.Artist, error) {
	return nil, errArtistsUnavailable
}

func TestAlbumNumberInBracketsNeedsTheSameArtistDateAndKind(t *testing.T) {
	release := func(id, released, artist, kind string, secondary ...string) musicbrainz.ReleaseGroup {
		return musicbrainz.ReleaseGroup{ID: id, Title: "Red Pines", FirstReleaseDate: released, PrimaryType: kind, SecondaryTypes: secondary, ArtistCredit: credit(artist)}
	}
	fourth := release("fourth", "2026-12-04", "Red Pines", "Album")
	older := []musicbrainz.ReleaseGroup{release("first", "1999-09-14", "Red Pines", "Album"), release("third", "2019-03-22", "Red Pines", "Album")}
	for _, c := range []struct {
		name, title string
		groups      []musicbrainz.ReleaseGroup
		want        string
	}{
		{"same date", "Red Pines (LP4)", append([]musicbrainz.ReleaseGroup{fourth}, older...), "fourth"},
		{"spaced and Roman", "Red Pines (LP IV)", append([]musicbrainz.ReleaseGroup{fourth}, older...), "fourth"},
		{"only older albums", "Red Pines (LP4)", older, ""},
		{"other artist", "Red Pines (LP4)", []musicbrainz.ReleaseGroup{release("other", "2026-12-04", "Ana Reyes", "Album")}, ""},
		{"EP", "Red Pines (LP4)", []musicbrainz.ReleaseGroup{release("other", "2026-12-04", "Red Pines", "EP")}, ""},
		{"live", "Red Pines (LP4)", []musicbrainz.ReleaseGroup{release("other", "2026-12-04", "Red Pines", "Album", "Live")}, ""},
		{"compilation", "Red Pines (LP4)", []musicbrainz.ReleaseGroup{release("other", "2026-12-04", "Red Pines", "Album", "Compilation")}, ""},
		{"unknown type", "Red Pines (LP4)", []musicbrainz.ReleaseGroup{release("other", "2026-12-04", "Red Pines", "")}, ""},
		{"volume", "Red Pines (Vol. 4)", []musicbrainz.ReleaseGroup{fourth}, ""},
		{"album number and another version", "Red Pines (LP4) (Remixes)", []musicbrainz.ReleaseGroup{fourth}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			resp := matchAlbum(t, c.groups, &pb.MatchReleaseRequest{Title: c.title, Artists: []string{"Red Pines"}, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}})
			expectMatch(t, resp, c.want)
			if resp.Match.GetEditionNote() != "" {
				t.Errorf("edition note = %q", resp.Match.EditionNote)
			}
		})
	}
}

type namesakes struct {
	fakeCatalog
	similar, equal int
	lookups        int
	filter         musicbrainz.ArtistFilter
}

func (n *namesakes) FindArtists(_ context.Context, name string) ([]musicbrainz.Artist, error) {
	n.lookups++
	var found []musicbrainz.Artist
	for i := range n.similar {
		found = append(found, musicbrainz.Artist{ID: fmt.Sprint(name, " similar ", i), Name: "The " + name})
	}
	for i := range n.equal {
		found = append(found, musicbrainz.Artist{ID: fmt.Sprint(name, " equal ", i), Name: name})
	}
	return found, nil
}

func (n *namesakes) FindReleaseGroups(_ context.Context, _ string, filter musicbrainz.ArtistFilter) ([]musicbrainz.ReleaseGroup, error) {
	n.filter = filter
	return nil, nil
}

func TestSearchByArtistIDStaysShort(t *testing.T) {
	many := []string{"Ana", "Bo", "Cy", "Dee", "Eve", "Flo", "Gus", "Hal"}
	for _, c := range []struct {
		name                         string
		artists                      []string
		similar, equal, ids, lookups int
	}{
		{"few namesakes", many[:2], 5, 5, 20, 2},
		{"many similar names", many[:2], 20, 3, 6, 2},
		{"only similar names", many[:1], 40, 0, 40, 1},
		{"many equal names of one artist", many[:1], 0, 100, 100, 1},
		{"many equal names of several artists", many[:4], 0, 100, 100, 4},
		{"many artists", many, 0, 1, 5, 5},
	} {
		t.Run(c.name, func(t *testing.T) {
			catalog := &namesakes{similar: c.similar, equal: c.equal}
			if _, err := NewService(catalog).MatchRelease(t.Context(), &pb.MatchReleaseRequest{Title: "Harbor", Artists: c.artists, Kind: pb.ReleaseKind_RELEASE_KIND_ALBUM}); err != nil {
				t.Fatal(err)
			}
			if len(catalog.filter.IDs) != c.ids || catalog.lookups != c.lookups {
				t.Errorf("%d IDs after %d lookups, want %d after %d", len(catalog.filter.IDs), catalog.lookups, c.ids, c.lookups)
			}
		})
	}
}
