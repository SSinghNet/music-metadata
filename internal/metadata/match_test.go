package metadata

import (
	"context"
	"errors"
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

func TestLiveReleaseNeedsTheSameNameArtistAndDate(t *testing.T) {
	group := func(title, released, kind, artist string, secondary ...string) musicbrainz.ReleaseGroup {
		return musicbrainz.ReleaseGroup{ID: title + released, Title: title, FirstReleaseDate: released, PrimaryType: kind, SecondaryTypes: secondary, ArtistCredit: credit(artist)}
	}
	live := group("Harbor (Live)", "2026-12-04", "Album", "Ana", "Live")
	for _, c := range []struct {
		name, wanted string
		groups       []musicbrainz.ReleaseGroup
		want         string
	}{
		{"live in brackets", "Harbor", []musicbrainz.ReleaseGroup{live}, live.ID},
		{"live with a subtitle", "HARBOR: ONE", []musicbrainz.ReleaseGroup{group("Harbor One: Songs From Concerts 2019-2023", "2026-12-04", "Album", "Ana", "Live")}, "Harbor One: Songs From Concerts 2019-20232026-12-04"},
		{"longer name", "Harbor", []musicbrainz.ReleaseGroup{group("Harbor Lights (Live)", "2026-12-04", "Album", "Ana", "Live")}, ""},
		{"a month apart", "Harbor", []musicbrainz.ReleaseGroup{group("Harbor (Live)", "2026-11-04", "Album", "Ana", "Live")}, ""},
		{"undated", "Harbor", []musicbrainz.ReleaseGroup{group("Harbor (Live)", "", "Album", "Ana", "Live")}, ""},
		{"similar artist", "Harbor", []musicbrainz.ReleaseGroup{group("Harbor (Live)", "2026-12-04", "Album", "Anna", "Live")}, ""},
		{"live remixes", "Harbor", []musicbrainz.ReleaseGroup{group("Harbor (Live)", "2026-12-04", "Album", "Ana", "Live", "Remix")}, ""},
		{"studio album", "Harbor", []musicbrainz.ReleaseGroup{live, group("Harbor", "2019-01-01", "Album", "Ana")}, "Harbor2019-01-01"},
		{"studio album with a longer title", "Harbor", []musicbrainz.ReleaseGroup{live, group("Harbor: Ten Songs", "2026-12-01", "Album", "Ana")}, "Harbor: Ten Songs2026-12-01"},
		{"older studio album with a longer title", "Harbor", []musicbrainz.ReleaseGroup{live, group("Harbor: Ten Songs", "2019-12-01", "Album", "Ana")}, ""},
		{"single of the same name", "Harbor", []musicbrainz.ReleaseGroup{live, group("Harbor", "2026-10-01", "Single", "Ana")}, ""},
		{"album of the same name by another artist", "Harbor", []musicbrainz.ReleaseGroup{live, group("Harbor", "2026-10-01", "Album", "Ulla Berg")}, live.ID},
		{"two live releases", "Harbor", []musicbrainz.ReleaseGroup{live, group("Harbor: Live at Home", "2026-12-04", "Album", "Ana", "Live")}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			resp := matchAlbum(t, c.groups, &pb.MatchReleaseRequest{Title: c.wanted, Artists: []string{"Ana"}, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}})
			if resp.Match.GetRelease().GetId() != c.want {
				t.Fatalf("got %q, want %q: %v", resp.Match.GetRelease().GetId(), c.want, resp)
			}
		})
	}
}

func TestMainArtistIsEnoughForAnExactTitleAndDate(t *testing.T) {
	both := []string{"Ana Reyes", "Bo Lindqvist"}
	for _, c := range []struct {
		name, found, released, kind string
		wanted, credited            []string
		secondary                   []string
		want                        bool
	}{
		{"main artist only", "Harbor", "2026-12-03", "Album", both, []string{"Ana Reyes"}, nil, true},
		{"main artist of three", "Harbor", "2026-12-03", "Album", []string{"Ana Reyes", "City Orchestra", "Bo Lindqvist"}, []string{"Ana Reyes"}, nil, true},
		{"two of three", "Harbor", "2026-12-03", "Album", []string{"Ana Reyes", "City Orchestra", "Bo Lindqvist"}, both, nil, true},
		{"other artist only", "Harbor", "2026-12-03", "Album", both, []string{"Bo Lindqvist"}, nil, false},
		{"main artist with someone else", "Harbor", "2026-12-03", "Album", both, []string{"Ana Reyes", "Cy Marsh"}, nil, false},
		{"similar title", "Harbors", "2026-12-03", "Album", both, []string{"Ana Reyes"}, nil, false},
		{"longer title", "Harbor (Suite)", "2026-12-03", "Album", both, []string{"Ana Reyes"}, nil, false},
		{"a month apart", "Harbor", "2026-11-03", "Album", both, []string{"Ana Reyes"}, nil, false},
		{"year only", "Harbor", "2026", "Album", both, []string{"Ana Reyes"}, nil, false},
		{"single", "Harbor", "2026-12-03", "Single", both, []string{"Ana Reyes"}, nil, false},
		{"remixes", "Harbor", "2026-12-03", "Album", both, []string{"Ana Reyes"}, []string{"Remix"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			resp := matchAlbum(t, []musicbrainz.ReleaseGroup{{Title: c.found, FirstReleaseDate: c.released, PrimaryType: c.kind, SecondaryTypes: c.secondary, ArtistCredit: credit(c.credited...)}},
				&pb.MatchReleaseRequest{Title: "Harbor", Artists: c.wanted, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}})
			if (resp.Match != nil) != c.want {
				t.Fatalf("resp = %v", resp)
			}
		})
	}
	resp := matchAlbum(t, []musicbrainz.ReleaseGroup{
		{ID: "alone", Title: "Harbor", FirstReleaseDate: "2026-12-04", ArtistCredit: credit("Ana Reyes")},
		{ID: "together", Title: "Harbor", FirstReleaseDate: "2026-12-01", ArtistCredit: credit(both...)},
	}, &pb.MatchReleaseRequest{Title: "Harbor", Artists: both, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}})
	if resp.Match.GetRelease().GetId() != "together" {
		t.Fatalf("match = %v", resp.Match)
	}
}

func TestAlbumNumberInBracketsNeedsTheSameArtistAndDate(t *testing.T) {
	album := func(id, released, artist string) musicbrainz.ReleaseGroup {
		return musicbrainz.ReleaseGroup{ID: id, Title: "Red Pines", FirstReleaseDate: released, ArtistCredit: credit(artist)}
	}
	older := []musicbrainz.ReleaseGroup{album("first", "1999-09-14", "Red Pines"), album("third", "2019-03-22", "Red Pines")}
	for _, c := range []struct {
		name, title string
		groups      []musicbrainz.ReleaseGroup
		want        string
	}{
		{"same date", "Red Pines (LP4)", append([]musicbrainz.ReleaseGroup{album("fourth", "2026-12-04", "Red Pines")}, older...), "fourth"},
		{"spaced and Roman", "Red Pines (LP IV)", append([]musicbrainz.ReleaseGroup{album("fourth", "2026-12-04", "Red Pines")}, older...), "fourth"},
		{"only older albums", "Red Pines (LP4)", older, ""},
		{"other artist", "Red Pines (LP4)", []musicbrainz.ReleaseGroup{album("other", "2026-12-04", "Ana Reyes")}, ""},
		{"volume", "Red Pines (Vol. 4)", []musicbrainz.ReleaseGroup{album("fourth", "2026-12-04", "Red Pines")}, ""},
		{"album number and another version", "Red Pines (LP4) (Remixes)", []musicbrainz.ReleaseGroup{album("fourth", "2026-12-04", "Red Pines")}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			resp := matchAlbum(t, c.groups, &pb.MatchReleaseRequest{Title: c.title, Artists: []string{"Red Pines"}, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}})
			if resp.Match.GetRelease().GetId() != c.want || resp.Match.GetEditionNote() != "" {
				t.Fatalf("got %q, want %q: %v", resp.Match.GetRelease().GetId(), c.want, resp)
			}
		})
	}
}
